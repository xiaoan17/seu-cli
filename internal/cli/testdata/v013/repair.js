
const repairSpaceName = "东南大学报修";
const spaces = await listTaskSpaces();
// 挑空间与所有权状态机只有 campus.js 一份：这里只负责把它算出来的结论落到报修自己的口径上。
const existing = findSpace(spaces, repairSpaceName, input.space);
const result = (state, space, extra = {}) =>
  console.log("SEU_CLI_RESULT " + JSON.stringify({ state, space, ...extra }));
async function repairPage() {
  const decision = decideSpace(existing, {
    name: repairSpaceName, space: input.space, resume: input.resume, missingState: "space_missing",
  });
  // 编号命中但那个空间不是报修的：报修自己的口径是 wrong_space 并带上那个空间的编号，
  // 共享状态机只按「找不到」报编号，所以这一格留在本地。
  if (decision.action === "missing" && existing) {
    result("wrong_space", existing.id);
    return;
  }
  if (decision.action === "missing" || decision.action === "blocked") {
    result(decision.state, decision.space);
    return;
  }

  const task = decision.action === "create" ? await taskSpace(repairSpaceName)
    : decision.action === "takeover" ? await takeOverTaskSpace(decision.space)
    : decision.action === "claim" ? await claimTaskSpace(decision.space)
    : await taskSpace(decision.space);
  announce(task, decision.newSpace);

  const tabs = await task.tabs();
  const serviceTabs = tabs.filter(tab => {
    try {
      return [campusOrigin, ...authOrigins].includes(new URL(tab.url).origin);
    } catch {
      return false;
    }
  });
  const blank = tabs.length === 1 && tabs[0].url === "about:blank";
  // 新建空间只有一个页面时，无论它的初始标签是什么（chrome://newtab/、about:blank
  // 或 Ego 自己的起始页），都当作可用的空白页；页面数不恰为 1 时一律不碰。
  const fresh = decision.newSpace && tabs.length === 1 && (await task.pages()).length === 1;
  let target = serviceTabs.length === 1 ? serviceTabs[0] : null;
  if (!target && !serviceTabs.length && (blank || fresh)) target = tabs[0];
  if (!target) {
    result("portal_tab_ambiguous", task.spaceId);
    return;
  }

  const page = target.label ? task.page(target.label) : await task.adopt(target.page);
  // open 会等单点登录的自动跳转走完，之后读到的才是最终落点。
  if (!serviceTabs.length) await open(page, input.url);

  const view = () => page.evaluate(() => ({
    origin: location.origin,
    host: location.hostname,
    path: location.pathname,
    subject: new URL(location.href).searchParams.get("subjectType"),
    home: [...document.querySelectorAll(".tabTitle")].some(
      element => element.textContent.trim() === "总务报修"),
    limited: [...document.querySelectorAll(".uni-modal")].some(
      element => element.textContent.includes("操作的太频繁") && element.getClientRects().length),
  }));
  // 从当前落点走到报修表单：首页 → 总务报修 → 工单报修。
  const advance = async () => {
    let current = await view();
    if (current.home && !current.limited && current.origin === campusOrigin) {
      await page.click(exactText("总务报修"), { label: "进入总务报修服务" });
      await page.waitForFunction(
        ({ path, hosts }) => location.pathname === path || hosts.includes(location.hostname),
        { path: conversationPath, hosts: authHosts }, { timeout: 10000 });
      current = await view();
    }
    if (current.path === conversationPath && current.subject === "zwc" && !current.limited) {
      await page.click('css=.sendType > uni-view:text-is("工单报修")', { label: "打开工单报修表单" });
      await page.waitForFunction(
        ({ path, hosts }) => location.pathname === path || hosts.includes(location.hostname),
        { path: repairPath, hosts: authHosts }, { timeout: 10000 });
      current = await view();
    }
    return current;
  };
  let current = await advance();
  // 途中经过认证页不算数：单点登录自己走完就从新的落点接着走，停在登录页才交给用户。
  for (let hops = 0; authHosts.includes(current.host) && hops < 3; hops++) {
    if (await atLogin(page)) {
      await task.handOff();
      result("login_required", task.spaceId);
      return;
    }
    current = await advance();
  }
  if (authHosts.includes(current.host)) {
    // 跳了好几轮还停在认证域名上：交给用户，不把半成品留在 Agent 手里。
    await task.handOff();
    result("login_required", task.spaceId, { reason: "sign_on_incomplete" });
    return;
  }
  if (current.limited) {
    result("rate_limited", task.spaceId);
    return;
  }
  if (current.origin !== campusOrigin || current.path !== repairPath || current.subject !== "zwc") {
    result("form_unverified", task.spaceId);
    return;
  }
  await page.waitForSelector("css=textarea.uni-textarea-textarea", { state: "visible", timeout: 6000 });
  if (!input.draft) {
    result("form_ready", task.spaceId, { page: page.label });
    return;
  }
  const fields = await prepare(page, input.draft);
  result("prepared", task.spaceId, { page: page.label, fields, submitted: false });
}


try {
  await repairPage();
} catch (error) {
  const message = /^(field_missing|unexpected_form_fields|campus_unverified|category_unverified|building_ambiguous|building_unverified|form_values_unverified)$/
    .test(error.message) ? error.message : error.name;
  result("browser_error", existing?.id ?? input.space, { reason: message });
}
