package native

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/xiaoan17/seu-cli/internal/cli"
)

var paths = map[string]string{"summary": network.home, "bills": "/Self/bill/monthPay", "topups": "/Self/bill/payMent"}

// pageLoader keeps the offline smoke test entirely in memory. The CLI
// has one fixed loader and exposes no arbitrary URL, script or profile path.
type pageLoader func(*mygo.Window, *mygo.Session, string) error

// Authentication and browser-backed services share this store. Keep its name stable
// across releases, including installations that opted in before v1.
type loginProfile string

const deviceProfile loginProfile = "seu-cli-login-v1"

func (profile loginProfile) session() *mygo.Session {
	if profile == "" {
		return mygo.NewEphemeralSession()
	}
	return mygo.NewSession(string(profile))
}

func (profile loginProfile) runWeb(ctx context.Context, action string, saved []mygo.Cookie) webResult {
	return profile.runApp(ctx, action, saved, loadPage)
}

func (profile loginProfile) runApp(ctx context.Context, action string, saved []mygo.Cookie, load pageLoader) webResult {
	if !desktop() || !mygo.WebViewAvailable() {
		return webResult{body: state("webview_unavailable")}
	}
	timeout := 30 * time.Second
	if !cli.SilentLogin(ctx) && (action == "login" || strings.HasSuffix(action, ".login")) {
		timeout = 4 * time.Minute
	}
	// A cached session or an automatic SSO redirect should not take focus.
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	done := make(chan webResult, 1)
	mygo.App.WhenReady(func() {
		go func() {
			defer mygo.App.Quit()
			done <- load.visit(ctx, action, saved, profile)
		}()
	})
	if mygo.App.Run() != nil {
		return webResult{body: state("webview_error")}
	}
	select {
	case r := <-done:
		return r
	default:
		return webResult{body: state("cancelled")}
	}
}

func (load pageLoader) visit(ctx context.Context, action string, saved []mygo.Cookie, profile loginProfile) webResult {
	if action == "forget" {
		if profile == "" || profile.session().ClearData(mygo.SiteDataAll) != nil {
			return webResult{body: state("profile_clear_failed")}
		}
		return webResult{body: result{"state": "ok", "profile_cleared": true}}
	}
	// A successful probe must not even open the login store. If both sites
	// need authentication, share one session even in temporary mode.
	shared := sync.OnceValue(profile.session)
	if action == "all.login" {
		reused := map[string]bool{}
		var both []mygo.Cookie
		for _, target := range []site{network, ehall} {
			r := load.access(ctx, target, "login", target.eligible(saved, time.Now()), shared)
			if r.body["state"] != "ok" {
				r.body["service"] = target.name
				return r
			}
			reused[target.name] = r.body["reused"] == true
			both = append(both, r.cookies...)
		}
		return webResult{result{"state": "ok", "reused": reused, "services": []string{network.name, ehall.name}}, both}
	}
	target := network
	if strings.HasPrefix(action, "ehall.") {
		target = ehall
		action = strings.TrimPrefix(action, "ehall.")
	}
	return load.access(ctx, target, action, saved, shared)
}

func (load pageLoader) access(ctx context.Context, site site, action string, saved []mygo.Cookie, shared func() *mygo.Session) webResult {
	report := action
	if action == "login" || action == "session" || action == "balance" {
		report = "summary"
		if site == ehall {
			report = "probe"
		}
	}
	path := paths[report]
	if site == ehall {
		path = strings.TrimPrefix(cli.AcademicURL(report), site.origin())
		if report == "probe" {
			path = site.home
		}
	}
	if path == "" {
		return webResult{body: state("unsupported")}
	}
	if action == "login" && len(saved) > 0 {
		// A failed network probe must not silently start another sign-in.
		probeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		probe := load.access(probeCtx, site, "session", saved, nil)
		cancel()
		if probe.body["state"] == "ok" {
			probe.body["reused"] = true
			return probe
		}
		if probe.body["state"] != "login_required" {
			return probe
		}
		saved = nil
	}
	if action == "login" {
		session := shared()
		first := load.readPage(ctx, site, session, true, report, site.entry(), path)
		if first["state"] != "ok" {
			return webResult{body: first}
		}
		// Poll the cookie store independently of DOM readiness.
		deadline := time.Now().Add(5 * time.Second)
		diagnosed := false
		for len(saved) == 0 {
			cookies, err := session.Cookies.List(mygo.CookieFilter{URL: site.origin() + site.home})
			if err != nil {
				return webResult{body: state("cookie_read_failed")}
			}
			now := time.Now()
			saved = site.eligible(cookies, now)
			if !diagnosed && os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") == "1" && (len(cookies) > 0 || now.After(deadline)) {
				_ = json.NewEncoder(os.Stderr).Encode(site.cookieStats(cookies, now))
				diagnosed = true
			}
			if len(saved) > 0 {
				break
			}
			if time.Now().After(deadline) || ctx.Err() != nil {
				return webResult{body: state("session_unverified")}
			}
			time.Sleep(150 * time.Millisecond)
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
	}
	// Verify a login in a second isolated session before committing anything.
	session := mygo.NewEphemeralSession()
	for _, cookie := range saved {
		if session.Cookies.Set(cookie) != nil {
			return webResult{body: state("cookie_restore_failed")}
		}
	}
	data := load.readPage(ctx, site, session, false, report, site.origin()+path, path)
	if data["state"] != "ok" {
		return webResult{body: data}
	}
	switch action {
	case "login", "session":
		return webResult{result{"state": "ok", "service": site.name}, saved}
	case "balance":
		metric, ok := data["balance"].(map[string]any)
		if !ok || (metric["unit"] != "元" && metric["unit"] != "￥") {
			return webResult{body: state("structure_mismatch")}
		}
		return webResult{body: result{"state": "ok", "accounts": result{"network": result{"state": "ok", "amount": metric["value"], "unit": "元", "source": "校园网用户自助服务系统"}}}}
	default:
		if site == network {
			data["report"] = report
		}
		return webResult{body: data}
	}
}

func viewScript(report string) string {
	name, _ := json.Marshal(report)
	return "(() => {\n" + cli.NetworkViewJS + "\nconst spec = networkSpecs[" + string(name) + "];" + `
 if (location.origin !== spec.origin || location.pathname !== spec.path) return "";
 if (document.querySelector('input[type="password"]')) return "login_required";
 const data = spec.kind === "summary" ? summaryView(spec) : tableView(spec);
 if (!data?.ready) return "";
 const reply = shapeNetwork(data, spec);
 return reply.state === "ok" ? JSON.stringify(reply) : "structure_mismatch";
 })()`
}

func (load pageLoader) readPage(ctx context.Context, site site, session *mygo.Session, login bool, report, start, target string) result {
	id := "seu-query-" + site.name
	if login {
		id = "seu-login-" + site.name
	}
	policy, err := mygo.CompileContentRules(id, site.rules(login))
	if err != nil {
		return state("policy_unavailable")
	}
	win := mygo.NewWindow(mygo.WindowOptions{Title: "东南大学 · " + site.title, Width: 1040, Height: 760, Hidden: true, Page: mygo.PageOptions{
		Untrusted: true, Session: session, DevTools: mygo.DevToolsDisabled, ContentRules: []*mygo.ContentRules{policy},
	}})
	p := win.Page()
	p.SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			mygo.App.Quit()
		}
	})
	blocked := make(chan string, 1)
	upgrades := make(chan string, 1)
	upgraded := map[string]bool{}
	p.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if !site.allowed(e.URL, login) {
			e.PreventDefault()
			if login && site == ehall {
				if secure := upgradeCallback(e.URL); secure != "" {
					select {
					case upgrades <- secure:
					default:
					}
					return
				}
			}
			if os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") == "1" {
				if u, err := url.Parse(e.URL); err == nil {
					stage := "other"
					if u.Host == site.host {
						stage = "same_host"
						switch u.Path {
						case "/login", "/index.html", "/new/index.html", site.home:
							stage = u.Path
						}
					}
					_ = json.NewEncoder(os.Stderr).Encode(result{"service": site.name, "stage": "blocked", "route": stage, "scheme": u.Scheme, "ticket_present": u.Query().Has("ticket"), "params": len(u.Query())})
				}
			}
			reason := "navigation_blocked"
			if !login && site.allowed(e.URL, true) {
				reason = "login_required"
			}
			select {
			case blocked <- reason:
			default:
			}
		}
	})
	if !site.allowed(start, login) || load(win, session, start) != nil {
		return state("webview_error")
	}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	script := viewScript(report)
	if site == ehall {
		script = academicScript(report, false)
	}
	opened, redirected := false, false
	last := ""
	lastStage := ""
	stage := func(name string) {
		if name != lastStage && os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") == "1" {
			lastStage = name
			_ = json.NewEncoder(os.Stderr).Encode(result{"service": site.name, "stage": name, "interactive": login && !cli.SilentLogin(ctx)})
		}
	}
	var prompt loginPrompt
	defer func() {
		if prompt.shown {
			win.Hide()
			mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		}
	}()
	stage("opening")
	for {
		select {
		case <-ctx.Done():
			if ctx.Err() == context.Canceled {
				return state("cancelled")
			}
			return state("browser_timeout")
		case secure := <-upgrades:
			u, err := url.Parse(secure)
			if err != nil || upgraded[u.Path] || !site.allowed(secure, login) || load(win, session, secure) != nil {
				return state("navigation_blocked")
			}
			upgraded[u.Path] = true
		case reason := <-blocked:
			return state(reason)
		case <-tick.C:
			current := p.URL()
			if current == "" || current == "about:blank" {
				continue
			}
			if !site.allowed(current, login) {
				return state("navigation_blocked")
			}
			u, _ := url.Parse(current)
			if login && !prompt.shown {
				// Give redirects time to finish, including same-origin login forms.
				challenge := u.Host != site.host || (site == network && (u.Path == "/Self/login" || u.Path == "/Self/")) || (site == ehall && u.Path == "/login")
				if !challenge && u.Path == target {
					challenge = last == "login_required"
				}
				if prompt.ready(time.Now(), current, challenge && !p.IsLoading()) {
					if cli.SilentLogin(ctx) {
						return state("login_required")
					}
					prompt.shown = true
					mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
					win.Show()
				}
			}
			switch {
			case u.Host != site.host:
				stage("authentication")
			case u.Path == target:
				stage("application")
			default:
				stage("intermediate")
			}
			if site == network && !login && u.Host == site.host && (u.Path == "/Self/login" || u.Path == "/Self/") {
				return state("login_required")
			}
			if site == ehall && login && !redirected && u.Host == site.host && (u.Path == "/new/index.html" || u.Path == "/index.html") {
				redirected = true
				if load(win, session, site.origin()+target) != nil {
					return state("webview_error")
				}
				continue
			}
			if u.Host != site.host || u.Path != target {
				last = ""
				continue
			}
			raw, err := p.EvalContext(ctx, script)
			text, ok := raw.(string)
			if err != nil || !ok || text == "" {
				last = ""
				continue
			}
			if site == ehall && report == "timetable" && text == "opened" && !opened {
				opened = true
				script = academicScript(report, true)
				last = ""
				continue
			}
			if text == "login_required" && login {
				last = text
				continue
			}

			if len(text) > 1<<20 {
				return state("structure_mismatch")
			}
			if text != last {
				last = text
				continue
			}
			if text == "login_required" || text == "structure_mismatch" || text == "application_unavailable" {
				return state(text)
			}
			if site == ehall {
				if report == "probe" && text == "verified" {
					return state("ok")
				}
				return cli.NativeAcademicReport(report, text)
			}
			var data result
			if json.Unmarshal([]byte(text), &data) != nil || data["state"] != "ok" {
				return state("structure_mismatch")
			}
			return data
		}
	}
}

// A redirect, a new load or a return to the service restarts the grace period.
// No URL or ticket is written to the diagnostic output.
type loginPrompt struct {
	location string
	since    time.Time
	shown    bool
}

func (p *loginPrompt) ready(now time.Time, location string, waiting bool) bool {
	if p.shown || !waiting {
		p.location = ""
		return false
	}
	if p.location != location {
		p.location, p.since = location, now
		return false
	}
	return now.Sub(p.since) >= 3*time.Second
}
