package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/plugin/protocol"
	"fluentlauncher/internal/testutil"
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

func waitForHostConfigs(t *testing.T, path string, wantCount int, timeout time.Duration) []HostConfiguration {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		data, err := os.ReadFile(path)
		if err == nil {
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) >= wantCount && lines[0] != "" {
				out := make([]HostConfiguration, 0, len(lines))
				for _, line := range lines {
					var cfg HostConfiguration
					if err := json.Unmarshal([]byte(line), &cfg); err != nil {
						t.Fatalf("unmarshal configureHost payload %q: %v", line, err)
					}
					out = append(out, cfg)
				}
				return out
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d configureHost payloads in %s", wantCount, path)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestBackgroundStartupPassesOpenedAtLoginOnce(t *testing.T) {
	source := testutil.PluginFixture(t, "vendor.commands.host")
	r, err := protocol.ReadManifest(source)
	if err != nil {
		t.Fatal(err)
	}
	r.Manifest.BackgroundStartup = true

	m := NewManager()
	t.Cleanup(m.Dispose)
	m.SetHostProvider(func(protocol.Registration) HostProvider { return &integrationHost{} })
	m.SetOpenedAtLogin(true)

	opts := settings.DefaultPluginOptions()
	opts.EnabledIDs = []string{r.Manifest.ID}
	opts.QueryTimeoutMs = 3000

	logPath := filepath.Join(r.Directory, "configure_host.jsonl")
	m.Configure([]protocol.Registration{r}, opts)
	waitForRunning(t, m, true, 5*time.Second)

	configs := waitForHostConfigs(t, logPath, 1, 3*time.Second)
	if !configs[0].OpenedAtLogin {
		t.Fatal("initial login background startup did not pass openedAtLogin=true")
	}

	// Manual restart after login must not be treated as a login startup.
	m.Restart(r.Manifest.ID)
	configs = waitForHostConfigs(t, logPath, 2, 5*time.Second)
	if configs[1].OpenedAtLogin {
		t.Fatal("manual restart unexpectedly passed openedAtLogin=true")
	}

	// Disabling and re-enabling later must also pass openedAtLogin=false.
	disabled := opts
	disabled.EnabledIDs = nil
	m.Configure([]protocol.Registration{r}, disabled)
	waitForRunning(t, m, false, 3*time.Second)

	m.Configure([]protocol.Registration{r}, opts)
	configs = waitForHostConfigs(t, logPath, 3, 5*time.Second)
	if configs[2].OpenedAtLogin {
		t.Fatal("re-enabling plugin unexpectedly passed openedAtLogin=true")
	}
}
