package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/core/shortcuts"
	"fluentlauncher/internal/plugin"
	"fluentlauncher/internal/plugin/protocol"
	"fluentlauncher/internal/testutil"
)

func TestCommandCatalogLifecycle(t *testing.T) {
	a := newLocalizedApp()
	a.plugins = plugin.NewManager()
	t.Cleanup(a.plugins.Dispose)
	a.plugins.OnCommandsChanged(a.invalidateShortcutCache)
	const id = "vendor.tool"
	manifest := protocol.Manifest{ID: id, Name: "实用工具", Keywords: []string{"截图", "clip"}, Commands: []protocol.Command{
		{ID: "region", Title: "区域截图", Scope: shortcuts.Global, Activation: "invoke"},
		{ID: "clip", Title: "打开剪贴板历史", Scope: shortcuts.Search, Activation: "showQuery", Query: "clip "},
	}}
	registrations := []protocol.Registration{{Manifest: manifest}}
	a.settings.Plugins.EnabledIDs = []string{id}
	a.plugins.Configure(registrations, a.settings.Plugins)
	find := func(q search.Query) []model.Result {
		results, err := a.ensureShortcutCache().catalog.Search(context.Background(), q, 10)
		if err != nil {
			t.Fatal(err)
		}
		return results
	}
	for _, text := range []string{"qyjt", "quyujietu", "区域截图", "quyu截图"} {
		got := find(search.ParseQuery(text))
		if len(got) != 1 || got[0].Entry.ID != "plugin:vendor.tool:region" {
			t.Fatalf("%q: %+v", text, got)
		}
	}
	for _, text := range []string{"q", "in", "go", "quyu截徒", "app qyjt", "file qyjt", "win qyjt", "tool qyjt", ">clip hello", "实用工具"} {
		if got := find(search.ParseQuery(text)); len(got) != 0 {
			t.Fatalf("unexpected catalog hit for %q: %+v", text, got)
		}
	}
	if a.plugins.Statuses()[0].Running {
		t.Fatal("indexing started the plugin")
	}
	direct := find(search.Query{Scope: search.ScopePlugins, Text: "截图"})
	live := model.Result{Entry: model.Entry{ID: "plugin:vendor.tool:region", Title: "区域截图", Kind: model.Plugin}, Score: 13000}
	merged := search.Merge([]search.Batch{{Results: direct}, {Results: []model.Result{live}}}, 10)
	if len(direct) != 1 || len(merged) != 1 || merged[0].Entry.Kind != model.Plugin {
		t.Fatalf("duplicate or missing live action: %+v", merged)
	}
	for _, text := range []string{"dkjtbls", "dakaijiantiebanlishi", "jtb"} {
		if got := find(search.ParseQuery(text)); len(got) == 0 || got[0].Entry.PluginResult != "clip" {
			t.Fatal(text, got)
		}
	}
	a.query = "jtb"
	a.results = find(search.ParseQuery(a.query))
	a.resultsReady = true
	tt := ui.NewTester(a.view, 760, 560)
	a.input.Focus()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.query != "clip " {
		t.Fatalf("showQuery via Enter: %q", a.query)
	}
	disabled := a.settings.Plugins
	disabled.EnabledIDs = nil
	a.plugins.Configure(registrations, disabled)
	a.query = "jtb"
	a.resultsReady = true
	a.executeSelected(model.Open)
	if a.query != "jtb" || len(find(search.ParseQuery("qyjt"))) != 0 {
		t.Fatal("stale command after disable")
	}
	a.plugins.Configure(registrations, a.settings.Plugins)
	if hits := find(search.ParseQuery("qyjt")); len(hits) != 1 {
		t.Fatalf("command not restored after enable: %v", hits)
	}
	replacement := manifest
	replacement.Commands = []protocol.Command{{ID: "clip", Title: "打开剪贴板历史", Scope: shortcuts.Search, Activation: "showQuery", Query: "clip new"}}
	err := a.plugins.ReplacePackage(id, func() ([]protocol.Registration, error) {
		if len(find(search.ParseQuery("jtb"))) != 0 {
			t.Fatal("replacing plugin was searchable")
		}
		return []protocol.Registration{{Manifest: replacement}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	a.resultsReady = true
	a.executeSelected(model.Open)
	if a.query != "jtb" {
		t.Fatal("old selection invoked a changed command")
	}
	a.results = find(search.ParseQuery("jtb"))
	a.resultsReady = true
	a.executeSelected(model.Open)
	if a.query != "clip new" || len(find(search.ParseQuery("qyjt"))) != 0 {
		t.Fatal("replacement commands not reflected in catalog")
	}
}

func TestSearchCommandInvokesColdPlugin(t *testing.T) {
	a := newLocalizedApp()
	a.plugins = plugin.NewManager()
	const id = "vendor.commands.search"
	dir := testutil.PluginFixture(t, id)
	t.Cleanup(a.plugins.Dispose)
	reg, err := protocol.ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.Plugins.EnabledIDs = []string{id}
	a.plugins.Configure([]protocol.Registration{reg}, a.settings.Plugins)
	a.query = "write marker"
	a.results, err = a.ensureShortcutCache().catalog.Search(context.Background(), search.ParseQuery(a.query), 10)
	if err != nil || len(a.results) != 1 || a.plugins.Statuses()[0].Running {
		t.Fatal("expected a single cold command", err, a.results)
	}
	a.resultsReady = true
	a.executeSelected(model.Open)
	if a.query != "" {
		t.Fatal("search invoke did not dismiss the panel")
	}
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
		data, err := os.ReadFile(filepath.Join(dir, "commands.txt"))
		if err == nil && string(data) == "write\n" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("search command did not execute")
}
