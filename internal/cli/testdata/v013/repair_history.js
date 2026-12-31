const historySpace = "东南大学报修记录";
async function run() {
  const lookup = await lookupTask(historySpace, "history_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const tabs = await task.tabs();
    const serviceTabs = tabs.filter(tab => {
      try {
        return [historyOrigin, historyAuthOrigin].includes(new URL(tab.url).origin);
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
      emit({ state: "history_tab_ambiguous", space: task.spaceId });
      return;
    }
    const page = target.label ? task.page(target.label) : await task.adopt(target.page);
    if (!serviceTabs.length) await open(page, input.url);
    const pageNum = Number.isInteger(input.page) && input.page > 0 ? input.page : 1;
    const outcome = input.code
      ? await readDetail(page, input.status, input.code, pageNum)
      : await readHistoryPage(page, input.status, pageNum);
    if (outcome.state === "login_required") await task.handOff();
    emit({ ...outcome, space: task.spaceId });
  } catch {
    emit({ state: "browser_error", space: task.spaceId });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space }); }
