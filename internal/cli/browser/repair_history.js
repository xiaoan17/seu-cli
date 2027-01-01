
const historyOrigin = "https://jsjb.seu.edu.cn";
const historyAuthOrigin = "https://auth.seu.edu.cn";
const historyHomePath = "/h5/";
const historyMyPath = "/h5/pages/my/My";
const historyRecordPath = "/h5/pages/repair/repairRecord/RepairRecord";
const historyDetailPath = "/h5/pages/repair/repairDetail/RepairDetail";
// 真实页面只读验证：列表请求的 ResourceTiming pathname 固定为该路径。
const historyListPath = "/api/v1/workorder/woInfo/woInfos/my/page";
// 列表首屏固定 pageNum=1；状态→查询条件映射来自真实页面。
const historyStatusQuery = {
  "待受理": { pageNum: "1", status: "1", evaluateStatus: "0" },
  "办理中": { pageNum: "1", status: "2", evaluateStatus: "0" },
  "待评价": { pageNum: "1", status: "3", evaluateStatus: "0" },
  "已评价": { pageNum: "1", status: "3", evaluateStatus: "1" },
  "已取消": { pageNum: "1", status: "4", evaluateStatus: "0" },
};
// 详情页只取这六个已验字段；正文、附件、定位、手机号一律不读。
const historyDetailFieldNames = ["诉求编号", "状态", "反馈日期", "诉求类型", "服务组", "服务分类"];
// 实查同源办理进度请求路径前缀；只看 pathname，绝不读它的 query。
const historyProgressPath = "/api/v1/workorder/woReply/woReplys/woInfo/";

const exactText = label => "text=" + JSON.stringify(label);

function historyRoute() {
  return { origin: location.origin, path: location.pathname };
}

function historyPathIs(path) {
  return location.pathname === path;
}

// 选中项以 computed fontWeight=700 判定，其他项为 400。
function historyTabs(wanted) {
  const tabs = [...document.querySelectorAll(".u-tab-item")];
  return {
    matches: tabs.flatMap((tab, index) => tab.textContent.trim() === wanted ? [index] : []),
    selected: tabs.filter(tab => getComputedStyle(tab).fontWeight === "700")
      .map(tab => tab.textContent.trim()),
  };
}

// 只认：同源 + 该列表路径 + 该状态查询条件 + 成功 HTTP 的 resource timing。
// 函数体自包含（page.evaluate 不传闭包）。
function historyView({ origin, recordPath, wanted, baseline, listPath, params }) {
  if (location.origin !== origin) return { state: "origin_unverified", path: location.pathname };
  if (location.pathname !== recordPath) return { state: "route_unverified", path: location.pathname };
  const startedAt = baseline?.documentStarted === performance.timeOrigin ? baseline.startedAt : 0;
  const entries = performance.getEntriesByType("resource").filter(request => {
    if (request.startTime < startedAt || request.responseEnd <= 0) return false;
    if (!["xmlhttprequest", "fetch"].includes(request.initiatorType)) return false;
    // 实测：WKWebView 的 resource timing 不提供 responseStatus。引擎给出状态码时要求 2xx；
    // 没有状态码时只要求该请求确实完成（responseEnd > 0，上一行已保证）。两种情况都
    // 必须同源且路径精确等于业务列表接口。
    if (typeof request.responseStatus === "number" && !(request.responseStatus >= 200 && request.responseStatus < 300)) return false;
    let url;
    try { url = new URL(request.name); } catch { return false; }
    if (url.origin !== origin || url.pathname !== listPath) return false;
    return Object.entries(params).every(([key, value]) => url.searchParams.get(key) === value);
  });
  if (!entries.length) return null;
  const completed = entries.at(-1);
  const load = [performance.timeOrigin, entries.length, completed.startTime, completed.responseEnd];
  const requested = Number(new URL(completed.name).searchParams.get("pageSize"));
  const pageSize = Number.isInteger(requested) && requested > 0 ? requested : null;
  const tabs = [...document.querySelectorAll(".u-tab-item")];
  const selected = tabs.filter(tab => getComputedStyle(tab).fontWeight === "700");
  if (selected.length !== 1 || selected[0].textContent.trim() !== wanted) return null;
  // 只有真正还盖在页面上的加载指示才算加载中。实测 uni-app 的 toast 图标
  // （uni-icon_toast uni-loading）在淡出动画结束后仍留在 DOM 里：祖先 UNI-TOAST 的
  // opacity 已经是 0，但它自身仍有 layout box，getClientRects() 照样返回 1，
  // 只看它会把已经渲染完的列表当成还在加载。逐级向上累计可见性即可区分。
  const loadingShown = node => {
    if (!node.getClientRects().length) return false;
    for (let ancestor = node; ancestor; ancestor = ancestor.parentElement) {
      const style = getComputedStyle(ancestor);
      if (style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0) return false;
    }
    return true;
  };
  if ([...document.querySelectorAll('[class*="loading"]')].some(loadingShown)) return null;
  const emptyNode = document.querySelector(".empty .no-data-text");
  const emptyText = emptyNode && emptyNode.getClientRects().length ? emptyNode.textContent.trim() : null;
  const readRecord = box => {
    const codeText = box.querySelector(".code")?.textContent.trim() ?? "";
    const code = codeText.match(/^诉求编号：\s*(\S+)$/)?.[1] ?? null;
    // 只提取稳定最小字段，诉求内容等正文不送进 driver 回执。
    const fields = {};
    for (const label of box.querySelectorAll(".content .min-label")) {
      const name = label.textContent.trim().replace(/[：:]$/, "");
      if (!["反馈日期", "服务组", "服务分类"].includes(name)) continue;
      fields[name] = label.parentElement?.querySelector(".value")?.textContent.trim() ?? "";
    }
    return { code, code_text: codeText, fields };
  };
  const records = [...document.querySelectorAll(".recordBox .recordList")].map(readRecord);
  // 既没有记录也没有“暂无数据”标记，说明还在加载或结构不可核验。
  if (!records.length && emptyText !== "暂无数据") return null;
  if (records.length && emptyText) return { state: "list_ambiguous" };
  const endMarker = document.querySelector(".bottom-line");
  const end = !!endMarker?.getClientRects().length && endMarker.textContent.trim() === "- 已经到底了 -";
  return { state: "ok", load, page_size: pageSize, end, empty: !records.length, records };
}

// 滚到底触发页面自身去取下一页；浏览器自己不请求任何接口。
function historyScroll() {
  const root = document.scrollingElement || document.documentElement;
  window.scrollTo(0, root ? root.scrollHeight : 0);
  return true;
}

// 连续两次读到相同结果才认为列表稳定。
async function settleHistory(page, options, timeout = 12000) {
  const deadline = Date.now() + timeout;
  let previous = null;
  while (Date.now() < deadline) {
    const view = await page.evaluate(historyView, options).catch(() => null);
    if (view && view.state !== "ok") return view;
    if (view) {
      // 记录内容与列表请求时间点都连续两次一致才认为稳定。
      const signature = JSON.stringify([view.empty, view.records, view.load, view.end]);
      if (signature === previous) return view;
      previous = signature;
    } else {
      previous = null;
    }
    await new Promise(resolve => setTimeout(resolve, 250));
  }
  return { state: "stale_unverified" };
}

// 翻页专用：等目标页请求成功且已选状态未变，再等追加数量与结果连续多次稳定。
// previous 是此前的全部 DOM 记录，用来核对前缀没被改写、并切出本批。
async function settleHistoryPage(page, options, previousRecords, timeout = 12000) {
  const before = previousRecords.length;
  const prefix = JSON.stringify(previousRecords);
  const deadline = Date.now() + timeout;
  let previous = null;
  let stable = 0;
  while (Date.now() < deadline) {
    const view = await page.evaluate(historyView, options).catch(() => null);
    if (view && view.state !== "ok") return view;
    if (view) {
      const appended = view.records.slice(before);
      const signature = JSON.stringify([view.empty, view.records.length, appended, view.load, view.end]);
      // 请求完成到 DOM 追加之间有空档，所以要连续多次一致才认，不能两次就断定空页。
      stable = signature === previous ? stable + 1 : 0;
      if (stable >= 3) {
        // 已有批次被改写或变短，说明 DOM 不可信，不能按页取批。
        if (view.records.length < before || JSON.stringify(view.records.slice(0, before)) !== prefix) {
          return { state: "page_batch_unverified" };
        }
        if (!appended.length) return { state: "page_empty", load: view.load };
        if (view.page_size && appended.length > view.page_size) {
          return { state: "page_batch_unverified" };
        }
        return { state: "ok", load: view.load, all: view.records, records: appended, end: view.end };
      }
      previous = signature;
    } else {
      previous = null;
      stable = 0;
    }
    await new Promise(resolve => setTimeout(resolve, 250));
  }
  return { state: "stale_unverified" };
}

// 采集同文档时间门槛（自包含）：documentStarted + performance.now()。
function historyGate() {
  return { documentStarted: performance.timeOrigin, startedAt: performance.now() };
}

async function readHistory(page, wanted, timeout = 12000, fresh = false) {
  const route = () => page.evaluate(historyRoute).catch(() => null);
  const atAuth = async current => !current || current.origin === historyAuthOrigin || await atLogin(page);
  let current = await route();
  if (await atAuth(current)) return { state: "login_required" };
  if (current.origin !== historyOrigin) return { state: "origin_unverified", path: current.path };
  // 同一页面可能已经翻过页：停在报修记录页时 DOM 里的首屏不可信，
  // 必须回到首页再进我的报修。只在明确的报修记录页这么做，不碰任何无关页面。
  if (fresh && current.path === historyRecordPath) {
    await open(page, input.url);
    current = await route();
    if (await atAuth(current)) return { state: "login_required" };
    if (current.origin !== historyOrigin || current.path !== historyHomePath) {
      return { state: "route_unverified", path: current.path };
    }
  }
  // 进入我的诉求前记录同文档时间门槛，避免同一 SPA 里更早的请求被误用。
  let navGate = null;
  if (current.path !== historyRecordPath) {
    if (!current.path.startsWith("/h5/")) return { state: "route_unverified", path: current.path };
    if (current.path !== historyHomePath) {
      await open(page, input.url);
      current = await route();
      if (await atAuth(current)) return { state: "login_required" };
      if (current.origin !== historyOrigin || current.path !== historyHomePath) {
        return { state: "route_unverified", path: current.path };
      }
    }
    await page.click(exactText("我的"), { label: "进入我的页面" });
    await page.waitForFunction(historyPathIs, historyMyPath, { timeout: 10000 }).catch(() => {});
    current = await route();
    if (current?.origin === historyOrigin && current.path === historyMyPath) {
      navGate = await page.evaluate(historyGate).catch(() => null);
      if (!navGate) return { state: "stale_unverified" };
      await page.click(exactText("我的诉求"), { label: "打开我的诉求" });
      await page.waitForFunction(historyPathIs, historyRecordPath, { timeout: 10000 }).catch(() => {});
      current = await route();
    }
    if (await atAuth(current)) return { state: "login_required" };
    if (current.origin !== historyOrigin || current.path !== historyRecordPath) {
      return { state: "route_unverified", path: current.path };
    }
  }
  await page.waitForFunction(status => {
    const tabs = [...document.querySelectorAll(".u-tab-item")];
    return tabs.some(tab => tab.textContent.trim() === status)
      && tabs.filter(tab => getComputedStyle(tab).fontWeight === "700").length === 1;
  }, wanted, { timeout }).catch(() => {});
  const tabs = await page.evaluate(historyTabs, wanted);
  if (tabs.matches.length !== 1 || tabs.selected.length !== 1) {
    return { state: "status_unverified", selected: tabs.selected };
  }
  const currentStatus = tabs.selected[0];
  if (!Object.hasOwn(historyStatusQuery, wanted) || !Object.hasOwn(historyStatusQuery, currentStatus)) {
    return { state: "status_unverified", selected: tabs.selected };
  }
  const viewOptions = (status, baseline) => ({
    origin: historyOrigin, recordPath: historyRecordPath, wanted: status, baseline,
    listPath: historyListPath, params: historyStatusQuery[status],
  });
  // 先等当前选中状态的首屏真实匹配并稳定（零条匹配请求不会通过）。
  const first = await settleHistory(page, viewOptions(currentStatus, navGate), timeout);
  if (first.state !== "ok") return first;
  if (currentStatus === wanted) {
    return { state: first.empty ? "empty" : "ok", status: wanted, records: first.records, end: first.end };
  }
  // 再采集 documentStarted 与 performance.now()，点目标状态，等目标请求。
  const clickGate = await page.evaluate(historyGate).catch(() => null);
  if (!clickGate) return { state: "stale_unverified" };
  await page.click("css=.u-tab-item >> nth=" + tabs.matches[0], { label: "选择诉求状态" });
  const view = await settleHistory(page, viewOptions(wanted, clickGate), timeout);
  if (view.state !== "ok") return view;
  return { state: view.empty ? "empty" : "ok", status: wanted, records: view.records, end: view.end };
}

// pageNum 为 1 时沿用首屏逻辑；更大时逐页滚到底，认页面自己发出的那一页请求。
// 一律以 fresh 重新加载出干净首屏，避免把同一 space 里已经翻出来的记录当首屏。
async function readHistoryPage(page, wanted, pageNum, timeout = 12000) {
  const first = await readHistory(page, wanted, timeout, true);
  if (first.state !== "ok" && first.state !== "empty") return first;
  if (pageNum === 1) {
    return { ...first, page: 1, offset: 0, total: first.records.length };
  }
  if (first.state === "empty") {
    return { state: "page_empty", status: wanted, page: pageNum, records: [], offset: 0, total: 0 };
  }
  const query = historyStatusQuery[wanted];
  let loaded = first.records;
  let batch = first.records;
  let end = first.end;
  let offset = 0;
  for (let index = 2; index <= pageNum; index++) {
    if (end) {
      return { state: "page_empty", status: wanted, page: pageNum, records: [], offset: loaded.length, total: loaded.length };
    }
    const gate = await page.evaluate(historyGate).catch(() => null);
    if (!gate) return { state: "stale_unverified" };
    await page.evaluate(historyScroll).catch(() => null);
    const before = loaded.length;
    const view = await settleHistoryPage(page, {
      origin: historyOrigin, recordPath: historyRecordPath, wanted, baseline: gate,
      listPath: historyListPath, params: { ...query, pageNum: String(index) },
    }, loaded, timeout);
    if (view.state === "page_empty") {
      return { state: "page_empty", status: wanted, page: pageNum, records: [], offset: before, total: loaded.length };
    }
    if (view.state !== "ok") return { ...view, status: wanted, page: pageNum };
    loaded = view.all;
    batch = view.records;
    end = view.end;
    offset = before;
  }
  return { state: "ok", status: wanted, page: pageNum, records: batch, offset, total: loaded.length };
}

// 找到编号精确匹配的那一行，返回它的行序号和行内 .codeBox 在全列表 .codeBox 中的序号。
// 只认行内唯一的 .codeBox，且它不能落在 .btn（会话）或任何写操作控件里。
function historyDetailTarget({ wanted }) {
  const found = [];
  let boxIndex = 0;
  const rows = [...document.querySelectorAll(".recordBox .recordList")];
  rows.forEach((row, rowIndex) => {
    const boxes = [...row.querySelectorAll(".codeBox")];
    const codeText = row.querySelector(".code")?.textContent.trim() ?? "";
    const code = codeText.match(/^诉求编号：\s*(\S+)$/)?.[1] ?? null;
    if (code === wanted && boxes.length === 1 && !boxes[0].closest(".btn")
      && boxes[0].getClientRects().length) {
      found.push({ rowIndex, boxIndex });
    }
    boxIndex += boxes.length;
  });
  return found;
}

// 只读详情页：字段取同 .u-flex 里的相邻 .value，进度只取 .name 与 .time。
// 绝不读取或回传 location.search（query 含整个工单）。
function historyDetailView({ origin, detailPath, fields: wanted, progressPath, baseline }) {
  if (location.origin !== origin) return { state: "origin_unverified", path: location.pathname };
  if (location.pathname !== detailPath) return { state: "route_unverified", path: location.pathname };
  // 只有真正还盖在页面上的加载指示才算加载中；实测 uni-app 的 toast 图标淡出后仍留在
  // DOM 里（祖先 opacity 为 0，但它自身仍有 layout box），只看 getClientRects() 会误判。
  const loadingShown = node => {
    if (!node.getClientRects().length) return false;
    for (let ancestor = node; ancestor; ancestor = ancestor.parentElement) {
      const style = getComputedStyle(ancestor);
      if (style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0) return false;
    }
    return true;
  };
  if ([...document.querySelectorAll('[class*="loading"]')].some(loadingShown)) return null;
  const fields = {};
  for (const label of document.querySelectorAll(".min-label")) {
    const name = label.textContent.trim().replace(/[：:]$/, "");
    if (!wanted.includes(name)) continue;
    const row = label.closest(".u-flex");
    if (!row) continue;
    fields[name] = row.querySelector(".value")?.textContent.trim() ?? "";
  }
  // 诉求编号还没回显就是详情自身仍在加载。
  if (!fields["诉求编号"]) return null;
  // 办理进度请求还没成功结束就不能判空，否则会把「还没回来」当成「没有进度」。
  const startedAt = baseline?.documentStarted === performance.timeOrigin ? baseline.startedAt : 0;
  const replied = performance.getEntriesByType("resource").some(request => {
    if (request.startTime < startedAt || request.responseEnd <= 0) return false;
    if (!["xmlhttprequest", "fetch"].includes(request.initiatorType)) return false;
    // 实测：WKWebView 的 resource timing 不提供 responseStatus。引擎给出状态码时要求 2xx；
    // 没有状态码时只要求该请求确实完成（responseEnd > 0，上一行已保证）。
    if (typeof request.responseStatus === "number" && !(request.responseStatus >= 200 && request.responseStatus < 300)) return false;
    let url;
    try { url = new URL(request.name); } catch { return false; }
    // 只比 origin 与 pathname；这条请求的 query 不读、不回传。
    return url.origin === origin && url.pathname.startsWith(progressPath);
  });
  if (!replied) return null;
  const progress = [...document.querySelectorAll(".lineList")]
    .filter(item => item.getClientRects().length > 0)
    .map(item => ({
      action: item.querySelector(".operationItem .name")?.textContent.trim() ?? "",
      time: item.querySelector(".operationContent .operateName .time")?.textContent.trim() ?? "",
    }));
  // 允许真实空进度；有条目就必须同时有动作和时间。
  if (progress.some(step => !step.action || !step.time)) return { state: "progress_unverified" };
  return { state: "ok", fields, progress };
}

async function settleDetail(page, options, timeout = 12000) {
  const deadline = Date.now() + timeout;
  let previous = null;
  while (Date.now() < deadline) {
    const view = await page.evaluate(historyDetailView, options).catch(() => null);
    if (view && view.state !== "ok") return view;
    if (view) {
      const signature = JSON.stringify([view.fields, view.progress]);
      if (signature === previous) return view;
      previous = signature;
    } else {
      previous = null;
    }
    await new Promise(resolve => setTimeout(resolve, 250));
  }
  return { state: "stale_unverified" };
}

async function readDetail(page, wanted, code, pageNum, timeout = 12000) {
  const list = await readHistoryPage(page, wanted, pageNum, timeout);
  if (list.state !== "ok") {
    if (list.state === "empty" || list.state === "page_empty") {
      return { state: "detail_not_found", status: wanted, page: pageNum };
    }
    return list;
  }
  // 先确认这一页取到的批次里恰好有这条工单；跨页的工单不能靠整页 DOM 蒙混点进去。
  const inPage = list.records.filter(record => record.code === code);
  if (inPage.length !== 1) {
    return {
      state: inPage.length ? "detail_target_ambiguous" : "detail_not_found",
      status: wanted, page: pageNum,
    };
  }
  const tabs = await page.evaluate(historyTabs, wanted);
  if (tabs.selected.length !== 1 || tabs.selected[0] !== wanted) {
    return { state: "status_unverified", selected: tabs.selected };
  }
  const targets = await page.evaluate(historyDetailTarget, { wanted: code });
  // 命中的那一行还必须落在本页批次的行区间里，否则 DOM 与页码对不上。
  const within = targets.filter(target =>
    target.rowIndex >= list.offset && target.rowIndex < list.offset + list.records.length);
  if (within.length !== 1) {
    return {
      state: targets.length ? "detail_target_ambiguous" : "detail_not_found",
      status: wanted, page: pageNum,
    };
  }
  const gate = await page.evaluate(historyGate).catch(() => null);
  if (!gate) return { state: "stale_unverified" };
  await page.click("css=.recordBox .recordList .codeBox >> nth=" + within[0].boxIndex, { label: "打开诉求详情" });
  await page.waitForFunction(historyPathIs, historyDetailPath, { timeout: 10000 }).catch(() => {});
  const view = await settleDetail(page, {
    origin: historyOrigin, detailPath: historyDetailPath, fields: historyDetailFieldNames,
    progressPath: historyProgressPath, baseline: gate,
  }, timeout);
  if (view.state !== "ok") return view;
  // 详情回显的诉求编号必须与请求的编号一致，否则整条回执作废。
  if (view.fields["诉求编号"] !== code) return { state: "detail_code_unverified", status: wanted };
  return { state: "ok", status: wanted, page: pageNum, code, fields: view.fields, progress: view.progress };
}

// Native entry
if (await open(page, input.url)) {
  emit({state:"login_required"});
  return;
}
const pageNum = input.page ?? 1;
emit(input.code ? await readDetail(page, input.status, input.code, pageNum)
  : await readHistoryPage(page, input.status, pageNum));
