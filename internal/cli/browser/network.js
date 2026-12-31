
const networkOrigin = "https://selfservice.seu.edu.cn";

const networkSpecs = {
  summary: {
    kind: "summary", url: networkOrigin + "/Self/", origin: networkOrigin, path: "/Self/dashboard",
    labels: [
      { traffic: "已用流量", balance: "账户余额", method: "计费方式：" },
      { traffic: "Used Flow", balance: "Balance", method: "Charge type：" },
    ],
  },
  bills: {
    kind: "table", url: networkOrigin + "/Self/bill/monthPay", origin: networkOrigin, path: "/Self/bill/monthPay",
    table: "#monthPay", columns: 8, keep: 8, field: "year", selector: "select#year",
    headers: ["账单开始时间", "账单结束时间", "套餐", "基本月租(元)", "时长/流量计费（元）", "使用时长(分钟)", "使用流量(MB)", "出账时间"],
    englishHeaders: ["Bill Start Time", "Bill Ending Time", "Package", "Monthly Fee(RMB)", "Duration/Flow Billing(RMB)", "Usage Duration(Min)", "Usage Flow(MB)", "Create Time"],
    keys: ["bill_start", "bill_end", "plan", "base_rent", "usage_charge", "used_minutes", "used_traffic_mb", "issued_at"],
  },
  topups: {
    kind: "table", url: networkOrigin + "/Self/bill/payMent", origin: networkOrigin, path: "/Self/bill/payMent",
    table: "#payMent", columns: 5, keep: 3, field: "range", selector: "input#dtp-1",
    headers: ["交费时间", "金额", "交费类型", "受理终端", "备注"],
    englishHeaders: ["Payment Time", "Amount", "Payment Type", "Receiving Terminal", "Remarks"],
    keys: ["paid_at", "amount", "payment_type", "terminal", "note"],
  },
};

// Both labels must be on the dashboard before any value is read.
function summaryReady(spec) {
  if (location.origin !== spec.origin || location.pathname !== spec.path) {
    return !!document.querySelector('input[type="password"]');
  }
  const labels = [...document.querySelectorAll("dl")].flatMap(dl =>
    [...dl.querySelectorAll("dd")].map(node => node.textContent.trim()));
  return spec.labels.some(({ traffic, balance }) => labels.includes(traffic) && labels.includes(balance));
}

// The unit stays verbatim; only the number in front of it is separated out.
function summaryView(spec) {
  if (location.origin !== spec.origin || location.pathname !== spec.path) return null;
  const readText = node => node?.textContent.trim().replace(/\s+/g, " ") ?? "";
  const blocks = [...document.querySelectorAll("dl")];
  const labels = blocks.flatMap(dl => [...dl.querySelectorAll("dd")].map(readText));
  const localized = spec.labels.filter(({ traffic, balance }) => labels.includes(traffic) && labels.includes(balance));
  if (localized.length !== 1) return { ready: false };
  const { traffic, balance, method } = localized[0];

  const metric = name => {
    const owners = blocks.filter(dl =>
      [...dl.querySelectorAll("dd")].some(dd => readText(dd) === name));
    if (owners.length !== 1) return null;
    const dt = owners[0].querySelector("dt");
    if (!dt) return null;
    const unit = readText(dt.querySelector("small.unit"));
    const raw = readText(dt);
    if (!unit || !raw.endsWith(unit)) return null;
    const value = raw.slice(0, raw.length - unit.length).trim();
    if (!/^[+-]?\d+(?:\.\d+)?$/.test(value)) return null;
    return { value, unit };
  };

  // Only <label> elements are considered: the cell around the label repeats the
  // same text, so scanning every element would count the billing method twice.
  // Read the value from the sibling cell the label points at.
  const methodLabels = [...document.querySelectorAll("label")].filter(node => readText(node) === method);
  if (methodLabels.length !== 1) {
    return { ready: true, used_traffic: null, balance: null, billing_method: null };
  }
  const billingMethod = readText(
    methodLabels[0].parentElement?.nextElementSibling?.querySelector("span"));

  return {
    ready: true,
    used_traffic: metric(traffic),
    balance: metric(balance),
    billing_method: billingMethod,
  };
}

// A single colspan row is only an empty result when it carries the page's own
// empty marker; any other placeholder or loading text means "not loaded yet".
// page.evaluate serializes this function, so it must stay self-contained.
function tableReady(spec) {
  if (location.origin !== spec.origin || location.pathname !== spec.path) {
    return !!document.querySelector('input[type="password"]');
  }
  if ([...document.querySelectorAll(".fixed-table-loading")].some(node => node.getClientRects().length)) return false;
  const table = document.querySelector(spec.table);
  if (!table) return false;
  const body = [...table.querySelectorAll("tbody tr")];
  if (!body.length) return false;
  let markers = 0;
  for (const row of body) {
    const cells = [...row.querySelectorAll("td")];
    if (cells.length === spec.columns) continue;
    if (cells.length !== 1 || Number(cells[0].getAttribute("colspan")) !== spec.columns) return false;
    const emptyText = cells[0].textContent.trim().replace(/\s+/g, " ");
    if (emptyText !== "没有找到匹配的记录" && emptyText !== "No matching records found") return false;
    markers++;
  }
  // A placeholder row must stand alone; mixed with data it is not a result.
  if (markers && body.length !== 1) return false;
  // The line reads "显示第 1 到第 5 条记录，总共 12 条记录" (or English bootstrap-table
  // "Showing 1 to 5 of 12 rows"); an empty table renders literal null counters.
  const text = document.querySelector(".fixed-table-pagination .pagination-info")
    ?.textContent.trim().replace(/\s+/g, " ") ?? "";
  const match = text.match(/^显示第 (null|\d+) 到第 (null|\d+) 条记录，总共 (null|\d+) 条记录$/)
    || text.match(/^Showing (null|\d+) to (null|\d+) of (null|\d+) (?:rows|records)$/);
  if (!match) return false;
  const pagination = { total: match[3] === "null" ? null : Number(match[3]) };
  if (pagination.total === null || pagination.total === 0) return true;
  return /^\d+$/.test(
    document.querySelector(".fixed-table-pagination .page-number.active")?.textContent.trim() ?? "");
}

function tableView(spec) {
  if (location.origin !== spec.origin || location.pathname !== spec.path) return null;
  const readText = node => node?.textContent.trim().replace(/\s+/g, " ") ?? "";
  if ([...document.querySelectorAll(".fixed-table-loading")].some(node => node.getClientRects().length)) {
    return { ready: false };
  }
  const table = document.querySelector(spec.table);
  if (!table) return { ready: false };
  const body = [...table.querySelectorAll("tbody tr")];
  if (!body.length) return { ready: false };
  const cells = body.map(row => [...row.querySelectorAll("td")]);
  // A placeholder row may only stand alone: mixed with data rows, or carrying
  // any text but the empty marker, it is not a result.
  const placeholders = cells.filter(row => row.length !== spec.columns);
  if (placeholders.length) {
    const emptyText = readText(placeholders[0][0]);
    const unique = cells.length === 1 && placeholders[0].length === 1
      && Number(placeholders[0][0].getAttribute("colspan")) === spec.columns
      && (emptyText === "没有找到匹配的记录" || emptyText === "No matching records found");
    if (!unique) return { ready: false };
  }
  const marker = cells.length === 1 && cells[0].length === 1;
  // The line reads "显示第 1 到第 5 条记录，总共 12 条记录" (or English bootstrap-table
  // "Showing 1 to 5 of 12 rows"); an empty table renders literal null counters and
  // has no active page. This function runs inside the page, so it is inline.
  const infoText = readText(document.querySelector(".fixed-table-pagination .pagination-info"));
  const match = infoText.match(/^显示第 (null|\d+) 到第 (null|\d+) 条记录，总共 (null|\d+) 条记录$/)
    || infoText.match(/^Showing (null|\d+) to (null|\d+) of (null|\d+) (?:rows|records)$/);
  if (!match) return { ready: false };
  const count = value => (value === "null" ? null : Number(value));
  const from = count(match[1]);
  const to = count(match[2]);
  const total = count(match[3]);
  // Only the standalone marker is empty; shapeNetwork rejects it if the page
  // still reports a positive total.
  const empty = marker;
  if (!marker && (total === null || total === 0)) return { ready: false };
  const active = readText(document.querySelector(".fixed-table-pagination .page-number.active"));
  const page = /^\d+$/.test(active) ? Number(active) : null;
  if (!marker && total > 0 && page === null) return { ready: false };
  return {
    ready: true,
    headers: [...table.querySelectorAll("thead th")].map(readText),
    from,
    to,
    total,
    page,
    empty,
    rows: cells.map(row => row.slice(0, spec.keep).map(readText)),
    field: document.querySelector(spec.selector)?.value ?? null,
  };
}

function shapeNetwork(data, spec) {
  if (spec.kind === "summary") {
    if (!data.used_traffic || !data.balance || !data.billing_method) {
      return { state: "structure_mismatch" };
    }
    return {
      state: "ok",
      used_traffic: data.used_traffic,
      balance: data.balance,
      billing_method: data.billing_method,
    };
  }
  if (spec.kind !== "table") return { state: "unknown_report" };
  const knownHeaders = [spec.headers, spec.englishHeaders].some(headers =>
    data.headers.length === headers.length && headers.every((text, index) => text === data.headers[index]));
  if (!knownHeaders) {
    return { state: "structure_mismatch", headers: data.headers };
  }
  if (!data.field) return { state: "structure_mismatch" };
  // The displayed page must agree with the page's own counters. An empty table
  // has no counters at all (null) or a zero total.
  const consistent = data.empty
    ? data.total === null || data.total === 0
    : data.total > 0 && data.page !== null && data.to !== null && data.to <= data.total
      && data.rows.length === data.to - data.from + 1;
  if (!consistent) return { state: "structure_mismatch" };
  const keys = spec.keys.slice(0, spec.keep);
  return {
    state: "ok",
    [spec.field]: data.field,
    page: data.page,
    pagination: { from: data.from, to: data.to, total: data.total },
    records: data.empty ? [] : data.rows.map(row =>
      Object.fromEntries(keys.map((key, index) => [key, row[index]]))),
  };
}
