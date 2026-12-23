package app

import (
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/core/shortcuts"
)

func TestQueryDeliveryKeepsLatestAcrossGenerations(t *testing.T) {
	var box latestQueryUpdate
	var posted []func()
	var applied []int64
	post := func(fn func()) { posted = append(posted, fn) }
	apply := func(value queryDelivery) { applied = append(applied, value.generation) }
	for i := int64(1); i <= 100; i++ {
		box.publish(queryDelivery{generation: i}, post, apply)
	}
	box.publish(queryDelivery{generation: 4}, post, apply)
	if len(posted) != 1 {
		t.Fatalf("queued %d callbacks for a busy UI", len(posted))
	}
	posted[0]()
	if len(applied) != 1 || applied[0] != 100 {
		t.Fatal("stale result replaced newest query")
	}
	box.publish(queryDelivery{generation: 101}, post, apply)
	if len(posted) != 2 {
		t.Fatal("mailbox did not schedule again after draining")
	}
	posted[1]()
}

func TestQueryDeliveryConcurrentPublish(t *testing.T) {
	var box latestQueryUpdate
	var callback func()
	var wg sync.WaitGroup
	for i := int64(1); i <= 100; i++ {
		wg.Go(func() {
			box.publish(queryDelivery{generation: i}, func(fn func()) { callback = fn }, func(v queryDelivery) {
				if v.generation != 100 {
					t.Error("wrong generation")
				}
			})
		})
	}
	wg.Wait()
	callback()
}

func TestLateProviderMovesDefaultSelectionToFirstResult(t *testing.T) {
	a := newLocalizedApp()
	a.query = "tele"
	a.queryGeneration.Store(1)
	early := model.Result{Entry: model.Entry{ID: "early", Title: "Telegram.lnk"}}
	first := model.Result{Entry: model.Entry{ID: "first", Title: "Telegram"}}
	a.deliverQuery(queryDelivery{generation: 1, query: a.query, update: search.Update{Results: []model.Result{early}}})
	tt := ui.NewTester(a.view, 760, 560)
	a.deliverQuery(queryDelivery{generation: 1, query: a.query, update: search.Update{Results: []model.Result{first, early}}})
	tt.Frame()
	entry, ok := a.selected()
	if !ok || entry.ID != first.Entry.ID {
		t.Fatalf("selected %q after results reordered, want %q", entry.ID, first.Entry.ID)
	}
	firstRow, ok := tt.Find(first.Entry.Title)
	hint, hasHint := tt.Find(a.primaryShortcutHint("search.actions"))
	if !ok || !hasHint || hint.Y < firstRow.Y || hint.Y >= firstRow.Y+firstRow.H {
		t.Fatalf("first result or its action hint is not visible: row=%+v, hint=%+v", firstRow, hint)
	}
}

func TestLateProviderPreservesKeyboardSelection(t *testing.T) {
	a := newLocalizedApp()
	a.query = "tele"
	a.queryGeneration.Store(2)
	first := model.Result{Entry: model.Entry{ID: "one", Title: "Telegram"}}
	second := model.Result{Entry: model.Entry{ID: "two", Title: "Telegram.lnk"}}
	a.deliverQuery(queryDelivery{generation: 2, query: a.query, update: search.Update{Results: []model.Result{first, second}}})
	tt := ui.NewTester(a.view, 760, 560)
	a.input.Focus()
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	newFirst := model.Result{Entry: model.Entry{ID: "three", Title: "Telegram Desktop"}}
	items := []model.Result{newFirst, first, second}
	a.deliverQuery(queryDelivery{generation: 2, query: a.query, update: search.Update{Results: items}})
	if entry, _ := a.selected(); entry.ID != second.Entry.ID {
		t.Fatal("late provider reset user's selection")
	}
	a.deliverQuery(queryDelivery{generation: 1, update: search.Update{}})
	if len(a.results) != 3 {
		t.Fatal("obsolete results applied")
	}
	a.queryGeneration.Store(3)
	a.deliverQuery(queryDelivery{generation: 3, query: a.query, update: search.Update{Results: []model.Result{second, newFirst, first}}})
	if entry, _ := a.selected(); entry.ID != second.Entry.ID || a.chosen != 0 {
		t.Fatal("refresh of the same query did not retain user's selection")
	}
}

func TestNewQueryResetsSelectionAndScrollWithSameResults(t *testing.T) {
	a := newLocalizedApp()
	a.query = "tel"
	a.queryGeneration.Store(1)
	items := []model.Result{
		{Entry: model.Entry{ID: "one", Title: "Telegram"}},
		{Entry: model.Entry{ID: "two", Title: "Telegram.lnk"}},
		{Entry: model.Entry{ID: "three", Title: "Telegram Desktop"}},
		{Entry: model.Entry{ID: "four", Title: "Telegram Web"}},
	}
	a.deliverQuery(queryDelivery{generation: 1, query: a.query, update: search.Update{Results: items}})
	tt := ui.NewTester(a.view, 480, 160)
	a.choose(len(items) - 1)
	tt.Frame()
	if first, _ := a.list.Visible(); first == 0 {
		t.Fatal("test setup did not scroll past the first result")
	}
	a.query = "tele"
	a.queryGeneration.Store(2)
	a.deliverQuery(queryDelivery{generation: 2, query: a.query, update: search.Update{Results: items}})
	tt.Frame()
	if entry, _ := a.selected(); entry.ID != items[0].Entry.ID {
		t.Fatalf("new query selected %q, want %q", entry.ID, items[0].Entry.ID)
	}
	if first, _ := a.list.Visible(); first != 0 {
		t.Fatalf("new query first visible row = %d, want 0", first)
	}
}

func TestActionsStayOnOriginalResultAndCloseWhenInvalidated(t *testing.T) {
	a := newLocalizedApp()
	a.query = "demo"
	early := model.Result{Entry: model.Entry{ID: "early", Title: "Demo", Kind: model.Application, RunElevated: true}}
	late := model.Result{Entry: model.Entry{ID: "late", Title: "Demo 2", Kind: model.Application}}
	send := func(items ...model.Result) {
		a.deliverQuery(queryDelivery{query: a.query, update: search.Update{Results: items}})
	}
	send(early)
	tt := ui.NewTester(a.view, 760, 560)
	a.input.Focus()
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Frame()
	send(late, early)
	if selected, _ := a.selected(); !a.actionsOpen || selected.ID != "early" {
		t.Fatal("late batch changed the menu target")
	}
	early.Entry.RunElevated = false
	send(late, early)
	if selected, _ := a.selected(); a.actionsOpen || selected.RunElevated {
		t.Fatal("stale elevated action survived refresh")
	}
	a.openActions()
	send(late)
	if a.actionsOpen {
		t.Fatal("removed entry retained its menu")
	}
}

func TestDangerousConfirmationExpiresWithSearch(t *testing.T) {
	for name, dismiss := range map[string]func(*App){
		"dismiss": func(a *App) { a.runSearchCommand("search.dismiss") },
		"blur":    (*App).hidePanel,
		"edit":    func(a *App) { a.query = "new"; a.updateResults() },
		"reorder": func(a *App) { a.setResults([]model.Result{{Entry: model.Entry{ID: "other"}}}) },
	} {
		t.Run(name, func(t *testing.T) {
			a := newLocalizedApp()
			a.query = "shutdown"
			a.resultsQuery = a.query
			key := "sys.cmd:" + search.PowerShutdownID
			a.armOrConfirm(key)
			dismiss(a)
			if a.isConfirming(key) {
				t.Fatal("stale confirmation")
			}
		})
	}
}

// A plugin row without actions reports accidental dispatch via a notice.
func TestSearchCompositionKeepsCandidateKeys(t *testing.T) {
	for _, key := range []ui.Key{ui.KeyEnter, ui.KeyK} {
		a := newLocalizedApp()
		a.settings.Shortcuts["search.execute"] = shortcuts.Binding{Keys: []string{"Enter", "Ctrl+Enter"}, Enabled: true}
		a.query = "wei"
		row := model.Result{Entry: model.Entry{ID: "chat", Title: "微信", Kind: model.Plugin}}
		a.deliverQuery(queryDelivery{query: a.query, update: search.Update{Results: []model.Result{row}}})
		tt := ui.NewTester(a.view, 760, 560)
		a.input.Focus()
		tt.Frame()
		tt.Compose("xin", 3)
		if !a.composing {
			t.Fatal("expected an active input method")
		}
		tt.Key(0, ui.KeyEnter)
		tt.Key(ui.Ctrl, key)
		if a.notice != "" || a.actionsOpen || a.query != "wei" {
			t.Errorf("shortcut during composition: key=%v query=%q notice=%q menu=%v", key, a.query, a.notice, a.actionsOpen)
			continue
		}
		tt.Type("信")
		tt.Frame()
		if a.query != "wei信" || a.composing {
			t.Fatalf("commit: query=%q composing=%v", a.query, a.composing)
		}
		a.deliverQuery(queryDelivery{generation: a.queryGeneration.Load(), query: a.query, update: search.Update{Results: a.results}})
		tt.Key(ui.Ctrl, key)
		if a.notice == "" && !a.actionsOpen {
			t.Fatalf("shortcut %v still unavailable after commit", key)
		}
	}
}

func TestRapidInputCannotActOnPreviousResults(t *testing.T) {
	a := newLocalizedApp()
	tt := ui.NewTester(a.view, 760, 560)
	a.input.Focus()
	tt.Frame()
	tt.Type("w")
	row := model.Result{Entry: model.Entry{ID: "old", Title: "Old", Kind: model.Plugin}}
	first := queryDelivery{generation: a.queryGeneration.Load(), query: a.query, update: search.Update{Results: []model.Result{row}}}
	a.deliverQuery(first)
	tt.Type("x")
	tt.Key(ui.Ctrl, ui.KeyK)
	if a.actionsOpen {
		t.Fatal("opened stale actions while waiting for wx")
	}
	tt.Key(0, ui.KeyEnter)
	if a.notice != "" {
		t.Fatal("dispatched stale entry")
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Type("ei信")
	if a.query != "wei信" {
		t.Fatalf("rapid edits: %q", a.query)
	}
	tt.Key(0, ui.KeyEscape)
	if a.query != "" {
		t.Fatal("Escape did not clear the query")
	}
	a.deliverQuery(queryDelivery{generation: a.queryGeneration.Load(), query: ""})
	a.deliverQuery(first)
	if len(a.results) != 0 || a.resultsQuery != "" {
		t.Fatal("late results returned after clearing")
	}
}

func TestPendingClickCannotSwitchTargets(t *testing.T) {
	a := newLocalizedApp()
	a.setResults([]model.Result{{Entry: model.Entry{ID: "old", Kind: model.Plugin}}})
	a.selectResult(0)
	a.pendingOpen = true
	a.setResults([]model.Result{{Entry: model.Entry{ID: "new", Kind: model.Plugin}}})
	if a.pendingOpen {
		t.Fatal("queued click would open the replacement row")
	}
}
