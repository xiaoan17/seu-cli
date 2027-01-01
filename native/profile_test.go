package native

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// Use a separate random session, never the real login profile. A persistent
// test cookie on a reserved domain represents a site remembering the device.
func TestNamedProfile(t *testing.T) {
	if os.Getenv("SEU_TEST_PROFILE") != "1" || runtime.GOOS != "darwin" {
		t.Skip("opt-in macOS profile test")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	profile := fmt.Sprintf("seu-cli-test-%d", time.Now().UnixNano())
	for _, step := range []string{"session", "promoted", "write", "temporary", "read", "clear", "absent"} {
		// The promotion step waits six seconds for the store and then polls
		// for the commit, which is tight on a loaded runner.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cmd := exec.CommandContext(ctx, exe)
		cmd.Stderr = os.Stderr
		cmd.Env = append(os.Environ(), "SEU_TEST_PROFILE_ID="+profile, "SEU_TEST_PROFILE_STEP="+step)
		err := cmd.Run()
		cancel()
		if err != nil {
			t.Errorf("profile subprocess %s failed: %v", step, err)
		} else {
			t.Log("verified", step)
		}
	}
}

func testProfileStep(name, step string) int {
	if len(name) < 20 || name[:13] != "seu-cli-test-" {
		return 2
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	done := make(chan bool, 1)
	mygo.App.WhenReady(func() {
		go func() {
			defer mygo.App.Quit()
			profile := loginProfile(name)
			if step == "clear" {
				r := pageLoader(nil).visit(context.Background(), "forget", profile.session())
				done <- r["profile_cleared"] == true
				return
			}
			if step == "temporary" {
				profile = ""
			}
			s := profile.session()
			c := mygo.Cookie{Name: "sample", Value: "fixture", Domain: "offline.invalid", Path: "/", Secure: true, HTTPOnly: true, SameSite: mygo.CookieSameSiteLax, Expires: time.Now().Add(10 * time.Minute)}
			switch step {
			case "session":
				// A sign-in leaves session cookies, which the store drops when
				// the process quits. Keep them before quitting, as a login does.
				if !profileStorage(s, step) {
					done <- false
					return
				}
				grant := mygo.Cookie{Name: "grant", Value: "fixture", Domain: "promote.invalid", Path: "/", Secure: true, HTTPOnly: true, SameSite: mygo.CookieSameSiteLax}
				if err := s.Cookies.Set(grant); err != nil {
					fmt.Fprintf(os.Stderr, "session cookie failed: %v\n", err)
					done <- false
					return
				}
				time.Sleep(6 * time.Second)
				list, err := s.Cookies.List(mygo.CookieFilter{URL: "https://promote.invalid/"})
				if err != nil || len(list) != 1 || !list[0].Expires.IsZero() {
					fmt.Fprintf(os.Stderr, "session cookie missing before exit: count=%d error=%v\n", len(list), err)
					done <- false
					return
				}
				promotionDomains = []string{"promote.invalid"}
				n, err := promoteSessionCookies(context.Background(), s.Cookies)
				if err != nil || n != 1 {
					fmt.Fprintf(os.Stderr, "promotion failed: kept=%d error=%v\n", n, err)
				}
				done <- err == nil && n == 1
			case "promoted":
				storageOK := profileStorage(s, step)
				list, err := s.Cookies.List(mygo.CookieFilter{URL: "https://promote.invalid/"})
				kept := err == nil && len(list) == 1 && list[0].Name == "grant" && !list[0].Expires.IsZero()
				if !kept || !storageOK {
					fmt.Fprintf(os.Stderr, "promoted cookie missing in a later process: kept=%t localStorage=%t count=%d error=%v\n", kept, storageOK, len(list), err)
				}
				done <- kept && storageOK
			case "write":
				// Attach the WebView before touching its cookie store, just as
				// a login page would do when it receives a Set-Cookie header.
				if !profileStorage(s, step) {
					done <- false
					return
				}
				if err := s.Cookies.Set(c); err != nil {
					fmt.Fprintf(os.Stderr, "profile write failed (cookie error: %v)\n", err)
					done <- false
					return
				}
				// WKWebView commits website data asynchronously. Keep the fixture
				// alive for a verification round trip, as in the real login flow.
				time.Sleep(6 * time.Second)
				list, err := s.Cookies.List(mygo.CookieFilter{URL: "https://offline.invalid/"})
				if err != nil || len(list) != 1 || list[0].Value != c.Value || list[0].Expires.IsZero() {
					fmt.Fprintf(os.Stderr, "persistent cookie missing before exit: count=%d error=%v\n", len(list), err)
					done <- false
					return
				}
				done <- profileStorage(s, "read")
			case "temporary", "read", "absent":
				storageOK := profileStorage(s, step)
				list, err := s.Cookies.List(mygo.CookieFilter{URL: "https://offline.invalid/"})
				cookiesOK := err == nil && ((step != "read" && len(list) == 0) || (step == "read" && len(list) == 1 && list[0].Value == c.Value))
				if !cookiesOK || !storageOK {
					fmt.Fprintf(os.Stderr, "profile %s: cookies=%t count=%d localStorage=%t error=%v\n", step, cookiesOK, len(list), storageOK, err)
				}
				done <- cookiesOK && storageOK
			}
		}()
	})
	if mygo.App.Run() != nil || len(done) != 1 || !<-done {
		return 1
	}
	return 0
}

// Token-based services use origin-local storage in the persistent WebView.
// Check that this data follows the same isolation and reset rules as cookies.
func profileStorage(s *mygo.Session, step string) bool {
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Page: mygo.PageOptions{Session: s, Untrusted: true, DevTools: mygo.DevToolsDisabled}})
	p := w.Page()
	ready := make(chan struct{}, 1)
	p.OnDidFinishLoad(func() {
		select {
		case ready <- struct{}{}:
		default:
		}
	})
	p.LoadHTML("<!doctype html><title>fixture</title>", "https://offline.invalid/")
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	select {
	case <-ready:
	case <-ctx.Done():
		return false
	}
	js := `localStorage.getItem('sample') === null`
	switch step {
	case "write":
		js = `(() => {localStorage.setItem('sample', 'fixture'); return localStorage.getItem('sample') === 'fixture'})()`
	case "read":
		js = `localStorage.getItem('sample') === 'fixture'`
	}
	ok, err := p.EvalContext(ctx, js)
	return err == nil && ok == true
}
