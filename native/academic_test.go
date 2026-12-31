package native

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/xiaoan17/seu-cli/internal/cli"
)

func educationCookie() mygo.Cookie {
	c := sample()
	c.Domain = ehall.host
	c.Path = "/gsapp"
	c.Value = "synthetic-edu-only"
	return c
}

func TestMultiServiceIsolation(t *testing.T) {
	net := testStore(t)
	edu := store{site: ehall, dir: net.dir, keys: &memoryKeys{}}
	login := func(_ context.Context, action string, cookies []mygo.Cookie) webResult {
		if action != "all.login" || len(cookies) != 0 {
			t.Fatal("unexpected session")
		}
		sso := sample()
		sso.Domain = "auth.seu.edu.cn"
		sso.Path = "/"
		return webResult{state("ok"), []mygo.Cookie{sample(), sso, educationCookie()}}
	}
	ctx := context.Background()
	if loginBoth(ctx, net, edu, login)["state"] != "ok" {
		t.Fatal("login")
	}
	for _, s := range []store{net, edu} {
		cookies, err := s.load(time.Now())
		if err != nil || len(cookies) != 1 || cookies[0].Domain != s.site.host {
			t.Fatal("cross-site leakage")
		}
	}
	if bytes.Equal(net.keys.(*memoryKeys).data, edu.keys.(*memoryKeys).data) {
		t.Fatal("shared encryption key")
	}
	original, err := os.ReadFile(filepath.Join(net.dir, network.fileName()))
	if err != nil {
		t.Fatal(err)
	}
	box, err := net.box(false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := box.Open(nil, nil, original, ehall.scope()); err == nil {
		t.Fatal("wrong service accepted")
	}
	if err := edu.erase(); err != nil {
		t.Fatal(err)
	}
	if _, err := net.load(time.Now()); err != nil {
		t.Fatal("logout removed other service")
	}
	failed := func(context.Context, string, []mygo.Cookie) webResult {
		return webResult{state("ok"), []mygo.Cookie{sample()}}
	}
	if loginBoth(ctx, net, edu, failed)["state"] != "session_unverified" {
		t.Fatal("missing second site")
	}
	after, err := os.ReadFile(filepath.Join(net.dir, network.fileName()))
	if err != nil || !bytes.Equal(original, after) {
		t.Fatal("failed login replaced session")
	}
}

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
		if cli.NativeAcademicReport("exams", raw)["state"] == "ok" {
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
}

func TestReusePreservesExpiry(t *testing.T) {
	s := testStore(t)
	unlock, err := s.lock(true)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.save(record{Saved: time.Now().Add(-48 * time.Hour), Cookies: []mygo.Cookie{sample()}}); err != nil {
		t.Fatal(err)
	}
	unlock()
	path := filepath.Join(s.dir, s.site.fileName())
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	web := func(_ context.Context, action string, cookies []mygo.Cookie) webResult {
		if action != "login" || len(cookies) != 1 {
			t.Fatal("saved session skipped")
		}
		return webResult{result{"state": "ok", "reused": true}, cookies}
	}
	if operate(context.Background(), "login", s, web)["reused"] != true {
		t.Fatal("not reused")
	}
	fresh, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(fresh, old) {
		t.Fatal("saved session changed")
	}
}
