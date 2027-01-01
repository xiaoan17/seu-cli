package native

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/gofrs/flock"
)

var (
	errBusy    = errors.New("session_busy")
	errStorage = errors.New("session_storage_error")
)

// Only the lock and empty sign-out markers live here. Never open legacy
// encrypted sessions. The named system WebView owns all website data.
func lockDevice() (string, func(), error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", nil, errStorage
	}
	dir := filepath.Join(root, "seu-cli-native")
	unlock, err := lockDir(dir)
	return dir, unlock, err
}

func lockDir(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, errStorage
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, errStorage
	}
	path := filepath.Join(dir, "session.lock")
	if st, err := os.Lstat(path); err == nil && !st.Mode().IsRegular() {
		return nil, errStorage
	}
	f := flock.New(path, flock.SetPermissions(0600))
	ok, err := f.TryLock()
	if err != nil {
		return nil, errStorage
	}
	if !ok {
		return nil, errBusy
	}
	return func() { _ = f.Unlock() }, nil
}

func (s site) marker(dir string) string { return filepath.Join(dir, s.name+".signed-out") }

// A site may still have SSO following a service logout. Require an
// explicit sign-in before allowing silent authentication again.
func (s site) blocked(dir string) result {
	_, err := os.Lstat(s.marker(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return state(errStorage.Error())
	}
	return result{"state": "login_required", "service": s.name, "reason": "signed_out"}
}
func (s site) setSignedOut(dir string, off bool) error {
	path := s.marker(dir)
	if !off {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}
