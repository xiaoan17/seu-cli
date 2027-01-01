package native

import (
	"context"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/xiaoan17/seu-cli/internal/cli"
)

const version = "2.1.0-dev"

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	v := cli.Version
	if v == "dev" {
		v = version
	}
	return cli.RunStandalone(cli.WithPageRunner(ctx, runPages), v, invoke, args, stdout, stderr)
}

type result = map[string]any

func state(s string) result { return result{"state": s} }

func desktop() bool {
	return runtime.GOOS != "linux" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

func invoke(ctx context.Context, action string) result {
	if action == "doctor" || action == "doctor.probe" {
		return doctor(ctx, action == "doctor.probe")
	}
	explicitProfile := strings.HasPrefix(action, "profile.")
	action = strings.TrimPrefix(action, "profile.")
	login := action == "login" || strings.HasSuffix(action, ".login")
	if login && !explicitProfile {
		r := loginProfile("").runApp(ctx, action, loadPage)
		r["temporary"] = true
		return r
	}
	dir, unlock, err := lockDevice()
	if err != nil {
		return state(err.Error())
	}
	defer unlock()
	return operateProfile(ctx, dir, action, explicitProfile, deviceProfile.runApp)
}

func operateProfile(ctx context.Context, dir, action string, explicitProfile bool, run func(context.Context, string, pageLoader) result) result {
	target := network
	if strings.HasPrefix(action, "ehall.") {
		target = ehall
	}
	targets := []site{target}
	login := action == "login" || strings.HasSuffix(action, ".login")
	logout := action == "logout" || strings.HasSuffix(action, ".logout")
	if logout && explicitProfile {
		action = "forget"
	}
	if action == "forget" || action == "all.login" {
		targets = []site{network, ehall}
	}
	for _, s := range targets {
		if logout {
			if err := s.setSignedOut(dir, true); err != nil {
				return state(errStorage.Error())
			}
		} else if !login || cli.SilentLogin(ctx) {
			if blocked := s.blocked(dir); blocked != nil {
				return blocked
			}
		}
	}
	r := run(ctx, action, loadPage)
	if login && r["state"] == "ok" {
		for _, s := range targets {
			if err := s.setSignedOut(dir, false); err != nil {
				return state(errStorage.Error())
			}
		}
	}
	return r
}
