//go:build windows

package hostservices

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	maxSecretKeyLen   = 128
	maxSecretValueLen = 16 * 1024
	maxSecretsPerID   = 64
)

var (
	crypt32              = windows.NewLazySystemDLL("crypt32.dll")
	procCryptProtect     = crypt32.NewProc("CryptProtectData")
	procCryptUnprotect   = crypt32.NewProc("CryptUnprotectData")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func replaceFile(source, destination string) error {
	srcPtr, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	dstPtr, err := windows.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(srcPtr, dstPtr, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

func dpapiProtect(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, nil
	}
	in := dataBlob{cbData: uint32(len(plain)), pbData: &plain[0]}
	var out dataBlob
	const cryptProtectUIForbidden = 0x1
	r, _, err := procCryptProtect.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.pbData)))
	res := make([]byte, out.cbData)
	copy(res, unsafe.Slice(out.pbData, out.cbData))
	return res, nil
}

func dpapiUnprotect(cipher []byte) ([]byte, error) {
	if len(cipher) == 0 {
		return nil, nil
	}
	in := dataBlob{cbData: uint32(len(cipher)), pbData: &cipher[0]}
	var out dataBlob
	const cryptProtectUIForbidden = 0x1
	r, _, err := procCryptUnprotect.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.pbData)))
	res := make([]byte, out.cbData)
	copy(res, unsafe.Slice(out.pbData, out.cbData))
	return res, nil
}

func validateSecretKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > maxSecretKeyLen {
		return errors.New("invalid secret key")
	}
	return nil
}

func (s *Store) loadSecretsLocked(pluginID string) (map[string]string, error) {
	dir, _, err := s.Directories(pluginID)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "secrets.bin")
	cipher, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) || len(cipher) == 0 {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	plain, err := dpapiUnprotect(cipher)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	if err := json.Unmarshal(plain, &values); err != nil {
		return nil, err
	}
	return values, nil
}

func (s *Store) saveSecretsLocked(pluginID string, values map[string]string) error {
	dir, _, err := s.Directories(pluginID)
	if err != nil {
		return err
	}
	plain, err := json.Marshal(values)
	if err != nil {
		return err
	}
	cipher, err := dpapiProtect(plain)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".secrets-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(cipher)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return replaceFile(f.Name(), filepath.Join(dir, "secrets.bin"))
}

// GetSecret returns a DPAPI-protected secret value for pluginID.
func (s *Store) GetSecret(pluginID, key string) (string, bool, error) {
	if err := validateSecretKey(key); err != nil {
		return "", false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	values, err := s.loadSecretsLocked(pluginID)
	if err != nil {
		return "", false, err
	}
	v, ok := values[key]
	return v, ok, nil
}

// SetSecret encrypts and stores a secret value bound to the current Windows user.
func (s *Store) SetSecret(pluginID, key, value string) error {
	if err := validateSecretKey(key); err != nil {
		return err
	}
	if len(value) > maxSecretValueLen {
		return errors.New("secret value exceeds size limit")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	values, err := s.loadSecretsLocked(pluginID)
	if err != nil {
		return err
	}
	if _, exists := values[key]; !exists && len(values) >= maxSecretsPerID {
		return errors.New("too many secrets stored for plugin")
	}
	values[key] = value
	return s.saveSecretsLocked(pluginID, values)
}

// DeleteSecret removes a stored secret key for pluginID.
func (s *Store) DeleteSecret(pluginID, key string) error {
	if err := validateSecretKey(key); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	values, err := s.loadSecretsLocked(pluginID)
	if err != nil {
		return err
	}
	if _, exists := values[key]; !exists {
		return nil
	}
	delete(values, key)
	return s.saveSecretsLocked(pluginID, values)
}
