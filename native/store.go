package native

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/gofrs/flock"
)

const (
	maxBytes        = 128 << 10
	temporaryMaxAge = 24 * time.Hour
)

var (
	errMissing       = errors.New("login_required")
	errStorage       = errors.New("session_storage_error")
	errAuthorization = errors.New("keychain_authorization_required")
	errKeys          = errors.New("credential_store_unavailable")
	errBusy          = errors.New("session_busy")
	errInvalid       = errors.New("session_invalid")
)

type keys interface {
	Get(string) ([]byte, error)
	Set(string, []byte, ...mygo.SecretOptions) error
	Delete(string) error
}
type store struct {
	site  site
	dir   string
	keys  keys
	login *loginState
}

// One service in one login command. Reuse the cipher for a replacement
// record without reading the Keychain twice or retaining a raw key.
type loginState struct {
	temporary bool
	box       cipher.AEAD
}
type record struct {
	Saved     time.Time
	Cookies   []mygo.Cookie
	Temporary bool `json:",omitempty"`
}

// Serialize the complete operation, including the second-session login
// check. Logout can never race a delayed write from an earlier login.
func (s store) lock(create bool) (func(), error) {
	if create {
		if err := os.MkdirAll(s.dir, 0700); err != nil {
			return nil, errStorage
		}
	}
	info, err := os.Lstat(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errMissing
	}
	if err != nil || !info.IsDir() || !private(info) {
		return nil, errStorage
	}
	path := filepath.Join(s.dir, "session.lock")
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
func private(info os.FileInfo) bool {
	return runtime.GOOS == "windows" || info.Mode().Perm()&0077 == 0
}

func (s store) box(create bool) (cipher.AEAD, error) {
	if s.login != nil && s.login.box != nil {
		return s.login.box, nil
	}
	k, err := s.keys.Get(s.site.keyID())
	if errors.Is(err, mygo.ErrSecretNotFound) && create {
		k = make([]byte, 32)
		rand.Read(k)
		err = s.keys.Set(s.site.keyID(), k)
	}
	defer clear(k)
	if errors.Is(err, errAuthorization) {
		return nil, errAuthorization
	}
	if err != nil || len(k) != 32 {
		return nil, errKeys
	}
	b, err := aes.NewCipher(k)
	if err != nil {
		return nil, errKeys
	}
	a, err := cipher.NewGCMWithRandomNonce(b)
	if err != nil {
		return nil, errKeys
	}
	if s.login != nil {
		s.login.box = a
	}
	return a, nil
}

func (s store) save(r record) error {
	r.Temporary = s.login != nil && s.login.temporary
	data, err := json.Marshal(r)
	if err != nil {
		return errInvalid
	}
	defer clear(data)
	a, err := s.box(true)
	if err != nil {
		return err
	}
	sealed := a.Seal(nil, nil, data, s.site.scope())
	if len(sealed) > maxBytes {
		return errInvalid
	}
	f, err := os.CreateTemp(s.dir, ".session-*")
	if err != nil {
		return errStorage
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(sealed); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return errStorage
	}
	if os.Rename(f.Name(), filepath.Join(s.dir, s.site.fileName())) != nil {
		return errStorage
	}
	return nil
}

func (s store) load(now time.Time) ([]mygo.Cookie, error) {
	path := filepath.Join(s.dir, s.site.fileName())
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errMissing
	}
	if err != nil || !st.Mode().IsRegular() || !private(st) || st.Size() > maxBytes {
		return nil, errStorage
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errStorage
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !os.SameFile(st, current) {
		return nil, errStorage
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return nil, errStorage
	}
	a, err := s.box(false)
	if err != nil {
		return nil, err
	}
	raw, err := a.Open(nil, nil, data, s.site.scope())
	if err != nil {
		return nil, errInvalid
	}
	defer clear(raw)
	var r record
	if json.Unmarshal(raw, &r) != nil || r.Saved.After(now) {
		return nil, errInvalid
	}
	// Normal sessions remain candidates until the service or the cookie expires.
	// Every query still contacts the service. A saved file alone proves nothing.
	if r.Temporary && now.Sub(r.Saved) >= temporaryMaxAge {
		return nil, errMissing
	}
	cookies := s.site.eligible(r.Cookies, now)
	if len(cookies) == 0 {
		return nil, errMissing
	}
	return cookies, nil
}

func (s store) erase() error {
	err := os.Remove(filepath.Join(s.dir, s.site.fileName()))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errStorage
	}
	if err := s.keys.Delete(s.site.keyID()); err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
		return errKeys
	}
	return nil
}
