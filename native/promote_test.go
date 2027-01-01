package native

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// fakeStore is a cookie store that commits what Set wrote only after a few
// reads, as WKWebView does.
type fakeStore struct {
	cookies []mygo.Cookie
	pending []mygo.Cookie
	commit  int
	lists   int
	sets    []mygo.Cookie
}

func (f *fakeStore) List(mygo.CookieFilter) ([]mygo.Cookie, error) {
	f.lists++
	if f.pending != nil && f.lists >= f.commit {
		f.cookies = append(f.cookies, f.pending...)
		f.pending = nil
	}
	return append([]mygo.Cookie(nil), f.cookies...), nil
}

func (f *fakeStore) Set(c mygo.Cookie) error {
	f.sets = append(f.sets, c)
	if f.commit > 0 {
		f.pending = append(f.pending, c)
		return nil
	}
	f.cookies = append(f.cookies, c)
	return nil
}

func session(name, domain string) mygo.Cookie {
	return mygo.Cookie{Name: name, Value: "fixture", Domain: domain, Path: "/", Secure: true, HTTPOnly: true, SameSite: mygo.CookieSameSiteLax}
}

func TestSchoolHost(t *testing.T) {
	for host, want := range map[string]bool{
		"seu.edu.cn": true, "auth.seu.edu.cn": true, ".seu.edu.cn": true,
		"x.selfservice.seu.edu.cn": true, "AUTH.SEU.EDU.CN": true,
		"evilsu.edu.cn": false, "seu.edu.cn.evil.com": false, "evil.com": false, "": false,
	} {
		if schoolHost(host) != want {
			t.Errorf("%q: want %t", host, want)
		}
	}
}

func TestPromotableCookies(t *testing.T) {
	persistent := session("TRUST_DEVICE", "auth.seu.edu.cn")
	persistent.Expires = time.Now().Add(24 * time.Hour)
	unpolicied := session("JSESSIONID", network.host)
	unpolicied.Secure, unpolicied.SameSite = false, mygo.CookieSameSiteNone
	list := []mygo.Cookie{
		session("TGC", "auth.seu.edu.cn"),
		session("sid", "vcard-app.seu.edu.cn"),
		session("domain", ".seu.edu.cn"),
		session("sub", "x."+network.host),
		unpolicied,
		session("other", "evil.example.com"),
		session("lookalike", "evilsu.edu.cn"),
		persistent,
	}
	var names []string
	for _, c := range promotableCookies(list) {
		names = append(names, c.Name)
	}
	want := []string{"TGC", "sid", "domain", "sub", "JSESSIONID"}
	if len(names) != len(want) {
		t.Fatalf("wrong selection: %v", names)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("wrong selection: %v", names)
		}
	}
}

func TestPromoteKeepsSessionCookiesOfTheSchoolOnly(t *testing.T) {
	persistent := session("TRUST_DEVICE", "auth.seu.edu.cn")
	persistent.Expires = time.Now().Add(24 * time.Hour)
	unpolicied := session("JSESSIONID", network.host)
	unpolicied.Secure, unpolicied.SameSite = false, mygo.CookieSameSiteNone
	store := &fakeStore{cookies: []mygo.Cookie{session("TGC", "auth.seu.edu.cn"), unpolicied, session("other", "evil.example.com"), persistent}}
	before := time.Now().Add(sessionPromotionTTL)
	n, err := promoteSessionCookies(context.Background(), store)
	if err != nil || n != 2 || len(store.sets) != 2 {
		t.Fatalf("n=%d err=%v sets=%d", n, err, len(store.sets))
	}
	keptTGC, keptSession := store.sets[0], store.sets[1]
	if keptTGC.Name != "TGC" || keptTGC.Domain != "auth.seu.edu.cn" || keptTGC.Path != "/" || !keptTGC.Secure || !keptTGC.HTTPOnly || keptTGC.SameSite != mygo.CookieSameSiteLax {
		t.Fatalf("cookie changed shape: %+v", keptTGC)
	}
	// A cookie without a policy must come back as Lax, not as None.
	if keptSession.Name != "JSESSIONID" || keptSession.SameSite != mygo.CookieSameSiteLax || keptSession.Secure {
		t.Fatalf("unpolicied cookie changed policy: %+v", keptSession)
	}
	for _, c := range store.sets {
		if c.Expires.Before(before.Truncate(time.Second)) || c.Expires.After(before.Add(2*time.Second)) {
			t.Fatalf("unexpected expiry %v", c.Expires)
		}
	}
	for _, c := range store.cookies {
		if c.Name == "TRUST_DEVICE" && !c.Expires.Equal(persistent.Expires) {
			t.Fatal("a cookie the site dated itself was changed")
		}
	}
}

func TestPromoteWaitsForTheStoreToCommit(t *testing.T) {
	store := &fakeStore{cookies: []mygo.Cookie{session("TGC", "auth.seu.edu.cn")}, commit: 3}
	n, err := promoteSessionCookies(context.Background(), store)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v lists=%d", n, err, store.lists)
	}
}

func TestPromoteReportsCookiesThatWereNotKept(t *testing.T) {
	store := &fakeStore{cookies: []mygo.Cookie{session("TGC", "auth.seu.edu.cn")}, commit: 1 << 30}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := promoteSessionCookies(ctx, store); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unkept cookies must not pass: %v", err)
	}
}

func TestPromoteWithoutSessionCookiesDoesNothing(t *testing.T) {
	persistent := session("TRUST_DEVICE", "auth.seu.edu.cn")
	persistent.Expires = time.Now().Add(time.Hour)
	store := &fakeStore{cookies: []mygo.Cookie{persistent}}
	n, err := promoteSessionCookies(context.Background(), store)
	if err != nil || n != 0 || len(store.sets) != 0 || store.lists != 1 {
		t.Fatalf("n=%d err=%v sets=%d lists=%d", n, err, len(store.sets), store.lists)
	}
}
