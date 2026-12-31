package native

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/xiaoan17/seu-cli/internal/cli"
)

// Verify the real process setting, but simulate the system's decision.
// Never read, modify, or ask for permission to use a real Keychain item.
type restrictedKeys struct {
	*memoryKeys
	t *testing.T
}

func (k restrictedKeys) Get(string) ([]byte, error) {
	var allowed uint8
	if loadKeychainUI().get(&allowed) != 0 || allowed != 0 {
		k.t.Fatal("prompt enabled during quiet read")
	}
	return nil, errors.New("synthetic denial (OSStatus -25308)")
}

func TestMacQuietKeychain(t *testing.T) {
	ui := loadKeychainUI()
	var before, after uint8
	if ui == nil || ui.get(&before) != 0 {
		t.Fatal("missing keychain interaction API")
	}
	s := testStore(t)
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.dir, s.site.fileName())
	if err := os.WriteFile(path, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	s.keys = nonInteractive(restrictedKeys{&memoryKeys{}, t})
	r := operate(context.Background(), "login", s, func(context.Context, string, []mygo.Cookie) webResult {
		t.Fatal("must not launch a login on keychain denial")
		return webResult{}
	})
	if r["state"] != "keychain_authorization_required" {
		t.Fatal(r)
	}
	if ui.get(&after) != 0 || after != before {
		t.Fatal("process interaction setting not restored")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "existing" {
		t.Fatal("session modified")
	}
}

func TestMacPromptPolicy(t *testing.T) {
	for args, want := range map[string]bool{
		"session": false, "session --service ehall": false, "login --silent": false,
		"login --silent --service all": false, "login --service ehall --silent": false,
		"network summary": false, "grades": false, "login": true, "login --service ehall": true,
		"login --service all": true, "logout": true,
	} {
		var out, errs bytes.Buffer
		called := false
		fn := func(ctx context.Context, action string) result {
			called = true
			if keychainPromptAllowed(ctx, action) != want {
				t.Errorf("wrong prompt policy for %s", args)
			}
			return state("ok")
		}
		if cli.RunStandalone(context.Background(), version, fn, strings.Fields(args), &out, &errs) != 0 || !called {
			t.Fatal(args)
		}
	}
}
