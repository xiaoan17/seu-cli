package native

import (
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
)

// MyGO's plain Secrets use the login keychain on macOS. A changed ad hoc
// signature may require a fresh grant. Never answer that prompt for the user.
// Scope the Security framework setting to one call in this process only.
type keychainUI struct {
	get func(*uint8) int32
	set func(uint8) int32
}

var loadKeychainUI = sync.OnceValue(func() *keychainUI {
	lib, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	get, err := purego.Dlsym(lib, "SecKeychainGetUserInteractionAllowed")
	if err != nil {
		return nil
	}
	set, err := purego.Dlsym(lib, "SecKeychainSetUserInteractionAllowed")
	if err != nil {
		return nil
	}
	ui := new(keychainUI)
	purego.RegisterFunc(&ui.get, get)
	purego.RegisterFunc(&ui.set, set)
	return ui
})

var keychainGate sync.Mutex

func withoutKeychainUI(fn func() error) error {
	keychainGate.Lock()
	defer keychainGate.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ui := loadKeychainUI()
	var old uint8
	if ui == nil || ui.get(&old) != 0 || ui.set(0) != 0 {
		return errKeys // fail closed if a future OS removes the legacy API
	}
	defer ui.set(old)
	err := fn()
	// MyGO wraps OSStatus without exposing a typed status. Do not log it.
	if err != nil && strings.HasSuffix(err.Error(), "(OSStatus -25308)") {
		return errAuthorization
	}
	return err
}

type quietKeys struct{ keys }

func nonInteractive(k keys) keys { return quietKeys{k} }

func (q quietKeys) Get(id string) ([]byte, error) {
	var data []byte
	err := withoutKeychainUI(func() error {
		var e error
		data, e = q.keys.Get(id)
		return e
	})
	return data, err
}
func (q quietKeys) Set(id string, data []byte, options ...mygo.SecretOptions) error {
	return withoutKeychainUI(func() error { return q.keys.Set(id, data, options...) })
}
func (q quietKeys) Delete(id string) error {
	return withoutKeychainUI(func() error { return q.keys.Delete(id) })
}
