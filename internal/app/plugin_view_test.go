package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/plugin/protocol"
)

func TestPluginViewLayoutsRenderWithTester(t *testing.T) {
	a := &App{
		settings: settings.Default(),
		pluginWins: map[string]*pluginViewSession{},
	}

	layouts := []protocol.ViewModel{
		{
			ViewID:            "dict",
			Title:             "英语查词",
			Layout:            protocol.ViewLayoutListDetail,
			Detachable:        true,
			SearchPlaceholder: "输入英文单词实时查词…",
			SearchValue:       "implement",
			Tabs: []protocol.ViewTab{
				{ID: "dict", Title: "查词"},
				{ID: "translate", Title: "翻译"},
				{ID: "review", Title: "复习", Badge: "3"},
			},
			ActiveTab:      "dict",
			SelectedItemID: "implement",
			Items: []protocol.ViewListItem{
				{ID: "implement", Title: "implement", Subtitle: "vt. 实施，执行", Badge: "IELTS"},
				{ID: "implementation", Title: "implementation", Subtitle: "n. 实施；履行", Badge: "CET6"},
			},
			Blocks: []protocol.ViewBlock{
				{Kind: "heading", Title: "implement", Subtitle: "/ˈɪmplɪmənt/"},
				{Kind: "badges", Badges: []string{"CET4", "CET6", "IELTS"}},
				{Kind: "buttons", Buttons: []protocol.ViewButton{
					{ID: "play", Title: "朗读发音", Icon: "volume", Tone: "primary", Shortcut: "Ctrl+P"},
					{ID: "save", Title: "加入生词本", Icon: "star", Shortcut: "Ctrl+S"},
				}},
				{Kind: "divider"},
				{Kind: "section", Title: "中文释义", Text: "vt. 实施，执行\nn. 工具"},
			},
			StatusText: "本地词库 80000 词就绪",
		},
		{
			ViewID:           "translate",
			Title:            "整句翻译",
			Layout:           protocol.ViewLayoutSplitIO,
			Detachable:       true,
			InputLabel:       "原文",
			InputPlaceholder: "输入或粘贴英文/中文句子…",
			InputValue:       "Hello world",
			Dropdowns: []protocol.ViewDropdown{
				{ID: "provider", Label: "引擎", Value: "auto", Options: []string{"auto", "edge_free", "google_gtx"}},
			},
			Blocks: []protocol.ViewBlock{
				{Kind: "section", Title: "译文", Text: "你好，世界\n第二行可划选复制", Selectable: true},
				{Kind: "callout", Tone: "info", Title: "提示", Text: "异步推送结果，不会超时"},
			},
		},
		{
			ViewID:                 "review",
			Title:                  "生词复习",
			Layout:                 protocol.ViewLayoutCard,
			Detachable:             true,
			InlineInputLabel:       "拼写自测",
			InlineInputPlaceholder: "输入英文单词按回车校验…",
			InlineInputSubmitID:    "review:spell-check",
			InlineInputSubmitTitle: "校验拼写",
			Blocks: []protocol.ViewBlock{
				{Kind: "heading", Title: "implement", Subtitle: "/ˈɪmplɪmənt/"},
				{Kind: "buttons", Buttons: []protocol.ViewButton{
					{ID: "again", Title: "忘了", Tone: "danger", Shortcut: "1"},
					{ID: "hard", Title: "模糊", Shortcut: "2"},
					{ID: "good", Title: "认识", Tone: "primary", Shortcut: "3"},
				}},
			},
		},
	}

	for _, vm := range layouts {
		sess := &pluginViewSession{
			id:             "pv-test-" + vm.ViewID,
			pluginID:       "official.english",
			pluginName:     "英语查词与生词本",
			dropdownValues: map[string]*string{},
			listHover:      -1,
			listHoverNext:  -1,
		}
		sess.syncFromModel(vm)
		a.panelView = sess

		tester := ui.NewTester(func(c *ui.Context) {
			a.view(c)
		}, 820, 560)
		tester.Frame()
		tester.Frame()

		// Also verify detached window layout rendering at 920x640.
		detachedTester := ui.NewTester(func(c *ui.Context) {
			a.detachedPluginWindowView(c, sess)
		}, 920, 640)
		detachedTester.Frame()
		detachedTester.Frame()
	}

	// Verify async host view update refreshes session state and rejects wrong plugin.
	if err := a.applyHostViewUpdate("other.plugin", a.panelView.id, protocol.ViewModel{ViewID: "review"}); err == nil {
		t.Fatal("expected error when another plugin attempts to update view session")
	}
	if err := a.applyHostViewUpdate("official.english", a.panelView.id, protocol.ViewModel{
		ViewID:     "review",
		Title:      "已异步更新",
		Layout:     protocol.ViewLayoutCard,
		StatusText: "推送成功",
	}); err != nil {
		t.Fatalf("applyHostViewUpdate failed: %v", err)
	}
	if a.panelView.view.Title != "已异步更新" || a.panelView.view.StatusText != "推送成功" {
		t.Fatalf("view model not updated: %+v", a.panelView.view)
	}
}

func TestParseViewShortcut(t *testing.T) {
	mods, key, ok := parseViewShortcut("Ctrl+P")
	if !ok || mods != ui.Ctrl || key != ui.KeyP {
		t.Fatalf("unexpected Ctrl+P parse: mods=%v key=%v ok=%v", mods, key, ok)
	}
	mods, key, ok = parseViewShortcut("Space")
	if !ok || mods != 0 || key != ui.KeySpace {
		t.Fatalf("unexpected Space parse: mods=%v key=%v ok=%v", mods, key, ok)
	}
	mods, key, ok = parseViewShortcut("1")
	if !ok || mods != 0 || key != ui.Key1 {
		t.Fatalf("unexpected 1 parse: mods=%v key=%v ok=%v", mods, key, ok)
	}
	mods, key, ok = parseViewShortcut("Ctrl+Enter")
	if !ok || mods != ui.Ctrl || key != ui.KeyEnter {
		t.Fatalf("unexpected Ctrl+Enter parse: mods=%v key=%v ok=%v", mods, key, ok)
	}
}

func TestPluginViewListStepAndShortcutLookup(t *testing.T) {
	a := &App{settings: settings.Default()}
	sess := &pluginViewSession{
		view: protocol.ViewModel{
			SelectedItemID: "a",
			Items: []protocol.ViewListItem{
				{ID: "a", Title: "apple"},
				{ID: "b", Title: "banana"},
				{ID: "c", Title: "cherry"},
			},
			HeaderActions: []protocol.ViewButton{
				{ID: "trans:run", Title: "翻译", Shortcut: "Ctrl+Enter"},
			},
		},
	}
	if !a.stepPluginViewListSelection(sess, 1) || sess.view.SelectedItemID != "b" {
		t.Fatalf("expected step down to b, got %q", sess.view.SelectedItemID)
	}
	if !a.stepPluginViewListSelection(sess, -1) || sess.view.SelectedItemID != "a" {
		t.Fatalf("expected step up to a, got %q", sess.view.SelectedItemID)
	}
	if !a.stepPluginViewListSelection(sess, -1) || sess.view.SelectedItemID != "c" {
		t.Fatalf("expected wrap around to c, got %q", sess.view.SelectedItemID)
	}
	if id := findViewShortcutButton(sess.view, "Ctrl+Enter"); id != "trans:run" {
		t.Fatalf("expected trans:run, got %q", id)
	}
}
