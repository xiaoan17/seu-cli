package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 实测：WKWebView 的 resource timing 不提供 responseStatus（todo.seu.edu.cn 的
// 列表接口成功返回、页面渲染出卡片，responseStatus 仍是 undefined）。业务视图
// 因此只把状态码当成「引擎给了就必须是 2xx」的附加条件，没有状态码时要求该请求
// 确实完成。全部为合成测试数据，不来自任何真实账户页面。

// runBrowserCore runs the shipped browser/<name>.js up to its "// Native entry"
// marker against a synthetic page. The package-level script variables are
// rewritten by legacy_browser_test.go's init, so the source is read from disk
// to test exactly what ships.
func runBrowserCore(t *testing.T, name, fixture, probe string) object {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed to run the embedded browser script")
	}
	source, err := os.ReadFile(filepath.Join("browser", name+".js"))
	if err != nil {
		t.Fatal(err)
	}
	core, _, _ := strings.Cut(string(source), "// Native entry")
	cmd := exec.Command(node, "--input-type=module")
	cmd.Stdin = strings.NewReader(fixture + "\n" + core + "\n" + probe + "\n")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("browser script: %v\n%s", err, output)
	}
	var reply object
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &reply); err != nil {
		t.Fatalf("decode %q: %v", output, err)
	}
	return reply
}

// The three resource variants every view is checked against.
const (
	// WKWebView: completed, but the engine reports no status at all.
	resourceNoStatus = "noStatus(request())"
	// An engine that does report a status must still see a success.
	resourceOK = "request()"
	// A reported failure must stay rejected, exactly as before.
	resourceFailed = "request({ responseStatus: 500 })"
	// A request that never finished must stay rejected.
	resourceUnfinished = "noStatus(request({ responseEnd: 0 }))"
)

// every fixture shares the same request builder.
const requestBuilder = `
const request = (over = {}) => ({
  name: ENTRY, initiatorType: "xmlhttprequest",
  startTime: 10, responseEnd: 20, responseStatus: 200, ...over,
});
const noStatus = entry => { delete entry.responseStatus; return entry; };
`

func TestPortalTasksAcceptsMissingResponseStatus(t *testing.T) {
	const fixture = `
let location = { origin: "https://todo.seu.edu.cn", pathname: "/h5/pages/my/TodoList" };
const performance = { timeOrigin: 1000, now: () => 5, getEntriesByType: () => resources };
const tab = (text, active) => ({ textContent: text, classList: { contains: name => active && name === "pc-tab-act" } });
const emptyNode = { textContent: "暂无数据", getClientRects: () => [1] };
const document = {
  querySelector: sel => sel === ".common-empty" ? emptyNode : null,
  querySelectorAll: sel => sel === ".pc-tab-item" ? [tab("我的待办", false), tab("我的申请", true)] : [],
};
` + requestBuilder + `
const resources = [RESOURCES];
const options = {
  origin: "https://todo.seu.edu.cn", path: "/h5/pages/my/TodoList", wanted: "我的申请",
  baseline: null, listPath: "/api/v1/flow/flowTaskInfo/flowTaskInfos/my/apply/page",
  params: { pageNum: "1" }, emptyText: "暂无数据",
};
const view = tasksView(options);
console.log(JSON.stringify({ state: view === null ? null : view.state, empty: view?.empty ?? null }));
`
	entry := `"https://todo.seu.edu.cn/api/v1/flow/flowTaskInfo/flowTaskInfos/my/apply/page?pageNum=1"`
	for _, test := range []struct {
		name, resources string
		state           any
	}{
		{"WKWebView reports no status", resourceNoStatus, "ok"},
		{"engine reports success", resourceOK, "ok"},
		{"engine reports failure", resourceFailed, nil},
		{"request never finished", resourceUnfinished, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			reply := runBrowserCore(t, "portal_tasks",
				strings.Replace(strings.Replace(fixture, "ENTRY", entry, 1), "RESOURCES", test.resources, 1), "")
			if reply["state"] != test.state {
				t.Fatalf("state = %v, want %v: %v", reply["state"], test.state, reply)
			}
			if test.state == "ok" && reply["empty"] != true {
				t.Fatalf("the empty marker must be an empty result: %v", reply)
			}
		})
	}
}

func TestSpendingAcceptsMissingResponseStatus(t *testing.T) {
	const fixture = `
const location = { origin: "https://card.example", pathname: "/campus-card-pc/billing" };
const performance = { timeOrigin: 1, getEntriesByType: () => resources };
` + requestBuilder + `
const resources = [RESOURCES];
const load = billingView({ origin: "https://card.example", pageNumber: 0 });
console.log(JSON.stringify({ count: load.requestCount }));
`
	entry := `"https://card.example/billing"`
	for _, test := range []struct {
		name, resources string
		count           float64
	}{
		{"WKWebView reports no status", resourceNoStatus, 1},
		{"engine reports success", resourceOK, 1},
		{"engine reports failure", resourceFailed, 0},
		{"request never finished", resourceUnfinished, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			reply := runBrowserCore(t, "spending",
				strings.Replace(strings.Replace(fixture, "ENTRY", entry, 1), "RESOURCES", test.resources, 1), "")
			if reply["count"] != test.count {
				t.Fatalf("requestCount = %v, want %v: %v", reply["count"], test.count, reply)
			}
		})
	}
}

func TestLibraryRoomsAcceptsMissingResponseStatus(t *testing.T) {
	const fixture = `
const location = { origin: "https://libic.seu.edu.cn", pathname: "/ic-web/space" };
const performance = { timeOrigin: 1, now: () => 5, getEntriesByType: () => resources };
const dateInput = { value: "2026-12-04", getClientRects: () => [1] };
// A block without timeline rows yields window_unverified, which only a view
// that got past the request gate can report.
const block = {
  getClientRects: () => [1],
  querySelector: sel => sel === ".title" ? { querySelector: () => ({ textContent: "测试研修间" }) } : null,
  querySelectorAll: () => [],
};
const document = {
  querySelector: sel => sel === ".el-date-editor input" ? dateInput : null,
  querySelectorAll: sel => sel === ".time-wrapp" ? [block] : [],
};
` + requestBuilder + `
const resources = [RESOURCES];
const view = roomsOccupancyView({
  origin: "https://libic.seu.edu.cn", date: "2026-12-04",
  reservePath: "/ic-web/reserve", resvDates: "20261204", baseline: null,
});
console.log(JSON.stringify({ state: view === null ? null : view.state }));
`
	entry := `"https://libic.seu.edu.cn/ic-web/reserve?resvDates=20261204"`
	for _, test := range []struct {
		name, resources string
		state           any
	}{
		{"WKWebView reports no status", resourceNoStatus, "window_unverified"},
		{"engine reports success", resourceOK, "window_unverified"},
		{"engine reports failure", resourceFailed, nil},
		{"request never finished", resourceUnfinished, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			reply := runBrowserCore(t, "library",
				strings.Replace(strings.Replace(fixture, "ENTRY", entry, 1), "RESOURCES", test.resources, 1), "")
			if reply["state"] != test.state {
				t.Fatalf("state = %v, want %v: %v", reply["state"], test.state, reply)
			}
		})
	}
}

func TestRepairHistoryAcceptsMissingResponseStatus(t *testing.T) {
	const listFixture = `
const location = { origin: "https://jsjb.seu.edu.cn", pathname: "/h5/pages/repair/repairRecord/RepairRecord" };
const performance = { timeOrigin: 1, now: () => 5, getEntriesByType: () => resources };
const visible = { getClientRects: () => [1] };
globalThis.getComputedStyle = node => ({ fontWeight: node.weight });
const document = {
  querySelector: sel => sel === ".empty .no-data-text" ? { ...visible, textContent: "暂无数据" } : null,
  querySelectorAll: sel => sel === ".u-tab-item"
    ? [{ textContent: "办理中", weight: "700" }, { textContent: "待受理", weight: "400" }]
    : [],
};
` + requestBuilder + `
const resources = [RESOURCES];
const view = historyView({
  origin: "https://jsjb.seu.edu.cn", recordPath: "/h5/pages/repair/repairRecord/RepairRecord",
  wanted: "办理中", baseline: null,
  listPath: "/api/v1/workorder/woInfo/woInfos/my/page",
  params: { pageNum: "1", status: "2", evaluateStatus: "0" },
});
console.log(JSON.stringify({ state: view === null ? null : view.state, empty: view?.empty ?? null }));
`
	// The fixture is prepended to the script, so it cannot reference the
	// script's own constants: use the literal paths they hold.
	listEntry := `"https://jsjb.seu.edu.cn/api/v1/workorder/woInfo/woInfos/my/page?pageNum=1&pageSize=10&status=2&evaluateStatus=0"`
	for _, test := range []struct {
		name, resources string
		state           any
	}{
		{"WKWebView reports no status", resourceNoStatus, "ok"},
		{"engine reports success", resourceOK, "ok"},
		{"engine reports failure", resourceFailed, nil},
		{"request never finished", resourceUnfinished, nil},
	} {
		t.Run("list/"+test.name, func(t *testing.T) {
			reply := runBrowserCore(t, "repair_history",
				strings.Replace(strings.Replace(listFixture, "ENTRY", listEntry, 1), "RESOURCES", test.resources, 1), "")
			if reply["state"] != test.state {
				t.Fatalf("state = %v, want %v: %v", reply["state"], test.state, reply)
			}
		})
	}

	const detailFixture = `
const location = { origin: "https://jsjb.seu.edu.cn", pathname: "/h5/pages/repair/repairDetail/RepairDetail" };
const performance = { timeOrigin: 1, now: () => 5, getEntriesByType: () => resources };
const label = (name, value) => ({
  textContent: name + "：",
  closest: sel => sel === ".u-flex"
    ? { querySelector: inner => inner === ".value" ? { textContent: value } : null }
    : null,
});
const document = {
  querySelector: () => null,
  querySelectorAll: sel => sel === ".min-label" ? [label("诉求编号", "TEST-1")] : [],
};
` + requestBuilder + `
const resources = [RESOURCES];
const view = historyDetailView({
  origin: "https://jsjb.seu.edu.cn", detailPath: "/h5/pages/repair/repairDetail/RepairDetail",
  fields: ["诉求编号", "状态", "反馈日期", "诉求类型", "服务组", "服务分类"],
  progressPath: "/api/v1/workorder/woReply/woReplys/woInfo/", baseline: null,
});
console.log(JSON.stringify({ state: view === null ? null : view.state, progress: view?.progress?.length ?? null }));
`
	// 进度请求带一段 query，用来证明脚本只比 pathname、绝不回传它。
	detailEntry := `"https://jsjb.seu.edu.cn/api/v1/workorder/woReply/woReplys/woInfo/9001?token=fixtureSecret"`
	for _, test := range []struct {
		name, resources string
		state           any
	}{
		{"WKWebView reports no status", resourceNoStatus, "ok"},
		{"engine reports success", resourceOK, "ok"},
		{"engine reports failure", resourceFailed, nil},
		{"request never finished", resourceUnfinished, nil},
	} {
		t.Run("detail/"+test.name, func(t *testing.T) {
			reply := runBrowserCore(t, "repair_history",
				strings.Replace(strings.Replace(detailFixture, "ENTRY", detailEntry, 1), "RESOURCES", test.resources, 1), "")
			if reply["state"] != test.state {
				t.Fatalf("state = %v, want %v: %v", reply["state"], test.state, reply)
			}
			// 进度请求没成功结束前不能判空。
			if test.state == nil && reply["progress"] != nil {
				t.Fatalf("an unverified detail must not report progress: %v", reply)
			}
		})
	}
}

// The gate must stay a single shared judgement: a view that re-introduces a
// bare status comparison would silently reject every WKWebView request again.
func TestNoBareResponseStatusGateRemains(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("browser", "*.js"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no embedded browser scripts found")
	}
	for _, path := range paths {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for number, line := range strings.Split(string(source), "\n") {
			if !strings.Contains(line, "responseStatus") || !strings.Contains(line, ">= 200") {
				continue
			}
			if strings.Contains(line, `typeof request.responseStatus === "number"`) {
				continue
			}
			if strings.Contains(line, "? request.responseStatus") {
				continue
			}
			t.Errorf("%s:%d 用裸的状态码比较做门槛，WKWebView 下会拒绝所有请求：%s",
				filepath.Base(path), number+1, strings.TrimSpace(line))
		}
	}
}
