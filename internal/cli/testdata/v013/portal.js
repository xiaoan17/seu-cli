const portalSpace = "东南大学门户应用查询";
async function run() {
  const lookup = await lookupTask(portalSpace, "portal_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const tabs = await task.tabs();
    // 只复用门户或统一认证的标签页，不动用户已有的其他页面。
    const serviceTabs = tabs.filter(tab => {
      try {
        return [portalOrigin, ...authHosts.map(host => "https://" + host)].includes(new URL(tab.url).origin);
      } catch {
        return false;
      }
    });
    const blank = tabs.length === 1 && tabs[0].url === "about:blank";
    // 新建空间的唯一初始标签是 chrome:，只在页面数也恰为 1 时接受。
    const fresh = newSpace && tabs.length === 1 && (await task.pages()).length === 1;
    let target = serviceTabs.length === 1 ? serviceTabs[0] : null;
    if (!target && !serviceTabs.length && (blank || fresh)) target = tabs[0];
    if (!target) {
      emit({ state: "portal_tab_ambiguous", space: task.spaceId });
      return;
    }
    const page = target.label ? task.page(target.label) : await task.adopt(target.page);
    if (!serviceTabs.length) await open(page, input.url);
    const outcome = await readPortal(page, input.keyword ?? "");
    if (outcome.state === "login_required") await task.handOff();
    emit({ ...outcome, space: task.spaceId, new_space: newSpace });
  } catch {
    emit({ state: "browser_error", space: task.spaceId });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space }); }
