
function billingView({ origin, pageNumber, previousLoad, previousRows }) {
  if (location.origin !== origin) return null;
  // 实测：WKWebView 的 resource timing 不提供 responseStatus。引擎给出状态码时要求 2xx；
  // 没有状态码时只要求该请求确实完成（responseEnd > 0）。
  const requestCount = performance.getEntriesByType("resource").filter(request =>
    request.name.startsWith(origin + "/")
    && ["xmlhttprequest", "fetch"].includes(request.initiatorType)
    && (typeof request.responseStatus === "number"
      ? request.responseStatus >= 200 && request.responseStatus < 300
      : request.responseEnd > 0)).length;
  const load = { documentStarted: performance.timeOrigin, requestCount };
  if (pageNumber === 0) return load;
  if (location.pathname !== "/campus-card-pc/billing") return null;
  const lastCount = load.documentStarted === previousLoad.documentStarted ? previousLoad.requestCount : 0;
  if (requestCount <= lastCount) return null;

  const table = document.querySelector(".el-table");
  const readText = node => node?.innerText.trim().replace(/\s+/g, " ") ?? "";
  const totalText = readText(document.querySelector(".el-pagination__total"));
  const totalMatch = totalText.match(/^共\s*(\d+)\s*条$/);
  const total = totalMatch ? Number(totalMatch[1]) : null;
  // 只有真正还盖在表格上的遮罩才算加载中。实测账单表格渲染完后，.el-loading-mask
  // 会停在淡出动画的末帧：它自身 opacity 已经是 0，但仍占满整个表格区域，
  // getClientRects() 照样返回 1，只看它会把已就绪的一页当成 still_loading。
  // 逐级向上累计可见性即可区分。
  const maskShown = node => {
    if (!node.getClientRects().length) return false;
    for (let ancestor = node; ancestor; ancestor = ancestor.parentElement) {
      const style = getComputedStyle(ancestor);
      if (style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0) return false;
    }
    return true;
  };
  const pending = [...document.querySelectorAll(".el-loading-mask")].some(maskShown);
  if (!table || pending || total === null) return null;

  const next = document.querySelector(".el-pagination .btn-next");
  const active = Number(readText(document.querySelector(".el-pager .active")));
  const body = [...table.querySelectorAll(".el-table__body-wrapper tbody tr")];
  if (total === 0 && pageNumber === 1 && !body.length && table.querySelector(".el-table__empty-text")) {
    return { load, total, next: false, rows: [] };
  }
  if (active !== pageNumber || !body.length || !next) return null;

  const headers = [...table.querySelectorAll(".el-table__header-wrapper th:not(.gutter)")].map(readText);
  const columns = ["内容", "金额", "支付方式", "入账时间"].map(label => headers.indexOf(label));
  if (columns.includes(-1) || body.some(row => row.cells.length !== headers.length)) return null;
  const rows = body.map(row => columns.map(index => readText(row.cells[index])));
  if (previousRows?.length === rows.length && rows.every((row, index) =>
    row.every((cell, column) => cell === previousRows[index][column]))) return null;
  return { load, total, next: !next.disabled, rows };
}

// billingView 读不出来时，再看一眼卡在哪一环。检查顺序与 billingView 一致；
// 只回一个原因码，不带页面内容。全部通过却仍读不出来，就是这一页的数据请求还没观察到。
function billingBlock({ origin, pageNumber, previousRows }) {
  if (location.origin !== origin) return "origin_not_card";
  if (pageNumber === 0) return "page_unreadable";
  if (location.pathname !== "/campus-card-pc/billing") return "path_not_billing";
  const table = document.querySelector(".el-table");
  if (!table) return "table_missing";
  // 与 billingView 同一把尺子：opacity 已经为 0 的淡出残留遮罩不算加载中。
  const maskShown = node => {
    if (!node.getClientRects().length) return false;
    for (let ancestor = node; ancestor; ancestor = ancestor.parentElement) {
      const style = getComputedStyle(ancestor);
      if (style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0) return false;
    }
    return true;
  };
  if ([...document.querySelectorAll(".el-loading-mask")].some(maskShown)) return "still_loading";
  const readText = node => node?.innerText.trim().replace(/\s+/g, " ") ?? "";
  const totalMatch = readText(document.querySelector(".el-pagination__total")).match(/^共\s*(\d+)\s*条$/);
  if (!totalMatch) return "pagination_total_unparsed";
  const body = [...table.querySelectorAll(".el-table__body-wrapper tbody tr")];
  const emptyFirstPage = Number(totalMatch[1]) === 0 && pageNumber === 1 && !body.length
    && table.querySelector(".el-table__empty-text");
  if (!emptyFirstPage) {
    if (Number(readText(document.querySelector(".el-pager .active"))) !== pageNumber) return "page_not_active";
    if (!body.length) return "rows_missing";
    if (!document.querySelector(".el-pagination .btn-next")) return "next_button_missing";
    const headers = [...table.querySelectorAll(".el-table__header-wrapper th:not(.gutter)")].map(readText);
    const columns = ["内容", "金额", "支付方式", "入账时间"].map(label => headers.indexOf(label));
    if (columns.includes(-1)) return "columns_unrecognized";
    if (body.some(row => row.cells.length !== headers.length)) return "cell_count_mismatch";
    const rows = body.map(row => columns.map(index => readText(row.cells[index])));
    if (previousRows?.length === rows.length && rows.every((row, index) =>
      row.every((cell, column) => cell === previousRows[index][column]))) return "page_not_advanced";
  }
  return "response_not_observed";
}

// 账单读不出来：先分清是不是掉到了登录页，再说明卡在第几页的哪一环。
async function billingStopped(page, options) {
  if (await atLogin(page)) return { state: "login_required" };
  const reason = await page.evaluate(billingBlock, options).catch(() => null);
  return {
    state: "billing_unavailable",
    reason: typeof reason === "string" ? reason : "page_unreadable",
    page: options.pageNumber,
  };
}

async function readBilling(page) {
  const origin = input.card_origin;
  const previousLoad = await page.evaluate(billingView, { origin, pageNumber: 0 });
  if (!previousLoad) return billingStopped(page, { origin, pageNumber: 0 });
  await page.click('text="账单"', { label: "打开校园卡账单" });
  const options = {
    origin,
    pageNumber: 1,
    previousLoad,
  };
  const records = [];
  let first = null;
  let lastTimestamp = null;
  let count = 0;
  // 列表通常按入账时间倒序，但不拿它当成败条件：出现过「后一条比前一条新」就记下来，
  // 之后不再凭「见到一条早于起日」提前收工，而是读到整页都早于起日（或没有下一页）为止，最后统一排序。
  let reordered = false;
  const finish = () => {
    if (!reordered) return { state: "ok", records };
    const key = row => row.date + " " + row.time;
    records.sort((left, right) => (key(left) < key(right) ? 1 : key(left) > key(right) ? -1 : 0));
    return { state: "ok", records, reordered: true };
  };

  while (true) {
    await page.waitForFunction(billingView, options, { timeout: 12000 }).catch(() => {});
    const view = await page.evaluate(billingView, options).catch(() => null);
    if (!view) return billingStopped(page, options);
    first ??= view;
    count += view.rows.length;
    const expected = Math.min(first.rows.length, view.total - (options.pageNumber - 1) * first.rows.length);
    if (view.total !== first.total || view.rows.length !== expected || view.next !== (count < view.total)) {
      return { state: "billing_changed_during_read", page: options.pageNumber };
    }

    let olderThanStart = false;
    let allOlderThanStart = view.rows.length > 0;
    for (const [description, amount, payment, posted] of view.rows) {
      const parts = posted.match(/^(今天|昨天|\d{4}-\d{2}-\d{2}) (\d{2}:\d{2}:\d{2})$/);
      if (!parts) return { state: "billing_time_unrecognized", page: options.pageNumber };
      const date = parts[1] === "今天" ? input.today : parts[1] === "昨天" ? input.yesterday : parts[1];
      const time = parts[2];
      const timestamp = date + " " + time;
      if (lastTimestamp && lastTimestamp < timestamp) reordered = true;
      lastTimestamp = timestamp;
      if (date < input.start) olderThanStart = true;
      else allOlderThanStart = false;
      if (date >= input.start && date <= input.end) records.push({ date, time, description, amount, payment });
    }
    if (!view.next || (reordered ? allOlderThanStart : olderThanStart)) return finish();
    options.pageNumber += 1;
    options.previousLoad = view.load;
    options.previousRows = view.rows;
    await page.click("css=.el-pagination .btn-next", { label: "读取校园卡账单下一页" });
  }
}

// Native entry
const opened = await openCampusCard(page);
emit(opened.state === "ok" ? await readBilling(opened.page) : opened);
