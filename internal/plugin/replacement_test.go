package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/plugin/protocol"
	"fluentlauncher/internal/testutil"
)

func TestReplacementBlocksQueriesAndFailureKeepsOldPackage(t *testing.T) {
	source := testutil.PluginFixture(t, "official.echo")
	repo := NewRepository(filepath.Join(t.TempDir(), "plugins"))
	if _, err := repo.Install(source, false); err != nil {
		t.Fatal(err)
	}
	m := NewManager()
	defer m.Dispose()
	m.Configure(repo.Installed(), echoOptions())
	query := func() int {
		t.Helper()
		results, err := m.Search(context.Background(), search.Query{Text: "echo hello", Scope: search.ScopeAll}, 10)
		if err != nil {
			t.Fatal(err)
		}
		return len(results)
	}
	if query() != 1 {
		t.Fatal("fixture did not start")
	}
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- m.ReplacePackage("official.echo", func() ([]protocol.Registration, error) {
			close(entered)
			<-release
			return nil, errors.New("installation failed")
		})
	}()
	<-entered
	if query() != 0 {
		t.Fatal("query restarted the plugin while files were being replaced")
	}
	close(release)
	if err := <-done; err == nil {
		t.Fatal("installation failure lost")
	}
	if query() != 1 {
		t.Fatal("old plugin did not recover after failed installation")
	}
	stale := repo.Installed()[0]
	newSource := testutil.PluginFixture(t, "official.echo")
	newRegistration, err := protocol.ReadManifest(newSource)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.ReplacePackage("official.echo", func() ([]protocol.Registration, error) {
		if err := os.RemoveAll(stale.Directory); err != nil {
			return nil, err
		}
		return []protocol.Registration{newRegistration}, nil
	}); err != nil {
		t.Fatal(err)
	}
	results := m.searchOne(context.Background(), stale.Manifest.ID, "queued", "echo", 10, 2)
	if len(results) != 1 || results[0].Entry.Title != "queued" {
		t.Fatal("queued query used the old executable path", results)
	}
}

func TestFailedUpgradeRecoversBackgroundPlugin(t *testing.T) {
	m, r, opts := commandManager(t, "vendor.commands.background")
	r.Manifest.BackgroundStartup = true
	m.Configure([]protocol.Registration{r}, opts)
	waitForRunning(t, m, true, 5*time.Second)
	failure := errors.New("replace failed")
	err := m.ReplacePackage(r.Manifest.ID, func() ([]protocol.Registration, error) { return nil, failure })
	if !errors.Is(err, failure) {
		t.Fatal("original error was lost", err)
	}
	waitForRunning(t, m, true, 4*time.Second)
}

func TestOverlappingPackageSnapshotsPreserveBothUpdates(t *testing.T) {
	m := NewManager()
	defer m.Dispose()
	plugin := func(id, version string) protocol.Registration {
		return protocol.Registration{Manifest: protocol.Manifest{ID: id, Version: version}}
	}
	a, b := plugin("a", "1.0"), plugin("b", "1.0")
	m.Configure([]protocol.Registration{a, b}, echoOptions())
	a2, b2 := plugin("a", "2.0"), plugin("b", "2.0")
	err := m.ReplacePackage("a", func() ([]protocol.Registration, error) {
		// A read the package list, then B completed before A published it.
		err := m.ReplacePackage("b", func() ([]protocol.Registration, error) { return []protocol.Registration{a2, b2}, nil })
		return []protocol.Registration{a2, b}, err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		if got, ok := m.Registration(id); !ok || got.Manifest.Version != "2.0" {
			t.Errorf("%s reverted to %s", id, got.Manifest.Version)
		}
	}
}
