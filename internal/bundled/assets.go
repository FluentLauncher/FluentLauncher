// Package bundled contains only the launcher's own runtime assets.
package bundled

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

//go:embed icon.png
var Icon []byte

//go:generate go run ../../scripts/icons -source ../../assets/brand/source.png -out .

//go:embed tray.png
var TrayIcon []byte

//go:embed Sqlitecore.dll
var sqliteLibrary []byte

var (
	sqliteDigestOnce sync.Once
	sqliteDigestHex  string
)

func sqliteLibraryDigestHex() string {
	sqliteDigestOnce.Do(func() {
		digest := sha256.Sum256(sqliteLibrary)
		sqliteDigestHex = fmt.Sprintf("%x", digest)
	})
	return sqliteDigestHex
}

func sqliteCacheMatches(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.Size() != int64(len(sqliteLibrary)) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	const sampleSize = 4096
	n := len(sqliteLibrary)
	if n <= sampleSize*2 {
		buf, err := io.ReadAll(f)
		return err == nil && bytes.Equal(buf, sqliteLibrary)
	}
	var head, tail [sampleSize]byte
	if _, err := io.ReadFull(f, head[:]); err != nil || !bytes.Equal(head[:], sqliteLibrary[:sampleSize]) {
		return false
	}
	if _, err := f.ReadAt(tail[:], int64(n-sampleSize)); err != nil || !bytes.Equal(tail[:], sqliteLibrary[n-sampleSize:]) {
		return false
	}
	return true
}

// SQLiteLibrary extracts the pinned runtime to a content-addressed user cache.
// Different runtime versions get different paths, leaving loaded DLLs intact.
func SQLiteLibrary(cache string) (string, error) {
	dir := filepath.Join(cache, "sqlite", sqliteLibraryDigestHex())
	path := filepath.Join(dir, "Sqlitecore.dll")
	if sqliteCacheMatches(path) {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "sqlite-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(sqliteLibrary)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}
