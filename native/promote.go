package native

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// sessionPromotionTTL bounds how long the session cookies of a completed
// sign-in are kept in the CLI's own WebView store. The sites set their own
// persistent cookies for about eight hours, so this adds no longer window
// than the sites themselves do.
const sessionPromotionTTL = 8 * time.Hour

// promotionCommitWait is how long the store gets to report the new expiry.
// WKWebView commits website data asynchronously.
const promotionCommitWait = 8 * time.Second

var errPromotion = errors.New("session cookies were not kept")

// promotionDomains are the domains whose session cookies a sign-in may
// leave behind: the school's own domain, which covers the two services,
// the authentication hosts and the campus card host, including cookies the
// single sign-on sets on the domain itself. Nothing outside it is kept.
var promotionDomains = []string{"seu.edu.cn"}

// cookiePromoter is the part of a session's cookie store this needs.
type cookiePromoter interface {
	List(mygo.CookieFilter) ([]mygo.Cookie, error)
	Set(mygo.Cookie) error
}

// schoolHost reports whether host is one of the promotion domains or a host
// below one of them.
func schoolHost(host string) bool {
	host = strings.TrimPrefix(strings.ToLower(host), ".")
	for _, domain := range promotionDomains {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

// promotableCookies picks the cookies a finished sign-in would lose when
// the process quits: the session cookies of the school's hosts, ready to be
// written back. Cookies the sites dated themselves are left exactly as they
// are, and a cookie the store would refuse is skipped rather than failing
// the whole sign-in.
func promotableCookies(list []mygo.Cookie) []mygo.Cookie {
	var out []mygo.Cookie
	for _, c := range list {
		if !c.Expires.IsZero() || !schoolHost(c.Domain) {
			continue
		}
		if c, ok := rewritable(c); ok {
			out = append(out, c)
		}
	}
	return out
}

// rewritable returns the cookie as the store accepts it again with an
// expiry. A cookie the engine reports as SameSite None without Secure was
// set without a policy, since a real None needs Secure: write it back as
// Lax, which is what a browser applies to it anyway.
func rewritable(c mygo.Cookie) (mygo.Cookie, bool) {
	if c.Name == "" || strings.Contains(c.Name, "=") {
		return c, false
	}
	if c.Path == "" {
		c.Path = "/"
	}
	if c.SameSite == mygo.CookieSameSiteNone && !c.Secure {
		c.SameSite = mygo.CookieSameSiteLax
	}
	if strings.HasPrefix(c.Name, "__Secure-") || strings.HasPrefix(c.Name, "__Host-") {
		if !c.Secure {
			return c, false
		}
		if strings.HasPrefix(c.Name, "__Host-") && (strings.HasPrefix(c.Domain, ".") || c.Path != "/") {
			return c, false
		}
	}
	return c, true
}

// promoteSessionCookies keeps the session cookies of a completed sign-in in
// the CLI's own WebView store, so that a later process can reuse them
// without a new authentication. The values never leave that store and the
// system keychain is not involved. It returns how many cookies were kept.
func promoteSessionCookies(ctx context.Context, jar cookiePromoter) (int, error) {
	list, err := jar.List(mygo.CookieFilter{})
	if err != nil {
		return 0, err
	}
	diagnoseCookies(list, "promotion_start")
	promote := promotableCookies(list)
	if len(promote) == 0 {
		return 0, nil
	}
	expires := time.Now().Add(sessionPromotionTTL).UTC().Truncate(time.Second)
	for _, c := range promote {
		c.Expires = expires
		if err := jar.Set(c); err != nil {
			return 0, err
		}
	}
	deadline := time.Now().Add(promotionCommitWait)
	for {
		if list, err = jar.List(mygo.CookieFilter{}); err != nil {
			return 0, err
		}
		if kept(list, promote) {
			return len(promote), nil
		}
		if time.Now().After(deadline) {
			return 0, errPromotion
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// kept reports whether every promoted cookie is now in the store with an
// expiry of its own.
func kept(list, want []mygo.Cookie) bool {
	have := make(map[string]bool, len(list))
	for _, c := range list {
		if !c.Expires.IsZero() {
			have[c.Domain+"\x00"+c.Path+"\x00"+c.Name] = true
		}
	}
	for _, c := range want {
		if !have[c.Domain+"\x00"+c.Path+"\x00"+c.Name] {
			return false
		}
	}
	return true
}

// diagnoseStore reports what a session's store holds, for a run with
// SEU_CLI_SESSION_DIAGNOSTICS=2.
func diagnoseStore(jar cookiePromoter, stage string) {
	if os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") != "2" {
		return
	}
	if list, err := jar.List(mygo.CookieFilter{}); err == nil {
		diagnoseCookies(list, stage)
	}
}

// diagnoseCookies writes cookie metadata, never a value.
func diagnoseCookies(list []mygo.Cookie, stage string) {
	if os.Getenv("SEU_CLI_SESSION_DIAGNOSTICS") != "2" {
		return
	}
	for _, c := range list {
		kind := "session"
		if !c.Expires.IsZero() {
			kind = "persistent"
		}
		_ = json.NewEncoder(os.Stderr).Encode(result{"stage": stage, "domain": c.Domain, "name": c.Name, "path": c.Path, "kind": kind, "secure": c.Secure, "http_only": c.HTTPOnly, "same_site": string(c.SameSite), "value_length": len(c.Value)})
	}
}
