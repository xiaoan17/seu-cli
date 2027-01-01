package native

import (
	"context"
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

func doctor(ctx context.Context, probe bool) result {
	report := result{"state": "ok", "backend": "mygo", "mygo_version": mygo.Version, "webview_detected": mygo.WebViewAvailable(), "credential_store": "not_used", "session_backend": "webview_profile", "render": "not_probed"}
	if runtime.GOOS == "linux" {
		report["display_configured"] = desktop()
	}
	if !probe {
		return report
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	report["render"] = "unavailable"
	if desktop() && report["webview_detected"] == true {
		rendered := runDesktop(ctx, false, func() result {
			w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Page: mygo.PageOptions{Session: mygo.NewEphemeralSession(), Untrusted: true, DevTools: mygo.DevToolsDisabled}})
			page := w.Page()
			ready := make(chan struct{}, 1)
			page.OnDidFinishLoad(func() {
				select {
				case ready <- struct{}{}:
				default:
				}
			})
			page.LoadHTML("<!doctype html><title>offline-probe</title>", "https://offline.invalid/")
			select {
			case <-ctx.Done():
				return state("timeout")
			case <-ready:
			}
			value, err := page.EvalContext(ctx, "document.title")
			if err != nil || value != "offline-probe" {
				return state("failed")
			}
			return state("ok")
		})
		report["render"] = rendered["state"]
	}
	if report["render"] != "ok" {
		report["state"] = "probe_failed"
	}
	return report
}
