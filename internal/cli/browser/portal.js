
const portalOrigin = "https://i.seu.edu.cn";
// 门户外壳的两个合法落点。直接打开 /index.html 时，页面的 axios 响应拦截器会因
// WKWebView 不给响应头而抛出 TypeError（e.headers），SPA 挂载不出来；走统一认证的
// /login 入口会先拿 ticket 再回到这两个落点之一，此时应用中心正常渲染。两者是同一份
// 文档（实测字节数一致），只是落点由服务端决定，所以都必须接受。
const portalHomePath = "/index.html";
const portalAltHomePath = "/default/index.html";
const portalHomePaths = [portalHomePath, portalAltHomePath];
// 能稳定挂载门户外壳的入口。
const portalSignonURL = "https://i.seu.edu.cn/login";
// 应用中心入口与内容都在这个同源 iframe 里。
const portalFramePath = "/SYS_TEMPLATE_DESIGN/pc/index.html";
const portalFrameRoot = "/SYS_TEMPLATE_DESIGN/";
const portalEntryLabel = "应用中心";
const portalInputPlaceholder = "请输入服务名称";
const portalEmptyText = "未找到相关服务";
// 只读取当前可见的一批结果，不滚动、不翻页，也不代表全量应用。
const portalBatchLimit = 50;
// 提交搜索时给输入框打的标记：门户重新渲染应用中心会换掉输入框，标记随之消失。
const portalSearchMark = "data-seu-cli-search";
// 每次提交用不同的标记值：复用空间时，上一次查询留下的标记不会被当成本次的。
let portalSearchSeq = 0;
const portalSearchToken = () => "seu-cli-" + Date.now().toString(36) + "-" + (++portalSearchSeq);
// 这两个状态说明本次搜索已被页面丢弃，需要重新提交。
const portalSearchLost = ["search_unverified", "keyword_unverified"];
// 空词查询读到的列表和提交前一模一样时，用这个不可能命中的词确认搜索通道仍然有效。
const portalProbeKeyword = "__seu_cli_probe__";
// 哨兵词需要自己的时间：主时限不够时，只在需要核验时延长这么多。
const portalProbeBudget = 3000;

const portalSleep = wait => new Promise(resolve => setTimeout(resolve, wait));
const portalRemaining = deadline => Math.max(0, deadline - Date.now());

const portalExactText = label => "text=" + JSON.stringify(label);

function portalRoute() {
  return { origin: location.origin, path: location.pathname };
}

function portalHost(origin) {
  try { return new URL(origin).hostname; } catch { return null; }
}

// 失败分支只回状态和诊断计数，不回任何页面地址或页面文本。
// 入口在同源 iframe 里：只认 同源 + 该路由 + 唯一可见的 .nav__title。
// 函数体自包含（page.evaluate 不传闭包），常量经参数传入。
function portalEntryView(spec) {
  if (location.origin !== spec.origin) return { state: "origin_unverified" };
  if (!spec.homePaths.includes(location.pathname)) return { state: "route_unverified" };
  const docs = [];
  for (const frame of document.querySelectorAll("iframe")) {
    let view = null;
    let doc = null;
    try { view = frame.contentWindow.location; } catch { view = null; }
    if (!view || view.origin !== spec.origin || view.pathname !== spec.framePath) continue;
    try { doc = frame.contentDocument; } catch { doc = null; }
    if (doc) docs.push(doc);
  }
  if (docs.length !== 1) return { state: "entry_unverified", frames: docs.length, matches: 0 };
  const matches = [...docs[0].querySelectorAll(".nav__title")].filter(node =>
    node.getClientRects().length > 0
    && node.textContent.trim() === spec.label);
  if (matches.length !== 1) return { state: "entry_unverified", frames: 1, matches: matches.length };
  return { state: "ok", matches: 1 };
}

// 只认：同源 + 模板路由下的 iframe + 唯一的搜索框和搜索按钮。
// active 用来确认当前就是应用中心，而不是另一个同样带卡片的结果页。
function portalPanelView(spec) {
  if (location.origin !== spec.origin) return { state: "origin_unverified" };
  if (!spec.homePaths.includes(location.pathname)) return { state: "route_unverified" };
  const panels = [];
  for (const frame of document.querySelectorAll("iframe")) {
    let view = null;
    let doc = null;
    try { view = frame.contentWindow.location; } catch { view = null; }
    if (!view || view.origin !== spec.origin || !view.pathname.startsWith(spec.frameRoot)) continue;
    try { doc = frame.contentDocument; } catch { doc = null; }
    if (!doc) continue;
    const card = doc.querySelector(".allServiceCard");
    if (!card || !card.getClientRects().length) continue;
    panels.push({
      inputs: card.querySelectorAll('input[placeholder="' + spec.placeholder + '"]').length,
      buttons: card.querySelectorAll(".allServiceItem_input_button").length,
      active: [...doc.querySelectorAll(".nav__title")].filter(node =>
        node.getClientRects().length > 0
        && node.textContent.trim() === spec.label
        && !!node.closest("li.el-menu-item")?.classList.contains("is-active")).length,
    });
  }
  if (panels.length !== 1) return { state: "panel_unverified", panels: panels.length };
  if (panels[0].inputs !== 1 || panels[0].buttons !== 1) {
    return { state: "panel_unverified", panels: 1, inputs: panels[0].inputs, buttons: panels[0].buttons };
  }
  return { state: "ok", panels: 1, active: panels[0].active };
}

// 在 iframe 内把输入框设为本次关键词（空词即清空）并点搜索按钮。
// 复用同一个空间时必须重设输入，否则空词查询会读到上一次的结果。
// 用原生 setter 触发框架的响应式更新。输入框带上 spec.mark，读结果时据此确认
// 眼前的输入框仍是提交搜索的那一个。
function portalSearch(spec) {
  if (location.origin !== spec.origin) return { state: "origin_unverified" };
  if (!spec.homePaths.includes(location.pathname)) return { state: "route_unverified" };
  let target = null;
  let panels = 0;
  for (const frame of document.querySelectorAll("iframe")) {
    let view = null;
    let doc = null;
    try { view = frame.contentWindow.location; } catch { view = null; }
    if (!view || view.origin !== spec.origin || !view.pathname.startsWith(spec.frameRoot)) continue;
    try { doc = frame.contentDocument; } catch { doc = null; }
    if (!doc) continue;
    const card = doc.querySelector(".allServiceCard");
    if (!card || !card.getClientRects().length) continue;
    panels++;
    const inputs = card.querySelectorAll('input[placeholder="' + spec.placeholder + '"]');
    const buttons = card.querySelectorAll(".allServiceItem_input_button");
    if (inputs.length !== 1 || buttons.length !== 1) return { state: "panel_unverified", panels, inputs: inputs.length, buttons: buttons.length };
    target = { frame, input: inputs[0], button: buttons[0] };
  }
  if (!target || panels !== 1) return { state: "panel_unverified", panels };
  const scope = target.input.ownerDocument.defaultView ?? target.frame.contentWindow;
  const setter = Object.getOwnPropertyDescriptor(scope.HTMLInputElement.prototype, "value")?.set;
  if (setter) setter.call(target.input, spec.keyword);
  else target.input.value = spec.keyword;
  for (const type of ["input", "change"]) {
    target.input.dispatchEvent(new scope.Event(type, { bubbles: true }));
  }
  target.input.setAttribute(spec.mark, spec.token);
  target.button.click();
  const value = target.input.value;
  if (value !== spec.keyword) return { state: "search_unverified", value_length: value.length };
  return { state: "ok" };
}

// 只读取可见的应用名；输入框必须是提交搜索的那一个，且正是本次关键词（空词必须是空）。
// 空结果必须同时出现真实的「未找到相关服务」标记。
function portalResultsView(spec) {
  if (location.origin !== spec.origin) return { state: "origin_unverified" };
  if (!spec.homePaths.includes(location.pathname)) return { state: "route_unverified" };
  let doc = null;
  let panels = 0;
  for (const frame of document.querySelectorAll("iframe")) {
    let view = null;
    let candidate = null;
    try { view = frame.contentWindow.location; } catch { view = null; }
    if (!view || view.origin !== spec.origin || !view.pathname.startsWith(spec.frameRoot)) continue;
    try { candidate = frame.contentDocument; } catch { candidate = null; }
    if (!candidate) continue;
    const card = candidate.querySelector(".allServiceCard");
    if (!card || !card.getClientRects().length) continue;
    panels++;
    doc = candidate;
  }
  if (panels !== 1 || !doc) return { state: "panel_unverified", panels };
  const active = [...doc.querySelectorAll(".nav__title")].filter(node =>
    node.getClientRects().length > 0
    && node.textContent.trim() === spec.label
    && !!node.closest("li.el-menu-item")?.classList.contains("is-active")).length;
  if (active !== 1) return { state: "panel_unverified", panels, active };
  const card = doc.querySelector(".allServiceCard");
  const input = card.querySelector('input[placeholder="' + spec.placeholder + '"]');
  if (!input) return { state: "panel_unverified", panels, inputs: 0 };
  // spec.snapshot 只用来记下提交搜索前当前可见的列表，不做任何核验。
  if (!spec.snapshot) {
    // 输入框被换掉说明应用中心重新渲染过，眼前的列表不是本次搜索的结果。
    // 空词查询只能靠这个标记发现：新输入框同样是空的。
    if (input.getAttribute(spec.mark) !== spec.token) return { state: "search_unverified" };
    const value = input.value;
    // 空词查询读到旧关键词的结果属于不可核验，而不是「未过滤的一批」。
    if (value !== spec.keyword) return { state: "keyword_unverified", value_length: value.length };
    // 只有真正还盖在页面上的加载指示才算加载中；逐级向上累计可见性，
    // 避免把 opacity 已经为 0 的残留元素当成还在加载。
    const loadingShown = node => {
      if (!node.getClientRects().length) return false;
      for (let ancestor = node; ancestor; ancestor = ancestor.parentElement) {
        const style = getComputedStyle(ancestor);
        if (style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0) return false;
      }
      return true;
    };
    if ([...card.querySelectorAll('[class*="loading"]')].some(loadingShown)) return null;
  }
  const services = [...card.querySelectorAll(".favoriteapp-center .we-tooltip.item")]
    .filter(node => node.getClientRects().length > 0)
    .map(node => node.textContent.trim())
    .filter(text => text.length > 0);
  const emptyNode = [...doc.querySelectorAll(".city_list")].find(node => node.getClientRects().length > 0);
  const markedEmpty = !!emptyNode && emptyNode.textContent.trim() === spec.emptyText;
  if (!services.length) {
    // 既没有条目也没有明确的空标记，说明还在加载或结构不可核验。
    if (!markedEmpty) return { state: "empty_unverified", service_count: 0 };
    return { state: "empty", services: [] };
  }
  if (markedEmpty) return { state: "list_ambiguous", service_count: services.length };
  const truncated = services.length > spec.limit;
  return { state: "ok", services: truncated ? services.slice(0, spec.limit) : services, truncated };
}

// 轮询到某个视图成立；期间出现登录页即判定需要登录。
async function awaitPortalView(page, view, spec, timeout, ready) {
  const deadline = Date.now() + timeout;
  let last = null;
  while (Date.now() < deadline) {
    const current = await page.evaluate(view, spec).catch(() => null);
    if (current) {
      if (ready(current)) return current;
      last = current;
    }
    if (await atLogin(page, portalRemaining(deadline))) return { state: "login_required" };
    await portalSleep(250);
  }
  return last ?? { state: "stale_unverified" };
}

// 连续两次读到相同结果才认为列表稳定；搜索被页面丢弃时立即返回，由调用方重新提交。
// 页面已经不在门户路由上时，先确认是不是转到了登录页。至少读一次，时限为 0 也读。
async function settlePortal(page, spec, timeout = 12000) {
  const deadline = Date.now() + timeout;
  let previous = null;
  let last = null;
  for (;;) {
    const view = await page.evaluate(portalResultsView, spec).catch(() => null);
    if (view) {
      last = view;
      if (portalSearchLost.includes(view.state)) return view;
      if (view.state === "ok" || view.state === "empty") {
        const signature = JSON.stringify([view.state, view.services, view.truncated ?? false]);
        if (signature === previous) return view;
        previous = signature;
      } else {
        previous = null;
        if (view.state === "origin_unverified" || view.state === "route_unverified") {
          if (await atLogin(page, portalRemaining(deadline))) return { state: "login_required" };
        }
      }
    } else {
      previous = null;
    }
    if (Date.now() >= deadline) break;
    await portalSleep(250);
  }
  return last ?? { state: "stale_unverified" };
}

// 提交一次搜索并等结果稳定。retry 为真表示这次提交没成功或已被页面丢弃，需要重新提交。
async function searchPortal(page, spec, keyword, deadline) {
  const token = portalSearchToken();
  const searched = await page.evaluate(portalSearch, { ...spec, keyword, token }).catch(() => null);
  // 重新渲染的中途文档会短暂读不到，搜索框也可能暂时不在：都当作这次提交没成功。
  if (!searched || searched.state === "panel_unverified") {
    return { view: { state: searched ? "panel_unverified" : "search_unverified" }, retry: true };
  }
  if (searched.state !== "ok") return { view: searched, retry: false };
  const view = await settlePortal(page, {
    ...spec, keyword, token, emptyText: portalEmptyText, limit: portalBatchLimit,
  }, portalRemaining(deadline));
  return { view, retry: portalSearchLost.includes(view.state) };
}

async function readPortal(page, keyword, timeout = 12000) {
  const atAuth = async current => !current
    || authHosts.includes(portalHost(current.origin))
    || await atLogin(page);
  let current = await page.evaluate(portalRoute).catch(() => null);
  if (await atAuth(current)) return { state: "login_required" };
  if (current.origin !== portalOrigin || !portalHomePaths.includes(current.path)) {
    // 回到独立的起始页，避免沿用上一次查询留下的页面状态。
    await open(page, input.url);
    current = await page.evaluate(portalRoute).catch(() => null);
    if (await atAuth(current)) return { state: "login_required" };
  }
  const panelSpec = {
    origin: portalOrigin, homePaths: portalHomePaths, frameRoot: portalFrameRoot,
    placeholder: portalInputPlaceholder, label: portalEntryLabel, mark: portalSearchMark,
  };
  const panelReady = view => view.state === "ok" && view.active === 1;
  // 进入后应用中心常常已经就绪：直接读，只有缺 panel 或当前不是应用中心才点入口。
  let panel = await page.evaluate(portalPanelView, panelSpec).catch(() => null);
  if (!panel || !panelReady(panel)) {
    const entry = await awaitPortalView(page, portalEntryView, {
      origin: portalOrigin, homePaths: portalHomePaths,
      framePath: portalFramePath, label: portalEntryLabel,
    }, timeout, view => view.state === "ok");
    if (entry.state !== "ok") return entry;
    // text= 选择器同时检查同源 iframe。
    await page.click(portalExactText(portalEntryLabel), { label: "打开门户应用中心" });
    panel = await awaitPortalView(page, portalPanelView, panelSpec, timeout, panelReady);
  }
  if (panel.state !== "ok") return panel;
  if (panel.active !== 1) return { state: "panel_unverified", panels: panel.panels, active: panel.active };

  // 空词也必须重新提交，把输入框清空后再读当前可见的一批。
  // 门户首次加载后会把应用中心重新渲染一次，输入框和已提交的搜索随之丢失；
  // 丢了就在同一个时限内重新提交，重复的只是同一次只读搜索。
  let deadline = Date.now() + timeout;
  // 提交前先记下当前可见的列表：空词查询读到的东西和它一模一样时，
  // 分不清是「搜索本来就没改变列表」还是「搜索被页面丢掉了」。
  const before = keyword === ""
    ? await page.evaluate(portalResultsView, { ...panelSpec, snapshot: true }).catch(() => null)
    : null;
  const unchanged = view => before?.state === "ok"
    && JSON.stringify(view.services ?? []) === JSON.stringify(before.services);
  let view = { state: "search_unverified" };
  // 时限用完时，最后一次提交可能连页面都没读到：那时报上一次真正看到的状态。
  let seen = null;
  for (;;) {
    if (await atLogin(page, portalRemaining(deadline))) return { state: "login_required" };
    const attempt = await searchPortal(page, panelSpec, keyword, deadline);
    view = attempt.view;
    if (view.state !== "stale_unverified") seen = view;
    let retry = attempt.retry;
    if (!retry && keyword === "" && unchanged(view)) {
      // 主时限不够做核验时延长一次；之后仍然只在这个时限内重试。
      if (portalRemaining(deadline) < portalProbeBudget) deadline = Date.now() + portalProbeBudget;
      // 用一个不可能命中的词确认搜索通道此刻有效：必须读到空结果。
      // 读到列表说明搜索被丢掉了，这份结果不能当成查询结果交出去。
      const probe = await searchPortal(page, panelSpec, portalProbeKeyword, deadline);
      if (probe.view.state === "login_required") return probe.view;
      retry = !(probe.view.state === "empty" || probe.view.state === "empty_unverified");
      if (retry) view = { state: "search_unverified" };
    }
    if (!retry) break;
    // 时限用完就按最后一次看到的状态如实报告，不再提交。
    if (Date.now() >= deadline) break;
    await portalSleep(250);
  }
  if (view.state === "stale_unverified" && seen) view = seen;
  if (view.state !== "ok" && view.state !== "empty") return { ...view, keyword };
  const report = { state: view.state, keyword, services: view.services ?? [] };
  if (view.truncated) report.truncated = true;
  return report;
}

// Native entry
if (await open(page, input.url)) {
  emit({state:"login_required"});
  return;
}
emit(await readPortal(page, input.keyword ?? ""));
