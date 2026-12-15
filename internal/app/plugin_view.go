package app

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/plugin/protocol"
	"fluentlauncher/locales"
)

var pluginViewIcons = map[string]*ui.SVG{
	"back":        ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m15 18-6-6 6-6"/></svg>`)),
	"window":      ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/></svg>`)),
	"pin":         ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/></svg>`)),
	"volume":      ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14"/></svg>`)),
	"star":        ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>`)),
	"star-filled": ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>`)),
	"copy":        ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/></svg>`)),
	"refresh":     ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`)),
	"external":    ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" x2="21" y1="14" y2="3"/></svg>`)),
	"download":    ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" x2="12" y1="15" y2="3"/></svg>`)),
	"swap":        ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m16 3 4 4-4 4"/><path d="M20 7H4"/><path d="m8 21-4-4 4-4"/><path d="M4 17h16"/></svg>`)),
	"check":       ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>`)),
	"trash":       ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>`)),
	"book":        ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H19a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H6.5a1 1 0 0 1 0-5H20"/></svg>`)),
}

// pluginViewSession holds all UI state for one open plugin view, either hosted
// inline inside the launcher panel or in a detached native MyGo window.
type pluginViewSession struct {
	id         string
	pluginID   string
	pluginName string
	view       protocol.ViewModel
	detached   bool
	embedded   bool
	pinned     bool
	win        *mygo.Window
	errText    string
	busy       bool

	searchText        string
	searchHandle      ui.Handle
	inputText         string
	inputHandle       ui.Handle
	inlineText        string
	inlineHandle      ui.Handle
	dropdownValues    map[string]*string
	selectableTexts   map[string]*string
	ctrlBools             map[string]*bool
	ctrlNums              map[string]*float64
	ctrlTexts             map[string]*string
	lastSyncedCtrlTexts   map[string]string
	ctrlCollapsibles      map[string]*bool
	inFlightControls      map[string]bool
	pendingControlChanges map[string]string
	lastSliderSent        map[string]string
	listState             ui.ListState
	listHover         int
	listHoverNext     int
	detailScroll      ui.ScrollState
	lastSyncedSearch  string
	lastSyncedInput   string
	lastSyncedInline  string
	searchInFlight    bool
	pendingSearch     *string
	inputInFlight     bool
	pendingInput      *string
	inputDebounce     *time.Timer
	needsInitialFocus bool
}

func (s *pluginViewSession) stopTimers() {
	if s.inputDebounce != nil {
		s.inputDebounce.Stop()
		s.inputDebounce = nil
	}
	s.pendingInput = nil
	s.pendingSearch = nil
}

func (s *pluginViewSession) listIndexByID(id string) int {
	if id == "" {
		return -1
	}
	for i, it := range s.view.Items {
		if it.ID == id {
			return i
		}
	}
	return -1
}

func (s *pluginViewSession) selectedListIndex() int {
	if len(s.view.Items) == 0 {
		return -1
	}
	if idx := s.listIndexByID(s.view.SelectedItemID); idx >= 0 {
		return idx
	}
	return 0
}

func (s *pluginViewSession) syncFromModel(vm protocol.ViewModel) {
	prevViewID := s.view.ViewID
	prevTab := s.view.ActiveTab
	prevSelectedID := s.view.SelectedItemID
	s.view = vm
	s.errText = ""
	if s.dropdownValues == nil {
		s.dropdownValues = map[string]*string{}
	}
	if s.selectableTexts == nil {
		s.selectableTexts = map[string]*string{}
	}
	for _, dd := range vm.Dropdowns {
		val := dd.Value
		if ptr, ok := s.dropdownValues[dd.ID]; ok {
			*ptr = val
		} else {
			s.dropdownValues[dd.ID] = &val
		}
	}
	viewChanged := prevViewID != vm.ViewID || prevTab != vm.ActiveTab
	if viewChanged {
		s.listState = ui.ListState{}
		s.detailScroll.X = 0
		s.detailScroll.Y = 0
		s.needsInitialFocus = true
		clear(s.lastSyncedCtrlTexts)
	}
	// Sync search/input values when switching views/tabs or when the plugin
	// explicitly pushed a new value while no local edit is in flight or pending.
	if viewChanged || (!s.searchInFlight && s.pendingSearch == nil && vm.SearchValue != s.lastSyncedSearch) {
		s.searchText = vm.SearchValue
		s.lastSyncedSearch = vm.SearchValue
	}
	if viewChanged || (!s.inputInFlight && s.pendingInput == nil && s.inputDebounce == nil && vm.InputValue != s.lastSyncedInput) {
		s.inputText = vm.InputValue
		s.lastSyncedInput = vm.InputValue
	}
	if viewChanged || vm.InlineInputValue != s.lastSyncedInline || vm.InlineInputSubmitID == "" {
		s.inlineText = vm.InlineInputValue
		s.lastSyncedInline = vm.InlineInputValue
	}
	if len(vm.Items) > 0 && vm.SelectedItemID != "" && (viewChanged || vm.SelectedItemID != prevSelectedID) {
		if idx := s.listIndexByID(vm.SelectedItemID); idx >= 0 {
			if idx > 0 || !viewChanged {
				s.listState.ScrollIntoView(idx)
			}
		}
		if !viewChanged && prevSelectedID != "" {
			s.detailScroll.Y = 0
		}
	}
	s.syncControlState(vm.Blocks)
}

func (s *pluginViewSession) invalidate(panel *mygo.Window) {
	if s.detached && s.win != nil {
		s.win.Invalidate()
		return
	}
	if panel != nil {
		panel.Invalidate()
	}
}

func (a *App) invalidateViewSession(s *pluginViewSession) {
	if s == nil {
		return
	}
	if s.embedded {
		if a.settingsWin != nil {
			a.settingsWin.Invalidate()
		}
		return
	}
	s.invalidate(a.panel)
}

func (a *App) nextPluginViewSessionID() string {
	return fmt.Sprintf("pv-%d", a.viewSeq.Add(1))
}

func (a *App) findPluginViewSession(sessionID string) *pluginViewSession {
	if a.panelView != nil && a.panelView.id == sessionID {
		return a.panelView
	}
	if a.market.settingsSess != nil && a.market.settingsSess.id == sessionID {
		return a.market.settingsSess
	}
	if a.pluginWins != nil {
		if sess, ok := a.pluginWins[sessionID]; ok {
			return sess
		}
	}
	return nil
}

// openPluginView starts a declarative plugin view either inside the launcher
// panel or directly inside a detached native window.
func (a *App) openPluginView(pluginID, viewID string, params map[string]string, detached bool) {
	if a.plugins == nil || pluginID == "" || viewID == "" {
		return
	}
	pluginName := pluginID
	if reg, ok := a.plugins.Registration(pluginID); ok && reg.Manifest.Name != "" {
		pluginName = reg.Manifest.Name
	}

	// If opening in the panel, replace any previous inline panel view.
	if !detached && a.panelView != nil {
		a.closePluginViewSession(a.panelView, false)
	}

	// If opening detached and a detached window already exists for this plugin, reuse it.
	if detached && a.pluginWins != nil {
		for _, existing := range a.pluginWins {
			if existing.pluginID == pluginID && existing.win != nil {
				existing.busy = true
				existing.win.Show()
				existing.win.Focus()
				sid := existing.id
				go a.fetchOpenViewInto(existing.pluginID, sid, viewID, params)
				return
			}
		}
	}

	sess := &pluginViewSession{
		id:         a.nextPluginViewSessionID(),
		pluginID:   pluginID,
		pluginName: pluginName,
		detached:   detached,
		busy:       true,
		view: protocol.ViewModel{
			ViewID:     viewID,
			Title:      pluginName,
			Layout:     protocol.ViewLayoutListDetail,
			Detachable: true,
			Loading:    true,
		},
		dropdownValues:    map[string]*string{},
		listHover:         -1,
		listHoverNext:     -1,
		needsInitialFocus: true,
	}

	if detached {
		a.hidePanel()
		a.attachDetachedWindow(sess)
	} else {
		a.actionsOpen = false
		a.promptOpen = false
		a.panelView = sess
		a.show()
		if a.panel != nil {
			a.panel.Invalidate()
		}
	}

	go a.fetchOpenViewInto(pluginID, sess.id, viewID, params)
}

func (a *App) fetchOpenViewInto(pluginID, sessionID, viewID string, params map[string]string) {
	vm, err := a.plugins.OpenView(context.Background(), pluginID, protocol.ViewOpenRequest{
		SessionID: sessionID,
		ViewID:    viewID,
		Params:    params,
	})
	a.publishUpdate(func() {
		sess := a.findPluginViewSession(sessionID)
		if sess == nil {
			// Closed before response arrived; notify plugin to clean up.
			go a.plugins.CloseView(context.Background(), pluginID, sessionID)
			return
		}
		sess.busy = false
		if err != nil {
			sess.view.Loading = false
			sess.errText = err.Error()
			a.invalidateViewSession(sess)
			return
		}
		sess.syncFromModel(vm)
		if sess.detached && sess.win != nil && vm.Title != "" {
			sess.win.SetTitle(sess.pluginName + " · " + vm.Title)
		}
		a.invalidateViewSession(sess)
	})
}

func (a *App) attachDetachedWindow(sess *pluginViewSession) {
	if a.pluginWins == nil {
		a.pluginWins = map[string]*pluginViewSession{}
	}
	sess.detached = true
	title := sess.pluginName
	if sess.view.Title != "" && sess.view.Title != sess.pluginName {
		title = sess.pluginName + " · " + sess.view.Title
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Hidden:            true,
		Title:             title,
		Width:             920,
		Height:            640,
		MinWidth:          640,
		MinHeight:         460,
		Transparent:       true,
		Vibrancy:          mygo.VibrancyMica,
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		AlwaysOnTop:       sess.pinned,
		StateKey:          "plugin-view:" + sess.pluginID,
		Content: ui.View(func(c *ui.Context) {
			a.detachedPluginWindowView(c, sess)
		}),
	})
	a.clampToWorkArea(win)
	if icon := windowIconPNG(); icon != nil {
		_ = win.SetIcon(icon)
	}
	sess.win = win
	a.pluginWins[sess.id] = sess
	win.OnClose(func(*mygo.CloseEvent) {
		sess.stopTimers()
		if a.pluginWins != nil && a.pluginWins[sess.id] == sess {
			delete(a.pluginWins, sess.id)
		}
		sess.win = nil
		if a.plugins != nil {
			go a.plugins.CloseView(context.Background(), sess.pluginID, sess.id)
		}
	})
	a.applyWindowBackdrop(win, a.displayTheme())
	win.Show()
	win.Focus()
}

// detachPanelView pops the currently open inline plugin view out into a
// standalone native window while preserving its exact sessionID and live state.
func (a *App) detachPanelView() {
	sess := a.panelView
	if sess == nil {
		return
	}
	a.panelView = nil
	// Reset widget handles so the new window binds fresh window-scoped handles.
	sess.searchHandle = ui.Handle{}
	sess.inputHandle = ui.Handle{}
	sess.inlineHandle = ui.Handle{}
	sess.listState = ui.ListState{}
	sess.detailScroll = ui.ScrollState{}
	sess.needsInitialFocus = true
	a.hidePanel()
	a.attachDetachedWindow(sess)
}

func (a *App) closePluginViewSession(sess *pluginViewSession, refocusSearch bool) {
	if sess == nil {
		return
	}
	sess.stopTimers()
	if sess.detached {
		if sess.win != nil {
			sess.win.Close()
		} else if a.pluginWins != nil {
			delete(a.pluginWins, sess.id)
			if a.plugins != nil {
				go a.plugins.CloseView(context.Background(), sess.pluginID, sess.id)
			}
		}
		return
	}
	if a.panelView == sess {
		a.panelView = nil
	}
	if a.plugins != nil {
		go a.plugins.CloseView(context.Background(), sess.pluginID, sess.id)
	}
	if refocusSearch {
		a.input.Focus()
	}
	if a.panel != nil {
		a.panel.Invalidate()
	}
}

func (a *App) handlePluginStopped(pluginID string) {
	a.publishUpdate(func() {
		if a.panelView != nil && a.panelView.pluginID == pluginID {
			a.panelView = nil
			a.input.Focus()
			if a.panel != nil {
				a.panel.Invalidate()
			}
		}
		if a.market.settingsSess != nil && a.market.settingsSess.pluginID == pluginID {
			a.market.settingsSess = nil
			a.market.settingsSessKey = ""
			if a.settingsWin != nil {
				a.settingsWin.Invalidate()
			}
		}
		for id, sess := range a.pluginWins {
			if sess.pluginID == pluginID {
				delete(a.pluginWins, id)
				if sess.win != nil {
					win := sess.win
					sess.win = nil
					win.Close()
				}
			}
		}
	})
}

func (a *App) closeAllPluginViews() {
	a.closeEmbeddedSettingsView()
	if a.panelView != nil {
		sess := a.panelView
		sess.stopTimers()
		a.panelView = nil
		if a.plugins != nil {
			go a.plugins.CloseView(context.Background(), sess.pluginID, sess.id)
		}
	}
	for id, sess := range a.pluginWins {
		sess.stopTimers()
		delete(a.pluginWins, id)
		if sess.win != nil {
			win := sess.win
			sess.win = nil
			win.Close()
		}
	}
}

func (a *App) applyHostViewUpdate(pluginID, sessionID string, vm protocol.ViewModel) error {
	sess := a.findPluginViewSession(sessionID)
	if sess == nil {
		return serviceError("unavailable", "view session is not active")
	}
	if sess.pluginID != pluginID {
		return serviceError("not_declared", "view session belongs to another plugin")
	}
	sess.busy = false
	sess.syncFromModel(vm)
	if sess.detached && sess.win != nil && vm.Title != "" {
		sess.win.SetTitle(sess.pluginName + " · " + vm.Title)
	}
	a.invalidateViewSession(sess)
	return nil
}

func (a *App) applyHostViewClose(pluginID, sessionID string) error {
	sess := a.findPluginViewSession(sessionID)
	if sess == nil {
		return nil
	}
	if sess.pluginID != pluginID {
		return serviceError("not_declared", "view session belongs to another plugin")
	}
	a.closePluginViewSession(sess, true)
	return nil
}

// dispatchCoalescedControlChange keeps at most one in-flight ViewEventChange
// per control on a session, coalescing intermediate drag updates (such as
// sliders) so rapid mouse motion cannot flood the plugin RPC queue or cause
// out-of-order responses to snap the thumb backward.
func (a *App) dispatchCoalescedControlChange(sess *pluginViewSession, targetID, value string) {
	if sess == nil || a.plugins == nil || targetID == "" {
		return
	}
	if sess.inFlightControls == nil {
		sess.inFlightControls = map[string]bool{}
	}
	if sess.pendingControlChanges == nil {
		sess.pendingControlChanges = map[string]string{}
	}
	if sess.inFlightControls[targetID] {
		sess.pendingControlChanges[targetID] = value
		return
	}
	sess.inFlightControls[targetID] = true
	pluginID := sess.pluginID
	sessionID := sess.id
	viewID := sess.view.ViewID
	go func() {
		res, err := a.plugins.SendViewEvent(context.Background(), pluginID, protocol.ViewEvent{
			SessionID: sessionID,
			ViewID:    viewID,
			Type:      protocol.ViewEventChange,
			TargetID:  targetID,
			Value:     value,
		})
		a.publishUpdate(func() {
			current := a.findPluginViewSession(sessionID)
			if current == nil {
				return
			}
			delete(current.inFlightControls, targetID)
			if err != nil {
				delete(current.pendingControlChanges, targetID)
				current.busy = false
				current.errText = err.Error()
				a.invalidateViewSession(current)
				return
			}
			if pendingVal, hasMore := current.pendingControlChanges[targetID]; hasMore {
				delete(current.pendingControlChanges, targetID)
				a.dispatchCoalescedControlChange(current, targetID, pendingVal)
				return
			}
			current.busy = false
			if res.Close {
				a.closePluginViewSession(current, true)
				return
			}
			if res.View != nil {
				current.syncFromModel(*res.View)
				if current.detached && current.win != nil && res.View.Title != "" {
					current.win.SetTitle(current.pluginName + " · " + res.View.Title)
				}
			}
			a.invalidateViewSession(current)
		})
	}()
}

const pluginViewInputDebounce = 100 * time.Millisecond

// dispatchCoalescedSearch keeps at most one ViewEventSearch RPC in flight per
// session, collapsing intermediate keystrokes into the latest query.
func (a *App) dispatchCoalescedSearch(sess *pluginViewSession, value string) {
	if sess == nil || a.plugins == nil {
		return
	}
	if sess.searchInFlight {
		cp := value
		sess.pendingSearch = &cp
		return
	}
	sess.searchInFlight = true
	pluginID := sess.pluginID
	sessionID := sess.id
	viewID := sess.view.ViewID
	go func() {
		res, err := a.plugins.SendViewEvent(context.Background(), pluginID, protocol.ViewEvent{
			SessionID: sessionID,
			ViewID:    viewID,
			Type:      protocol.ViewEventSearch,
			TargetID:  "search",
			Value:     value,
		})
		a.publishUpdate(func() {
			current := a.findPluginViewSession(sessionID)
			if current == nil {
				return
			}
			current.searchInFlight = false
			if err != nil {
				current.pendingSearch = nil
				current.busy = false
				current.errText = err.Error()
				a.invalidateViewSession(current)
				return
			}
			if current.pendingSearch != nil {
				nextVal := *current.pendingSearch
				current.pendingSearch = nil
				a.dispatchCoalescedSearch(current, nextVal)
				return
			}
			current.busy = false
			if res.Close {
				a.closePluginViewSession(current, true)
				return
			}
			if res.View != nil {
				current.syncFromModel(*res.View)
				if current.detached && current.win != nil && res.View.Title != "" {
					current.win.SetTitle(current.pluginName + " · " + res.View.Title)
				}
			}
			a.invalidateViewSession(current)
		})
	}()
}

// dispatchCoalescedInput debounces multi-line ViewEventInput edits on the host
// side and keeps at most one RPC in flight so rapid typing never stalls or snaps back.
func (a *App) dispatchCoalescedInput(sess *pluginViewSession, value string) {
	if sess == nil || a.plugins == nil {
		return
	}
	cp := value
	sess.pendingInput = &cp
	if sess.inputDebounce != nil {
		sess.inputDebounce.Reset(pluginViewInputDebounce)
		return
	}
	sessionID := sess.id
	sess.inputDebounce = time.AfterFunc(pluginViewInputDebounce, func() {
		a.publishUpdate(func() {
			current := a.findPluginViewSession(sessionID)
			if current == nil {
				return
			}
			current.inputDebounce = nil
			a.flushPendingInput(current)
		})
	})
}

func (a *App) flushPendingInput(sess *pluginViewSession) {
	if sess == nil || a.plugins == nil || sess.inputInFlight || sess.pendingInput == nil {
		return
	}
	value := *sess.pendingInput
	sess.pendingInput = nil
	sess.inputInFlight = true
	pluginID := sess.pluginID
	sessionID := sess.id
	viewID := sess.view.ViewID
	go func() {
		res, err := a.plugins.SendViewEvent(context.Background(), pluginID, protocol.ViewEvent{
			SessionID: sessionID,
			ViewID:    viewID,
			Type:      protocol.ViewEventInput,
			TargetID:  "input",
			Value:     value,
		})
		a.publishUpdate(func() {
			current := a.findPluginViewSession(sessionID)
			if current == nil {
				return
			}
			current.inputInFlight = false
			if err != nil {
				current.pendingInput = nil
				current.busy = false
				current.errText = err.Error()
				a.invalidateViewSession(current)
				return
			}
			if current.pendingInput != nil && current.inputDebounce == nil {
				a.flushPendingInput(current)
				return
			}
			current.busy = false
			if res.Close {
				a.closePluginViewSession(current, true)
				return
			}
			if res.View != nil {
				current.syncFromModel(*res.View)
				if current.detached && current.win != nil && res.View.Title != "" {
					current.win.SetTitle(current.pluginName + " · " + res.View.Title)
				}
			}
			a.invalidateViewSession(current)
		})
	}()
}

func (a *App) dispatchPluginViewEvent(sess *pluginViewSession, evType, targetID, value string) {
	if sess == nil || a.plugins == nil {
		return
	}
	var flushInput *string
	if evType == protocol.ViewEventAction || evType == protocol.ViewEventDropdown {
		if sess.inputDebounce != nil {
			sess.inputDebounce.Stop()
			sess.inputDebounce = nil
		}
		if sess.pendingInput != nil {
			v := *sess.pendingInput
			sess.pendingInput = nil
			flushInput = &v
		}
	}
	pluginID := sess.pluginID
	sessionID := sess.id
	viewID := sess.view.ViewID
	go func() {
		if flushInput != nil {
			_, _ = a.plugins.SendViewEvent(context.Background(), pluginID, protocol.ViewEvent{
				SessionID: sessionID,
				ViewID:    viewID,
				Type:      protocol.ViewEventInput,
				TargetID:  "input",
				Value:     *flushInput,
			})
		}
		res, err := a.plugins.SendViewEvent(context.Background(), pluginID, protocol.ViewEvent{
			SessionID: sessionID,
			ViewID:    viewID,
			Type:      evType,
			TargetID:  targetID,
			Value:     value,
		})
		a.publishUpdate(func() {
			current := a.findPluginViewSession(sessionID)
			if current == nil {
				return
			}
			current.busy = false
			if err != nil {
				current.errText = err.Error()
				a.invalidateViewSession(current)
				return
			}
			if res.Close {
				a.closePluginViewSession(current, true)
				return
			}
			if res.View != nil {
				current.syncFromModel(*res.View)
				if current.detached && current.win != nil && res.View.Title != "" {
					current.win.SetTitle(current.pluginName + " · " + res.View.Title)
				}
			}
			a.invalidateViewSession(current)
		})
	}()
}

func (a *App) detachedPluginWindowView(c *ui.Context, sess *pluginViewSession) {
	theme := *c.Theme()
	a.applyUITheme(&theme)
	theme.FontSize = settingsFontSize
	c.SetTheme(&theme)

	a.drawShell(c, &theme, func() {
		ui.Column(c).Fill().Children(func() {
			a.pluginWindowCaptionBar(c, &theme, sess)
			ui.Divider(c)
			ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
				a.drawPluginView(c, &theme, sess, true)
			})
		})
	})
}

func (a *App) pluginWindowCaptionBar(c *ui.Context, theme *ui.Theme, sess *pluginViewSession) {
	title := sess.pluginName
	if sess.view.Title != "" && sess.view.Title != sess.pluginName {
		title = sess.pluginName + " · " + sess.view.Title
	}
	row := ui.Row(c).Height(40).Padding(6, 12).Gap(8).AlignItems(ui.Center).DragWindow()
	row.Children(func() {
		if logo := a.brandBitmap(); logo != nil {
			ui.Image(c, logo).Size(18, 18).Radius(4)
		}
		ui.Text(c, title).FontSize(12).Bold().TextColor(theme.Text).Grow(1).SingleLine()

		// Pin-on-top toggle so users can keep the detached view visible over other apps.
		c.Key("pin-toggle")
		pinLabel := locales.PluginViewPin()
		if sess.pinned {
			pinLabel = locales.PluginViewPinned()
		}
		pinBtn := ui.ButtonBase(c).Padding(4, 10).Radius(6).Label(pinLabel).Tooltip(locales.PluginViewPinTooltip())
		if sess.pinned {
			pinBtn.Background(theme.Accent.Alpha(0.22)).Border(1, theme.Accent.Alpha(0.6))
		} else if pinBtn.Hovered() {
			pinBtn.Background(theme.SurfaceHover)
		}
		pinBtn.Children(func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				tint := theme.TextMuted
				if sess.pinned {
					tint = theme.Accent
				}
				ui.Icon(c, pluginViewIcons["pin"]).FontSize(theme.FontSize * 0.85).TextColor(tint)
				ui.Text(c, pinLabel).FontSize(theme.FontSize * 0.78).TextColor(tint).SingleLine()
			})
		})
		if pinBtn.Clicked() {
			sess.pinned = !sess.pinned
			if sess.win != nil {
				sess.win.SetAlwaysOnTop(sess.pinned)
			}
		}

		a.windowButton(c, theme, "—", locales.WindowMinimize(), false, func() {
			if sess.win != nil {
				sess.win.Minimize()
			}
		})
		a.windowButton(c, theme, "✕", locales.WindowClose(), true, func() {
			if sess.win != nil {
				sess.win.Close()
			}
		})
	})
}

func (a *App) drawPluginView(c *ui.Context, theme *ui.Theme, sess *pluginViewSession, detached bool) {
	// Register Esc to return to search when hosted inline inside the launcher panel.
	if !detached {
		c.OnShortcut(0, ui.KeyEscape, func() {
			a.closePluginViewSession(sess, true)
		})
	}
	a.registerViewButtonShortcuts(c, sess)
	a.registerListNavigationShortcuts(c, sess)

	ui.Column(c).Fill().MinHeight(0).Children(func() {
		a.drawPluginViewHeader(c, theme, sess, detached)
		ui.Divider(c)
		if sess.errText != "" {
			ui.Row(c).Padding(8, 16).Gap(8).Background(theme.Danger.Alpha(0.14)).Children(func() {
				ui.Text(c, sess.errText).FontSize(12).TextColor(theme.Danger).Grow(1)
			})
			ui.Divider(c)
		}
		a.drawPluginViewBody(c, theme, sess)
		ui.Divider(c)
		a.drawPluginViewFooter(c, theme, sess)
	})
}

func (a *App) drawPluginViewHeader(c *ui.Context, theme *ui.Theme, sess *pluginViewSession, detached bool) {
	vm := sess.view
	w, h := c.Size()
	compactW := w > 0 && w < 640
	compactH := h > 0 && h < 480
	padV, padH := float32(10), float32(14)
	rowGap := float32(8)
	if compactH {
		padV, padH = 6, 12
		rowGap = 6
	}
	hasDropdowns := len(vm.Dropdowns) > 0
	hasActions := len(vm.HeaderActions) > 0
	hasSearch := vm.SearchPlaceholder != ""
	inlineSearchActions := hasSearch && !hasDropdowns && hasActions

	ui.Column(c).FillWidth().Padding(padV, padH).Gap(rowGap).Children(func() {
		// Row 1: Navigation (Back + Tabs / Title) + Window Chrome (Detach + Grip).
		// Keeping dropdowns and tab-specific actions off this row prevents tabs
		// from colliding with controls on narrow launcher widths.
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			if !detached {
				c.Key("pv-back")
				backPadV, backPadH := float32(5), float32(8)
				if compactW {
					backPadV, backPadH = 4, 7
				}
				back := ui.ButtonBase(c).Padding(backPadV, backPadH).Radius(6).Shrink(0).Label(locales.PluginViewBackSearch()).Tooltip(locales.PluginViewBackSearch() + " (Esc)")
				if back.Hovered() {
					back.Background(theme.SurfaceHover)
				}
				back.Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, pluginViewIcons["back"]).FontSize(theme.FontSize * 0.95).TextColor(theme.Text)
						ui.Text(c, locales.PluginViewBack()).FontSize(theme.FontSize * 0.85).TextColor(theme.Text).SingleLine()
					})
				})
				if back.Clicked() {
					a.closePluginViewSession(sess, true)
				}
			}

			if len(vm.Tabs) > 0 {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Wrap().Grow(1).MinWidth(0).Children(func() {
					tabPadV, tabPadH := float32(5), float32(11)
					if compactW {
						tabPadV, tabPadH = 4, 8
					}
					for _, tab := range vm.Tabs {
						tab := tab
						c.Key("tab:" + tab.ID)
						active := tab.ID == vm.ActiveTab
						btn := ui.ButtonBase(c).Padding(tabPadV, tabPadH).Radius(6).Shrink(0).Label(tab.Title)
						if active {
							btn.Background(selectionTint(theme))
						} else if btn.Hovered() {
							btn.Background(theme.SurfaceHover)
						}
						btn.Children(func() {
							ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
								txt := ui.Text(c, tab.Title).FontSize(12).TextColor(theme.Text).SingleLine()
								if active {
									txt.Bold()
								}
								if tab.Badge != "" {
									ui.Badge(c, tab.Badge).FontSize(10)
								}
							})
						})
						if btn.Clicked() && !active {
							a.dispatchPluginViewEvent(sess, protocol.ViewEventTab, tab.ID, "")
						}
					}
				})
			} else {
				ui.Text(c, vm.Title).FontSize(14).Bold().TextColor(theme.Text).Grow(1).MinWidth(0).SingleLine()
			}

			if !detached && vm.Detachable {
				c.Key("pv-detach")
				iconOnly := w > 0 && w < 560
				popPadV, popPadH := float32(5), float32(9)
				if iconOnly {
					popPadV, popPadH = 5, 7
				}
				pop := ui.ButtonBase(c).Padding(popPadV, popPadH).Radius(6).Shrink(0).Label(locales.PluginViewDetach()).Tooltip(locales.PluginViewDetachTooltip())
				if pop.Hovered() {
					pop.Background(theme.SurfaceHover)
				}
				pop.Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, pluginViewIcons["window"]).FontSize(theme.FontSize * 0.9).TextColor(theme.Text)
						if !iconOnly {
							ui.Text(c, locales.PluginViewDetach()).FontSize(theme.FontSize * 0.85).TextColor(theme.Text).SingleLine()
						}
					})
				})
				if pop.Clicked() {
					a.detachPanelView()
				}
			}

			if !detached {
				a.panelGrip(c, theme)
			}
		})

		// Row 2: Tab-specific controls (dropdowns + header actions), wrapping
		// cleanly on narrow widths so no control ever overlaps or clips.
		if hasDropdowns || (hasActions && !inlineSearchActions) {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				for _, dd := range vm.Dropdowns {
					dd := dd
					c.Key("dd:" + dd.ID)
					a.drawViewDropdown(c, theme, sess, dd)
				}
				for _, act := range vm.HeaderActions {
					act := act
					c.Key("hdr:" + act.ID)
					a.drawViewActionButton(c, theme, sess, act, true)
				}
			})
		}

		// Search bar row (optionally sharing the row with compact header actions
		// such as export buttons when no dropdowns are present).
		if hasSearch {
			drawSearchBox := func(minW float32) {
				c.Key("pv-search-row")
				box := ui.Row(c).Grow(1).MinWidth(minW).Padding(4, 10).Gap(8).AlignItems(ui.Center).Radius(8).
					Background(theme.Surface).Border(1, theme.Border)
				box.Children(func() {
					ui.Icon(c, searchIcon).FontSize(15).TextColor(theme.TextMuted)
					in := ui.TextInputBase(c, &sess.searchText).Bind(&sess.searchHandle).Grow(1).MinWidth(0).FontSize(13).
						Placeholder(vm.SearchPlaceholder).Label(vm.SearchPlaceholder).OnTextKey(func(k ui.TextKey) bool {
						if k.Mods == 0 {
							return a.handlePluginViewListKey(sess, k.Key)
						}
						return false
					})
					if sess.needsInitialFocus {
						sess.needsInitialFocus = false
						sess.searchHandle.Focus()
					}
					if in.Changed() {
						sess.lastSyncedSearch = sess.searchText
						a.dispatchCoalescedSearch(sess, sess.searchText)
					}
				})
			}

			if inlineSearchActions {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
					drawSearchBox(200)
					for _, act := range vm.HeaderActions {
						act := act
						c.Key("hdr:" + act.ID)
						a.drawViewActionButton(c, theme, sess, act, true)
					}
				})
			} else {
				ui.Row(c).FillWidth().Children(func() {
					drawSearchBox(0)
				})
			}
		}
	})
}

func (a *App) drawViewDropdown(c *ui.Context, theme *ui.Theme, sess *pluginViewSession, dd protocol.ViewDropdown) {
	ptr := sess.dropdownValues[dd.ID]
	if ptr == nil {
		v := dd.Value
		ptr = &v
		sess.dropdownValues[dd.ID] = ptr
	}
	sel := ui.SelectBase(c, ptr)
	trigger := sel.Trigger
	trigger.Padding(4, 9).Gap(5).Radius(7).Shrink(0).Label(dd.Label).Tooltip(dd.Label).
		Background(theme.Surface).Border(1, theme.Border)
	if trigger.Hovered() {
		trigger.Background(theme.SurfaceHover)
	}
	if sel.Open() {
		trigger.Border(1, theme.Accent)
	}
	trigger.OnChange(func() {
		a.dispatchPluginViewEvent(sess, protocol.ViewEventDropdown, dd.ID, *ptr)
	})
	trigger.Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, *ptr).FontSize(12).TextColor(theme.Text).SingleLine()
			ui.Icon(c, chevronIcon).FontSize(10).TextColor(theme.TextMuted)
		})
	})
	sel.Popup(func(panel ui.Element) {
		panel.Margin(4, 0, 0, 0).Padding(4).Radius(theme.Radius+2).
			Background(theme.Background).Border(1, theme.Border).
			Shadow(0, 6, 20, 0, theme.Inverse.Alpha(0.18))
		ui.Scroll(c).MaxHeight(220).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				for _, opt := range dd.Options {
					item := sel.Item(opt).Padding(5, 10).Radius(6)
					fg := theme.Text
					switch {
					case item.Highlighted():
						item.Background(theme.Accent)
						fg = theme.AccentText
					case opt == *ptr:
						item.Background(selectionTint(theme))
					}
					item.Children(func() {
						ui.Text(c, opt).FontSize(12).TextColor(fg).SingleLine()
					})
				}
			})
		})
	})
}

func (a *App) drawPluginViewBody(c *ui.Context, theme *ui.Theme, sess *pluginViewSession) {
	vm := sess.view
	switch vm.Layout {
	case protocol.ViewLayoutSplitIO:
		a.drawSplitIOLayout(c, theme, sess)
	case protocol.ViewLayoutCard:
		a.drawCardLayout(c, theme, sess)
	default:
		a.drawListDetailLayout(c, theme, sess)
	}
}

func (a *App) drawListDetailLayout(c *ui.Context, theme *ui.Theme, sess *pluginViewSession) {
	vm := sess.view
	sess.listHover = sess.listHoverNext
	sess.listHoverNext = -1
	w, h := c.Size()
	listWidth := float32(230)
	if w > 0 {
		listWidth = float32(clampFloat(float64(w)*0.30, 150, 240))
	}
	detailPadV, detailPadH := float32(14), float32(18)
	detailGap := float32(10)
	if (w > 0 && w < 640) || (h > 0 && h < 460) {
		detailPadV, detailPadH = 10, 14
		detailGap = 8
	}

	ui.Row(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
		// Left pane: selectable item list.
		ui.Column(c).Width(listWidth).Shrink(0).FillHeight().MinHeight(0).Padding(6).Children(func() {
			if len(vm.Items) == 0 {
				msg := locales.PluginViewEmptyItems()
				if vm.Loading {
					msg = locales.PluginViewLoading()
				}
				ui.Text(c, msg).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Padding(12)
				return
			}
			sess.listState.Selected = nil
			sess.listState.Key = func(i int) any { return vm.Items[i].ID }
			sess.listState.Label = func(i int) string { return vm.Items[i].Title }
			ui.List(c, &sess.listState, len(vm.Items), func(i int) {
				item := vm.Items[i]
				selected := item.ID == vm.SelectedItemID || (vm.SelectedItemID == "" && i == 0)
				bg := ui.Transparent
				if selected {
					bg = selectionTint(theme)
				} else if i == sess.listHover {
					bg = theme.SurfaceHover
				}
				c.Key("item:" + item.ID)
				row := ui.Row(c).Padding(7, 10).Gap(8).AlignItems(ui.Center).Radius(7).Background(bg).
					Role(ui.RoleListItem).Selected(selected)
				row.Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, item.Title).FontSize(13).TextColor(theme.Text).SingleLine()
						if item.Subtitle != "" {
							ui.Text(c, item.Subtitle).FontSize(11).TextColor(theme.TextMuted).SingleLine()
						}
					})
					if item.Badge != "" {
						ui.Badge(c, item.Badge).FontSize(10).Shrink(0)
					}
				})
				if row.Clicked() {
					a.selectPluginViewListIndex(sess, i, true)
				}
				if row.Hovered() {
					sess.listHoverNext = i
				}
			}).Focusable().Grow(1).HandleInput(func(ev ui.InputEvent) bool {
				if ev.Kind == ui.InputKeyDown && ev.Mods == 0 {
					return a.handlePluginViewListKey(sess, ev.Key)
				}
				return false
			})
		})

		// Vertical separator.
		ui.Box(c).Width(1).Shrink(0).FillHeight().Background(theme.Border)

		// Right pane: rich detail blocks with scroll.
		ui.Scroll(c).TrackScroll(&sess.detailScroll).Grow(1).MinWidth(0).FillHeight().MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Padding(detailPadV, detailPadH).Gap(detailGap).Children(func() {
				a.drawViewBlocks(c, theme, sess, vm.Blocks)
				a.drawInlineInputBlock(c, theme, sess)
			})
		})
	})
}

func (a *App) drawSplitIOLayout(c *ui.Context, theme *ui.Theme, sess *pluginViewSession) {
	vm := sess.view
	_, h := c.Size()
	compactH := h > 0 && h < 500
	padV, padH := float32(10), float32(14)
	gap := float32(8)
	minLines, maxLines := 2, 5
	if compactH {
		padV, padH = 8, 12
		gap = 7
		minLines, maxLines = 2, 3
	}

	drawInput := func() {
		if vm.InputLabel != "" {
			ui.Text(c, vm.InputLabel).FontSize(11).Bold().TextColor(theme.TextMuted)
		}
		c.Key("pv-split-input")
		ta := ui.TextArea(c, &sess.inputText).Bind(&sess.inputHandle).FontSize(13).MinHeight(0).
			Lines(minLines, maxLines).FillWidth().
			Placeholder(vm.InputPlaceholder).Label(vm.InputLabel).OnTextKey(func(k ui.TextKey) bool {
			if k.Mods == ui.Ctrl && k.Key == ui.KeyEnter {
				if id := findViewShortcutButton(sess.view, "Ctrl+Enter"); id != "" {
					a.dispatchPluginViewEvent(sess, protocol.ViewEventAction, id, "")
					return true
				}
			}
			return false
		})
		if sess.needsInitialFocus {
			sess.needsInitialFocus = false
			sess.inputHandle.Focus()
		}
		if ta.Changed() {
			sess.lastSyncedInput = sess.inputText
			a.dispatchCoalescedInput(sess, sess.inputText)
		}
	}

	// On compact panel heights, let the source input scroll together with the
	// translation blocks so the user can read the full output comfortably rather
	// than peering through a narrow slit below a pinned textarea.
	if compactH {
		ui.Scroll(c).TrackScroll(&sess.detailScroll).Grow(1).FillWidth().MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Padding(padV, padH).Gap(gap).Children(func() {
				drawInput()
				ui.Divider(c)
				a.drawViewBlocks(c, theme, sess, vm.Blocks)
			})
		})
		return
	}

	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Padding(padV, padH).Gap(gap).Children(func() {
		drawInput()
		ui.Divider(c)
		ui.Scroll(c).TrackScroll(&sess.detailScroll).Grow(1).FillWidth().MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Padding(2, 0).Gap(gap).Children(func() {
				a.drawViewBlocks(c, theme, sess, vm.Blocks)
			})
		})
	})
}

func (a *App) drawCardLayout(c *ui.Context, theme *ui.Theme, sess *pluginViewSession) {
	vm := sess.view
	w, h := c.Size()
	outerV, outerH := float32(18), float32(28)
	innerV, innerH := float32(18), float32(22)
	gap := float32(12)
	if (w > 0 && w < 640) || (h > 0 && h < 480) {
		outerV, outerH = 10, 14
		innerV, innerH = 12, 16
		gap = 8
	}
	ui.Scroll(c).TrackScroll(&sess.detailScroll).Grow(1).FillWidth().MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Padding(outerV, outerH).Gap(gap).Children(func() {
			ui.Column(c).FillWidth().Padding(innerV, innerH).Gap(gap).Radius(12).
				Background(theme.Surface).Border(1, theme.Border).Children(func() {
				a.drawViewBlocks(c, theme, sess, vm.Blocks)
				a.drawInlineInputBlock(c, theme, sess)
			})
		})
	})
}

func (a *App) drawViewBlocks(c *ui.Context, theme *ui.Theme, sess *pluginViewSession, blocks []protocol.ViewBlock) {
	if len(blocks) == 0 {
		if sess.view.Loading {
			ui.Text(c, locales.PluginViewLoadingContent()).FontSize(theme.FontSize * 0.92).TextColor(theme.TextMuted)
		}
		return
	}
	_, h := c.Size()
	compactH := h > 0 && h < 480
	for i, blk := range blocks {
		blk := blk
		c.Key(fmt.Sprintf("blk:%d:%s", i, blk.Kind))
		switch blk.Kind {
		case "heading":
			headingSize := float32(22)
			if compactH {
				headingSize = 18
			}
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				if blk.Title != "" {
					if len(blk.Badges) > 0 {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, blk.Title).FontSize(headingSize).Bold().TextColor(theme.Text)
							for j, b := range blk.Badges {
								c.Key(fmt.Sprintf("hbadge:%d:%d", i, j))
								badge := ui.Badge(c, b).FontSize(11).Shrink(0)
								if blk.Muted != "" {
									badge.Tooltip(blk.Muted)
								}
							}
						})
					} else {
						ui.Text(c, blk.Title).FontSize(headingSize).Bold().TextColor(theme.Text)
					}
				}
				if blk.Subtitle != "" {
					ui.Text(c, blk.Subtitle).FontSize(12).TextColor(theme.TextMuted)
				}
			})
		case "badges":
			if len(blk.Badges) > 0 {
				ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
					for j, b := range blk.Badges {
						c.Key(fmt.Sprintf("badge:%d:%d", i, j))
						ui.Badge(c, b).FontSize(11)
					}
				})
			}
		case "buttons":
			if len(blk.Buttons) > 0 {
				ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
					for _, btn := range blk.Buttons {
						btn := btn
						c.Key(fmt.Sprintf("btn:%d:%s", i, btn.ID))
						a.drawViewActionButton(c, theme, sess, btn, compactH)
					}
				})
			}
		case "section":
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				if blk.Title != "" {
					ui.Text(c, blk.Title).FontSize(12).Bold().TextColor(theme.TextMuted)
				}
				if blk.Text != "" {
					if blk.Selectable {
						if sess.selectableTexts == nil {
							sess.selectableTexts = map[string]*string{}
						}
						key := fmt.Sprintf("sel:%d", i)
						ptr := sess.selectableTexts[key]
						if ptr == nil {
							v := blk.Text
							ptr = &v
							sess.selectableTexts[key] = ptr
						} else if *ptr != blk.Text {
							*ptr = blk.Text
						}
						maxLines := 6
						if compactH {
							maxLines = 4
						}
						ui.TextArea(c, ptr).ReadOnly(true).FontSize(13).MinHeight(0).Lines(1, maxLines).FillWidth().Label(blk.Title)
					} else {
						ui.Text(c, blk.Text).FontSize(13).TextColor(theme.Text)
					}
				}
				if blk.Muted != "" {
					ui.Text(c, blk.Muted).FontSize(12).TextColor(theme.TextMuted)
				}
			})
		case "callout":
			bg := theme.Surface
			border := theme.Border
			fg := theme.Text
			switch blk.Tone {
			case "danger":
				bg = theme.Danger.Alpha(0.14)
				border = theme.Danger.Alpha(0.45)
				fg = theme.Danger
			case "warning":
				bg = theme.Warning.Alpha(0.14)
				border = theme.Warning.Alpha(0.45)
				fg = theme.Warning
			case "success":
				bg = theme.Success.Alpha(0.14)
				border = theme.Success.Alpha(0.45)
				fg = theme.Success
			case "info":
				bg = theme.Accent.Alpha(0.12)
				border = theme.Accent.Alpha(0.35)
			}
			ui.Column(c).FillWidth().Padding(10, 12).Gap(4).Radius(8).
				Background(bg).Border(1, border).Children(func() {
				if blk.Title != "" {
					ui.Text(c, blk.Title).FontSize(13).Bold().TextColor(fg)
				}
				if blk.Text != "" {
					ui.Text(c, blk.Text).FontSize(12).TextColor(theme.Text)
				}
			})
		case "loading":
			msg := blk.Text
			if msg == "" {
				msg = locales.PluginViewLoadingNetwork()
			}
			ui.Row(c).Padding(8, 12).Gap(8).Radius(8).Background(theme.Surface).Border(1, theme.Border).Children(func() {
				ui.Text(c, msg).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted)
			})
		case "divider":
			ui.Divider(c)
		case "grid":
			a.drawGridBlock(c, theme, sess, blk)
		case "collapsible":
			a.drawCollapsibleBlock(c, theme, sess, blk)
		case "control":
			a.drawControlBlock(c, theme, sess, blk.Control)
		}
	}
}

func (a *App) drawPluginViewFooter(c *ui.Context, theme *ui.Theme, sess *pluginViewSession) {
	vm := sess.view
	_, h := c.Size()
	padV, padH := float32(8), float32(14)
	if h > 0 && h < 480 {
		padV, padH = 5, 12
	}
	ui.Row(c).FillWidth().Padding(padV, padH).Gap(8).AlignItems(ui.Center).Children(func() {
		status := vm.StatusText
		if status == "" && vm.Loading {
			status = locales.PluginViewLoading()
		}
		ui.Text(c, status).FontSize(theme.FontSize * 0.78).TextColor(theme.TextMuted).Grow(1).MinWidth(0).SingleLine()

		for _, act := range vm.FooterActions {
			act := act
			c.Key("ftr:" + act.ID)
			a.drawViewActionButton(c, theme, sess, act, true)
		}
	})
}

func (a *App) drawViewActionButton(c *ui.Context, theme *ui.Theme, sess *pluginViewSession, btn protocol.ViewButton, compact bool) {
	padV, padH := float32(6), float32(12)
	fontSize := float32(12)
	if compact {
		padV, padH = 4, 8
		fontSize = 11
	}

	bg := theme.Surface
	hoverBg := theme.SurfaceHover
	border := theme.Border
	fg := theme.Text

	switch btn.Tone {
	case "primary":
		bg = theme.Accent
		hoverBg = theme.Accent.Alpha(0.88)
		border = theme.Accent
		fg = theme.AccentText
	case "danger":
		bg = theme.Danger.Alpha(0.16)
		hoverBg = theme.Danger.Alpha(0.28)
		border = theme.Danger.Alpha(0.5)
		fg = theme.Danger
	case "subtle":
		bg = ui.Transparent
		hoverBg = theme.SurfaceHover
		border = ui.Transparent
	}

	el := ui.ButtonBase(c).Padding(padV, padH).Radius(7).Shrink(0).Label(btn.Title)
	if btn.Shortcut != "" {
		el.Tooltip(btn.Title + " (" + btn.Shortcut + ")")
	}
	if btn.Disabled {
		el.Disabled(true).Background(theme.Surface.Alpha(0.5))
		fg = theme.TextMuted
	} else {
		if el.Hovered() {
			el.Background(hoverBg)
		} else if bg != ui.Transparent {
			el.Background(bg)
		}
		if border != ui.Transparent {
			el.Border(1, border)
		}
	}

	el.Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			if svg, ok := pluginViewIcons[btn.Icon]; ok {
				ui.Icon(c, svg).FontSize(fontSize + 1).TextColor(fg)
			}
			if btn.Title != "" {
				ui.Text(c, btn.Title).FontSize(fontSize).TextColor(fg).SingleLine()
			}
			if btn.Shortcut != "" {
				hintColor := theme.TextMuted
				if btn.Tone == "primary" {
					hintColor = theme.AccentText.Alpha(0.85)
				}
				ui.Text(c, btn.Shortcut).FontSize(fontSize - 1).TextColor(hintColor).SingleLine()
			}
		})
	})

	if !btn.Disabled && el.Clicked() {
		a.dispatchPluginViewEvent(sess, protocol.ViewEventAction, btn.ID, "")
	}
}

func (a *App) registerViewButtonShortcuts(c *ui.Context, sess *pluginViewSession) {
	inputFocused := sess.searchHandle.Focused(c) || sess.inputHandle.Focused(c) || sess.inlineHandle.Focused(c)
	collect := func(buttons []protocol.ViewButton) {
		for _, btn := range buttons {
			btn := btn
			if btn.Disabled || strings.TrimSpace(btn.Shortcut) == "" {
				continue
			}
			mods, key, ok := parseViewShortcut(btn.Shortcut)
			if !ok {
				continue
			}
			// Bare keys like Space, 1, 2, 3 must not steal typing when an input has focus.
			if mods == 0 && inputFocused {
				continue
			}
			c.OnShortcut(mods, key, func() {
				a.dispatchPluginViewEvent(sess, protocol.ViewEventAction, btn.ID, "")
			})
		}
	}
	collect(sess.view.HeaderActions)
	for _, blk := range sess.view.Blocks {
		if blk.Kind == "buttons" {
			collect(blk.Buttons)
		}
	}
	collect(sess.view.FooterActions)
}

func parseViewShortcut(raw string) (ui.Modifiers, ui.Key, bool) {
	parts := strings.Split(strings.TrimSpace(raw), "+")
	if len(parts) == 0 {
		return 0, 0, false
	}
	var mods ui.Modifiers
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "ctrl", "control":
			mods |= ui.Ctrl
		case "alt":
			mods |= ui.Alt
		case "shift":
			mods |= ui.Shift
		default:
			return 0, 0, false
		}
	}
	last := strings.TrimSpace(parts[len(parts)-1])
	switch strings.ToLower(last) {
	case "space":
		return mods, ui.KeySpace, true
	case "enter", "return":
		return mods, ui.KeyEnter, true
	}
	runes := []rune(last)
	if len(runes) == 1 {
		r := unicode.ToUpper(runes[0])
		if r >= 'A' && r <= 'Z' {
			return mods, ui.KeyA + ui.Key(r-'A'), true
		}
		if r >= '0' && r <= '9' {
			return mods, ui.Key0 + ui.Key(r-'0'), true
		}
	}
	return 0, 0, false
}

func (a *App) registerListNavigationShortcuts(c *ui.Context, sess *pluginViewSession) {
	if sess == nil || len(sess.view.Items) == 0 {
		return
	}
	if sess.view.Layout != "" && sess.view.Layout != protocol.ViewLayoutListDetail {
		return
	}
	if sess.inputHandle.Focused(c) || sess.inlineHandle.Focused(c) {
		return
	}
	c.OnShortcut(0, ui.KeyUp, func() {
		a.stepPluginViewListSelection(sess, -1)
	})
	c.OnShortcut(0, ui.KeyDown, func() {
		a.stepPluginViewListSelection(sess, 1)
	})
	c.OnShortcut(0, ui.KeyPageUp, func() {
		a.pagePluginViewListSelection(sess, -1)
	})
	c.OnShortcut(0, ui.KeyPageDown, func() {
		a.pagePluginViewListSelection(sess, 1)
	})
}

func (a *App) handlePluginViewListKey(sess *pluginViewSession, key ui.Key) bool {
	switch key {
	case ui.KeyUp:
		return a.stepPluginViewListSelection(sess, -1)
	case ui.KeyDown:
		return a.stepPluginViewListSelection(sess, 1)
	case ui.KeyPageUp:
		return a.pagePluginViewListSelection(sess, -1)
	case ui.KeyPageDown:
		return a.pagePluginViewListSelection(sess, 1)
	default:
		return false
	}
}

func (a *App) selectPluginViewListIndex(sess *pluginViewSession, idx int, dispatch bool) bool {
	if sess == nil || len(sess.view.Items) == 0 {
		return false
	}
	if idx < 0 {
		idx = 0
	} else if idx >= len(sess.view.Items) {
		idx = len(sess.view.Items) - 1
	}
	targetID := sess.view.Items[idx].ID
	sess.listState.ScrollIntoView(idx)
	changed := targetID != sess.view.SelectedItemID
	if changed {
		sess.view.SelectedItemID = targetID
		sess.detailScroll.Y = 0
	}
	sess.invalidate(a.panel)
	if dispatch && changed {
		a.dispatchPluginViewEvent(sess, protocol.ViewEventSelect, targetID, "")
	}
	return true
}

func (a *App) stepPluginViewListSelection(sess *pluginViewSession, delta int) bool {
	if sess == nil || len(sess.view.Items) == 0 {
		return false
	}
	cur := sess.selectedListIndex()
	next := cur + delta
	if next < 0 {
		next = len(sess.view.Items) - 1
	} else if next >= len(sess.view.Items) {
		next = 0
	}
	return a.selectPluginViewListIndex(sess, next, true)
}

func (a *App) pagePluginViewListSelection(sess *pluginViewSession, dir int) bool {
	if sess == nil || len(sess.view.Items) == 0 || dir == 0 {
		return false
	}
	first, last := sess.listState.Visible()
	step := last - first
	if step < 1 {
		step = 5
	}
	cur := sess.selectedListIndex()
	next := cur + dir*step
	if next < 0 {
		next = 0
	} else if next >= len(sess.view.Items) {
		next = len(sess.view.Items) - 1
	}
	return a.selectPluginViewListIndex(sess, next, true)
}

func findViewShortcutButton(vm protocol.ViewModel, shortcut string) string {
	match := func(btns []protocol.ViewButton) string {
		for _, b := range btns {
			if !b.Disabled && strings.EqualFold(strings.TrimSpace(b.Shortcut), shortcut) {
				return b.ID
			}
		}
		return ""
	}
	if id := match(vm.HeaderActions); id != "" {
		return id
	}
	for _, blk := range vm.Blocks {
		if blk.Kind == "buttons" {
			if id := match(blk.Buttons); id != "" {
				return id
			}
		}
	}
	return match(vm.FooterActions)
}

func (a *App) drawInlineInputBlock(c *ui.Context, theme *ui.Theme, sess *pluginViewSession) {
	vm := sess.view
	if strings.TrimSpace(vm.InlineInputSubmitID) == "" {
		return
	}
	submitTitle := vm.InlineInputSubmitTitle
	if submitTitle == "" {
		submitTitle = locales.PluginViewSubmit()
	}
	submitID := vm.InlineInputSubmitID

	ui.Divider(c)
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		if vm.InlineInputLabel != "" {
			ui.Text(c, vm.InlineInputLabel).FontSize(12).Bold().TextColor(theme.TextMuted)
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			c.Key("pv-inline-input:" + submitID)
			in := ui.TextInput(c, &sess.inlineText).Bind(&sess.inlineHandle).Grow(1).
				Placeholder(vm.InlineInputPlaceholder).Label(vm.InlineInputLabel).OnTextKey(func(k ui.TextKey) bool {
				if k.Mods == 0 && k.Key == ui.KeyEnter {
					sess.lastSyncedInline = sess.inlineText
					a.dispatchPluginViewEvent(sess, protocol.ViewEventAction, submitID, sess.inlineText)
					return true
				}
				return false
			})
			_ = in
			c.Key("pv-inline-submit:" + submitID)
			btn := ui.ButtonBase(c).Padding(6, 14).Radius(7).Background(theme.Accent).Label(submitTitle)
			if btn.Hovered() {
				btn.Background(theme.Accent.Alpha(0.88))
			}
			btn.Children(func() {
				ui.Text(c, submitTitle).FontSize(12).TextColor(theme.AccentText).SingleLine()
			})
			if btn.Clicked() {
				sess.lastSyncedInline = sess.inlineText
				a.dispatchPluginViewEvent(sess, protocol.ViewEventAction, submitID, sess.inlineText)
			}
		})
	})
}


