package native

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/xiaoan17/seu-cli/internal/cli"
)

type memoryKeys struct {
	data   []byte
	denied bool
}

func (k *memoryKeys) Get(string) ([]byte, error) {
	if k.denied {
		return nil, errors.New("private-error-detail")
	}
	if k.data == nil {
		return nil, mygo.ErrSecretNotFound
	}
	return bytes.Clone(k.data), nil
}
func (k *memoryKeys) Set(_ string, v []byte, _ ...mygo.SecretOptions) error {
	if k.denied {
		return errors.New("private-error-detail")
	}
	k.data = bytes.Clone(v)
	return nil
}
func (k *memoryKeys) Delete(string) error { k.data = nil; return nil }

func sample() mygo.Cookie {
	return mygo.Cookie{Name: "mock", Value: "synthetic-test-only", Domain: network.host, Path: "/Self", Secure: true, HTTPOnly: true, SameSite: mygo.CookieSameSiteLax}
}
func testStore(t *testing.T) store {
	return store{site: network, dir: filepath.Join(t.TempDir(), "native"), keys: &memoryKeys{}}
}

func TestStoreLifecycle(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	count := 0
	web := func(_ context.Context, action string, cookies []mygo.Cookie) webResult {
		count++
		if action != "login" && (len(cookies) != 1 || cookies[0].Value != sample().Value) {
			t.Fatal("credentials not restored")
		}
		return webResult{state("ok"), []mygo.Cookie{sample()}}
	}
	check := func(action, want string) {
		if r := operate(ctx, action, s, web); r["state"] != want {
			t.Fatalf("%s: got %v", action, r)
		}
	}
	check("session", "login_required")
	if _, err := os.Stat(s.dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("empty session mutated state")
	}
	check("login", "ok")
	path := filepath.Join(s.dir, s.site.fileName())
	encrypted, err := os.ReadFile(path)
	if err != nil || bytes.Contains(encrypted, []byte(sample().Value)) {
		t.Fatal("missing ciphertext or plaintext leak")
	}
	check("session", "ok")
	if _, err := s.load(time.Now().Add(48 * time.Hour)); err != nil {
		t.Fatal("session discarded solely because of local age")
	}
	unlock, err := s.lock(false)
	if err != nil {
		t.Fatal(err)
	}
	check("logout", "session_busy")
	unlock()
	k := s.keys.(*memoryKeys)
	k.denied = true
	check("summary", "credential_store_unavailable")
	k.denied = false
	encrypted[len(encrypted)-1] ^= 1
	if err := os.WriteFile(path, encrypted, 0600); err != nil {
		t.Fatal(err)
	}
	check("session", "session_invalid")
	check("logout", "ok")
	check("logout", "ok")
	check("balance", "login_required")
	if count != 2 || len(k.data) > 0 {
		t.Fatal("unexpected webview or retained key")
	}
}

func TestNoSaveOnFailure(t *testing.T) {
	for _, r := range []webResult{{body: state("cancelled")}, {body: state("ok")}, {body: state("session_unverified"), cookies: []mygo.Cookie{sample()}}} {
		s := testStore(t)
		out := operate(context.Background(), "login", s, func(context.Context, string, []mygo.Cookie) webResult { return r })
		if out["state"] == "ok" || s.keys.(*memoryKeys).data != nil {
			t.Fatal("unverified login persisted")
		}
	}
}

func TestSecurityBoundaries(t *testing.T) {
	for _, s := range []string{"http://" + network.host + network.home, "https://" + network.host + ".example.org/", "https://" + network.host + ":443/", "https://a@" + network.host + network.home, "file:///tmp/no", "https://seu.edu.cn/", "javascript:void(0)"} {
		if network.allowed(s, true) || network.allowed(s, false) {
			t.Error(s)
		}
	}
	auth := "https://auth.seu.edu.cn/login"
	if !network.allowed(auth, true) || network.allowed(auth, false) || !network.allowed(network.origin()+network.home, false) || network.allowed(network.origin()+"/Self/%2e%2e/evil", false) {
		t.Fatal("navigation scope")
	}
	now := time.Now()
	for _, modify := range []func(*mygo.Cookie){
		func(c *mygo.Cookie) { c.Domain = ".seu.edu.cn" },
		func(c *mygo.Cookie) { c.Domain = "auth.seu.edu.cn" },
		func(c *mygo.Cookie) { c.Path = "/auth" },
		func(c *mygo.Cookie) { c.HTTPOnly = false },
		func(c *mygo.Cookie) { c.Domain = "." + network.host },
		func(c *mygo.Cookie) { c.Expires = now },
	} {
		c := sample()
		modify(&c)
		if len(network.eligible([]mygo.Cookie{c}, now)) != 0 {
			t.Fatal("accepted out-of-scope cookie")
		}
	}
}

func TestCommandSurface(t *testing.T) {
	for _, tc := range []struct {
		args   string
		code   int
		called string
	}{
		{"doctor --probe", 1, "doctor.probe"}, {"login --silent --temporary", 2, ""}, {"login --silent", 1, "profile.login"}, {"schema", 0, ""}, {"--version", 0, ""}, {"login --auto", 2, ""}, {"session --space 3", 2, ""},
		{"balance invalid", 2, ""}, {"balance --space 1", 2, ""},
		{"network summary", 1, "summary"}, {"network bills", 1, "bills"}, {"network topups", 1, "topups"},
		{"session", 1, "session"}, {"login", 1, "profile.login"}, {"logout", 1, "logout"},
		{"login --remember-device", 1, "profile.login"}, {"login --remember-device=false", 1, "login"},
		{"login --temporary", 1, "login"}, {"login --temporary=false", 1, "profile.login"},
		{"login --temporary --remember-device", 2, ""}, {"login --remember-device=false --temporary", 2, ""},
		{"session --temporary", 2, ""}, {"logout --temporary", 2, ""},
	} {
		var out, stderr bytes.Buffer
		called := ""
		fn := func(_ context.Context, action string) result { called = action; return state("login_required") }
		code := cli.RunStandalone(context.Background(), version, fn, strings.Fields(tc.args), &out, &stderr)
		if code != tc.code || called != tc.called || strings.Contains(out.String(), "ego-browser") {
			t.Errorf("%s: %d %s %s", tc.args, code, called, stderr.String())
		}
		if tc.args == "schema" && !json.Valid(out.Bytes()) {
			t.Fatal("invalid schema")
		}
	}
}

func TestExistingSessionSurvivesCancelledReplacement(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	web := func(context.Context, string, []mygo.Cookie) webResult {
		return webResult{state("ok"), []mygo.Cookie{sample()}}
	}
	if operate(ctx, "login", s, web)["state"] != "ok" {
		t.Fatal("fixture login")
	}
	cancel := func(context.Context, string, []mygo.Cookie) webResult { return webResult{body: state("cancelled")} }
	if operate(ctx, "login", s, cancel)["state"] != "cancelled" {
		t.Fatal("cancel")
	}
	got, err := s.load(time.Now())
	if err != nil || len(got) != 1 || got[0].Value != sample().Value {
		t.Fatal("existing session lost")
	}
}

func TestDeniedSecretStoreNeverCreatesSession(t *testing.T) {
	s := testStore(t)
	s.keys.(*memoryKeys).denied = true
	web := func(context.Context, string, []mygo.Cookie) webResult {
		return webResult{state("ok"), []mygo.Cookie{sample()}}
	}
	out := operate(context.Background(), "login", s, web)
	raw, _ := json.Marshal(out)
	if out["state"] != "credential_store_unavailable" || bytes.Contains(raw, []byte("private-error-detail")) || bytes.Contains(raw, []byte(sample().Value)) {
		t.Fatal("unredacted or unexpected reply")
	}
	if _, err := os.Stat(filepath.Join(s.dir, s.site.fileName())); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("persisted after denied access")
	}
}

func TestReplayHardensOnlyScopedCookieCopies(t *testing.T) {
	c := sample()
	c.Secure = false
	c.SameSite = mygo.CookieSameSiteNone
	legacy := c
	legacy.HTTPOnly = false
	legacy.Name = "JSESSIONID"
	strict := sample()
	strict.SameSite = mygo.CookieSameSiteStrict
	all := []mygo.Cookie{c, legacy, strict}
	got := network.eligible(all, time.Now())
	if len(got) != 2 || got[1].SameSite != mygo.CookieSameSiteStrict {
		t.Fatal("wrong scope or weakened strict cookie")
	}
	for _, item := range got {
		if !item.Secure || !item.HTTPOnly || item.SameSite == mygo.CookieSameSiteNone {
			t.Fatal("unsafe replay")
		}
	}
	if all[0].Secure || all[1].HTTPOnly {
		t.Fatal("modified source")
	}
	stats := network.cookieStats(all, time.Now())
	if stats["matched"] != 3 || stats["eligible"] != 2 || stats["none_without_secure"] != 2 || stats["http_only"] != 2 {
		t.Fatal("incorrect diagnostic counts")
	}
	data, _ := json.Marshal(stats)
	for _, s := range []string{c.Name, c.Value, legacy.Name, network.host, "/Self"} {
		if bytes.Contains(data, []byte(s)) {
			t.Fatal("unsafe diagnostics")
		}
	}
}

func TestDoctorStoreIsolation(t *testing.T) {
	k := &memoryKeys{}
	if checkStore(k) != "ok" || len(k.data) != 0 {
		t.Fatal("probe left data behind")
	}
	k.denied = true
	if checkStore(k) != "write_failed" {
		t.Fatal("denied write not reported")
	}
}

func TestSessionRetention(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name      string
		temporary bool
		expires   time.Time
		wantErr   error
	}{
		{"server_session", false, time.Time{}, nil},
		{"persistent_cookie", false, now.Add(72 * time.Hour), nil},
		{"expired_cookie", false, now.Add(48 * time.Hour), errMissing},
		{"temporary", true, time.Time{}, errMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testStore(t)
			unlock, err := s.lock(true)
			if err != nil {
				t.Fatal(err)
			}
			defer unlock()
			s.login = &loginState{temporary: tc.temporary}
			c := sample()
			c.Expires = tc.expires
			if err := s.save(record{Saved: now, Cookies: []mygo.Cookie{c}}); err != nil {
				t.Fatal(err)
			}
			s.login = nil
			if _, err := s.load(now.Add(23 * time.Hour)); err != nil {
				t.Fatal(err)
			}
			got, err := s.load(now.Add(48 * time.Hour))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}
			if err == nil && (len(got) != 1 || !got[0].Expires.Equal(tc.expires)) {
				t.Fatal("cookie lifetime changed")
			}
		})
	}
}

func TestReplacementWithOneGrant(t *testing.T) {
	s := testStore(t)
	web := func(_ context.Context, _ string, _ []mygo.Cookie) webResult {
		return webResult{state("ok"), []mygo.Cookie{sample()}}
	}
	if operate(context.Background(), "login", s, web)["state"] != "ok" {
		t.Fatal("setup")
	}
	s.login = &loginState{}
	k := s.keys.(*memoryKeys)
	out := operate(context.Background(), "login", s, func(ctx context.Context, action string, saved []mygo.Cookie) webResult {
		if len(saved) != 1 {
			t.Fatal("missing old session")
		}
		// Only one secret read is authorized for this login.
		k.denied = true
		c := sample()
		c.Value = "replacement"
		return webResult{state("ok"), []mygo.Cookie{c}}
	})
	if out["state"] != "ok" {
		t.Fatal(out)
	}
	s.login = nil
	if _, err := s.load(time.Now()); !errors.Is(err, errKeys) {
		t.Fatal("grant carried over to next command")
	}
	k.denied = false
	got, err := s.load(time.Now())
	if err != nil || len(got) != 1 || got[0].Value != "replacement" {
		t.Fatal("replacement not saved")
	}
}

func TestPromptWaitsForStableSignIn(t *testing.T) {
	var p loginPrompt
	now := time.Now()
	for _, step := range []struct {
		seconds       int
		page          string
		waiting, want bool
	}{
		{0, "redirect", true, false}, {2, "redirect", true, false},
		{3, "auth", true, false}, {4, "auth", false, false},
		{5, "auth", true, false}, {7, "auth", true, false}, {8, "auth", true, true},
		{12, "auth", true, false},
	} {
		if p.ready(now.Add(time.Duration(step.seconds)*time.Second), step.page, step.waiting) != step.want {
			t.Fatal(step)
		}
		if step.want {
			p.shown = true
		}
	}
}
