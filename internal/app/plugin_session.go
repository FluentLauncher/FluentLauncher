package app

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/plugin/protocol"
)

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

	searchText            string
	searchHandle          ui.Handle
	inputText             string
	inputHandle           ui.Handle
	inlineText            string
	inlineHandle          ui.Handle
	dropdownValues        map[string]*string
	selectableTexts       map[string]*string
	ctrlBools             map[string]*bool
	ctrlNums              map[string]*float64
	ctrlTexts             map[string]*string
	lastSyncedCtrlTexts   map[string]string
	ctrlCollapsibles      map[string]*bool
	inFlightControls      map[string]bool
	pendingControlChanges map[string]string
	lastSliderSent        map[string]string
	listState             ui.ListState
	listHover             int
	listHoverNext         int
	detailScroll          ui.ScrollState
	lastSyncedSearch      string
	lastSyncedInput       string
	lastSyncedInline      string
	searchInFlight        bool
	pendingSearch         *string
	inputInFlight         bool
	pendingInput          *string
	inputDebounce         *time.Timer
	needsInitialFocus     bool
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

func sameDetachedViewSlot(existingViewID, targetViewID string) bool {
	if existingViewID == targetViewID {
		return true
	}
	return (existingViewID == "settings") == (targetViewID == "settings")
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

	// If opening detached and a matching detached window already exists for this
	// plugin (keeping settings separate from hub/main views), reuse it.
	if detached && a.pluginWins != nil {
		for _, existing := range a.pluginWins {
			if existing.pluginID == pluginID && existing.win != nil && sameDetachedViewSlot(existing.view.ViewID, viewID) {
				existing.busy = true
				if existing.win.IsMinimized() {
					existing.win.Restore()
				}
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
	stateKey := "plugin-view:" + sess.pluginID
	if sess.view.ViewID == "settings" {
		stateKey += ":settings"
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
		StateKey:          stateKey,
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
