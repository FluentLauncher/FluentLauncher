package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/plugin/protocol"
)

func TestPluginViewLayoutsRenderWithTester(t *testing.T) {
	a := &App{
		settings:   settings.Default(),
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
				{Kind: "heading", Title: "implement", Subtitle: "/ˈɪmplɪmənt/", Badges: []string{"10次"}, Muted: "已查询 10 次"},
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

func englishTranslateSampleView() protocol.ViewModel {
	return protocol.ViewModel{
		ViewID:     "translate",
		Title:      "多语种翻译",
		Layout:     protocol.ViewLayoutSplitIO,
		Detachable: true,
		StatusText: "引擎：auto · 自动检测 → 智能中英 · 语音：Edge 在线 · Ctrl+Enter 立即翻译",
		Tabs: []protocol.ViewTab{
			{ID: "dict", Title: "查词"},
			{ID: "translate", Title: "翻译"},
			{ID: "review", Title: "复习", Badge: "3"},
			{ID: "notebook", Title: "生词本", Badge: "12"},
		},
		ActiveTab:        "translate",
		InputLabel:       "原文（支持多行粘贴 · Ctrl+Enter 立即翻译）",
		InputPlaceholder: "输入或粘贴任意语种文本（如中文、英文、日文、韩文…）",
		InputValue:       "东东",
		Dropdowns: []protocol.ViewDropdown{
			{ID: "source", Label: "源语言", Value: "自动检测", Options: []string{"自动检测", "简体中文", "英语", "日语", "韩语"}},
			{ID: "target", Label: "目标语言", Value: "智能中英", Options: []string{"智能中英", "简体中文", "英语", "日语", "韩语"}},
			{ID: "provider", Label: "引擎", Value: "auto", Options: []string{"auto", "edge_free", "google_gtx", "ai_llm"}},
		},
		HeaderActions: []protocol.ViewButton{
			{ID: "trans:toggle-compare", Title: "对比", Icon: "swap", Tone: "subtle"},
			{ID: "trans:swap", Title: "互换", Icon: "swap", Tone: "subtle"},
			{ID: "trans:run", Title: "翻译", Icon: "refresh", Tone: "primary", Shortcut: "Ctrl+Enter"},
		},
		Blocks: []protocol.ViewBlock{
			{Kind: "section", Title: "译文（Bing 免费 · 简体中文 → 英语）", Text: "Dongdong", Selectable: true},
			{Kind: "buttons", Buttons: []protocol.ViewButton{
				{ID: "trans:play-dst", Title: "朗读译文", Icon: "volume", Tone: "primary", Shortcut: "Ctrl+P"},
				{ID: "trans:play-src", Title: "朗读原文", Icon: "volume"},
				{ID: "trans:ai-polish", Title: "AI 润色", Icon: "book"},
				{ID: "trans:copy", Title: "复制译文", Icon: "copy", Shortcut: "Ctrl+C"},
				{ID: "trans:save", Title: "收藏句段", Icon: "star", Shortcut: "Ctrl+S"},
				{ID: "trans:copy-both", Title: "复制双语", Icon: "copy", Tone: "subtle"},
			}},
			{Kind: "divider"},
			{Kind: "callout", Tone: "warning", Title: "AI 多风格润色不可用", Text: "请先在插件设置中填写 AI 大模型 BaseURL、API Key 和模型名，即可解锁口语/商务/学术多风格润色。"},
		},
	}
}

func rectsOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W-0.5 && a.X+a.W > b.X+0.5 && a.Y < b.Y+b.H-0.5 && a.Y+a.H > b.Y+0.5
}

func TestPluginViewCompactLayoutNoOverlapOrClip(t *testing.T) {
	vm := englishTranslateSampleView()
	viewports := []struct {
		name          string
		width, height int
		detached      bool
	}{
		{"min-480x320", 480, 320, false},
		{"compact-640x360", 640, 360, false},
		{"short-760x380", 760, 380, false},
		{"default-760x560", 760, 560, false},
		{"large-font", 920, 640, false},
		{"detached-920x640", 920, 640, true},
	}

	for _, vp := range viewports {
		t.Run(vp.name, func(t *testing.T) {
			a := &App{
				settings:   settings.Default(),
				pluginWins: map[string]*pluginViewSession{},
			}
			sess := &pluginViewSession{
				id:             "pv-compact-" + vp.name,
				pluginID:       "official.english",
				pluginName:     "英语查词与生词本",
				dropdownValues: map[string]*string{},
				listHover:      -1,
				listHoverNext:  -1,
			}
			if vp.name == "large-font" {
				a.settings.Theme.FontSize = 21
			}
			sess.syncFromModel(vm)
			a.panelView = sess

			tt := ui.NewTester(func(c *ui.Context) {
				if vp.detached {
					a.detachedPluginWindowView(c, sess)
				} else {
					a.view(c)
				}
			}, vp.width, vp.height)
			tt.Frame()
			tt.Frame()

			controls := []string{"查词", "复习", "生词本", "源语言", "目标语言", "引擎", "对比", "互换"}
			if !vp.detached {
				controls = append([]string{"返回搜索"}, controls...)
				controls = append(controls, "独立窗口")
			}

			rects := make([]ui.Rect, 0, len(controls))
			for _, label := range controls {
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("%s: control %q not found", vp.name, label)
				}
				if r.W <= 0 || r.H <= 0 {
					t.Fatalf("%s: control %q has empty bounds %+v", vp.name, label, r)
				}
				if r.X < -0.5 || r.X+r.W > float32(vp.width)+0.5 {
					t.Fatalf("%s: control %q clipped horizontally: %+v (width=%d)", vp.name, label, r, vp.width)
				}
				for j, prev := range rects {
					if rectsOverlap(prev, r) {
						t.Fatalf("%s: controls %q (%+v) and %q (%+v) overlap", vp.name, controls[j], prev, label, r)
					}
				}
				rects = append(rects, r)
			}

			// Verify both source input and translation output are visible at scroll top.
			inRect, ok := tt.Find(vm.InputLabel)
			if !ok || inRect.H <= 0 || inRect.H > 120 {
				t.Fatalf("%s: source input missing or oversized: ok=%v rect=%+v", vp.name, ok, inRect)
			}
			outRect, ok := tt.Find("译文（Bing 免费 · 简体中文 → 英语）")
			if !ok || outRect.H <= 0 {
				t.Fatalf("%s: translation output missing: ok=%v rect=%+v", vp.name, ok, outRect)
			}
			if vp.height >= 360 && outRect.Y+outRect.H > float32(vp.height)-20 {
				t.Fatalf("%s: translation output pushed below fold: out=%+v height=%d", vp.name, outRect, vp.height)
			}
		})
	}
}

// Opt-in visual render helper for inspecting compact and standard plugin views.
func TestPluginViewRenderPreviews(t *testing.T) {
	dir := os.Getenv("FL_TEST_RENDER_DIR")
	if dir == "" {
		t.Skip("set FL_TEST_RENDER_DIR to export UI previews")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	vm := englishTranslateSampleView()
	for _, vp := range []struct {
		name          string
		width, height int
	}{
		{"translate-480x320", 480, 320},
		{"translate-680x360", 680, 360},
		{"translate-760x560", 760, 560},
	} {
		a := &App{
			settings:   settings.Default(),
			pluginWins: map[string]*pluginViewSession{},
		}
		sess := &pluginViewSession{
			id:             "pv-render-" + vp.name,
			pluginID:       "official.english",
			pluginName:     "英语查词与生词本",
			dropdownValues: map[string]*string{},
			listHover:      -1,
			listHoverNext:  -1,
		}
		sess.syncFromModel(vm)
		a.panelView = sess

		img := ui.Render(func(c *ui.Context) {
			theme := ui.DarkTheme()
			c.SetTheme(theme)
			a.view(c)
		}, vp.width, vp.height, 1.5)
		file, err := os.Create(filepath.Join(dir, vp.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		encodeErr := png.Encode(file, img)
		closeErr := file.Close()
		if encodeErr != nil {
			t.Fatal(encodeErr)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
	}
}

func TestPluginViewListKeyboardScrollAndMouseFocus(t *testing.T) {
	items := make([]protocol.ViewListItem, 24)
	for i := range items {
		word := fmt.Sprintf("word-%02d", i)
		items[i] = protocol.ViewListItem{
			ID:       word,
			Title:    word,
			Subtitle: fmt.Sprintf("n. 释义 %02d", i),
		}
	}
	vm := protocol.ViewModel{
		ViewID:            "dict",
		Title:             "英语查词",
		Layout:            protocol.ViewLayoutListDetail,
		Detachable:        true,
		SearchPlaceholder: "输入英文单词实时查词…",
		SearchValue:       "word",
		Tabs: []protocol.ViewTab{
			{ID: "dict", Title: "查词"},
			{ID: "translate", Title: "翻译"},
		},
		ActiveTab:      "dict",
		SelectedItemID: items[0].ID,
		Items:          items,
		Blocks: []protocol.ViewBlock{
			{Kind: "heading", Title: "word-00", Subtitle: "/wɜːd/"},
			{Kind: "buttons", Buttons: []protocol.ViewButton{
				{ID: "play", Title: "美音", Icon: "volume", Tone: "primary", Shortcut: "Ctrl+P"},
			}},
		},
		StatusText: "↑/↓ 切词",
	}

	a := &App{
		settings:   settings.Default(),
		pluginWins: map[string]*pluginViewSession{},
	}
	sess := &pluginViewSession{
		id:                "pv-scroll-test",
		pluginID:          "official.english",
		pluginName:        "英语查词与生词本",
		dropdownValues:    map[string]*string{},
		listHover:         -1,
		listHoverNext:     -1,
		needsInitialFocus: true,
	}
	sess.syncFromModel(vm)
	a.panelView = sess

	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
	}, 760, 420)
	tt.Frame()
	tt.Frame()

	first0, last0 := sess.listState.Visible()
	if first0 != 0 || last0 <= 0 || last0 >= len(items)-1 {
		t.Fatalf("expected scrollable list starting at 0, got visible [%d, %d] of %d", first0, last0, len(items))
	}

	// 1. Step down past the initial viewport from the focused search box:
	// selection must move and the list must scroll to keep the chosen item visible.
	stepsPastFold := last0 + 4
	for i := 0; i < stepsPastFold; i++ {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	wantID := items[stepsPastFold].ID
	if sess.view.SelectedItemID != wantID {
		t.Fatalf("after %d Down presses, expected selected %q, got %q", stepsPastFold, wantID, sess.view.SelectedItemID)
	}
	first1, last1 := sess.listState.Visible()
	if first1 <= first0 || stepsPastFold < first1 || stepsPastFold > last1 {
		t.Fatalf("list did not scroll to keep %d visible: visible=[%d,%d] (initial=[%d,%d])",
			stepsPastFold, first1, last1, first0, last0)
	}

	// 2. Click a visible row with the mouse, then immediately press Down/Up/PageDown:
	// keyboard navigation must keep switching items and scrolling instead of only scrolling.
	clickIdx := first1 + 1
	if _, ok := tt.Find(items[clickIdx].Title); !ok {
		t.Fatalf("expected visible row %q to be findable", items[clickIdx].Title)
	}
	tt.Click(items[clickIdx].Title)
	tt.Frame()
	if sess.view.SelectedItemID != items[clickIdx].ID {
		t.Fatalf("after clicking row %d, expected selected %q, got %q", clickIdx, items[clickIdx].ID, sess.view.SelectedItemID)
	}

	for i := 0; i < 6; i++ {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	wantAfterClick := clickIdx + 6
	if sess.view.SelectedItemID != items[wantAfterClick].ID {
		t.Fatalf("after mouse select + 6 Down keys, expected %q, got %q", items[wantAfterClick].ID, sess.view.SelectedItemID)
	}
	first2, last2 := sess.listState.Visible()
	if wantAfterClick < first2 || wantAfterClick > last2 {
		t.Fatalf("after mouse select + Down keys, selected %d not in visible [%d,%d]", wantAfterClick, first2, last2)
	}

	// Press PageUp and verify it moves up and stays visible.
	tt.Key(0, ui.KeyPageUp)
	tt.Frame()
	afterPageUp := sess.selectedListIndex()
	if afterPageUp >= wantAfterClick {
		t.Fatalf("expected PageUp to move selection up from %d, got %d", wantAfterClick, afterPageUp)
	}
	first3, last3 := sess.listState.Visible()
	if afterPageUp < first3 || afterPageUp > last3 {
		t.Fatalf("after PageUp, selected %d not in visible [%d,%d]", afterPageUp, first3, last3)
	}

	// 3. Click a detail action button (moving focus out of both search box and list),
	// then press Up/Down and verify list navigation still works.
	if _, ok := tt.Find("美音"); !ok {
		t.Fatal("expected detail button '美音' to be findable")
	}
	tt.Click("美音")
	tt.Frame()

	prevIdx := sess.selectedListIndex()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if got := sess.selectedListIndex(); got != prevIdx+1 {
		t.Fatalf("after clicking detail button + Down, expected index %d, got %d", prevIdx+1, got)
	}
}

func TestSameDetachedViewSlot(t *testing.T) {
	if sameDetachedViewSlot("settings", "moyu-hub") {
		t.Fatal("settings window must not be reused when opening a hub view")
	}
	if sameDetachedViewSlot("moyu-hub", "settings") {
		t.Fatal("hub window must not be reused when opening settings")
	}
	if !sameDetachedViewSlot("settings", "settings") {
		t.Fatal("settings window should be reused for settings")
	}
	if !sameDetachedViewSlot("moyu-hub", "moyu-reader-toc") {
		t.Fatal("hub window should be reused for hub/reader alias views")
	}
}
