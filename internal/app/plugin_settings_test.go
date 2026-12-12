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

func TestPluginViewDynamicFormBlocksAndEmbeddedSettings(t *testing.T) {
	a := newPluginsApp(t)
	minGap, maxGap, stepGap := 2.0, 40.0, 1.0
	sess := &pluginViewSession{
		id:         "pv-test-settings",
		pluginID:   "official.monitor",
		pluginName: "Monitor",
		embedded:   true,
	}
	vm := protocol.ViewModel{
		ViewID:     "settings",
		Title:      "Monitor Settings",
		Layout:     protocol.ViewLayoutCard,
		Detachable: true,
		ActiveTab:  "taskbar",
		Tabs: []protocol.ViewTab{
			{ID: "float", Title: "Float"},
			{ID: "taskbar", Title: "Taskbar"},
		},
		Blocks: []protocol.ViewBlock{
			{
				Kind:    "grid",
				ID:      "g1",
				Title:   "Taskbar Layout",
				Columns: 2,
				Children: []protocol.ViewBlock{
					{Kind: "control", Control: &protocol.ViewControl{ID: "showTb", Kind: protocol.ControlSwitch, Title: "Enable Taskbar", BoolValue: true}},
					{Kind: "control", Control: &protocol.ViewControl{ID: "gap", Kind: protocol.ControlSlider, Title: "Column Gap", NumberValue: 8, Min: &minGap, Max: &maxGap, Step: &stepGap, Unit: "px"}},
					{Kind: "control", Control: &protocol.ViewControl{
						ID: "items", Kind: protocol.ControlChips, Title: "Visible Items", Span: 2,
						Selected: []string{"cpu", "net"},
						Options:  []protocol.ViewControlOption{{Value: "cpu", Label: "CPU"}, {Value: "mem", Label: "RAM"}, {Value: "net", Label: "Net"}},
					}},
					{Kind: "control", Control: &protocol.ViewControl{
						ID: "order", Kind: protocol.ControlSelect, Title: "Net Order", TextValue: "up_top",
						Options: []protocol.ViewControlOption{{Value: "up_top", Label: "Up on top"}, {Value: "down_top", Label: "Down on top"}},
					}},
					{Kind: "control", Control: &protocol.ViewControl{
						ID: "downColor", Kind: protocol.ControlColor, Title: "Download Color", TextValue: "#4CC2FF",
						Swatches: []string{"#4CC2FF", "#3BD671", "#FFB020"},
					}},
				},
			},
			{
				Kind:      "collapsible",
				ID:        "adv",
				Title:     "Advanced",
				Collapsed: false,
				Children: []protocol.ViewBlock{
					{Kind: "control", Control: &protocol.ViewControl{ID: "offset", Kind: protocol.ControlNumber, Title: "Offset X", NumberValue: 0, Unit: "px"}},
					{Kind: "control", Control: &protocol.ViewControl{ID: "nic", Kind: protocol.ControlText, Title: "Adapter", TextValue: "", Placeholder: "Auto"}},
				},
			},
		},
	}
	sess.syncFromModel(vm)
	a.market.settingsSess = sess
	a.market.settingsSessKey = "official.monitor:1.3.0:settings"

	tt := ui.NewTester(func(c *ui.Context) {
		theme := *c.Theme()
		a.applyUITheme(&theme)
		c.SetTheme(&theme)
		ui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
			a.renderEmbeddedSettingsView(c, &theme, protocol.Manifest{ID: "official.monitor", Name: "Monitor", Version: "1.3.0", SettingsView: "settings"})
		})
	}, 960, 760)
	tt.Frame()
}

func TestPluginViewControlStateSkipsInFlightSliderOverwrite(t *testing.T) {
	sess := &pluginViewSession{
		id:               "pv-slider-test",
		pluginID:         "official.monitor",
		inFlightControls: map[string]bool{"taskbarOffsetX": true},
		lastSliderSent:   map[string]string{"taskbarOffsetX": "120"},
	}
	v := 120.0
	sess.ctrlNums = map[string]*float64{"taskbarOffsetX": &v}
	vm := protocol.ViewModel{
		ViewID: "settings",
		Blocks: []protocol.ViewBlock{
			{Kind: "control", Control: &protocol.ViewControl{ID: "taskbarOffsetX", Kind: protocol.ControlSlider, NumberValue: 8}},
		},
	}
	sess.syncControlState(vm.Blocks)
	if *sess.ctrlNums["taskbarOffsetX"] != 120 {
		t.Fatalf("expected in-flight slider value preserved at 120, got %v", *sess.ctrlNums["taskbarOffsetX"])
	}

	delete(sess.inFlightControls, "taskbarOffsetX")
	sess.syncControlState(vm.Blocks)
	if *sess.ctrlNums["taskbarOffsetX"] != 8 {
		t.Fatalf("expected settled slider value synced to 8, got %v", *sess.ctrlNums["taskbarOffsetX"])
	}
	if _, exists := sess.lastSliderSent["taskbarOffsetX"]; exists {
		t.Fatal("expected lastSliderSent cleared after server sync")
	}
}

func TestPluginViewEmbeddedSettingsErrorShowsRecoveryUI(t *testing.T) {
	a := newPluginsApp(t)
	sess := &pluginViewSession{
		id:         "pv-err-settings",
		pluginID:   "official.monitor",
		pluginName: "Monitor",
		embedded:   true,
		errText:    "插件已退出，没有返回结果",
	}
	a.market.settingsSess = sess
	a.market.settingsSessKey = "official.monitor:1.3.0:settings"

	tt := ui.NewTester(func(c *ui.Context) {
		theme := *c.Theme()
		a.applyUITheme(&theme)
		c.SetTheme(&theme)
		ui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
			a.renderEmbeddedSettingsView(c, &theme, protocol.Manifest{
				ID: "official.monitor", Name: "Monitor", Version: "1.3.0", SettingsView: "settings",
			})
		})
	}, 960, 760)
	tt.Frame()
}

func TestPluginViewControlTextFullWidthAndSyncProtection(t *testing.T) {
	a := newPluginsApp(t)
	sess := &pluginViewSession{
		id:         "pv-text-test",
		pluginID:   "official.english",
		pluginName: "English",
		embedded:   true,
	}
	vm := protocol.ViewModel{
		ViewID: "settings",
		Title:  "English Settings",
		Layout: protocol.ViewLayoutCard,
		Blocks: []protocol.ViewBlock{
			{
				Kind:    "grid",
				ID:      "ai",
				Columns: 2,
				Children: []protocol.ViewBlock{
					{Kind: "control", Control: &protocol.ViewControl{
						ID:          "aiBaseURL",
						Kind:        protocol.ControlText,
						Title:       "AI Base URL",
						Description: "OpenAI-compatible endpoint",
						TextValue:   "https://api.example.com/v1",
						Placeholder: "https://api.openai.com/v1",
						Span:        2,
					}},
				},
			},
		},
	}
	sess.syncFromModel(vm)
	if got := *sess.ctrlTexts["aiBaseURL"]; got != "https://api.example.com/v1" {
		t.Fatalf("initial sync got %q", got)
	}

	// Simulate user typing a trailing space while plugin trims it on echo-back.
	*sess.ctrlTexts["aiBaseURL"] = "https://api.example.com/v1 "
	sess.syncControlState(vm.Blocks)
	if got := *sess.ctrlTexts["aiBaseURL"]; got != "https://api.example.com/v1 " {
		t.Fatalf("expected trailing space preserved while editing, got %q", got)
	}

	// Simulate user typing a new value with trailing space; plugin responds with trimmed value.
	*sess.ctrlTexts["aiBaseURL"] = "https://api.deepseek.com/v1 "
	vmTrimmed := vm
	vmTrimmed.Blocks = []protocol.ViewBlock{
		{
			Kind:    "grid",
			ID:      "ai",
			Columns: 2,
			Children: []protocol.ViewBlock{
				{Kind: "control", Control: &protocol.ViewControl{
					ID:        "aiBaseURL",
					Kind:      protocol.ControlText,
					Title:     "AI Base URL",
					TextValue: "https://api.deepseek.com/v1",
					Span:      2,
				}},
			},
		},
	}
	sess.syncControlState(vmTrimmed.Blocks)
	if got := *sess.ctrlTexts["aiBaseURL"]; got != "https://api.deepseek.com/v1 " {
		t.Fatalf("expected trimmed echo not to strip active trailing space, got %q", got)
	}

	// Simulate server reset (e.g. "Reset Defaults" button clears value to "").
	vmReset := vm
	vmReset.Blocks = []protocol.ViewBlock{
		{
			Kind:    "grid",
			ID:      "ai",
			Columns: 2,
			Children: []protocol.ViewBlock{
				{Kind: "control", Control: &protocol.ViewControl{
					ID:        "aiBaseURL",
					Kind:      protocol.ControlText,
					Title:     "AI Base URL",
					TextValue: "",
					Span:      2,
				}},
			},
		},
	}
	sess.syncControlState(vmReset.Blocks)
	if got := *sess.ctrlTexts["aiBaseURL"]; got != "" {
		t.Fatalf("expected server reset to clear input, got %q", got)
	}

	a.market.settingsSess = sess
	a.market.settingsSessKey = "official.english:1.4.0:settings"
	tt := ui.NewTester(func(c *ui.Context) {
		theme := *c.Theme()
		a.applyUITheme(&theme)
		c.SetTheme(&theme)
		ui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
			a.renderEmbeddedSettingsView(c, &theme, protocol.Manifest{
				ID: "official.english", Name: "English", Version: "1.4.0", SettingsView: "settings",
			})
		})
	}, 960, 760)
	tt.Frame()
}
