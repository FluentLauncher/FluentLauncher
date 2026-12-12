package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/plugin/protocol"
)

func TestPluginSettingsFlushKeepsLatestEditOnImmediateClose(t *testing.T) {
	a := newPluginsApp(t)
	manifest := protocol.Manifest{ID: "vendor.config", Name: "Configuration", Settings: []protocol.SettingDefinition{{ID: "text", Type: "text", Default: json.RawMessage(`""`)}}}
	a.savePluginSetting(manifest, "text", json.RawMessage(`"older"`))
	a.savePluginSetting(manifest, "text", json.RawMessage(`"latest"`))
	a.flushPluginSettings()
	values, err := a.pluginData.Get(manifest)
	if err != nil || string(values["text"]) != `"latest"` {
		t.Fatal(values, err)
	}
	if len(a.market.configWrites) != 0 {
		t.Fatal("saved edit still pending")
	}
	// Let the old debounce deadline pass: neither stopped nor already queued
	// workers may replace the value flushed during close.
	time.Sleep(450 * time.Millisecond)
	values, err = a.pluginData.Get(manifest)
	if err != nil || string(values["text"]) != `"latest"` {
		t.Fatal("obsolete edit overwrote close flush", values, err)
	}
}

func TestPluginSettingsTwoColumnGroupedLayout(t *testing.T) {
	a := newPluginsApp(t)
	minOp, maxOp := 0.15, 1.0
	manifest := protocol.Manifest{
		ID:      "vendor.grid",
		Name:    "Grid Plugin",
		Version: "1.0.0",
		Settings: []protocol.SettingDefinition{
			{ID: "a", Title: "Enable A", Group: "Display", Type: "bool", Default: json.RawMessage(`true`)},
			{ID: "b", Title: "Opacity", Group: "Display", Type: "number", Min: &minOp, Max: &maxOp, Default: json.RawMessage(`0.75`)},
			{ID: "c", Title: "Mode", Group: "Display", Type: "choice", Options: []string{"card", "compact"}, Default: json.RawMessage(`"card"`)},
			{ID: "d", Title: "Color", Group: "Colors", Type: "text", Description: "Hex color", Default: json.RawMessage(`"#4CC2FF"`)},
		},
	}
	a.market.configKey = manifest.ID + ":" + manifest.Version
	a.market.configValues = map[string]*pluginSettingValue{
		"a": {enabled: true},
		"b": {number: 0.75},
		"c": {text: "card"},
		"d": {text: "#4CC2FF"},
	}
	tt := ui.NewTester(func(c *ui.Context) {
		theme := *c.Theme()
		a.applyUITheme(&theme)
		c.SetTheme(&theme)
		ui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
			a.pluginSettings(c, manifest)
		})
	}, 900, 720)
	tt.Frame()
	if got := pluginSettingNumberStep(manifest.Settings[1]); got != 0.05 {
		t.Fatalf("expected opacity step 0.05, got %v", got)
	}
}
