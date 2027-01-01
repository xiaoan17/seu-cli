package native

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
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

func (profile loginProfile) runApp(ctx context.Context, action string, load pageLoader) result {
	if !desktop() || !mygo.WebViewAvailable() {
		return state("webview_unavailable")
	}
	timeout := 30 * time.Second
	if cli.RequestedTerm(ctx) != "" {
		// Switching the term and reloading the grid takes longer than a plain
		// read of the entry page.
		timeout = 90 * time.Second
	}
	if !cli.SilentLogin(ctx) && (action == "login" || strings.HasSuffix(action, ".login")) {
		timeout = 4 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return runDesktop(ctx, false, func() result { return load.visit(ctx, action, profile.session()) })
}

func (load pageLoader) visit(ctx context.Context, action string, session *mygo.Session) result {
	if action == "forget" {
		if session.IsEphemeral() || session.ClearData(mygo.SiteDataAll) != nil {
			return state("profile_clear_failed")
		}
		return result{"state": "ok", "profile_cleared": true}
	}
	if action == "all.login" {
		reused := map[string]bool{}
		for _, target := range []site{network, ehall} {
			r := load.access(ctx, target, "login", session)
			if r["state"] != "ok" {
				r["service"] = target.name
				return r
			}
			reused[target.name] = r["reused"] == true
		}
		return result{"state": "ok", "reused": reused, "services": []string{network.name, ehall.name}}
	}
	target := network
	if strings.HasPrefix(action, "ehall.") {
		target = ehall
		action = strings.TrimPrefix(action, "ehall.")
	}
	if action == "logout" {
		return target.logout(session.Cookies)
	}
	return load.access(ctx, target, action, session)
}

type cookieRemover interface {
	List(mygo.CookieFilter) ([]mygo.Cookie, error)
	Delete(mygo.Cookie) error
}

// MyGO's Domain filter includes subdomains. Delete only the service's
// exact domain and never export cookies or touch the shared SSO domain.
func (s site) logout(jar cookieRemover) result {
	list, err := jar.List(mygo.CookieFilter{Domain: s.host})
	if err != nil {
		return state("profile_clear_failed")
	}
	for _, c := range list {
		if strings.TrimPrefix(c.Domain, ".") == s.host && jar.Delete(mygo.Cookie{Name: c.Name, Domain: c.Domain, Path: c.Path}) != nil {
			return state("profile_clear_failed")
		}
	}
	return result{"state": "ok", "service": s.name, "profile_cleared": false}
}

func (load pageLoader) access(ctx context.Context, site site, action string, session *mygo.Session) result {
	defer diagnoseStore(session.Cookies, "access_end")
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
		return state("unsupported")
	}
	// Check the requested application first. Only a confirmed sign-in
	// challenge warrants an SSO attempt. Never turn a timeout into login.
	query := func() result {
		probe, cancel := context.WithTimeout(ctx, 30*time.Second)
		if cli.RequestedTerm(ctx) != "" {
			probe, cancel = context.WithTimeout(ctx, 60*time.Second)
		}
		defer cancel()
		return load.readPage(probe, site, session, false, false, report, site.origin()+path, path)
	}
	data := query()
	reused := data["state"] == "ok"
	if data["state"] == "login_required" && ctx.Err() == nil {
		interactive := action == "login" && !cli.SilentLogin(ctx)
		verify := "summary"
		if site == ehall {
			verify = "probe"
		}
		signed := load.readPage(ctx, site, session, true, interactive, verify, site.entry(), site.home)
		if signed["state"] != "ok" {
			return signed
		}
		if report == verify {
			data = signed
		} else {
			data = query()
		}
	}
	if data["state"] != "ok" {
		return data
	}
	// The sites hand out session cookies, which the store drops when this
	// process quits. Keep them in the CLI's own WebView store so that the
	// next process reuses the sign-in. A temporary window keeps nothing.
	promoted := 0
	var promotionErr error
	if !session.IsEphemeral() {
		promoted, promotionErr = promoteSessionCookies(ctx, session.Cookies)
	}
	var out result
	switch action {
	case "login":
		out = result{"state": "ok", "service": site.name, "reused": reused}
	case "session":
		out = result{"state": "ok", "service": site.name}
	case "balance":
		metric, ok := data["balance"].(map[string]any)
		if !ok || (metric["unit"] != "元" && metric["unit"] != "￥") {
			return state("structure_mismatch")
		}
		out = result{"state": "ok", "accounts": result{"network": result{"state": "ok", "amount": metric["value"], "unit": "元", "source": "校园网用户自助服务系统"}}}
	default:
		if site == network {
			data["report"] = report
		}
		out = data
	}
	if promotionErr != nil {
		// The sign-in worked, but a later process will have to authenticate
		// again. Say so instead of reporting a plain success.
		out["reuse"] = false
		out["promotion"] = "failed"
		return out
	}
	if promoted > 0 {
		out["promotion"] = "kept"
		out["promoted_cookies"] = promoted
	}
	return out
}

func networkSignInPath(path string) bool {
	return path == "/Self/login" || path == "/Self/" || path == "/Self/sso_login"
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

func (load pageLoader) readPage(ctx context.Context, site site, session *mygo.Session, login, interactive bool, report, start, target string) result {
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
		script = academicScript(report, false, cli.RequestedTerm(ctx))
	}
	opened, redirected := false, false
	last := ""
	lastScript := ""
	unverified := ""
	unverifiedSince := time.Time{}
	termSince := time.Time{}
	lastStage := ""
	stage := func(name string) {
		if name != lastStage && os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") == "1" {
			lastStage = name
			_ = json.NewEncoder(os.Stderr).Encode(result{"service": site.name, "stage": name, "interactive": interactive})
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
			diagnosePage(p, site, report)
			if unverified != "" {
				return state(unverified)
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
				challenge := u.Host != site.host || (site == network && networkSignInPath(u.Path)) || (site == ehall && u.Path == "/login")
				if !challenge && u.Path == target {
					challenge = last == "login_required"
				}
				if prompt.ready(time.Now(), current, challenge && !p.IsLoading()) {
					if !interactive {
						return state("login_required")
					}
					prompt.shown = true
					mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
					win.Show()
					win.Focus()
					stage("waiting_for_user")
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
			if site == network && !login && u.Host == site.host && networkSignInPath(u.Path) {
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
			diagnoseScript(site, report, err, ok, text, &lastScript)
			if err != nil || !ok || text == "" {
				last = ""
				unverified, unverifiedSince = "", time.Time{}
				continue
			}
			if site == ehall && report == "timetable" && text == "opened" && !opened {
				opened = true
				script = academicScript(report, true, cli.RequestedTerm(ctx))
				last = ""
				continue
			}
			if text == "login_required" && login {
				last = text
				continue
			}
			if reason, found := strings.CutPrefix(text, "unverified:"); found {
				// The page is there but does not show what the reader needs.
				// Give it time to finish rendering, then report the reason
				// instead of waiting for the whole deadline.
				if reason != unverified {
					unverified, unverifiedSince = reason, time.Now()
				}
				last = ""
				if time.Since(unverifiedSince) >= 12*time.Second {
					diagnosePage(p, site, report)
					return state(unverified)
				}
				continue
			}
			unverified, unverifiedSince = "", time.Time{}

			if text == "term_loading" || text == "term_opening" || text == "term_switching" {
				// The application's own term dialog is being driven; wait for it.
				if termSince.IsZero() {
					termSince = time.Now()
				}
				if time.Since(termSince) > 25*time.Second {
					return state("term_switch_timeout")
				}
				last = ""
				continue
			}
			if len(text) > 1<<20 {
				return state("structure_mismatch")
			}
			if text != last {
				last = text
				continue
			}
			if text == "login_required" || text == "structure_mismatch" || text == "application_unavailable" || text == "timetable_term_not_open" || text == "term_not_found" || text == "term_unavailable" {
				diagnosePage(p, site, report)
				return state(text)
			}
			if site == ehall {
				if report == "probe" && text == "verified" {
					return state("ok")
				}
				diagnoseReply(site, report, text)
				return cli.NativeAcademicReport(report, text, cli.RequestedTerm(ctx))
			}
			var data result
			if json.Unmarshal([]byte(text), &data) != nil || data["state"] != "ok" {
				return state("structure_mismatch")
			}
			return data
		}
	}
}

// diagnoseReply reports the shape of a reader's reply, never a course, a
// name or any other record, when SEU_CLI_SESSION_DIAGNOSTICS=2.
func diagnoseReply(site site, report, text string) {
	if os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") != "2" {
		return
	}
	var reply map[string]any
	if json.Unmarshal([]byte(text), &reply) != nil {
		return
	}
	summary := result{"service": site.name, "report": report, "stage": "reply", "keys": len(reply)}
	for _, key := range []string{"state", "scope", "empty", "count"} {
		if value, ok := reply[key]; ok {
			summary[key] = value
		}
	}
	if headers, ok := reply["headers"].([]any); ok {
		summary["headers"] = len(headers)
		first := []string{}
		for i, header := range headers {
			if i >= 3 {
				break
			}
			if name, ok := header.(string); ok {
				first = append(first, name)
			}
		}
		summary["first_headers"] = first
	}
	if courses, ok := reply["courses"].([]any); ok {
		summary["courses"] = len(courses)
	}
	if exams, ok := reply["exams"].([]any); ok {
		summary["exams"] = len(exams)
	}
	if term, ok := reply["term"].(map[string]any); ok {
		summary["term"] = term
	}
	if _, ok := reply["entry"]; ok {
		summary["has_entry"] = true
	}
	if _, ok := reply["space"]; ok {
		summary["has_space"] = true
	}
	_ = json.NewEncoder(os.Stderr).Encode(summary)
}

// diagnoseScript reports what the reader script answered, as a kind and never
// as a value, when SEU_CLI_SESSION_DIAGNOSTICS=2.
func diagnoseScript(site site, report string, err error, ok bool, text string, seen *string) {
	if os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") != "2" {
		return
	}
	kind := "json"
	switch {
	case err != nil:
		kind = "error"
	case !ok:
		kind = "not_a_string"
	case text == "":
		kind = "empty"
	case text == "opened":
		kind = "opened"
	case text == "login_required":
		kind = "login_required"
	case strings.HasPrefix(text, "unverified:"):
		kind = text
	}
	if kind == *seen {
		return
	}
	*seen = kind
	_ = json.NewEncoder(os.Stderr).Encode(result{"service": site.name, "report": report, "stage": "script", "kind": kind})
}

// diagnosePage reports the structure of the page a run gave up on, with no
// personal data in it, when SEU_CLI_SESSION_DIAGNOSTICS=2. For the timetable
// it also opens the single visible entry link and reports what came back.
func diagnosePage(p *mygo.Page, site site, report string) {
	if os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") != "2" {
		return
	}
	dumpPage(p, site, report, "gave_up")
	if site != ehall || (report != "timetable" && report != "exams") {
		return
	}
	type step struct {
		name string
		js   string
		wait time.Duration
	}
	steps := []step{{"cell", probeCellJS, 2 * time.Second}, {"link", probeLinkJS(report), 5 * time.Second}, {"double", probeDoubleJS, 5 * time.Second}}
	if report == "timetable" {
		steps = []step{
			{"dialog", probeDialogJS, 2 * time.Second},
			{"select", probeSelectJS, time.Second},
			{"confirm", probeConfirmJS, 5 * time.Second},
			{"row", probeJqueryJS, 8 * time.Second},
		}
	}
	// Probe how the page reacts to an interaction, one step at a time, so
	// that the reason a reader finds nothing becomes visible.
	for _, step := range steps {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		fired, _ := p.EvalContext(ctx, step.js)
		cancel()
		_ = json.NewEncoder(os.Stderr).Encode(result{"service": site.name, "report": report, "stage": "probe_" + step.name, "fired": fired})
		time.Sleep(step.wait)
		dumpPage(p, site, report, "after_"+step.name)
	}
	probeContract(p, site, report)
}

// probeContract reads the page's own scripts and reports how the application
// builds the request the reader is missing, so that nothing is guessed.
func probeContract(p *mygo.Page, site site, report string) {
	if os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") != "2" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	const js = `(() => {
  const paths = new Map();
  for (const s of document.scripts) {
    if (!s.src) continue;
    try { paths.set(new URL(s.src).pathname, s.src); } catch {}
  }
  for (const r of performance.getEntriesByType("resource")) {
    if (!/\.js(\?|$)/.test(r.name)) continue;
    try { const u = new URL(r.name); if (u.origin === location.origin) paths.set(u.pathname, r.name); } catch {}
  }
  return Promise.all([...paths].map(async ([path, url]) => {
    try { const r = await fetch(url, { credentials: "same-origin" }); return { path, text: await r.text() }; }
    catch (e) { return { path, text: "" }; }
  })).then(sources => {
    const needles = ["kbkfrqCheck", "isKfcx", "kbSfkfSpan", "暂未开放查询", "xskcbck"];
    const hits = [];
    for (const needle of needles) {
      let found = 0;
      for (const s of sources) {
        let i = s.text.indexOf(needle);
        while (i >= 0 && found < 3) {
          hits.push({ needle, path: s.path, at: i, snippet: s.text.slice(Math.max(0, i - 700), i + 1300) });
          found++;
          i = s.text.indexOf(needle, i + 1);
        }
      }
    }
    return JSON.stringify({ searched: sources.map(s => s.path).slice(0, 60), hits });
  });
})()`
	raw, err := p.EvalContext(ctx, js)
	text, _ := raw.(string)
	if err != nil || text == "" {
		_ = json.NewEncoder(os.Stderr).Encode(result{"service": site.name, "report": report, "stage": "contract", "failed": true})
		return
	}
	var found struct {
		Searched []string `json:"searched"`
		Hits     []struct {
			Needle  string `json:"needle"`
			Path    string `json:"path"`
			At      int    `json:"at"`
			Snippet string `json:"snippet"`
		} `json:"hits"`
	}
	if json.Unmarshal([]byte(text), &found) != nil {
		_ = json.NewEncoder(os.Stderr).Encode(result{"service": site.name, "report": report, "stage": "contract", "failed": true})
		return
	}
	_ = json.NewEncoder(os.Stderr).Encode(result{"service": site.name, "report": report, "stage": "contract", "searched": found.Searched, "hits": len(found.Hits)})
	for _, hit := range found.Hits {
		_ = json.NewEncoder(os.Stderr).Encode(result{"service": site.name, "report": report, "stage": "contract_hit", "needle": hit.Needle, "path": hit.Path, "at": hit.At, "snippet": hit.Snippet})
	}
}

// probeFireJS dispatches a full pointer and mouse sequence, which some
// component libraries need where a bare click() does nothing.
const probeFireJS = `const fire = el => {
  const r = el.getBoundingClientRect();
  const opts = { bubbles: true, cancelable: true, composed: true, view: window, clientX: r.left + r.width / 2, clientY: r.top + r.height / 2, button: 0, buttons: 1 };
  for (const type of ["pointerdown", "mousedown", "pointerup", "mouseup", "click"]) {
    el.dispatchEvent(type.startsWith("pointer") ? new PointerEvent(type, opts) : new MouseEvent(type, opts));
  }
  return true;
};
window.__diagOpen = window.__diagOpen || [];
if (!window.__diagHooked) {
  window.__diagHooked = true;
  const open = window.open;
  window.open = function (url) {
    try { const u = new URL(url, location.href); window.__diagOpen.push(u.origin + u.pathname); } catch { window.__diagOpen.push("unparsable"); }
    return open.apply(window, arguments);
  };
}`

const probeCellJS = `(() => {
` + probeFireJS + `
  const link = document.querySelector("a.j-row-edit");
  const cell = link && link.closest("td");
  if (!cell) return false;
  return fire(cell);
})()`

const probeDoubleJS = `(() => {
` + probeFireJS + `
  const link = document.querySelector("a.j-row-edit");
  if (!link) return false;
  const r = link.getBoundingClientRect();
  const opts = { bubbles: true, cancelable: true, composed: true, view: window, clientX: r.left + r.width / 2, clientY: r.top + r.height / 2, button: 0, buttons: 1, detail: 2 };
  link.dispatchEvent(new MouseEvent("dblclick", opts));
  return true;
})()`

// The application's own term dialog: open it, pick a term through the
// dropdown's widget API, then confirm.
const probeDialogJS = `(() => {
  const $ = window.jQuery || window.$;
  const link = document.querySelector('[data-action="changeSchoolYear_xskcb"]');
  window.__diagErrors = [];
  window.addEventListener("error", e => window.__diagErrors.push(String(e.message || "").slice(0, 200)));
  if (!$ || !link) return false;
  $(link).trigger("click");
  return true;
})()`

const probeSelectJS = `(() => {
  const $ = window.jQuery || window.$;
  const node = document.querySelector("#xnxqSelect");
  if (!$ || !node || !$(node).jqxDropDownList) return false;
  const items = $(node).jqxDropDownList("getItems") || [];
  if (!items.length) return false;
  const wanted = items.find(i => /秋季/.test(i.label || "")) || items[Math.min(1, items.length - 1)];
  $(node).jqxDropDownList("val", wanted.value);
  return { label: wanted.label, value: wanted.value };
})()`

const probeConfirmJS = `(() => {
  const $ = window.jQuery || window.$;
  const buttons = [...document.querySelectorAll("button, .bh-btn, input[type=button]")]
    .filter(b => b.getClientRects().length && /确定/.test((b.textContent || b.value || "").trim()));
  if (!$ || buttons.length !== 1) return { buttons: buttons.length };
  $(buttons[0]).trigger("click");
  return { clicked: true };
})()`

// jQuery's own trigger walks its own handler chain, so it reaches a
// delegated handler even where a component's native handler swallowed the
// native event on the way up.
const probeJqueryJS = `(() => {
  const $ = window.jQuery || window.$;
  const links = [...document.querySelectorAll("a.j-row-edit")].filter(n => n.getClientRects().length);
  window.__diagErrors = [];
  window.addEventListener("error", e => window.__diagErrors.push(String(e.message || "").slice(0, 200)));
  window.addEventListener("unhandledrejection", e => window.__diagErrors.push("rejection: " + String(e.reason || "").slice(0, 200)));
  if (!$ || links.length !== 1) return false;
  $(links[0]).trigger("click");
  return true;
})()`

// The grid's own widget API is not an event, so it may work where synthetic
// events do not: select the first row, then open its action.
const probeWidgetJS = `(() => {
` + probeFireJS + `
  const grid = document.querySelector(".jqx-grid");
  const $ = window.jQuery || window.$;
  let selected = false, rows = -1;
  if (grid && $) {
    try {
      const $g = $(grid);
      if ($g.jqxGrid) {
        const data = $g.jqxGrid("getrows");
        rows = data ? data.length : 0;
        if (rows > 0) { $g.jqxGrid("selectrow", 0); selected = true; }
      }
    } catch (e) { selected = false; }
  }
  const link = document.querySelector("a.j-row-edit");
  if (!link) return { selected, rows, fired: false };
  fire(link);
  return { selected, rows, fired: true };
})()`

func probeLinkJS(report string) string {
	selector := `document.querySelector("a.j-row-edit")`
	if report == "exams" {
		selector = `[...document.querySelectorAll("a")].find(n => n.getClientRects().length && (n.textContent || "").trim() === "考试信息查看")`
	}
	return `(() => {
` + probeFireJS + `
  const link = ` + selector + `;
  if (!link) return false;
  return fire(link);
})()`
}

func dumpPage(p *mygo.Page, site site, report, stage string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const js = `(() => {
  const t = n => (n.textContent ?? "").trim().replace(/\s+/g, " ");
  const vis = n => n.getClientRects().length > 0;
  const q = s => [...document.querySelectorAll(s)];
  const xhr = [...new Set(performance.getEntriesByType("resource")
    .filter(r => ["xmlhttprequest", "fetch"].includes(r.initiatorType) && r.responseStatus >= 200 && r.responseStatus < 300 && r.responseEnd > 0)
    .map(r => { try { return new URL(r.name).pathname; } catch { return ""; } })
    .filter(Boolean))].slice(0, 20);
  return JSON.stringify({
    path: location.pathname,
    ready: document.readyState,
    password: !!document.querySelector('input[type="password"]'),
    row_edit: q("a.j-row-edit").filter(vis).map(t),
    row_edit_all: q("a.j-row-edit").map(t),
    term: q("#ksxxckXnXqSpan").filter(vis).map(t),
    none_tip: q("#noneTip h3").filter(vis).map(t),
    containers: q("#ksxxck-ks-table, #ksxxck-kcks-table").length,
    zero_grid: q("table.zero-grid").length,
    zero_grid_head: q("table.zero-grid thead th").map(t).slice(0, 15),
    tables: q("table").length,
    xhr_paths: xhr,
    xhr_entries: performance.getEntriesByType("resource").filter(r => ["xmlhttprequest", "fetch"].includes(r.initiatorType)).slice(-15).map(r => ({
      path: (() => { try { return new URL(r.name).pathname; } catch { return ""; } })(),
      status: typeof r.responseStatus === "number" ? r.responseStatus : "n/a",
      end: r.responseEnd > 0,
      transfer: r.transferSize,
      encoded: r.encodedBodySize
    })),
    tables_detail: q("table").slice(0, 6).map(t => ({
      cls: t.className,
      id: t.id,
      head: [...t.querySelectorAll("thead th, tr:first-child th")].map(x => (x.textContent || "").trim()).slice(0, 14),
      rows: t.querySelectorAll("tbody tr").length || t.querySelectorAll("tr").length
    })),
    jqx_grid: q(".jqx-grid").length,
    jquery: typeof window.jQuery !== "undefined",
    grid_widget: (() => { try { const g = document.querySelector(".jqx-grid"); const $ = window.jQuery || window.$; return !!(g && $ && $(g).jqxGrid); } catch (e) { return false; } })(),
    table_classes: q("table").slice(0, 3).map(n => n.className),
    selected_rows: q(".jqx-grid-row-selected").length,
    selected_cells: q(".jqx-grid-cell-selected").length,
    container_classes: q("#ksxxck-ks-table, #ksxxck-kcks-table").map(n => n.className),
    link: (() => {
      const a = document.querySelector("a.j-row-edit");
      if (!a) return null;
      const row = a.closest("tr");
      return {
        attrs: [...a.attributes].map(n => n.name),
        action: a.getAttribute("data-action"),
        yx: a.getAttribute("data-yx"),
        xh_len: (a.getAttribute("data-xh") || "").length,
        xm_len: (a.getAttribute("data-xm") || "").length,
        href_path: (() => { try { return new URL(a.getAttribute("href") || "", location.href).pathname; } catch { return ""; } })(),
        onclick: typeof a.onclick === "function",
        ancestors: [a.parentElement, a.parentElement && a.parentElement.parentElement, row].filter(Boolean).map(n => n.className || n.tagName),
        row_cells: row ? row.querySelectorAll("td").length : 0
      };
    })(),
    resources: performance.getEntriesByType("resource").length,
    resource_probe: performance.getEntriesByType("resource").slice(0, 8).map(r => ({
      type: r.initiatorType,
      status: typeof r.responseStatus === "number" ? r.responseStatus : "n/a",
      path: (() => { try { return new URL(r.name).pathname; } catch { return ""; } })()
    })),
    opens: window.__diagOpen || [],
    errors: window.__diagErrors || [],
    xnxq_select: !!document.querySelector("#xnxqSelect"),
    xnxq_widget: (() => { try { const $ = window.jQuery || window.$; const n = document.querySelector("#xnxqSelect"); return !!(n && $ && $(n).jqxDropDownList); } catch (e) { return false; } })(),
    xnxq_items: (() => { try { const $ = window.jQuery || window.$; const n = document.querySelector("#xnxqSelect"); if (!n || !$ || !$(n).jqxDropDownList) return null; return ($(n).jqxDropDownList("getItems") || []).slice(0, 12).map(i => ({ label: i.label, value: i.value })); } catch (e) { return null; } })(),
    all_terms: (() => { const t = window.currentAllXnxqs; return Array.isArray(t) ? t.slice(0, 12).map(x => ({ label: x.MC ?? x.label, value: x.DM ?? x.value })) : null; })(),
    dialog_buttons: [...document.querySelectorAll("button, .bh-btn, input[type=button]")].filter(b => b.getClientRects().length).map(b => (b.textContent || b.value || "").trim()).filter(Boolean).slice(0, 12),
    term_span: (() => { const n = document.querySelector("#xskcbXnXqSpan"); return n ? (n.textContent || "").trim().slice(0, 40) : null; })(),
    open_span: (() => { const n = document.querySelector("#kbSfkfSpan"); return n ? (n.textContent || "").trim().slice(0, 60) : null; })(),
    dialogs: q(".bh-dialog, .modal, .jqx-window, .bh-window, .bh-dialog-warning").length,
    not_open: /暂未开放查询|未开放查询/.test(document.body ? document.body.innerText : ""),
    empty_marker: /没有数据|暂无数据|无数据|暂无/.test(document.body ? document.body.innerText : "")
  });
})()`
	raw, err := p.EvalContext(ctx, js)
	page, _ := raw.(string)
	_ = json.NewEncoder(os.Stderr).Encode(result{"service": site.name, "report": report, "stage": stage, "page": page, "failed": err != nil})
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
