const academicSpaces = {
  exams: "东南大学研究生考试安排",
  timetable: "东南大学研究生课表",
};
const academicMissing = {
  exams: "exams_space_missing",
  timetable: "timetable_space_missing",
};
// 只有连续两次读到相同的成功结果才提前稳定；任何错误状态都不提前返回
// （两次错误往往是加载竞态），一直等到超时再看最后读到的状态。
// 超时仍无稳定成功结果时：最后读到的是错误状态就报它，否则报 stale_unverified。
async function settleAcademic(page, view, options, timeout = 12000) {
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
  return { state: "stale_unverified" };
}

// 只打开精确入口；统一认证重定向按 atLogin 交回给已有的 handoff 流程。
async function readExams(page, timeout) {
  const entry = academicEntries.exams;
  const onEntry = route => !!route && route.origin === academicOrigin
    && sameAcademicPath(route.pathname, entry);
  if (await atLogin(page)) return { state: "login_required" };
  if (!onEntry(await page.evaluate(academicRoute).catch(() => null))) {
    await open(page, academicOrigin + entry);
    if (await atLogin(page)) return { state: "login_required" };
    if (!onEntry(await page.evaluate(academicRoute).catch(() => null))) {
      return { state: "route_unverified" };
    }
  }
  return await settleAcademic(page, examsView, {
    origin: academicOrigin, path: entry, listPath: examsListPath, emptyText: examsEmptyText,
    termSelector: examsTermSelector, tipSelector: examsTipSelector,
    containerSelector: examsContainerSelector,
  }, timeout);
}

// 入口与详情同路径：先等正向证据——已加载的详情表，或唯一可见的「课表查看」。
// 只有入口态才点击那一条链接；点完再等详情表的成功结果。
async function readTimetable(page, timeout) {
  const entry = academicEntries.timetable;
  const onEntry = route => !!route && route.origin === academicOrigin
    && sameAcademicPath(route.pathname, entry);
  if (await atLogin(page)) return { state: "login_required" };
  if (!onEntry(await page.evaluate(academicRoute).catch(() => null))) {
    await open(page, academicOrigin + entry);
    if (await atLogin(page)) return { state: "login_required" };
    if (!onEntry(await page.evaluate(academicRoute).catch(() => null))) {
      return { state: "route_unverified" };
    }
  }
  const entryOptions = { origin: academicOrigin, path: entry, entryText: timetableEntryText };
  const detailOptions = {
    origin: academicOrigin, path: entry, listPath: timetableListPath,
    tableSelector: timetableTableSelector, expected: timetableHeaders,
    emptyText: timetableEmptyText, colspan: timetableColspan, fields: timetableCourseFields,
  };
  const deadline = Date.now() + timeout;
  let last = null;
  let entrySeen = false;
  while (Date.now() < deadline) {
    const detail = await page.evaluate(timetableDetailView, detailOptions).catch(() => null);
    if (detail) {
      last = detail;
      if (detail.state === "ok") return detail;
    }
    const entryView = await page.evaluate(timetableEntryView, entryOptions).catch(() => null);
    if (entryView) {
      last = entryView;
      if (entryView.state === "ok") { entrySeen = true; break; }
    }
    await new Promise(resolve => setTimeout(resolve, 250));
  }
  if (!entrySeen) return last && last.state !== "ok" ? last : { state: "stale_unverified" };
  // 唯一的交互：点开「课表查看」这一条链接，不提交任何表单。
  await page.click("css=a.j-row-edit >> nth=0", { label: "打开课表查看" });
  return await settleAcademic(page, timetableDetailView, detailOptions, timeout);
}

async function readAcademic(page, kind, timeout = 12000) {
  if (kind === "exams") return await readExams(page, timeout);
  if (kind === "timetable") return await readTimetable(page, timeout);
  return { state: "unknown_kind" };
}

async function run() {
  const kind = input.kind;
  if (!Object.hasOwn(academicSpaces, kind)) {
    emit({ state: "unknown_kind", space: input.space ?? null, new_space: false });
    return;
  }
  const lookup = await lookupTask(academicSpaces[kind], academicMissing[kind]);
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const tabs = await task.tabs();
    const serviceTabs = tabs.filter(tab => {
      try {
        const url = new URL(tab.url);
        return url.origin === academicOrigin
          || (url.protocol === "https:" && authHosts.includes(url.hostname));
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
      emit({ state: "academic_tab_ambiguous", space: task.spaceId, new_space: newSpace });
      return;
    }
    const page = target.label ? task.page(target.label) : await task.adopt(target.page);
    const outcome = await readAcademic(page, kind);
    if (outcome.state === "login_required") await task.handOff();
    emit({ ...outcome, entry: academicOrigin + academicEntries[kind], space: task.spaceId, new_space: newSpace });
  } catch {
    emit({ state: "browser_error", space: task.spaceId, new_space: newSpace });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }
