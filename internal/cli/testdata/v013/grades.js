const gradesSpace = "东南大学研究生成绩";
// 连续两次读到完全相同的结果才认为页面稳定；错误状态不提前返回，
// 一直等到超时再看最后读到的状态。
async function settleGrades(page, view, options, timeout = 12000) {
  const deadline = Date.now() + timeout;
  let previous = null;
  let last = null;
  while (Date.now() < deadline) {
    const result = await page.evaluate(view, options).catch(() => null);
    if (result) {
      const signature = JSON.stringify(result);
      if (result.state === "ok" && signature === previous) return result;
      previous = signature;
      last = result;
    } else {
      previous = null;
      last = null;
    }
    await new Promise(resolve => setTimeout(resolve, 250));
  }
  if (last && last.state !== "ok") return last;
  return { state: "unverified", reason: "unstable" };
}

// 只打开精确入口；统一认证重定向按 atLogin 交回给已有的 handoff 流程。
async function readGrades(page, timeout = 12000) {
  const onEntry = route => !!route && route.origin === gradesOrigin
    && sameGradesPath(route.pathname, gradesEntry);
  if (await atLogin(page)) return { state: "login_required" };
  if (!onEntry(await page.evaluate(gradesRoute).catch(() => null))) {
    await open(page, gradesOrigin + gradesEntry);
    if (await atLogin(page)) return { state: "login_required" };
    if (!onEntry(await page.evaluate(gradesRoute).catch(() => null))) {
      return { state: "unverified", reason: "route_unverified" };
    }
  }
  return await settleGrades(page, gradesView, {
    origin: gradesOrigin, path: gradesEntry,
    groups: gradesGroups, summaryLabels: gradesSummaryLabels,
  }, timeout);
}

async function run() {
  const lookup = await lookupTask(gradesSpace, "grades_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const tabs = await task.tabs();
    const serviceTabs = tabs.filter(tab => {
      try {
        const url = new URL(tab.url);
        return url.origin === gradesOrigin
          || (url.protocol === "https:" && authHosts.includes(url.hostname));
      } catch {
        return false;
      }
    });
    const blank = tabs.length === 1 && tabs[0].url === "about:blank";
    // 新建空间的唯一初始标签是 chrome:，只在页面数也恰为 1 时接受。
    const fresh = newSpace && tabs.length === 1 && (await task.pages()).length === 1;
    // 只接手成绩自己的标签，绝不碰用户空间里的其它页面。
    let target = serviceTabs.length === 1 ? serviceTabs[0] : null;
    if (!target && !serviceTabs.length && (blank || fresh)) target = tabs[0];
    if (!target) {
      emit({ state: "grades_tab_ambiguous", space: task.spaceId, new_space: newSpace });
      return;
    }
    const page = target.label ? task.page(target.label) : await task.adopt(target.page);
    const outcome = await readGrades(page);
    if (outcome.state === "login_required") await task.handOff();
    emit({ ...outcome, entry: gradesOrigin + gradesEntry, space: task.spaceId, new_space: newSpace });
  } catch {
    emit({ state: "browser_error", space: task.spaceId, new_space: newSpace });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }
