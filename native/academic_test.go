package native

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/xiaoan17/seu-cli/internal/cli"
)

func TestAcademicGuards(t *testing.T) {
	for _, raw := range []string{network.entry(), network.origin() + network.home, "https://ehall.seu.edu.cn.evil.test/gsapp/", "https://res.seu.edu.cn/", "https://ehall.seu.edu.cn/misc", "http://ehall.seu.edu.cn" + ehall.home} {
		if ehall.allowed(raw, false) {
			t.Fatal("bad query destination")
		}
	}
	if !ehall.allowed(ehall.entry(), true) || ehall.allowed(ehall.entry(), false) || !ehall.allowed(cli.AcademicURL("timetable"), false) || !ehall.allowed(strings.Replace(cli.AcademicURL("timetable"), "*", "%2A", 1), false) {
		t.Fatal("ehall URL policy")
	}
	for _, raw := range []string{`{"state":"ok","entry":"https://other"}`, `{"state":"ok","space":1}`, `{"state":"ok","scope":"current_term","term":{"year":"2026-2027","season":"秋季"},"empty":true,"exams":[],"token":"test"}`} {
		if cli.NativeAcademicReport("exams", raw, "")["state"] == "ok" {
			t.Fatal("unverified exam data")
		}
	}
}

func TestAcademicCommands(t *testing.T) {
	for cmd, want := range map[string]string{
		"login --service all":                     "profile.all.login",
		"login --service ehall":                   "profile.ehall.login",
		"login --remember-device --service ehall": "profile.ehall.login",
		"login --service ehall --temporary":       "ehall.login",
		"login --service all --temporary":         "all.login",
		"logout --forget-device":                  "profile.logout",
		"logout --service ehall --forget-device":  "profile.ehall.logout",
		"session --service ehall":                 "ehall.session", "logout --service ehall": "ehall.logout",
		"academic timetable": "ehall.timetable", "academic exams": "ehall.exams", "grades": "ehall.grades",
		"session --remember-device": "", "session --service all": "", "logout --service all": "",
		"login --service bad": "", "grades --space 2": "",
	} {
		var out, errout bytes.Buffer
		action := ""
		code := cli.RunStandalone(context.Background(), version, func(_ context.Context, a string) result { action = a; return state("ok") }, strings.Fields(cmd), &out, &errout)
		if action != want || want == "" && code != 2 || want != "" && (code != 0 || !json.Valid(out.Bytes())) {
			t.Errorf("%s: %s exit %d", cmd, action, code)
		}
	}
}

func educationFixture(action string) string {
	const head = `<!doctype html><meta charset="utf-8">`
	const timing = `<script>performance.getEntriesByType=()=>[{initiatorType:"xmlhttprequest",responseStatus:200,responseEnd:10,name:location.origin+"`
	switch action {
	case "ehall.exams":
		return head + timing + `/gsapp/sys/wdksapp/modules/ksxxck/getWdksxx.do"}]</script><span id="ksxxckXnXqSpan">2026-2027学年 秋季</span><div id="noneTip"><h3>暂无考试信息</h3></div>`
	case "ehall.timetable":
		return head + timing + `/gsapp/sys/kbcxappseu/modules/xskcb/xswsckbkc.do"}]</script>
  <a class="j-row-edit" onclick="this.after(document.querySelector('template').content.cloneNode(true));this.remove()">课表查看</a>
  <template><table class="zero-grid"><thead><tr><th>学年学期</th><th>课程代码</th><th>课程名称</th><th>班级名称</th><th>校区</th><th>开课单位</th><th>上课方式</th><th>任课教师</th><th>上课人数</th><th>上课时间地点</th><th>备注</th></tr></thead><tbody><tr><td colspan="11">没有数据显示！</td></tr></tbody></table></template>`
	case "ehall.grades":
		return head + `<body><script>` + cli.GradesViewJS + `
   for(const g of gradesGroups){
    const table=document.createElement("table");table.id=g.id;
    const tr=table.insertRow();
    for(const label of g.headers){const th=document.createElement("th");th.textContent=label;tr.appendChild(th)}
    const row=table.insertRow(); for(const label of g.headers)row.insertCell().textContent="测试";
    document.body.appendChild(table)
   }</script>`
	}
	return head + `<a class="j-row-edit">课表查看</a>`
}

func TestTimetableScriptGuards(t *testing.T) {
	first, second := academicScript("timetable", false, ""), academicScript("timetable", true, "")
	for _, script := range []string{first, second} {
		for _, want := range []string{"timetableTermClosed()", `"timetable_term_not_open"`, "timetableDetailView("} {
			if !strings.Contains(script, want) {
				t.Fatalf("timetable script lacks %q", want)
			}
		}
	}
	// Only the first pass clicks the row action; the second one reads the
	// detail. The module itself triggers two clicks of its own.
	if strings.Count(first, `trigger("click")`) != strings.Count(second, `trigger("click")`)+1 {
		t.Fatal("the row click belongs to the first pass only")
	}
	for _, report := range []string{"probe", "exams", "grades"} {
		if strings.Contains(academicScript(report, false, ""), "timetable_term_not_open") {
			t.Fatalf("%s must not report the term state", report)
		}
	}
}

func TestCallbackUpgrade(t *testing.T) {
	for _, route := range []string{ehall.home, "/new/index.html", "/index.html"} {
		plain := "http://" + ehall.host + route
		if upgradeCallback(plain) != ehall.origin()+route || upgradeCallback(plain+"?to=elsewhere") != "" {
			t.Fatal("unsafe landing upgrade")
		}
	}
	const expected = "http://ehall.seu.edu.cn/login?service=https%3A%2F%2Fehall.seu.edu.cn%2Fgsapp%2Fsys%2Fkbcxappseu%2F%2Adefault%2Findex.do&ticket=sample"
	secure := upgradeCallback(expected)
	if secure != "https"+strings.TrimPrefix(expected, "http") || ehall.allowed(expected, true) || !ehall.allowed(secure, true) {
		t.Fatal("callback not confined to HTTPS")
	}
	for _, bad := range []string{expected + "&ticket=second", expected + "&redirect=offsite", expected + "#extra", strings.Replace(expected, "http://", "http://user@", 1), strings.Replace(expected, ".cn/", ".cn.example/", 1), strings.Replace(expected, "/login", "/other", 1), strings.Replace(expected, "gsapp", "other", 1), ehall.entry()} {
		if upgradeCallback(bad) != "" {
			t.Fatal("accepted invalid callback")
		}
	}
	// The single sign-on also hands the ticket to the service page itself.
	onHome := "http://" + ehall.host + ehall.home + "?ticket=sample"
	if got := upgradeCallback(onHome); got != "https"+strings.TrimPrefix(onHome, "http") || !ehall.allowed(got, true) {
		t.Fatalf("ticket on the service page not upgraded: %s", got)
	}
	for _, bad := range []string{onHome + "&ticket=second", onHome + "&to=elsewhere", "http://" + ehall.host + ehall.home + "?ticket=", "http://" + ehall.host + "/gsapp/other/index.do?ticket=sample", "http://" + ehall.host + "/new/index.html?service=" + ehall.origin() + ehall.home + "&ticket=sample"} {
		if upgradeCallback(bad) != "" {
			t.Fatal("accepted invalid callback: " + bad)
		}
	}
}

func TestTimetableScriptSwitchesTheRequestedTerm(t *testing.T) {
	const term = "2026-2027学年 秋季"
	withTerm := academicScript("timetable", false, term)
	if !strings.Contains(withTerm, `timetableSwitchTerm("2026-2027学年 秋季")`) || !strings.Contains(withTerm, `if(step!=="term_done") return step;`) {
		t.Fatal("the requested term is not switched")
	}
	switchAt, closedAt := strings.Index(withTerm, "const step=timetableSwitchTerm("), strings.Index(withTerm, "if(timetableTermClosed())")
	if switchAt < 0 || closedAt < 0 || switchAt > closedAt {
		t.Fatal("the term must be switched before the open check")
	}
	for _, script := range []string{academicScript("timetable", false, ""), academicScript("timetable", true, ""), academicScript("probe", false, term), academicScript("exams", false, term), academicScript("grades", false, term)} {
		if strings.Contains(script, "const step=timetableSwitchTerm(") {
			t.Fatal("only an explicit timetable term switches the term")
		}
	}
}
