const tasksSpace = "东南大学个人中心待办";
// 选一个属于本任务空间的标签页；用户自己开的不相关标签页一律不碰。
// 返回 null 表示无法确定唯一入口，由调用方给出 tasks_tab_ambiguous。
async function tasksTarget(task, newSpace) {
  const tabs = await task.tabs();
  const serviceTabs = tabs.filter(tab => {
    try {
      const url = new URL(tab.url);
      return url.origin === tasksOrigin || (url.protocol === "https:" && authHosts.includes(url.hostname));
    } catch {
      return false;
    }
  });
  const blank = tabs.length === 1 && tabs[0].url === "about:blank";
  // 新建空间的唯一初始标签是 chrome:，只在页面数也恰为 1 时接受。
  const fresh = newSpace && tabs.length === 1 && (await task.pages()).length === 1;
  let target = serviceTabs.length === 1 ? serviceTabs[0] : null;
  if (!target && !serviceTabs.length && (blank || fresh)) target = tabs[0];
  return target ? { tab: target, open: !serviceTabs.length } : null;
}

async function run() {
  const lookup = await lookupTask(tasksSpace, "tasks_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const chosen = await tasksTarget(task, newSpace);
    if (!chosen) {
      emit({ state: "tasks_tab_ambiguous", space: task.spaceId, new_space: newSpace });
      return;
    }
    const page = chosen.tab.label ? task.page(chosen.tab.label) : await task.adopt(chosen.tab.page);
    if (chosen.open) await open(page, tasksUrl);
    const outcome = await readTasks(page, input.view);
    if (outcome.state === "login_required") await task.handOff();
    emit({ ...outcome, space: task.spaceId, new_space: newSpace });
  } catch {
    emit({ state: "browser_error", space: task.spaceId, new_space: newSpace });
  }
}

async function readApplication(task, page, name, source) {
  const list = await readTasks(page, "applications");
  if (list.state !== "ok") return list;
  if (list.scope !== "first_visible_page") return { state: "stale_unverified" };
  const records = list.records ?? [];
  // 首屏没有任何可见卡片：分类清晰的空列表。
  if (!records.length) return { state: "empty", name, source, scope: "first_visible_page", count: 0 };
  const hits = records.filter(record => record.name === name && record.source === source);
  if (!hits.length) return { state: "not_found", name, source };
  if (hits.length > 1) return { state: "ambiguous", name, source, matches: hits.length };
  const match = await page.evaluate(appMatch, {
    origin: tasksOrigin, path: tasksPath, name, source,
    esealOrigin: appEsealOrigin, detailOrigin: appDetailOrigin, route: appDetailRoute,
  }).catch(() => null);
  if (!match) return { state: "stale_unverified" };
  if (match.state !== "found") {
    // 列表与页面不一致说明首屏又变了，不能按旧记录下结论。
    if (["empty", "not_found", "ambiguous"].includes(match.state)) {
      return { state: "stale_unverified" };
    }
    return match;
  }
  const pending = page.waitForEvent("popup", { timeout: 10000 }).catch(() => null);
  let receipt;
  try {
    receipt = await page.click(appSelector, { label: "查看申请详情" });
  } finally {
    await page.evaluate(appClear).catch(() => {});
  }
  // target=blank 实测会开新标签；没有弹窗时回落到当前标签页，由详情校验自己确认路由。
  let opened = receipt?.popups?.[0] ? task.page(receipt.popups[0].label) : await pending;
  if (!opened) {
    const matching = (await task.tabs()).filter(tab => {
      try {
        const url = new URL(tab.url);
        return tab.label && url.origin === appDetailOrigin && url.pathname === match.path &&
          url.searchParams.get("task") === match.task;
      } catch { return false; }
    });
    if (matching.length === 1) opened = task.page(matching[0].label);
  }
  const detail = opened ?? page;
  const outcome = await settleApplicationDetail(detail, {
    origin: appDetailOrigin, path: match.path, task: match.task, statuses: appStatuses,
  });
  if (outcome.state !== "ok") return outcome;
  return { state: "ok", name, source, status: outcome.status, scope: "first_visible_page" };
}

async function runApplication() {
  const lookup = await lookupTask(tasksSpace, "tasks_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const chosen = await tasksTarget(task, newSpace);
    if (!chosen) {
      emit({ state: "tasks_tab_ambiguous", space: task.spaceId, new_space: newSpace });
      return;
    }
    const page = chosen.tab.label ? task.page(chosen.tab.label) : await task.adopt(chosen.tab.page);
    if (chosen.open) await open(page, tasksUrl);
    const outcome = await readApplication(task, page, input.name, input.source);
    if (outcome.state === "login_required") await task.handOff();
    emit({ ...outcome, space: task.spaceId, new_space: newSpace });
  } catch {
    emit({ state: "browser_error", space: task.spaceId, new_space: newSpace });
  }
}

// 「申请状态」入口复用本文件的读取函数并自带入口；其余调用仍是待办列表。
if (input.entry === "application") {
  try { await runApplication(); }
  catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }
} else {
  try { await run(); }
  catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }
}
