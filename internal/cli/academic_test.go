package cli

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// Use the existing synthetic browser bootstrap for business-page parsing tests.
func surveyBrowserScript(t *testing.T, module, scenario string) object {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed to run the browser script")
	}
	cmd := exec.Command(node, "--input-type=module")
	cmd.Stdin = strings.NewReader(portalTasksFixture + module + "\n" + scenario)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var data object
	if err := json.Unmarshal(out, &data); err != nil {
		t.Fatalf("%v decoding %q", err, out)
	}
	return data
}

func TestAcademicExamMarkers(t *testing.T) {
	result := surveyBrowserScript(t, readAcademicScript(), `
const path = academicEntries.exams;
location = { origin: academicOrigin, pathname: path };
const term = node("2026-2027学年 秋季");
const tip = node("暂无考试信息");
const cells = [node("测试课程"), node("4号楼 302"), node("模拟教师")];
const row = node("", {}, { ":scope > td": cells });
const table = node("", {}, { "tbody > tr": [row] });
const grid = { ...node("", {}, {
  "table.jqx-grid-table": [table],
  ".jqx-grid-column-header": [node("课程名称"), node("考试地点"), node("监考教师")],
}), id: "ksxxck-ks-table" };
const options = {
  origin: academicOrigin, path, listPath: examsListPath, emptyText: examsEmptyText,
  termSelector: "#ksxxckXnXqSpan", tipSelector: "#noneTip h3", containerSelector: "#ksxxck-ks-table",
};
const setView = (empty, filled) => {
  document = node("", {}, { "#ksxxckXnXqSpan": [term], "#noneTip h3": empty ? [tip] : [],
    "#ksxxck-ks-table": filled ? [grid] : [] });
};
setView(true, false);
const unloaded = examsView(options).state;
resources = [request(academicOrigin + examsListPath)];
const empty = examsView(options).state;
setView(true, true);
const ambiguous = examsView(options).state;
setView(false, true);
const filled = examsView(options);
console.log(JSON.stringify({unloaded, empty, ambiguous, filled}));
`)
	if result["unloaded"] == "ok" || result["empty"] != "ok" || result["ambiguous"] == "ok" {
		t.Fatal(result)
	}
	filled := result["filled"].(map[string]any)
	rows := filled["exams"].([]any)
	entry := rows[0].(map[string]any)
	if filled["state"] != "ok" || filled["empty"] != false || len(rows) != 1 ||
		entry["location"] != "4号楼 302" || len(entry) != 3 {
		t.Fatal(result)
	}
}

func TestAcademicTimetableUsesCourseRows(t *testing.T) {
	headers, err := json.Marshal(academicTimetableHeaders)
	if err != nil {
		t.Fatal(err)
	}
	stubRepairHistoryBrowser(t, `{"state":"ok","scope":"course_table_headers","entry":"`+academicTimetableEntry+
		`","headers":`+string(headers)+`,"empty":false,"courses":[{"course_name":"测试课程","schedule":"周五 1-2 节"}]}`)
	data := readResult(t, 0, "academic", "timetable")
	if data["count"] != float64(1) || data["empty"] != false {
		t.Fatal(data)
	}
	course := data["courses"].([]any)[0].(map[string]any)
	if course["schedule"] != "周五 1-2 节" {
		t.Fatal(course)
	}
}

func TestAcademicTimetableClosedTerm(t *testing.T) {
	result := surveyBrowserScript(t, readAcademicScript(), `
location = { origin: academicOrigin, pathname: academicEntries.timetable };
document = { querySelector: selector => (selector === "#kbSfkfSpan" ? node("当前选择的学期课表暂未开放查询！") : null) };
const closed = timetableTermClosed();
document = { querySelector: () => node("") };
const blank = timetableTermClosed();
document = { querySelector: () => null };
const absent = timetableTermClosed();
console.log(JSON.stringify({ closed, blank, absent }));
`)
	if result["closed"] != true || result["blank"] != false || result["absent"] != false {
		t.Fatal(result)
	}
}

func TestValidTermLabel(t *testing.T) {
	for _, ok := range []string{"2026-2027学年 秋季", "2026-2027学年秋季", " 2026-2027学年  春季 "} {
		if !validTermLabel(ok) {
			t.Errorf("rejected %q", ok)
		}
	}
	for _, bad := range []string{"", "2026-2027", "2026-2027学年", "26-27学年 秋季", "学年 秋季", "2026_2027学年 秋季"} {
		if validTermLabel(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestAcademicTimetableRequestedTerm(t *testing.T) {
	headers, err := json.Marshal(academicTimetableHeaders)
	if err != nil {
		t.Fatal(err)
	}
	base := `{"state":"ok","scope":"course_table_headers","headers":` + string(headers) + `,"empty":true,"courses":[],`
	autumn := base + `"term":{"year":"2026-2027","season":"秋季"}}`
	if NativeAcademicReport("timetable", autumn, "2026-2027学年 秋季")["state"] != "ok" {
		t.Fatal("the term that was asked for was rejected")
	}
	if NativeAcademicReport("timetable", autumn, "2025-2026学年 秋季")["state"] == "ok" {
		t.Fatal("a reply for another term was accepted")
	}
	if NativeAcademicReport("timetable", base+`"term":null}`, "2026-2027学年 秋季")["state"] == "ok" {
		t.Fatal("a reply without a term was accepted for a requested term")
	}
	if NativeAcademicReport("timetable", base+`"term":null}`, "")["state"] != "ok" {
		t.Fatal("a plain read must not need a term")
	}
	if NativeAcademicReport("timetable", base+`"term":{"year":"2026","season":"秋季"}}`, "")["state"] == "ok" {
		t.Fatal("a malformed term was accepted")
	}
}

func TestAcademicTimetableSwitchTerm(t *testing.T) {
	result := surveyBrowserScript(t, readAcademicScript(), `
const items = [
  { label: "2026-2027学年 春季", value: "20262" },
  { label: "2026-2027学年 秋季", value: "20261" },
];
let picked = null;
const triggered = [];
let span = "2026-2027学年 春季";
let dialog = false;
const visible = () => [{ width: 1, height: 1 }];
const rowLink = { getClientRects: visible, textContent: "课表查看" };
const confirm = { getClientRects: visible, textContent: "确定", value: "" };
globalThis.window = {
  currentAllXnxqs: [
    { MC: "2026-2027学年 春季", DM: "20262" },
    { MC: "2026-2027学年 秋季", DM: "20261" },
  ],
  jQuery: () => ({
    jqxDropDownList: (op, value) => { if (op === "getItems") return items; picked = value; },
    trigger: () => { triggered.push(true); },
  }),
};
document = {
  querySelector: selector => {
    if (selector === "#xskcbXnXqSpan") return { textContent: span };
    if (selector === '[data-action="changeSchoolYear_xskcb"]') return {};
    if (selector === "#xnxqSelect") return dialog ? {} : null;
    return null;
  },
  querySelectorAll: selector => {
    if (selector === "a.j-row-edit") return [rowLink];
    if (selector === "button, .bh-btn, input[type=button]") return dialog ? [confirm] : [];
    return [];
  },
};
const wanted = "2026-2027学年 秋季";
// 学期列表还没到：必须等待，不能报「没有这个学期」。
window.currentAllXnxqs = [];
const loading = timetableSwitchTerm(wanted);
window.__seuTerm = undefined;
window.currentAllXnxqs = [
  { MC: "2026-2027学年 春季", DM: "20262" },
  { MC: "2026-2027学年 秋季", DM: "20261" },
];
const steps = [timetableSwitchTerm(wanted)];
dialog = true;
steps.push(timetableSwitchTerm(wanted));
span = wanted;
steps.push(timetableSwitchTerm(wanted), timetableSwitchTerm(wanted), timetableSwitchTerm(wanted));
const again = timetableSwitchTerm(wanted);
window.__seuTerm = undefined;
const missing = timetableSwitchTerm("1999-2000学年 秋季");
console.log(JSON.stringify({ steps, again, picked, missing, clicks: triggered.length, loading }));
`)
	steps, _ := result["steps"].([]any)
	want := []string{"term_opening", "term_switching", "term_switching", "term_switching", "term_done"}
	if len(steps) != len(want) {
		t.Fatal(result)
	}
	for i, step := range want {
		if steps[i] != step {
			t.Fatalf("step %d: %v", i, result)
		}
	}
	if result["again"] != "term_done" || result["picked"] != "20261" || result["missing"] != "term_not_found" || result["clicks"] != float64(2) || result["loading"] != "term_loading" {
		t.Fatal(result)
	}
}

func TestAcademicTimetablePendingCourses(t *testing.T) {
	result := surveyBrowserScript(t, readAcademicScript(), `
const cell = (text, link) => ({
  textContent: text,
  getClientRects: () => [{ width: 1, height: 1 }],
  querySelector: selector => (selector === "a" && link ? {} : null),
});
const row = cells => ({
  getClientRects: () => [{ width: 1, height: 1 }],
  querySelector: selector => (selector === "th" ? (cells.th ? {} : null) : null),
  querySelectorAll: selector => (selector === "th" ? (cells.th ?? []) : (selector === "td" ? (cells.td ?? []) : [])),
});
const table = rows => ({ getClientRects: () => [{ width: 1, height: 1 }], querySelectorAll: selector => (selector === "tr" ? rows : []) });
const head = row({ th: [cell("课程代码"), cell("课程名称")] });
const good = row({ td: [cell("CS101"), cell("测试课程")] });
const withLink = row({ td: [cell("CS102", true), cell("带链接课程")] });
const nameless = row({ td: [cell("CS103"), cell("   ")] });
const wrongHead = row({ th: [cell("课程代码"), cell("任课教师")] });
const setTable = t => { document = { querySelectorAll: selector => (selector === timetablePendingSelector ? (t ? [t] : []) : []) }; };
setTable(null);
const absent = timetablePendingView();
setTable(table([head, good]));
const one = timetablePendingView();
setTable(table([head, good, good]));
const two = timetablePendingView();
setTable(table([head, withLink]));
const linked = timetablePendingView();
setTable(table([head, nameless]));
const blank = timetablePendingView();
setTable(table([wrongHead, good]));
const wrong = timetablePendingView();
console.log(JSON.stringify({ absent, one, two, linked, blank, wrong }));
`)
	state := func(key string) string {
		value, _ := result[key].(map[string]any)
		state, _ := value["state"].(string)
		return state
	}
	courses := func(key string) []any {
		value, _ := result[key].(map[string]any)
		list, _ := value["courses"].([]any)
		return list
	}
	if state("absent") != "ok" || len(courses("absent")) != 0 {
		t.Fatal(result)
	}
	if state("one") != "ok" || len(courses("one")) != 1 {
		t.Fatal(result)
	}
	first := courses("one")[0].(map[string]any)
	if first["course_code"] != "CS101" || first["course_name"] != "测试课程" || len(first) != 2 {
		t.Fatal(result)
	}
	if state("two") != "ok" || len(courses("two")) != 2 {
		t.Fatal(result)
	}
	if state("linked") != "pending_rows_unverified" || state("blank") != "pending_rows_unverified" || state("wrong") != "pending_table_unverified" {
		t.Fatal(result)
	}
}

func TestAcademicTimetablePendingReport(t *testing.T) {
	headers, err := json.Marshal(academicTimetableHeaders)
	if err != nil {
		t.Fatal(err)
	}
	base := `{"state":"ok","scope":"course_table_headers","headers":` + string(headers) + `,"empty":true,"courses":[],`
	report := NativeAcademicReport("timetable", base+`"pending":[{"course_code":"CS101","course_name":"测试课程"}]}`, "")
	if report["state"] != "ok" || report["pending_count"] != 1 {
		t.Fatal(report)
	}
	pending := report["pending"].([]academicPendingCourse)
	if len(pending) != 1 || pending[0].CourseCode != "CS101" || pending[0].CourseName != "测试课程" {
		t.Fatal(report)
	}
	if NativeAcademicReport("timetable", base+`"pending":[{"course_code":"CS101","course_name":"  "}]}`, "")["state"] == "ok" {
		t.Fatal("a pending course without a name was accepted")
	}
	plain := NativeAcademicReport("timetable", base+`"pending":null}`, "")
	if plain["state"] != "ok" || plain["pending_count"] != 0 {
		t.Fatal(plain)
	}
}
