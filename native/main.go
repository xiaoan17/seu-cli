package native

import (
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/xiaoan17/seu-cli/internal/cli"
)

const version = "1.0.0-dev"

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	v := cli.Version
	if v == "dev" {
		v = version
	}
	return cli.RunStandalone(cli.WithPageRunner(ctx, runPages), v, invoke, args, stdout, stderr)
}

type result = map[string]any

func state(s string) result { return result{"state": s} }

func failure(err error) result {
	for _, known := range []error{errBusy, errKeys, errAuthorization, errMissing, errStorage, errInvalid} {
		if errors.Is(err, known) {
			return state(known.Error())
		}
	}
	return state("native_error")
}

func desktop() bool {
	return runtime.GOOS != "linux" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

func invoke(ctx context.Context, action string) result {
	if action == "doctor" || action == "doctor.probe" {
		return doctor(ctx, action == "doctor.probe")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return failure(errStorage)
	}
	// Only explicit login/logout can request a Keychain grant. In particular,
	// session probes and automated queries must not wait for a password.
	prompt := keychainPromptAllowed(ctx, action)
	var profile loginProfile
	if strings.HasPrefix(action, "profile.") {
		profile = deviceProfile
		action = strings.TrimPrefix(action, "profile.")
	}
	loggingIn := action == "login" || strings.HasSuffix(action, ".login")
	storage := func(target site) store {
		s := serviceStore(dir, target, prompt)
		if loggingIn {
			s.login = &loginState{temporary: profile == ""}
		}
		return s
	}
	if action == "all.login" {
		return loginBoth(ctx, storage(network), storage(ehall), profile.runWeb)
	}
	target := network
	if strings.HasPrefix(action, "ehall.") {
		target = ehall
		action = strings.TrimPrefix(action, "ehall.")
	}
	if action == "logout" && profile != "" {
		action = "forget"
	}
	return operate(ctx, action, storage(target), profile.runWeb)
}

type webResult struct {
	body    result
	cookies []mygo.Cookie
}
type browser func(context.Context, string, []mygo.Cookie) webResult

func operate(ctx context.Context, action string, s store, web browser) result {
	unlock, err := s.lock(action == "login" || action == "forget")
	if action == "logout" && errors.Is(err, errMissing) {
		return state("ok")
	}
	if err != nil {
		return failure(err)
	}
	defer unlock()
	if action == "logout" || action == "forget" {
		if err := s.erase(); err != nil {
			return failure(err)
		}
		if action == "forget" {
			return web(ctx, "forget", nil).body
		}
		return state("ok")
	}
	cookies, err := s.load(time.Now())
	if err != nil && !(action == "login" && errors.Is(err, errMissing)) {
		return failure(err)
	}
	webAction := action
	if s.site == ehall {
		webAction = "ehall." + action
	}
	r := web(ctx, webAction, cookies)
	if action == "login" && r.body["state"] == "ok" && r.body["reused"] != true {
		if ctx.Err() != nil {
			return state("cancelled")
		}
		now := time.Now()
		filtered := s.site.eligible(r.cookies, now)
		if len(filtered) == 0 {
			return state("session_unverified")
		}
		if err := s.save(record{Saved: now, Cookies: filtered}); err != nil {
			return failure(err)
		}
	}
	return r.body
}

// The stores share one lock. Verify both copies before replacing either.
// Two OS credential writes are not atomic, so report a partial save.
func loginBoth(ctx context.Context, net, edu store, web browser) result {
	unlock, err := net.lock(true)
	if err != nil {
		return failure(err)
	}
	defer unlock()
	var saved []mygo.Cookie
	for _, s := range []store{net, edu} {
		cookies, err := s.load(time.Now())
		if err != nil && !errors.Is(err, errMissing) {
			return failure(err)
		}
		saved = append(saved, cookies...)
	}
	r := web(ctx, "all.login", saved)
	if r.body["state"] != "ok" {
		return r.body
	}
	if ctx.Err() != nil {
		return state("cancelled")
	}
	now := time.Now()
	a, b := network.eligible(r.cookies, now), ehall.eligible(r.cookies, now)
	if len(a) == 0 || len(b) == 0 {
		return state("session_unverified")
	}
	reused, _ := r.body["reused"].(map[string]bool)
	if !reused[ehall.name] {
		if err := edu.save(record{Saved: now, Cookies: b}); err != nil {
			return failure(err)
		}
	}
	if !reused[network.name] {
		if err := net.save(record{Saved: now, Cookies: a}); err != nil {
			if reused[ehall.name] {
				return failure(err)
			}
			return result{"state": "partial_save", "saved": "ehall", "reason": failure(err)["state"]}
		}
	}
	return r.body
}

func keychainPromptAllowed(ctx context.Context, action string) bool {
	action = action[strings.LastIndexByte(action, '.')+1:]
	return action == "logout" || action == "login" && !cli.SilentLogin(ctx)
}
