package plugin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"fluentlauncher/internal/plugin/protocol"
)

func waitForRunning(t *testing.T, m *Manager, want bool, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		statuses := m.Statuses()
		if len(statuses) == 1 && statuses[0].Running == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("plugin running state did not reach %v within %v", want, timeout)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestBackgroundStartupLaunchesEnabledPluginAndRespectsActivity(t *testing.T) {
	m, r, opts := commandManager(t, "vendor.commands.activity")
	r.Manifest.BackgroundStartup = true
	opts.IdleSeconds = 1
	if err := os.WriteFile(filepath.Join(r.Directory, "active.txt"), []byte("true"), 0600); err != nil {
		t.Fatal(err)
	}
	m.Configure([]protocol.Registration{r}, opts)
	waitForRunning(t, m, true, 5*time.Second)

	// Stay alive across an idle cycle while activity is true.
	time.Sleep(1300 * time.Millisecond)
	if !m.Statuses()[0].Running {
		t.Fatal("background-startup plugin with active UI was recycled")
	}

	// Disabling stops it cleanly.
	opts.EnabledIDs = nil
	m.Configure([]protocol.Registration{r}, opts)
	waitForRunning(t, m, false, 3*time.Second)
}

func TestBackgroundStartupSkipsDisabledPlugin(t *testing.T) {
	m, r, opts := commandManager(t, "vendor.commands.activity")
	r.Manifest.BackgroundStartup = true
	opts.EnabledIDs = nil
	m.Configure([]protocol.Registration{r}, opts)
	time.Sleep(300 * time.Millisecond)
	if m.Statuses()[0].Running {
		t.Fatal("disabled background-startup plugin should not start")
	}
}
