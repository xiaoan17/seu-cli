
const authHosts = ["auth.seu.edu.cn", "newids.seu.edu.cn", "ids.seu.edu.cn"];
// 校外网络访问门户和办事大厅时，学校会先把请求引到这个 VPN 网关；它不是统一认证页，
// 页面上通常没有任何输入框（实测是一张「请下载并安装客户端」的提示页），在网页里登录解决不了，
// 要用户本人先连上校园网或学校 VPN。
const gatewayHost = "vpn.seu.edu.cn";
const gatewayHint = "学校把这次访问引到了 VPN 网关（" + gatewayHost + "），统一认证登录解决不了："
  + "先连上校园网或学校 VPN，再重新运行命令。";
// 最近一次 atLogin 的结论是不是「停在 VPN 网关上」。每次 atLogin 开头复位：
// 一次运行里可能先后看几个页面，只有最后一次的结论算数，
// 否则「先停在网关、之后页面恢复正常」会把后面无关的 login_required 也染上网关的原因。
let stoppedAtGateway = false;
// 这些 reason 本身就是 atLogin 的结论（「停在需要用户操作的页」），停在网关时以网关为准。
const signonReasons = ["signon_page"];
// 停在 VPN 网关时，给「需要登录」的结果补上原因：调用方据此知道统一认证的口令不一定够用。
// 脚本自己给了别的 reason（http_401、store_missing、space_delegated……）时原样保留，
// 也不补 hint：那些原因与网关无关，reason 说东、hint 说西会让人无从下手。
function withGateway(value) {
  if (!stoppedAtGateway || !value || typeof value !== "object") return value;
  if (value.state !== "login_required" && value.state !== "login_pending") return value;
  if (value.reason !== undefined && value.reason !== null && !signonReasons.includes(value.reason)) return value;
  return { ...value, reason: "vpn_gateway", hint: gatewayHint };
}
const emit = value => complete(withGateway(value));
// 单点登录自动跳转的三个时限。缺省值就是历史行为；需要放宽（慢网、慢机器）时，
// 由调用方在 input.signon 里按项覆盖，例如 input.signon = { settle: 5000 }。
const signOnDefaults = { timeout: 15000, settle: 3000, poll: 100 };

// 只认有限的非负数（数字或数字串），其余一律回落到缺省值：
// 一个脏输入不能把等待变成死循环，也不能把「停住多久」变成 0 而误判。
function signOnTiming(overrides) {
  const source = overrides && typeof overrides === "object" ? overrides : {};
  const timing = {};
  for (const key of Object.keys(signOnDefaults)) {
    const raw = source[key];
    const value = typeof raw === "number" ? raw
      : typeof raw === "string" && raw.trim() !== "" ? Number(raw)
      : NaN;
    timing[key] = Number.isFinite(value) && value >= 0 ? value : signOnDefaults[key];
  }
  return timing;
}

// input 由 Go 侧拼在脚本最前面；脚本被单独执行时可能没有 input，那就用缺省值。
const signOnSettings = signOnTiming(typeof input === "object" && input ? input.signon : null);
// 单点登录自动跳转最长等这么久；途中地址一直在变就继续等。
const signOnTimeout = signOnSettings.timeout;
// 认证页或带 ticket 的落地页上，地址连续这么久没再变，才认定它停住了。
const signOnSettle = signOnSettings.settle;
const signOnPoll = signOnSettings.poll;

// 认证域名上出现可见密码框，才是马上要用户操作的登录页；认证域上只有别的输入框
// （验证码、搜索框）或本校页面上出现密码框（页内二次认证弹窗），都可能只是路过，
// 一律先按「可能还在中转」等地址停住再下结论。
// 统一认证会话仍有效时，子站的首次访问会自己走完「认证页 → 带 ticket 的落地页 → 目标页」，
// 途中认证页没有任何可见输入框；这段路程记为 passing，不算需要登录。
// 隐藏域（CSRF 之类）不算输入框：认证页上有没有隐藏 input 不能用来判断需不需要登录。
// 登录表单常被嵌在同源 iframe 里，此时顶层文档一个输入框都没有；跨源 iframe 读不到就按读不到处理。
// 裸域 seu.edu.cn 也是本校域名。
// loaded 表示文档已经加载完；没加载完的认证页还在准备跳转，不能当作停住。
// 函数体自包含（page.evaluate 不传闭包）。
function signOnView(hosts) {
  // 一个文档里渲染出来的输入框；读不到（跨源、文档被换掉）就当没有，绝不抛错。
  const visibleInputs = doc => {
    let found = [];
    try { found = [...doc.querySelectorAll('input:not([type="hidden"])')]; } catch { return []; }
    return found.filter(input => {
      try { return input.getClientRects().length > 0; } catch { return false; }
    });
  };
  const inputs = visibleInputs(document);
  let frames = [];
  try { frames = [...document.querySelectorAll("iframe")]; } catch {}
  for (const frame of frames) {
    let doc = null;
    try { doc = frame.contentDocument; } catch { doc = null; }
    if (doc) inputs.push(...visibleInputs(doc));
  }
  // Track document changes without copying tickets, fragments or redirect URLs.
  const href = performance.timeOrigin;
  const loaded = document.readyState === "complete";
  const password = inputs.some(input => input.type === "password");
  // 认证域：没有密码框就一律按「可能还在中转」等地址停住。
  if (hosts.includes(location.hostname)) return { login: true, passing: !password, href, loaded };
  // VPN 网关：已通过 VPN 认证的会话会自己跳回目标页，所以同样先等地址停住；
  // 停住不动就和登录页一样，需要用户本人操作。域名写在函数体里是因为 evaluate 不传闭包。
  if (location.hostname === "vpn.seu.edu.cn") return { login: true, passing: true, gateway: true, href, loaded };
  const campus = location.hostname === "seu.edu.cn" || location.hostname.endsWith(".seu.edu.cn");
  // 本校页面上的密码框可能被 SSO 自己清掉，同样先等地址停住。
  if (campus && password) return { login: true, passing: true, href, loaded };
  // ticket 除了查询串和 hash，也可能落在路径段里（/ticket=ST-x、/ticket/ST-x、;ticket=ST-x）。
  const ticket = new URLSearchParams(location.search).has("ticket")
    || /ticket=/.test(location.hash)
    || /(?:^|[\/;])ticket(?:=|\/|$)/i.test(location.pathname ?? "");
  return { login: false, passing: ticket, href, loaded };
}

// 等单点登录的自动跳转走完再下结论：只有停在登录页不动才是真的需要登录。
// 地址还在变、或文档还没加载完，就继续等（慢网下跳转可能超过几秒）；
// 地址连续 signOnSettle 没变才算停住。不在跳转途中时只读一次就返回。
// signOnView 判不准（认证域上只有非密码输入框、本校页面上有密码框）时也走 passing，
// 所以这类页面同样要等地址停住，超时则按最后看到的状态如实报告。
async function detectLogin(page, timeout) {
  const deadline = Date.now() + timeout;
  let passing = false;
  let href = null;
  let stillSince = Date.now();
  // 只看本次的结论：上一次调用停在网关不代表这一次也停在网关。
  stoppedAtGateway = false;
  // 结论是「停在需要用户操作的页面」且那一页是 VPN 网关时记一笔，emit 会据此补上原因。
  const conclude = view => {
    stoppedAtGateway = !!(view?.login && view.gateway);
    return !!view?.login;
  };
  for (;;) {
    const view = await page.evaluate(signOnView, authHosts).catch(() => null);
    // 跳转途中文档会短暂读不到；从没见过跳转时读不到就按原样当作不在登录页。
    if (!view) {
      if (!passing) return false;
    } else if (!view.passing) {
      return conclude(view);
    } else {
      passing = true;
      if (view.href !== href || !view.loaded) {
        href = view.href;
        stillSince = Date.now();
      } else if (Date.now() - stillSince >= signOnSettle) {
        return conclude(view);
      }
    }
    if (Date.now() >= deadline) return conclude(view);
    await new Promise(resolve => setTimeout(resolve, signOnPoll));
  }
}

// Navigation can reach sign-on after a tile click or an asynchronous redirect.
// Prompt only on explicit opt-in, at most once per CLI invocation.
let prompted = false;
async function atLogin(page, timeout = signOnTimeout) {
  if (!await detectLogin(page, timeout)) return false;
  if (!input.interactive || stoppedAtGateway || prompted) return true;
  prompted = true;
  await call("signin");
  return detectLogin(page, signOnTimeout);
}

async function open(page, url) {
  // The portal root redirects to a plaintext URL. Start at the TLS landing page.
  if (url === "https://i.seu.edu.cn/") url += "index.html";
  try { await page.goto(url, { timeout: 14000 }); } catch {}
  // goto 可能在认证中转页上就返回：等跳转走完，调用方读到的才是最终落点。
  // 返回值就是「是否停在需要用户操作的登录页」，调用方不必再等一遍。
  // Give SPA redirects one event loop turn after the initial document load.
  await delay(250);
  return atLogin(page);
}

// 门户外壳的入口。实测直接打开 /index.html 时，页面的 axios 响应拦截器会因 WKWebView
// 不给响应头而抛出 TypeError（e.headers），SPA 挂载不出来，应用中心 iframe 停在
// about:blank；走统一认证的 /login 会先拿 ticket 再回到 /index.html 或
// /default/index.html，此时应用中心正常渲染。两者是同一份文档。
const portalEntry = "https://i.seu.edu.cn/login";

async function openCampusCard(portal) {
  const portalIsReady = acceptLogin => {
    if (acceptLogin && document.querySelector('input[type="password"]')) return true;
    if (location.origin !== "https://i.seu.edu.cn") return null;
    const frames = [...document.querySelectorAll("iframe")].map(frame => frame.contentDocument).filter(Boolean);
    const lists = [document, ...frames].map(doc => [...doc.querySelectorAll(".favoriteapp-center .we-tooltip.item")])
      .filter(tiles => tiles.length);
    if (lists.length !== 1) return null;
    const matches = lists[0].flatMap((tile, index) =>
      tile.getClientRects().length && tile.textContent.trim() === "校园卡" ? [index] : []);
    return matches.length === 1 ? { index: matches[0] } : null;
  };
  if (!(await portal.evaluate(portalIsReady, false).catch(() => false))) {
    if (await open(portal, portalEntry)) return { state: "login_required" };
    await portal.waitForFunction(portalIsReady, true, { timeout: 12000 }).catch(() => {});
  }
  if (await atLogin(portal)) return { state: "login_required" };
  const position = await portal.evaluate(portalIsReady, false);
  if (!position) return { state: "card_entry_unavailable" };
  const tile = "css=.favoriteapp-center .we-tooltip.item >> nth=" + position.index;
  await portal.click(tile);
  const page = portal;
  const cardIsReady = acceptLogin => (acceptLogin && !!document.querySelector('input[type="password"]'))
    || (location.origin === "https://vcard-app.seu.edu.cn"
      && location.pathname === "/campus-card-pc/campusCard"
      && /账户余额\s*[：:]\s*[￥¥]/.test(document.body?.innerText ?? ""));
  await page.waitForFunction(cardIsReady, true, { timeout: 12000 }).catch(() => {});
  if (await atLogin(page)) return { state: "login_required" };
  return await page.evaluate(cardIsReady, false).catch(() => false)
    ? { state: "ok", page }
    : { state: "unavailable" };
}
