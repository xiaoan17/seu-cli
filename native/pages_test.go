package native

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/xiaoan17/seu-cli/internal/cli"
)

func TestNativeSurface(t *testing.T) {
	var out, errs bytes.Buffer
	if Run(context.Background(), []string{"schema"}, &out, &errs) != 0 {
		t.Fatal(errs.String())
	}
	var schema struct {
		Commands []struct {
			Command        []string
			Authentication string
		}
	}
	// The manifest is the single source of truth. A literal here went stale
	// when wiki was added, and scripts/check-native.mjs drifted with it, which
	// only showed up in the release workflow after the tag was pushed.
	if json.Unmarshal(out.Bytes(), &schema) != nil {
		t.Fatal(errs.String())
	}
	want := len(strings.Split(strings.TrimSpace(commandManifest), "\n"))
	if len(schema.Commands) != want {
		t.Fatalf("schema lists %d commands, manifest lists %d", len(schema.Commands), want)
	}
	var got []string
	for _, cmd := range schema.Commands {
		got = append(got, strings.Join(cmd.Command, " "))
		out.Reset()
		if Run(context.Background(), append([]string{"schema"}, cmd.Command...), &out, &errs) != 0 {
			t.Fatal(cmd.Command)
		}
		for _, marker := range []string{"--space", "--resume", "ego-browser", "Ego Lite", "--auto\""} {
			if strings.Contains(out.String(), marker) {
				t.Errorf("legacy parameter in %v", cmd.Command)
			}
		}
	}
	for _, name := range strings.Split(strings.TrimSpace(commandManifest), "\n") {
		if !slices.Contains(got, name) {
			t.Errorf("missing %s", name)
		}
	}
}

// The skill ships with the npm package and is what an agent reads. A command
// group missing from its route table is invisible to every agent that relies
// on it, so the table is checked against the same manifest. Sub-commands are
// not required: the table writes groups in short form (network ... service /
// config) and tells the reader to ask `seu-cli schema` for the rest.
func TestSkillDocumentsEveryCommand(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "skill", "seu-cli", "references", "commands.md"))
	if err != nil {
		t.Fatal(err)
	}
	routes := routeTable(t, string(source))
	groups := map[string]bool{}
	for _, name := range strings.Split(strings.TrimSpace(commandManifest), "\n") {
		groups[strings.Fields(name)[0]] = true
	}
	for group := range groups {
		// `schema` documents itself.
		if group == "schema" {
			continue
		}
		if !strings.Contains(routes, "`"+group+" ") && !strings.Contains(routes, "`"+group+"`") &&
			!strings.Contains(routes, "`"+group+" [") {
			t.Errorf("skill route table has no entry for the %q command group", group)
		}
	}
}

// routeTable returns the 路由全表 section only. A group named anywhere else in
// the file, in 常用参数 for instance, is not a route and must not satisfy this.
func routeTable(t *testing.T, source string) string {
	t.Helper()
	_, rest, found := strings.Cut(source, "## 路由全表")
	if !found {
		t.Fatal("commands.md has no 路由全表 section")
	}
	table, _, found := strings.Cut(rest, "\n## ")
	if !found {
		t.Fatal("路由全表 is the last section; its end cannot be found")
	}
	return table
}

func TestPageRules(t *testing.T) {
	for name, hosts := range destinations {
		if cli.PageProgram(name) == "" {
			t.Fatal(name)
		}
		for _, bad := range []string{"https://" + hosts[0] + "@example.org/", "http://" + hosts[0] + "/", "https://" + hosts[0] + ".example/", "https://" + hosts[0] + ":8080/", "file:///tmp/index.html", "https://evil.example/"} {
			if allowedPage(bad, hosts) {
				t.Fatal(name, bad)
			}
		}
		if name != "recharge" && allowedPage("https://app.xiaoyuan.ccb.com/", hosts) {
			t.Fatal(name)
		}
		program := programSource(name, result{"keyword": "\n\"/*INPUT*/'; throw new Error(123); //"})
		for _, s := range []string{"taskSpace", "lookupTask(", "task.handOff", "task.adopt(", "ego-browser", "--resume"} {
			if strings.Contains(program, s) {
				t.Fatal(name, s)
			}
		}
		cmd := exec.Command("node", "--check")
		cmd.Stdin = strings.NewReader(program)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%s: %s", name, out)
		}
	}
}

func TestCombinedBalance(t *testing.T) {
	one := func(key string) result { return result{"state": "ok", "accounts": result{key: state("ok")}} }
	for _, tc := range []struct {
		net, card result
		want      string
	}{
		{one("network"), one("card"), "ok"}, {one("network"), state("login_required"), "login_required"},
		{state("credential_store_unavailable"), one("card"), "incomplete"},
	} {
		r := combineBalances(tc.net, tc.card)
		if r["state"] != tc.want || len(r["accounts"].(result)) != 2 {
			t.Fatal(r)
		}
	}
}

func testFlow(scenario string) int {
	name, variant, _ := strings.Cut(scenario, "-")
	// A flow needs about seven seconds on a developer machine and can take
	// several times that on a loaded CI runner, where a WebView cold start
	// alone is slow. Keep this below the parent's budget in smoke_test.go.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	input := result{"url": "https://" + destinations[name][0] + "/"}
	expected := "login_required"
	switch name {
	case "library":
		input["url"] = "https://libopac.seu.edu.cn/opac/search_adv.php"
	case "spending":
		input["card_origin"] = "https://vcard-app.seu.edu.cn"
	case "recharge":
		input["command"] = "status"
	case "repair", "repair_history":
		input["url"] = "https://jsjb.seu.edu.cn/h5/"
	case "finance":
		input["command"] = "bills"
		if scenario == "finance-token" {
			input["command"] = "invoices"
			expected = "no_invoices"
		}
	case "sports":
		if scenario == "sports-token" {
			input["scope"] = "resources"
			expected = "ok"
		}
	case "reimburse":
		input["command"] = "projects"
	case "portal_tasks":
		input["view"] = "applications"
	}
	load := func(w *mygo.Window, _ *mygo.Session, target string) error {
		html := `<input type="password">`
		switch name {
		case "campus_info":
			expected = "ok"
			html = `<title>2026-2027学年校历</title><a title="校历" href="/_upload/demo.pdf">下载</a>`
		case "classrooms":
			expected = "ok"
			html = `<script>window.fetch=async()=>({status:200,text:async()=>JSON.stringify({success:true,data:[{label:"校区",value:"a",children:[]}]})})</script>`
		case "balances", "spending":
			if name == "spending" && variant == "" {
				target = "https://auth.seu.edu.cn/login"
				break
			}
			expected = "ok"
			html = `<div class="favoriteapp-center"><button class="we-tooltip item" onclick="window.open('https://vcard-app.seu.edu.cn/campus-card-pc/campusCard')">校园卡</button></div>`
			if strings.HasPrefix(target, "https://vcard-app.") {
				html = `<p>账户余额：￥12.34</p>`
				if name == "spending" {
					html += `<button onclick="billing()">账单</button><script>
					function billing() {
					  history.pushState({}, "", "/campus-card-pc/billing");
					  performance.getEntriesByType = () => [{name:location.origin+"/fixture",initiatorType:"fetch",responseStatus:200}];
					  document.body.innerHTML = '<div class="el-table"><div class="el-table__empty-text">暂无账单</div></div><span class="el-pagination__total">共 0 条</span>';
					}
					</script>`
				}
			}
		case "library":
			if variant == "empty" {
				expected = "empty"
				html = `<button id="step">我的图书馆</button><script>
				const node = document.getElementById("step");
				node.onclick = () => {
				  if (node.textContent === "我的图书馆") {
				    history.pushState({}, "", "/reader/redr_info.php");
				    node.textContent = "当前借阅";
				  } else {
				    history.pushState({}, "", "/reader/book_lst.php");
				    document.body.innerHTML = '<div id="mainbox"><strong class="iconerr">您的该项记录为空！</strong></div>';
				  }
				};
				</script>`
			} else {
				target = "https://auth.seu.edu.cn/login"
			}
		case "recharge":
			if variant == "status" {
				expected = "ok"
				html = `<button onclick="window.open('https://app.xiaoyuan.ccb.com/#/cardrecharge')">充值</button>`
				if strings.HasPrefix(target, "https://app.xiaoyuan.ccb.com/") {
					html = `<p>校园卡余额：￥12.34</p><p>单笔交易限额 100 元</p>
					<div class="item-border on">微信支付</div><input placeholder="请输入金额">`
				}
			} else {
				target = "https://auth.seu.edu.cn/login"
			}
		case "portal_tasks":
			expected = "ok"
			html = `<div class="pc-tab-item pc-tab-act">我的申请</div><div class="common-empty">暂无数据</div>
    <script>performance.getEntriesByType=()=>[{initiatorType:'fetch',responseStatus:200,startTime:1,responseEnd:2,name:location.origin+'/api/v1/flow/flowTaskInfo/flowTaskInfos/my/apply/page?pageNum=1'}]</script>`
		case "sports":
			if scenario == "sports-token" {
				html = `<meta http-equiv="Content-Security-Policy" content="connect-src 'none'">
				<script>
				localStorage.setItem("oidc.user:test", JSON.stringify({access_token:["fixture","token"].join("-"),profile:{account:"private-fixture"}}));
				window.fetch = async (path, opts) => {
				  if (path !== "/bus/graphql/apps_yy_sys" || opts.headers.Authorization !== "Bearer fixture-token"
				    || opts.redirect !== "error" || JSON.parse(opts.body).operationName !== "findResourcesAllByAccount") throw Error();
				  return {status:200, text:async () => JSON.stringify({data:{findResourcesAllByAccount:[{id:"1",resources_name:"测试场馆"}]}})};
				};
				</script>`
			} else {
				target = "https://auth.seu.edu.cn/login"
			}
		case "finance":
			if scenario == "finance-token" {
				html = `<meta http-equiv="Content-Security-Policy" content="connect-src 'none'">
				<script>
				localStorage.setItem("user-store", JSON.stringify({token:"fixture-token"}));
				window.fetch = async (path, opts) => {
				  if (opts.headers.Authorization !== "Bearer fixture-token" || opts.redirect !== "error") throw Error();
				  const data = {
				    "/payment/query/getUser": {code:200, data:{name:"private-fixture"}},
				    "/payment/query/ticket": {code:200, rows:[], count:0, total:0}
				  }[path];
				  return {status:200, text:async () => JSON.stringify(data)};
				};
				</script>`
			} else {
				target = "https://auth.seu.edu.cn/login"
			}
		case "certificate_types":
			if variant == "menu" {
				expected = "ok"
				html = `<h2>证明打印申请</h2><button id="dysq" onclick="document.querySelector('section').hidden=false">申请证明</button>
				<section hidden><h2>选择证明类型</h2><div class="bh-form-group"><label>证明类型：</label>
				<button class="super-type" role="combobox" aria-owns="options" onclick="this.setAttribute('aria-expanded','true')">展开</button></div>
				<div id="options"><div role="listbox"><div role="option">测试证明</div></div></div></section>`
			}
		default:
			target = "https://auth.seu.edu.cn/login"
		}
		// WebView2 matches LoadHTML against the document request, which
		// omits the fragment. Restore the SPA route inside the offline page.
		if base, fragment, ok := strings.Cut(target, "#"); ok {
			route, _ := json.Marshal("#" + fragment)
			html = `<script>history.replaceState(null,"",` + string(route) + `)</script>` + html
			target = base
		}
		w.Page().LoadHTML(`<!doctype html><meta charset="utf-8">`+html, target)
		return nil
	}
	report := runDesktop(ctx, false, func() result { return drive(ctx, name, input, mygo.NewEphemeralSession(), load) })
	raw, _ := json.Marshal(report)
	if bytes.Contains(raw, []byte("fixture-token")) || bytes.Contains(raw, []byte("private-fixture")) {
		fmt.Fprintln(os.Stderr, "sensitive fixture value in response")
		return 1
	}
	if report["state"] != expected {
		fmt.Fprintln(os.Stderr, "flow", name, "got", report["state"], "want", expected)
		return 1
	}
	fmt.Println("verified flow", scenario, expected)
	return 0
}

const commandManifest = `schema
doctor
login
session
logout
services
catalog
portal apps
portal tasks
portal application
academic certificate-types
academic degree-progress
academic blind-review
academic lectures
academic exams
academic timetable
library loans
library rooms
spending
balance
recharge status
recharge open
recharge alert
network login
network logout
network status
network doctor
network service start
network service stop
network service status
network config auto-login
network summary
network bills
network topups
repair schema
repair draft
repair prepare
repair open
repair history
repair detail
campus calendar
campus shuttle
finance bills
finance invoices
finance reimbursements
finance remuneration
finance projects
grades
classrooms
sports
activities
evaluation
notices sources
notices fetch
notices sync
notices list
notices digest
wiki latest
wiki search
wiki hot
wiki story`

func TestDelayedSignIn(t *testing.T) {
	script := `const assert = require("node:assert/strict");
const input = {interactive:false};
let count = 0, current = {login:false};
const page = {evaluate: async () => current};
const call = async op => {assert.equal(op, "signin"); count++; current = {login:false};};
` + common + `
(async () => {
  assert.equal(await atLogin(page), false);
  current = {login:true};
  assert.equal(await atLogin(page), true);
  input.interactive = true;
  current = {login:true, gateway:true};
  assert.equal(await atLogin(page), true);
  assert.equal(count, 0);
  current = {login:true};
  assert.equal(await atLogin(page), false);
  current = {login:true};
  assert.equal(await atLogin(page), true);
  assert.equal(count, 1);
})().catch(() => process.exit(1));`
	cmd := exec.Command("node")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sign-in after navigation: %v %s", err, out)
	}
}

func TestUpgradedPage(t *testing.T) {
	hosts := []string{"i.seu.edu.cn", "vcard-app.seu.edu.cn"}
	if got := upgradedPage("http://vcard-app.seu.edu.cn/campus-card-pc/campusCard?x=1#top", hosts); got != "https://vcard-app.seu.edu.cn/campus-card-pc/campusCard?x=1#top" {
		t.Fatalf("plaintext link not followed over TLS: %s", got)
	}
	for _, bad := range []string{
		"https://vcard-app.seu.edu.cn/",
		"http://user@vcard-app.seu.edu.cn/",
		"http://vcard-app.seu.edu.cn:8080/",
		"http://evil.example.com/",
		"http://vcard-app.seu.edu.cn.evil.com/",
		"http://auth.seu.edu.cn/login",
		"javascript:alert(1)",
		"",
	} {
		if upgradedPage(bad, hosts) != "" {
			t.Fatalf("accepted %q", bad)
		}
	}
}
