
const academicOrigin = "https://ehall.seu.edu.cn";
// 入口是实测过的精确 HTTPS 业务页，不做前缀或包含匹配。
const academicEntries = {
  exams: "/gsapp/sys/wdksapp/*default/index.do",
  timetable: "/gsapp/sys/kbcxappseu/*default/index.do",
};
// 实测：点开「课表查看」后 location.pathname 不变，仍是上面的入口路径；
// 入口态与详情态只能靠页面证据区分，不能靠路由。
// 考试列表请求路径来自真实页面；空状态必须同时有它的同源成功响应。
const examsListPath = "/gsapp/sys/wdksapp/modules/ksxxck/getWdksxx.do";
const examsEmptyText = "暂无考试信息";
const examsTermSelector = "#ksxxckXnXqSpan";
const examsTipSelector = "#noneTip h3";
// 个人考试与考查课程的独立容器；监考容器 #ksxxck-jk-table 一律不查。
const examsContainerSelector = "#ksxxck-ks-table, #ksxxck-kcks-table";
const timetableEntryText = "课表查看";
// 详情页表头是实测的固定 11 列，顺序不可变；正文里的 .bh-* 学年控件不读，
// 学期一律不从正文推测。
const timetableHeaders = [
  "学年学期", "课程代码", "课程名称", "班级名称", "校区", "开课单位",
  "上课方式", "任课教师", "上课人数", "上课时间地点", "备注",
];
const timetableTableSelector = "table.zero-grid";
const timetableColspan = "11";
const timetableEmptyText = "没有数据显示！";
// 未生成课表课程：应用自己渲染在 #wsckbkc-index-table 里的两列表格；
// 没有未生成课程时应用不显示它。
const timetablePendingSelector = "#wsckbkc-index-table table.mtt_table1";
const timetablePendingHeaders = ["课程代码", "课程名称"];
// 空状态与有记录都要求本页面有同源 xswsckbkc.do 的 2xx 响应。
const timetableListPath = "/gsapp/sys/kbcxappseu/modules/xskcb/xswsckbkc.do";
// 普通行的 11 个可见 td 与表头一一对应；只读这些显示列，不读证件号，
// 单元格内带链接的行一律不读。
const timetableCourseFields = [
  "year_term", "course_code", "course_name", "class_name", "campus", "department",
  "mode", "teacher", "enrollment", "schedule", "remark",
];

// 学期未开放时，页面自己在 #kbSfkfSpan 给出这句话：这是服务端的声明，
// 不是读取失败，也不是核验不过。
function timetableTermClosed() {
  const notice = document.querySelector("#kbSfkfSpan");
  return !!notice && /暂未开放查询/.test(notice.textContent || "");
}

// 学期列表与当前学期都读页面自己的控件与状态，不从正文推测。
function timetableTerms() {
  const list = window.currentAllXnxqs;
  if (!Array.isArray(list)) return [];
  return list
    .map(t => ({ label: String(t.MC ?? t.label ?? "").trim(), value: String(t.DM ?? t.value ?? "").trim() }))
    .filter(t => t.label && t.value);
}

function timetableCurrentTerm() {
  const node = document.querySelector("#xskcbXnXqSpan");
  if (!node) return null;
  const label = (node.textContent || "").trim().replace(/\s+/g, " ");
  const match = label.match(/^(\d{4})-(\d{4})学年\s*(\S+)$/);
  if (!match) return null;
  return { label, year: match[1] + "-" + match[2], season: match[3] };
}

// 网格已重新载入：详情表在，或入口页恰好一个可见的行内动作。
function timetableGridReady() {
  if (document.querySelector(timetableTableSelector)) return true;
  const links = [...document.querySelectorAll("a.j-row-edit")].filter(n => n.getClientRects().length);
  return links.length === 1;
}

// 切学期只走应用自己的对话框：打开「更改学年学期」、按下拉框自身的 widget
// API 选值、点「确定」。每一步只做一次，进度记在 window.__seuTerm。
// 返回 term_done / term_opening / term_switching / term_not_found / term_unavailable。
function timetableSwitchTerm(wanted) {
  const state = window.__seuTerm || (window.__seuTerm = { wanted, stage: "start", hits: 0 });
  if (state.wanted !== wanted) return "term_unavailable";
  if (state.stage === "done") return "term_done";
  const $ = window.jQuery || window.$;
  if (!$) return "term_unavailable";
  const terms = timetableTerms();
  // 学期列表是异步拉取的：还没到就等，不把它当成「没有这个学期」。
  if (!terms.length) return "term_loading";
  const norm = s => String(s || "").replace(/\s+/g, "");
  const target = terms.find(t => norm(t.label) === norm(wanted));
  if (!target) return "term_not_found";
  const current = timetableCurrentTerm();
  const settled = !!(current && current.label === wanted && timetableGridReady());
  if (state.stage === "start") {
    // Already on the wanted term: nothing to switch.
    if (settled) {
      state.stage = "done";
      return "term_done";
    }
    const link = document.querySelector('[data-action="changeSchoolYear_xskcb"]');
    if (!link) return "term_unavailable";
    $(link).trigger("click");
    state.stage = "opening";
    return "term_opening";
  }
  const select = document.querySelector("#xnxqSelect");
  if (state.stage === "opening") {
    if (!select || !$(select).jqxDropDownList) return "term_opening";
    const buttons = [...document.querySelectorAll("button, .bh-btn, input[type=button]")]
      .filter(b => b.getClientRects().length && /确定/.test((b.textContent || b.value || "").trim()));
    if (buttons.length !== 1) return "term_opening";
    $(select).jqxDropDownList("val", target.value);
    $(buttons[0]).trigger("click");
    state.stage = "switching";
    state.hits = 0;
    return "term_switching";
  }
  // The term control shows the wanted term and the grid has settled: three
  // readings in a row, so that a stale grid of the previous term is not
  // mistaken for the new one.
  if (settled) {
    state.hits += 1;
    if (state.hits >= 3) {
      state.stage = "done";
      return "term_done";
    }
    return "term_switching";
  }
  state.hits = 0;
  return "term_switching";
}

function academicRoute() {
  return { origin: location.origin, pathname: location.pathname };
}

// 实测：WKWebView 的 resource timing 不提供 responseStatus。引擎给出状态码时
// 要求 2xx；没有状态码时要求该请求确实完成（responseEnd > 0）。两种情况都
// 必须同源且路径精确等于业务列表接口。
function verifiedRequest(request, origin, path) {
  if (!["xmlhttprequest", "fetch"].includes(request.initiatorType)) return false;
  if (!(request.responseEnd > 0)) return false;
  if (typeof request.responseStatus === "number" && !(request.responseStatus >= 200 && request.responseStatus < 300)) return false;
  let url;
  try { url = new URL(request.name); } catch { return false; }
  return url.origin === origin && url.pathname === path;
}

// 只认精确路径；星号可能被百分号编码，两种写法都接受，其余一律拒绝。
function sameAcademicPath(pathname, entry) {
  try {
    return decodeURIComponent(pathname) === entry;
  } catch {
    return pathname === entry;
  }
}

// 考试页：学期只认 #ksxxckXnXqSpan；空状态只认 #noneTip 里精确的 h3
// 「暂无考试信息」，并且必须有本页同源 getWdksxx.do 的成功响应。
// 非空记录来自个人考试和考查课程的可见表格。表头识别字段，数据列按同一顺序读取。
function examsView({ origin, path, listPath, emptyText, termSelector, tipSelector, containerSelector }) {
  if (location.origin !== origin) return { state: "origin_unverified" };
  let current;
  try { current = decodeURIComponent(location.pathname); } catch { current = location.pathname; }
  if (current !== path) return { state: "route_unverified" };
  const text = node => (node.textContent ?? "").trim().replace(/\s+/g, " ");
  const visible = node => node.getClientRects().length > 0;
  const termNodes = [...document.querySelectorAll(termSelector)].filter(visible);
  if (termNodes.length !== 1) return { state: "term_unverified" };
  const match = text(termNodes[0]).match(/^(\d{4})-(\d{4})学年\s*(\S+)$/);
  if (!match) return { state: "term_unverified" };
  const term = { year: match[1] + "-" + match[2], season: match[3] };
  const emptyHeads = [...document.querySelectorAll(tipSelector)]
    .filter(node => visible(node) && text(node) === emptyText);
  const containers = [...document.querySelectorAll(containerSelector)].filter(visible);
  const requests = performance.getEntriesByType("resource").some(request => verifiedRequest(request, origin, listPath));
  if (!requests) return { state: "exams_data_unverified", term };
  if (emptyHeads.length > 1) return { state: "empty_unverified", term };
  if (emptyHeads.length === 1) {
    if (containers.some(container => container.classList.contains("jqx-grid") ||
      [...container.querySelectorAll("table.jqx-grid-table")].some(visible))) {
      return { state: "exams_table_unverified", term };
    }
    return { state: "ok", scope: "current_term", term, empty: true, exams: [] };
  }
  const columns = new Map([
    ["课程名称", "course_name"], ["课程", "course_name"], ["课程代码", "course_code"], ["课程编号", "course_code"],
    ["考试日期", "date"], ["考试时间", "time"], ["考试起止时间", "time"], ["考试地点", "location"],
    ["考试教室", "location"], ["考场", "location"], ["校区", "campus"], ["考试校区", "campus"],
    ["座位号", "seat"], ["考试座位号", "seat"],
  ]);
  const exams = [];
  for (const container of containers) {
    const kind = container.id === "ksxxck-kcks-table" ? "assessment" : "exam";
    const tables = [...container.querySelectorAll("table.jqx-grid-table")].filter(visible);
    if (tables.length !== 1) continue;
    const headers = [...container.querySelectorAll(".jqx-grid-column-header")].filter(visible);
    const fields = (headers.length ? headers : [...tables[0].querySelectorAll("thead th")].filter(visible))
      .map(node => columns.get(text(node)));
    const recognized = fields.filter(Boolean);
    if (!recognized.includes("course_name") || new Set(recognized).size !== recognized.length) continue;
    for (const row of [...tables[0].querySelectorAll("tbody > tr")].filter(visible)) {
      const cells = [...row.querySelectorAll(":scope > td")].filter(visible);
      if (cells.length !== fields.length) continue;
      const exam = { kind };
      for (const [index, field] of fields.entries()) {
        if (field) exam[field] = text(cells[index]);
      }
      if (exam.course_name) exams.push(exam);
    }
  }
  if (!exams.length) return { state: "exams_rows_unverified", term };
  return { state: "ok", scope: "current_term", term, empty: false, exams };
}

// 课表入口页：只要求唯一可见且文本精确为「课表查看」的 a.j-row-edit。
// 不读 h2、不读 .bh-* 学年控件、不查任何 jqx-grid 行（那是选择个人记录的列表）。
// 函数体自包含（Ego page.evaluate 不传闭包）。
function timetableEntryView({ origin, path, entryText }) {
  if (location.origin !== origin) return { state: "origin_unverified" };
  let current;
  try { current = decodeURIComponent(location.pathname); } catch { current = location.pathname; }
  if (current !== path) return { state: "route_unverified" };
  const text = node => (node.textContent ?? "").trim().replace(/\s+/g, " ");
  const visible = node => node.getClientRects().length > 0;
  const links = [...document.querySelectorAll("a.j-row-edit")].filter(visible).map(text);
  if (links.length !== 1 || links[0] !== entryText) {
    return { state: "timetable_entry_unverified" };
  }
  return { state: "ok" };
}

// 课表详情页（与入口同路径）：只读唯一可见 table.zero-grid 的 THEAD，必须正好
// 是实测的 11 列且顺序一致。tbody 的每一行必须可归类：
//   空标记行——唯一可见单元格是 td[colspan='11'] 且文本精确为「没有数据显示！」；
//   普通行——恰 11 个可见 td、单元格内无链接，按表头顺序读成已显示列。
// 两种情况都要求本页面有同源 xswsckbkc.do 的 2xx 响应；缺核心列（课程名称、
// 课程代码、上课时间地点）或空标记与普通行混排一律 rows_unverified，不猜。
// 函数体自包含（Ego page.evaluate 不传闭包）。
function timetableDetailView({ origin, path, listPath, tableSelector, expected, emptyText, colspan, fields }) {
  if (location.origin !== origin) return { state: "origin_unverified" };
  let current;
  try { current = decodeURIComponent(location.pathname); } catch { current = location.pathname; }
  if (current !== path) return { state: "route_unverified" };
  const text = node => (node.textContent ?? "").trim().replace(/\s+/g, " ");
  const visible = node => node.getClientRects().length > 0;
  const tables = [...document.querySelectorAll(tableSelector)].filter(visible);
  if (tables.length !== 1) return { state: "timetable_table_unverified" };
  const headRows = [...tables[0].querySelectorAll("thead tr")].filter(visible);
  if (headRows.length !== 1) return { state: "timetable_table_unverified" };
  const headers = [...headRows[0].querySelectorAll("th")].map(text);
  if (headers.length !== expected.length || headers.some((value, index) => value !== expected[index])) {
    return { state: "timetable_table_unverified" };
  }
  const cellsOf = row => [...row.querySelectorAll("td")].filter(visible);
  const isMarker = row => {
    const cells = cellsOf(row);
    return cells.length === 1 && cells[0].getAttribute("colspan") === colspan
      && text(cells[0]) === emptyText;
  };
  const bodyRows = [...tables[0].querySelectorAll("tbody tr")].filter(visible);
  if (!bodyRows.length) return { state: "timetable_rows_unverified" };
  const markers = bodyRows.filter(isMarker);
  const courses = [];
  for (const row of bodyRows) {
    if (isMarker(row)) continue;
    const cells = cellsOf(row);
    if (cells.length !== fields.length) return { state: "timetable_rows_unverified" };
    // 单元格里的链接（详情页、附件等）一律不读。
    if (cells.some(cell => cell.querySelector("a"))) return { state: "timetable_rows_unverified" };
    const course = {};
    fields.forEach((field, index) => { course[field] = text(cells[index]); });
    if (!course.course_name || !course.course_code || !course.schedule) {
      return { state: "timetable_rows_unverified" };
    }
    courses.push(course);
  }
  if (markers.length > 1 || (markers.length === 1 && courses.length)) {
    return { state: "timetable_rows_unverified" };
  }
  const requests = performance.getEntriesByType("resource").filter(request => verifiedRequest(request, origin, listPath));
  if (!requests.length) return { state: "empty_unverified" };
  const pending = timetablePendingView();
  if (pending.state !== "ok") return { state: pending.state };
  // 只回传学年与季节：label 属于页面文案，不进结果。
  const now = timetableCurrentTerm();
  return {
    state: "ok", scope: "course_table_headers", headers,
    empty: markers.length === 1, courses, pending: pending.courses,
    term: now ? { year: now.year, season: now.season } : null
  };
}

// 未生成课表课程：只读唯一可见的那张两列表格，表头必须精确一致，每行恰两个
// 可见单元格且单元格内无链接，课程名称不能为空。表格不存在就是没有未生成课程。
function timetablePendingView() {
  const text = node => (node.textContent ?? "").trim().replace(/\s+/g, " ");
  const visible = node => node.getClientRects().length > 0;
  const tables = [...document.querySelectorAll(timetablePendingSelector)].filter(visible);
  if (!tables.length) return { state: "ok", courses: [] };
  if (tables.length !== 1) return { state: "pending_table_unverified" };
  const rows = [...tables[0].querySelectorAll("tr")].filter(visible);
  const head = rows.find(row => row.querySelector("th"));
  if (!head) return { state: "pending_table_unverified" };
  const headers = [...head.querySelectorAll("th")].map(text);
  if (headers.length !== timetablePendingHeaders.length ||
      headers.some((value, index) => value !== timetablePendingHeaders[index])) {
    return { state: "pending_table_unverified" };
  }
  const courses = [];
  for (const row of rows) {
    if (row.querySelector("th")) continue;
    const cells = [...row.querySelectorAll("td")].filter(visible);
    if (cells.length !== 2) return { state: "pending_rows_unverified" };
    if (cells.some(cell => cell.querySelector("a"))) return { state: "pending_rows_unverified" };
    const course = { course_code: text(cells[0]), course_name: text(cells[1]) };
    if (!course.course_name) return { state: "pending_rows_unverified" };
    courses.push(course);
  }
  return { state: "ok", courses };
}
