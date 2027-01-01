package native

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/xiaoan17/seu-cli/internal/cli"
)

//go:embed controller.js
var controller string

//go:embed common.js
var common string

// A program may only navigate to its own service and the university's SSO.
// Only the card recharge flow can enter the bank's hosted page.
var destinations = map[string][]string{
	"portal":            {"i.seu.edu.cn"},
	"portal_tasks":      {"todo.seu.edu.cn", "infoplus.seu.edu.cn"},
	"balances":          {"i.seu.edu.cn", "vcard-app.seu.edu.cn"},
	"spending":          {"i.seu.edu.cn", "vcard-app.seu.edu.cn"},
	"recharge":          {"vcard-app.seu.edu.cn", "app.xiaoyuan.ccb.com"},
	"repair":            {"jsjb.seu.edu.cn"},
	"repair_history":    {"jsjb.seu.edu.cn"},
	"finance":           {"caiwuchu.seu.edu.cn"},
	"reimburse":         {"caiwuchujf.seu.edu.cn"},
	"sports":            {"dndxyyg.seu.edu.cn"},
	"activities":        {"dekt.seu.edu.cn"},
	"evaluation":        {"i.seu.edu.cn", "pjxt.seu.edu.cn"},
	"library":           {"libic.seu.edu.cn", "libopac.seu.edu.cn"},
	"classrooms":        {"its.seu.edu.cn"},
	"certificate_types": {"ehall.seu.edu.cn"},
	"campus_info":       {"jwc.seu.edu.cn"},
}

func allowedPage(raw string, hosts []string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.User == nil && u.Scheme == "https" && u.Opaque == "" && slices.Contains(hosts, u.Host)
}

// upgradedPage returns the HTTPS twin of a plaintext URL of an allowed host.
// The sites sometimes write a link or a redirect as http, and following it
// would send the request, and the session it carries, in the clear. Only the
// scheme changes: a user, a port or a host outside the program's own
// destinations is refused.
func upgradedPage(raw string, hosts []string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Opaque != "" || u.Port() != "" {
		return ""
	}
	u.Scheme = "https"
	secure := u.String()
	if !allowedPage(secure, hosts) {
		return ""
	}
	return secure
}

func runPages(ctx context.Context, name string, input result, timeout time.Duration) result {
	if len(destinations[name]) == 0 || cli.PageProgram(name) == "" {
		return state("unsupported")
	}
	if name == "balances" && input["account"] == "network" {
		return invoke(ctx, "balance")
	}
	if !desktop() || !mygo.WebViewAvailable() {
		return state("webview_unavailable")
	}
	var dir string
	if name != "campus_info" {
		var unlock func()
		var err error
		dir, unlock, err = lockDevice()
		if err != nil {
			return state(err.Error())
		}
		defer unlock()
		if name == "certificate_types" {
			if blocked := ehall.blocked(dir); blocked != nil {
				return blocked
			}
		}
	}
	interactive := name == "repair" || name == "recharge" && input["command"] == "open" || input["interactive"] == true
	if interactive {
		timeout += 4 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return runDesktop(ctx, interactive, func() result {
		if name == "campus_info" {
			return drive(ctx, name, input, mygo.NewEphemeralSession(), loadPage)
		}
		session := deviceProfile.session()
		var networkReport result
		if name == "balances" && input["account"] == "all" {
			networkReport = network.blocked(dir)
			if networkReport == nil {
				probe, cancel := context.WithTimeout(ctx, 30*time.Second)
				networkReport = pageLoader(loadPage).visit(probe, "balance", session)
				cancel()
			}
		}
		if name == "certificate_types" {
			if r := pageLoader(loadPage).visit(ctx, "ehall.session", session); r["state"] != "ok" {
				return r
			}
		}
		report := drive(ctx, name, input, session, loadPage)
		if networkReport != nil {
			return combineBalances(networkReport, report)
		}
		return report
	})
}

func combineBalances(net, card result) result {
	accounts := result{}
	overall := "ok"
	for key, report := range map[string]result{"network": net, "card": card} {
		m, _ := report["accounts"].(result)
		account, _ := m[key].(result)
		if account == nil {
			account = state("unavailable")
			if report["state"] != "ok" {
				account["state"] = report["state"]
			}
		}
		accounts[key] = account
		if account["state"] == "login_required" {
			overall = "login_required"
		} else if account["state"] != "ok" && overall == "ok" {
			overall = "incomplete"
		}
	}
	return result{"state": overall, "accounts": accounts}
}

func loadPage(w *mygo.Window, _ *mygo.Session, target string) error { return w.Page().LoadURL(target) }

func runDesktop(ctx context.Context, visible bool, fn func() result) result {
	if !visible {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	}
	done := make(chan result, 1)
	mygo.App.WhenReady(func() { go func() { defer mygo.App.Quit(); done <- fn() }() })
	if mygo.App.Run() != nil {
		return state("webview_error")
	}
	// The work sends its report before it quits. Prefer it: a precise state
	// must not be replaced by the deadline it happened to reach.
	select {
	case report := <-done:
		return report
	default:
	}
	if ctx.Err() == context.DeadlineExceeded {
		return state("browser_timeout")
	}
	return state("cancelled")
}

func programSource(name string, input result) string {
	// Parse as JSON instead of interpolating object literals with special keys.
	encoded, _ := json.Marshal(input)
	literal, _ := json.Marshal(string(encoded))
	return strings.NewReplacer("// EMBEDDED_PROGRAM", common+"\n"+cli.PageProgram(name), "/*INPUT*/", "JSON.parse("+string(literal)+")").Replace(controller)
}

// drive keeps the program, user arguments and result queue in an isolated,
// offline window. Remote content cannot push requests to the controller.
func drive(parent context.Context, name string, input result, session *mygo.Session, load pageLoader) result {
	hosts := destinations[name]
	if len(hosts) == 0 {
		return state("unsupported")
	}
	allowed := slices.Clone(hosts)
	if name != "campus_info" && name != "certificate_types" {
		allowed = append(allowed, authHosts...)
	}
	rules, err := mygo.CompileContentRules("seu-flow-"+strings.ReplaceAll(name, "_", "-"), resourceRules(append(slices.Clone(allowed), "res.seu.edu.cn")))
	if err != nil {
		return state("policy_unavailable")
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	offline := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Page: mygo.PageOptions{Untrusted: true, Session: mygo.NewEphemeralSession(), DevTools: mygo.DevToolsDisabled}})
	control := offline.Page()
	control.SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
	control.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if e.URL != "about:blank" && e.URL != "https://offline.invalid/" {
			e.PreventDefault()
		}
	})
	loaded := make(chan struct{}, 1)
	control.OnDidFinishLoad(func() {
		select {
		case loaded <- struct{}{}:
		default:
		}
	})
	control.LoadHTML(`<!doctype html><meta http-equiv="Content-Security-Policy" content="default-src 'none'">`, "https://offline.invalid/")
	select {
	case <-loaded:
	case <-ctx.Done():
		return state("cancelled")
	case <-time.After(8 * time.Second):
		return state("controller_unavailable")
	}
	win := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 1080, Height: 780, Title: "东南大学 · " + name, Page: mygo.PageOptions{Untrusted: true, Session: session, DevTools: mygo.DevToolsDisabled, ContentRules: []*mygo.ContentRules{rules}}})
	page := win.Page()
	closed := make(chan struct{}, 1)
	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			select {
			case closed <- struct{}{}:
			default:
			}
			cancel()
		}
	})
	blocked := make(chan string, 1)
	deny := func(raw string) {
		if os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") == "1" {
			if u, err := url.Parse(raw); err == nil {
				host := "other"
				if strings.HasSuffix(u.Hostname(), ".seu.edu.cn") {
					host = u.Hostname()
				}
				_ = json.NewEncoder(os.Stderr).Encode(result{"stage": "blocked", "host": host, "scheme": u.Scheme})
			}
		}
		reason := "navigation_blocked"
		if allowedPage(raw, authHosts) {
			reason = "login_required"
		}
		select {
		case blocked <- reason:
		default:
		}
		cancel()
	}
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if allowedPage(e.URL, allowed) {
			return
		}
		e.PreventDefault()
		if secure := upgradedPage(e.URL, allowed); secure != "" {
			go func() {
				if ctx.Err() == nil {
					_ = load(win, session, secure)
				}
			}()
			return
		}
		deny(e.URL)
	})
	// Follow only allowlisted popups in this managed view. Never launch a
	// separate system browser, expose a privileged bridge or follow app schemes.
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		target := req.URL
		if !allowedPage(target, allowed) {
			secure := upgradedPage(target, allowed)
			if secure == "" {
				deny(req.URL)
				return nil
			}
			target = secure
		}
		go func() {
			if ctx.Err() == nil {
				_ = load(win, session, target)
			}
		}()
		return nil
	})
	if ok, err := control.EvalContext(ctx, programSource(name, input)); err != nil || ok != true {
		return state("controller_error")
	}
	for ctx.Err() == nil {
		req, err := control.EvalContext(ctx, "globalThis.nextRequest()")
		if err != nil {
			break
		}
		message, _ := req.(map[string]any)
		op, _ := message["op"].(string)
		arg, _ := message["value"].(string)
		var value any
		success := false
		switch op {
		case "goto", "reload":
			if op == "reload" {
				arg = page.URL()
			}
			if secure := upgradedPage(arg, hosts); secure != "" {
				arg = secure
			}
			if !allowedPage(arg, hosts) {
				return state("navigation_blocked")
			}
			ready := make(chan bool, 1)
			finish := func(ok bool) {
				select {
				case ready <- ok:
				default:
				}
			}
			offReady := page.OnDidFinishLoad(func() { finish(true) })
			offFailure := page.OnDidFailLoad(func(e *mygo.LoadError) {
				// A navigation superseded by SSO is not a failed request.
				if e != nil && e.URL == arg && e.Code != -999 {
					finish(false)
				}
			})
			off := func() { offReady(); offFailure() }
			if op == "reload" {
				page.Reload()
			} else if load(win, session, arg) != nil {
				off()
				return state("webview_error")
			}
			select {
			case success = <-ready:
				if !success && ctx.Err() == nil {
					off()
					return state("request_failed")
				}
			case <-ctx.Done():
			case <-time.After(20 * time.Second):
				off()
				return state("browser_timeout")
			}
			off()
		case "eval":
			raw := page.URL()
			if raw != "" && raw != "about:blank" && !allowedPage(raw, allowed) {
				return state("navigation_blocked")
			}
			// No user-supplied form data or business operations on an SSO page.
			origins, _ := json.Marshal(hosts)
			guard := "location.protocol==='https:' && " + string(origins) + ".includes(location.host)"
			if strings.HasPrefix(arg, "(function signOnView(") {
				guard = "true"
			}
			value, err = page.EvalContext(ctx, "("+guard+") ? ("+arg+") : null")
			success = err == nil
		case "signin":
			if input["interactive"] != true {
				return state("login_required")
			}
			win.Show()
			success = waitSignedIn(ctx, page, hosts)
			win.Hide()
			if !success {
				return state("login_required")
			}
		case "result":
			report, ok := message["value"].(map[string]any)
			if !ok || report["state"] == nil {
				return state("structure_mismatch")
			}
			if (name == "repair" && (report["state"] == "prepared" || report["state"] == "form_ready")) || (name == "recharge" && report["state"] == "page_ready") {
				win.Show()
				select {
				case <-closed:
				case <-parent.Done():
					return state("cancelled")
				}
			}
			return report
		default:
			return state("controller_error")
		}
		data, err := json.Marshal(value)
		if err != nil || len(data) > 4<<20 {
			return state("structure_mismatch")
		}
		literal, _ := json.Marshal(string(data))
		status := "false"
		if success {
			status = "true"
		}
		if _, err := control.EvalContext(ctx, "globalThis.respond("+status+",JSON.parse("+string(literal)+")); return true"); err != nil {
			break
		}
	}
	select {
	case why := <-blocked:
		return state(why)
	default:
	}
	if ctx.Err() != nil {
		return state("cancelled")
	}
	return state("controller_error")
}

func waitSignedIn(ctx context.Context, p *mygo.Page, hosts []string) bool {
	tick := time.NewTicker(350 * time.Millisecond)
	defer tick.Stop()
	var previous string
	for {
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
			raw := p.URL()
			if allowedPage(raw, hosts) && !p.IsLoading() {
				ready, err := p.EvalContext(ctx, `(() => {
					const docs = [document, ...Array.from(document.querySelectorAll("iframe"), f => f.contentDocument).filter(Boolean)];
					return document.readyState === "complete" && !docs.some(d =>
						[...d.querySelectorAll('input[type="password"]')].some(n => n.getClientRects().length));
				})()`)
				if err == nil && ready == true {
					if previous == raw {
						return true
					}
					previous = raw
					continue
				}
			}
			previous = ""
		}
	}
}
