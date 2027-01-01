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
}

func TestCommandSurface(t *testing.T) {
	for _, tc := range []struct {
		args   string
		code   int
		called string
	}{
		{"doctor --probe", 1, "doctor.probe"}, {"login --silent --temporary", 2, ""}, {"login --silent", 1, "profile.login"}, {"schema", 0, ""}, {"--version", 0, ""}, {"login --auto", 2, ""}, {"login --authorize-keychain", 2, ""}, {"session --space 3", 2, ""},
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

func TestProfileLockAndLegacyIsolation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "seu-cli-native")
	unlock, err := lockDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if _, err = lockDir(dir); !errors.Is(err, errBusy) {
		t.Fatal("expected exclusive lock")
	}
	legacy := filepath.Join(dir, "selfservice.v1.enc")
	if err := os.WriteFile(legacy, []byte("opaque"), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	run := func(_ context.Context, action string, _ pageLoader) result {
		calls++
		return state("ok")
	}
	invoke := func(a string, flag bool) result { return operateProfile(context.Background(), dir, a, flag, run) }
	if invoke("session", false)["state"] != "ok" || invoke("logout", false)["state"] != "ok" {
		t.Fatal("operation failed")
	}
	if invoke("balance", false)["state"] != "login_required" || calls != 2 || ehall.blocked(dir) != nil {
		t.Fatal("signed-out service must not silently sign back in")
	}
	if invoke("login", true)["state"] != "ok" || network.blocked(dir) != nil {
		t.Fatal("explicit login did not restore access")
	}
	if invoke("ehall.logout", true)["state"] != "ok" || ehall.blocked(dir) == nil || network.blocked(dir) == nil {
		t.Fatal("forget must cover both services")
	}
	if b, err := os.ReadFile(legacy); err != nil || string(b) != "opaque" {
		t.Fatal("legacy record changed")
	}
}

type fakeJar struct{ deleted []mygo.Cookie }

func (*fakeJar) List(f mygo.CookieFilter) ([]mygo.Cookie, error) {
	if f.Domain != ehall.host {
		return nil, errors.New("unscoped list")
	}
	return []mygo.Cookie{{Domain: ehall.host, Name: "local", Value: "private"}, {Domain: "." + ehall.host, Name: "domain"}, {Domain: "other." + ehall.host}, {Domain: network.host}, {Domain: ".seu.edu.cn"}}, nil
}
func (j *fakeJar) Delete(c mygo.Cookie) error { j.deleted = append(j.deleted, c); return nil }

func TestLogoutExactHost(t *testing.T) {
	jar := new(fakeJar)
	if ehall.logout(jar)["state"] != "ok" || len(jar.deleted) != 2 || jar.deleted[0].Value != "" || jar.deleted[0].Name != "local" || jar.deleted[1].Name != "domain" {
		t.Fatal("wrong cookie scope")
	}
}

func TestNoKeychainBackend(t *testing.T) {
	if r := doctor(context.Background(), false); r["credential_store"] != "not_used" || r["session_backend"] != "webview_profile" {
		t.Fatal(r)
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal("missing sources")
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		// No system credential store and no legacy encrypted session file.
		// Keeping the session cookies of a sign-in inside the CLI's own
		// WebView store is deliberate; see promote.go.
		for _, forbidden := range []string{"mygo.Secrets", "SecKeychain", ".v1.enc"} {
			if bytes.Contains(b, []byte(forbidden)) {
				t.Fatalf("%s uses %s", name, forbidden)
			}
		}
	}
}
