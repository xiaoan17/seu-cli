package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNetworkCommandSchema(t *testing.T) {
	for _, command := range [][]string{{"login"}, {"logout"}, {"status"}, {"doctor"}, {"service", "start"}, {"service", "stop"}, {"service", "status"}, {"config", "auto-login"}} {
		args := append([]string{"schema", "network"}, command...)
		var stdout, stderr bytes.Buffer
		if code := Run(context.Background(), args, &stdout, &stderr); code != 0 {
			t.Fatalf("schema %v failed (%d): %s", command, code, stderr.String())
		}
		var reply map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &reply); err != nil {
			t.Fatalf("schema %v returned invalid JSON: %v", command, err)
		}
		if reply["state"] != "ok" {
			t.Fatalf("schema %v: %v", command, reply)
		}
	}
}

func TestNetworkCredentialStorage(t *testing.T) {
	config := t.TempDir()
	t.Setenv("HOME", config)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("APPDATA", config)
	want := networkCredentials{Username: "account", Password: "secret"}
	if err := saveNetworkCredentials(want); err != nil {
		t.Fatal(err)
	}
	got, err := loadNetworkCredentials()
	if err != nil || got != want {
		t.Fatalf("load credentials = %#v, %v", got, err)
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "seu-cli", "network-credentials.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("credential permissions = %o", info.Mode().Perm())
	}
}
