package native

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

func doctor(ctx context.Context, probe bool) result {
	report := result{"state": "ok", "backend": "mygo", "mygo_version": mygo.Version, "webview_detected": mygo.WebViewAvailable(), "credential_store": "not_probed", "render": "not_probed"}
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
	report["credential_store"] = checkStore(mygo.Secrets.Service("cn.edu.seu.cli.diagnostics"))
	if report["credential_store"] != "ok" || report["render"] != "ok" {
		report["state"] = "probe_failed"
	}
	return report
}

// The probe never accesses service credentials. Report cleanup separately.
func checkStore(k keys) string {
	var sample [32]byte
	rand.Read(sample[:])
	id := "probe-" + hex.EncodeToString(sample[:12])
	if k.Set(id, sample[12:]) != nil {
		return "write_failed"
	}
	data, err := k.Get(id)
	defer clear(data)
	if k.Delete(id) != nil {
		return "cleanup_failed"
	}
	if err != nil || !bytes.Equal(data, sample[12:]) {
		return "read_failed"
	}
	return "ok"
}
