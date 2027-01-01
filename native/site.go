package native

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/xiaoan17/seu-cli/internal/cli"
)

type site struct {
	name, host, prefix, home, title string
}

var network = site{"selfservice", "selfservice.seu.edu.cn", "/Self/", "/Self/dashboard", "校园网自助认证"}
var ehall = site{"ehall", "ehall.seu.edu.cn", "/gsapp/", "/gsapp/sys/kbcxappseu/*default/index.do", "研究生教务认证"}
var authHosts = []string{"auth.seu.edu.cn", "newids.seu.edu.cn", "ids.seu.edu.cn", "vpn.seu.edu.cn", "i.seu.edu.cn"}

func (s site) origin() string { return "https://" + s.host }
func (s site) entry() string {
	if s == ehall {
		return s.origin() + "/login?service=" + url.QueryEscape(s.origin()+s.home)
	}
	return s.origin() + s.prefix
}

func (s site) allowed(raw string, login bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Scheme != "https" || u.Opaque != "" {
		return false
	}
	if login {
		if u.Host == s.host {
			return true
		}
		for _, h := range authHosts {
			if u.Host == h {
				return true
			}
		}
		return false
	}
	if u.Host != s.host {
		return false
	}
	if s == ehall {
		for _, name := range []string{"timetable", "exams", "grades"} {
			if s.origin()+u.Path == cli.AcademicURL(name) {
				return true
			}
		}
		return false
	}
	return strings.HasPrefix(u.EscapedPath(), s.prefix) && !strings.Contains(u.Path, "..") && u.EscapedPath() == u.Path
}

// OnWillNavigate only covers main-frame navigation. The resource origin
// res.seu.edu.cn is needed for eHall scripts, never as a login destination.
func (s site) rules(login bool) string {
	hosts := []string{s.host}
	if s == ehall {
		hosts = append(hosts, "res.seu.edu.cn")
	}
	if login {
		hosts = append(hosts, authHosts...)
	}
	return resourceRules(hosts)
}

func resourceRules(hosts []string) string {
	rule := func(pattern, action string) result {
		return result{"trigger": result{"url-filter": pattern}, "action": result{"type": action}}
	}
	list := []result{rule(".*", "block")}
	for _, h := range hosts {
		list = append(list, rule("^https://"+regexp.QuoteMeta(h)+"/", "ignore-previous-rules"))
	}
	b, _ := json.Marshal(list)
	return string(b)
}

// The eHall CAS service sometimes names an HTTP callback. Always cancel
// that navigation. Only replay the exact expected callback over TLS.
func upgradeCallback(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Host != ehall.host || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return ""
	}
	if strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") {
		return ""
	}
	landing := u.Path == ehall.home || u.Path == "/index.html" || u.Path == "/new/index.html"
	if !landing && u.EscapedPath() != "/login" {
		return ""
	}
	// A server redirect can point to a plaintext portal landing page.
	// Reconstruct only known destinations with no query or fragment.
	if u.RawQuery == "" && !u.ForceQuery {
		if landing {
			return ehall.origin() + u.Path
		}
		return ""
	}
	// The single sign-on hands the ticket to the service page itself, over
	// plaintext. Replay only a reviewed destination with exactly one ticket
	// and, on /login, the expected service.
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["ticket"]) != 1 || q.Get("ticket") == "" {
		return ""
	}
	for key, values := range q {
		if key == "ticket" {
			continue
		}
		if key != "service" || u.EscapedPath() != "/login" || len(values) != 1 || values[0] != ehall.origin()+ehall.home {
			return ""
		}
	}
	u.Scheme = "https"
	return u.String()
}
