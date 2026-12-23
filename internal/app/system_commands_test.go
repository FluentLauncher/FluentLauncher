package app

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/plugin"
	"fluentlauncher/locales"
)

func TestMarketplaceConcurrentOperationsAndIndependentButtons(t *testing.T) {
	a := newLocalizedApp()
	a.settingsPage = pagePlugins
	a.pluginRepo = plugin.NewRepository(t.TempDir())
	a.plugins = plugin.NewManager()
	a.official.client = plugin.NewCatalogClient(t.TempDir())
	a.official.catalog = &plugin.Catalog{
		SchemaVersion: 1,
		Plugins: []plugin.CatalogEntry{
			{ID: "official.echo", Version: "1.1.0", Name: map[string]string{"zh-Hans": "回显示例"}},
			{ID: "official.devtools", Version: "1.1.0", Name: map[string]string{"zh-Hans": "开发工具"}},
			{ID: "official.monitor", Version: "1.4.0", Name: map[string]string{"zh-Hans": "桌面监控"}},
		},
	}

	// Start operation for plugin A; plugin B must still be allowed concurrently!
	opA, _ := a.beginPluginOperation("official.echo", "回显示例", "1.1.0")
	if opA == nil {
		t.Fatal("expected opA started")
	}
	opA.downloaded, opA.total = 70, 100

	// Same plugin cannot be started twice simultaneously.
	if dup, _ := a.beginPluginOperation("official.echo", "回显示例", "1.1.0"); dup != nil {
		t.Fatal("expected duplicate operation on same plugin rejected")
	}

	// Different plugin CAN start concurrently without blocking!
	opB, _ := a.beginPluginOperation("official.devtools", "开发工具", "1.1.0")
	if opB == nil {
		t.Fatal("expected concurrent opB started while opA is running")
	}
	opB.downloaded, opB.total = 35, 100

	if len(a.activePluginOperations()) != 2 {
		t.Fatalf("expected 2 concurrent active ops, got %d", len(a.activePluginOperations()))
	}

	// Render the plugins settings page: both download percentages show and no global busy blocker appears.
	tt := ui.NewTester(a.settingsView, 1180, 900)
	tt.Frame()
	if tt.HasText(locales.MarketBusyHint()) {
		t.Fatal("unexpected global busy hint while concurrent installs are enabled")
	}
	if !tt.HasText(locales.MarketDownloading()+" 70%") || !tt.HasText(locales.MarketDownloading()+" 35%") {
		t.Fatalf("expected independent progress badges for both plugins, texts=%q", tt.Texts())
	}

	// Finish opA cleanly; opB stays active.
	a.finishPluginOperation(opA, nil)
	if !a.official.installing || !a.isPluginBusy("official.devtools") || a.isPluginBusy("official.echo") {
		t.Fatalf("expected only opB still busy after opA completes")
	}
	a.finishPluginOperation(opB, nil)
	if a.official.installing || len(a.activePluginOperations()) != 0 {
		t.Fatal("expected installing=false after all concurrent ops finish")
	}
}

func TestSystemCommandDangerousConfirmationAndSafeExecution(t *testing.T) {
	a := newLocalizedApp()
	a.resultsReady = true

	var mu sync.Mutex
	var executed []string
	doneCh := make(chan string, 4)
	orig := runSystemCommandFn
	runSystemCommandFn = func(id string) error {
		mu.Lock()
		executed = append(executed, id)
		mu.Unlock()
		doneCh <- id
		return nil
	}
	defer func() { runSystemCommandFn = orig }()

	// 1. Dangerous command (shutdown) requires second confirmation when enabled.
	shutdownEntry := model.Entry{ID: search.PowerShutdownID, Title: locales.PowerShutdownTitle(), Kind: model.Command}
	lockEntry := model.Entry{ID: search.PowerLockID, Title: locales.PowerLockTitle(), Kind: model.Command}
	a.results = []model.Result{{Entry: shutdownEntry}, {Entry: lockEntry}}
	a.selectResult(0)

	a.executeSelected(model.Open)
	if a.notice != locales.SysCmdConfirmPrompt(shutdownEntry.Title) {
		t.Fatalf("expected confirmation prompt on first press, got notice=%q", a.notice)
	}
	mu.Lock()
	if len(executed) != 0 {
		mu.Unlock()
		t.Fatalf("dangerous command executed without confirmation: %+v", executed)
	}
	mu.Unlock()

	// Moving selection cancels armed confirmation.
	a.selectResult(1)
	if a.confirmKey != "" || a.notice != "" {
		t.Fatalf("expected confirmation cleared after moving selection, key=%q notice=%q", a.confirmKey, a.notice)
	}

	// Safe command (lock) executes immediately on first press.
	a.executeSelected(model.Open)
	select {
	case id := <-doneCh:
		if id != search.PowerLockID {
			t.Fatalf("expected lock executed, got %s", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for lock command execution")
	}

	// Reopening after a successful action requires a fresh batch.
	if a.resultsReady {
		t.Fatal("hidden panel still accepts actions")
	}
	a.deliverQuery(queryDelivery{generation: a.queryGeneration.Load(), query: a.query, update: search.Update{Results: a.results}})
	// Dangerous command executes on second consecutive press within timeout.
	a.selectResult(0)
	a.executeSelected(model.Open) // arms
	a.executeSelected(model.Open) // confirms
	select {
	case id := <-doneCh:
		if id != search.PowerShutdownID {
			t.Fatalf("expected shutdown executed after confirmation, got %s", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for confirmed shutdown execution")
	}
}
