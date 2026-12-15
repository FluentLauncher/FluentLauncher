//go:build windows

package hostservices

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"fluentlauncher/internal/plugin/protocol"
)

func TestStoreSecretsDPAPIRoundTrip(t *testing.T) {
	s := NewStore(t.TempDir())
	id := "vendor.secrets"

	if val, found, err := s.GetSecret(id, "api_key"); err != nil || found || val != "" {
		t.Fatalf("initial GetSecret = (%q, %v, %v), want empty", val, found, err)
	}

	secret := "sk-live-super-secret-token-12345"
	if err := s.SetSecret(id, "api_key", secret); err != nil {
		t.Fatalf("SetSecret: %v", err)
	}

	// Ensure the secret is not stored in plaintext on disk.
	dir, _, err := s.Directories(id)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "secrets.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(secret)) {
		t.Fatal("secret was stored in plaintext on disk")
	}

	got, found, err := s.GetSecret(id, "api_key")
	if err != nil || !found || got != secret {
		t.Fatalf("GetSecret = (%q, %v, %v), want %q", got, found, err, secret)
	}

	if err := s.DeleteSecret(id, "api_key"); err != nil {
		t.Fatalf("DeleteSecret: %v", err)
	}
	if _, found, err := s.GetSecret(id, "api_key"); err != nil || found {
		t.Fatalf("after delete: found=%v err=%v", found, err)
	}
}

func TestStoreSetManyIfAtomic(t *testing.T) {
	s := NewStore(t.TempDir())
	m := protocol.Manifest{
		ID: "vendor.atomic",
		Settings: []protocol.SettingDefinition{
			{ID: "a", Type: "text", Default: json.RawMessage(`"one"`)},
			{ID: "b", Type: "bool", Default: json.RawMessage(`false`)},
		},
	}
	// One invalid key must reject the whole batch without writing key "a".
	err := s.SetManyIf(m, map[string]json.RawMessage{
		"a":       json.RawMessage(`"changed"`),
		"unknown": json.RawMessage(`"bad"`),
	}, nil)
	if err == nil {
		t.Fatal("expected error for unknown key")
	}
	vals, err := s.Get(m)
	if err != nil {
		t.Fatal(err)
	}
	if string(vals["a"]) != `"one"` {
		t.Fatalf("partial write leaked: a=%s", vals["a"])
	}

	// Valid batch persists both atomically.
	if err := s.SetManyIf(m, map[string]json.RawMessage{
		"a": json.RawMessage(`"updated"`),
		"b": json.RawMessage(`true`),
	}, nil); err != nil {
		t.Fatalf("SetManyIf valid: %v", err)
	}
	vals, err = s.Get(m)
	if err != nil {
		t.Fatal(err)
	}
	if string(vals["a"]) != `"updated"` || string(vals["b"]) != `true` {
		t.Fatalf("unexpected values after batch: %v", vals)
	}
}
