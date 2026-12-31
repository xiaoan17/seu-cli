package native

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/xiaoan17/seu-cli/internal/cli"
)

// Opt in with SEU_TEST_WEBVIEW=1. App.Run must execute on the main thread.
// No network requests, real credentials, user keychain or visible windows.
func TestMain(m *testing.M) {
	if id := os.Getenv("SEU_TEST_PROFILE_ID"); id != "" {
		os.Exit(testProfileStep(id, os.Getenv("SEU_TEST_PROFILE_STEP")))
	}
	if os.Getenv("SEU_TEST_WEBVIEW") != "1" {
		os.Exit(m.Run())
	}
	action := os.Getenv("SEU_TEST_ACTION")
	if action == "" {
		exe, err := os.Executable()
		if err != nil {
			panic(err)
		}
		name := fmt.Sprintf("seu-cli-test-%d", time.Now().UnixNano())
		failed := false
		actions := []string{"silent-challenge", "login", "temporary", "session", "balance", "summary", "topups", "bills", "reuse", "reuse-both", "reuse-network", "all.login", "temporary-both", "ehall.login", "ehall.session", "ehall.exams", "ehall.grades", "ehall.timetable"}
		if os.Getenv("SEU_TEST_FLOWS_ONLY") == "1" {
			actions = nil
		}
		for program := range destinations {
			actions = append(actions, "flow."+program)
		}
		actions = append(actions, "flow.finance-token", "flow.sports-token", "flow.library-empty", "flow.certificate_types-menu", "flow.spending-empty", "flow.recharge-status")
		for _, action := range actions {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			cmd := exec.CommandContext(ctx, exe)
			cmd.Env = append(os.Environ(), "SEU_TEST_ACTION="+action, "SEU_TEST_WEBVIEW_PROFILE="+name)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				fmt.Fprintln(os.Stderr, "failed", action, err)
				failed = true
			}
			cancel()
		}
		clear := exec.Command(exe)
		clear.Env = append(os.Environ(), "SEU_TEST_PROFILE_ID="+name, "SEU_TEST_PROFILE_STEP=clear")
		if clear.Run() != nil || failed {
			os.Exit(1)
		}
		return
	}
	name := os.Getenv("SEU_TEST_WEBVIEW_PROFILE")
	if !strings.HasPrefix(name, "seu-cli-test-") {
		os.Exit(2)
	}
	if key, ok := strings.CutPrefix(action, "flow."); ok {
		os.Exit(testFlow(key))
	}
	var profile loginProfile
	if action == "login" || strings.HasSuffix(action, ".login") || strings.HasPrefix(action, "reuse") {
		profile = loginProfile(name)
	}
	// Include WebView2's first-run profile setup in the same 30s budget
	// as a production silent login. The parent still bounds each process.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if action == "silent-challenge" {
		var observed bool
		fn := func(ctx context.Context, _ string) result {
			if !cli.SilentLogin(ctx) {
				return state("unexpected_prompt_policy")
			}
			return loginProfile(name).runApp(ctx, "login", nil, func(w *mygo.Window, _ *mygo.Session, _ string) error {
				if w.IsVisible() {
					return fmt.Errorf("visible window")
				}
				observed = true
				w.Page().LoadHTML(`<input type="password">`, network.origin()+"/Self/login")
				return nil
			}).body
		}
		var out, errs bytes.Buffer
		code := cli.RunStandalone(ctx, version, fn, []string{"login", "--silent"}, &out, &errs)
		if code != 1 || !observed || !strings.Contains(out.String(), "login_required") {
			fmt.Fprintf(os.Stderr, "silent challenge: exit=%d hidden page loaded=%t deadline=%v\n", code, observed, ctx.Err())
			os.Exit(1)
		}
		fmt.Println("verified", action)
		return
	}
	const fixture = `<!doctype html><meta charset="utf-8">
 <dl><dt>2.50<small class="unit">GB</small></dt><dd>已用流量</dd></dl>
 <dl><dt>6.80<small class="unit">元</small></dt><dd>账户余额</dd></dl>
 <table><tr><td><label>计费方式：</label></td><td><span>测试套餐</span></td></tr></table>`
	origin, home := network.origin(), network.home
	rounds := 0
	var interactive *mygo.Session
	load := func(w *mygo.Window, s *mygo.Session, target string) error {
		rounds++
		if w.IsVisible() {
			return fmt.Errorf("unexpected visible window")
		}
		if (action == "reuse" || action == "reuse-both" || action == "reuse-network") && target == network.entry() {
			return fmt.Errorf("unexpected network login")
		}
		if action == "reuse-both" && target == ehall.entry() {
			return fmt.Errorf("unexpected eHall login")
		}
		if target == network.entry() || target == ehall.entry() {
			if s.IsEphemeral() != (profile == "") || (profile != "" && s != profile.session()) || (interactive != nil && s != interactive) {
				return fmt.Errorf("unexpected login profile")
			}
			interactive = s
		} else if !s.IsEphemeral() || s == interactive {
			return fmt.Errorf("query or verification used the login profile")
		}
		if strings.HasPrefix(target, ehall.origin()+"/") {
			if target == ehall.entry() {
				if err := s.Cookies.Set(educationCookie()); err != nil {
					return err
				}
				target = ehall.origin() + ehall.home
			} else {
				got, err := s.Cookies.List(mygo.CookieFilter{})
				if err != nil || len(got) != 1 || got[0].Value != educationCookie().Value {
					return fmt.Errorf("wrong eHall session")
				}
			}
			w.Page().LoadHTML(educationFixture(action), target)
			return nil
		}
		if target == origin+"/Self/" {
			if err := s.Cookies.Set(sample()); err != nil {
				return err
			}
		} else {
			got, err := s.Cookies.List(mygo.CookieFilter{URL: target})
			if err != nil || len(got) != 1 || got[0].Value != sample().Value {
				return fmt.Errorf("cookie not restored")
			}
		}
		switch target {
		case origin + paths["topups"]:
			w.Page().LoadHTML(`<input id="dtp-1" value="12"><table id="payMent"><thead><tr><th>Payment Time</th><th>Amount</th><th>Payment Type</th><th>Receiving Terminal</th><th>Remarks</th></tr></thead><tbody><tr><td>12:00</td><td>5</td><td>test</td><td>private-terminal</td><td>private-note</td></tr></tbody></table>`+pagination, target)
		case origin + paths["bills"]:
			w.Page().LoadHTML(`<select id="year"><option>2026</option></select><table id="monthPay"><thead><tr><th>Bill Start Time</th><th>Bill Ending Time</th><th>Package</th><th>Monthly Fee(RMB)</th><th>Duration/Flow Billing(RMB)</th><th>Usage Duration(Min)</th><th>Usage Flow(MB)</th><th>Create Time</th></tr></thead><tbody><tr><td>1</td><td>2</td><td>test</td><td>4</td><td>5</td><td>6</td><td>7</td><td>8</td></tr></tbody></table>`+pagination, target)
		default:
			w.Page().LoadHTML(fixture, origin+home)
		}
		return nil
	}
	saved := []mygo.Cookie{sample()}
	want := 1
	if strings.HasPrefix(action, "ehall.") {
		saved = []mygo.Cookie{educationCookie()}
	}
	run := action
	switch action {
	case "login", "temporary":
		run, saved, want = "login", nil, 2
	case "ehall.login":
		saved, want = nil, 2
	case "all.login", "temporary-both":
		run, saved, want = "all.login", nil, 4
	case "reuse":
		run = "login"
	case "reuse-both":
		run = "all.login"
		saved = append(saved, educationCookie())
		want = 2
	case "reuse-network":
		run = "all.login"
		want = 3
	}
	r := profile.runApp(ctx, run, saved, load)
	raw, _ := json.Marshal(r.body)
	expected := map[string]string{"login": "selfservice", "session": "selfservice", "balance": "6.80", "summary": "2.50", "bills": "2026", "topups": "payment_type", "reuse": "\"reused\":true", "reuse-both": "\"ehall\":true", "reuse-network": "\"selfservice\":true", "all.login": "ehall", "ehall.session": "ehall", "ehall.grades": "degree_courses", "ehall.timetable": "course_table_headers", "ehall.exams": "current_term"}
	expected["temporary"], expected["temporary-both"], expected["ehall.login"] = "selfservice", "ehall", "ehall"
	if r.body["state"] != "ok" || rounds != want || ((run == "login" || run == "ehall.login") && len(r.cookies) != 1) || (run == "all.login" && len(r.cookies) != 2) || bytes.Contains(raw, []byte(educationCookie().Value)) || !bytes.Contains(raw, []byte(expected[action])) || bytes.Contains(raw, []byte("private-")) || bytes.Contains(raw, []byte(sample().Value)) {
		fmt.Fprintln(os.Stderr, "webview smoke:", action, r.body["state"], "pages:", rounds)
		os.Exit(1)
	}
	fmt.Println("verified", action)
}

const pagination = `<div class="fixed-table-pagination"><span class="pagination-info">Showing 1 to 1 of 1 records</span><span class="page-number active">1</span></div>`
