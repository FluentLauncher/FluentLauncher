//go:build windows

package plugin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/diag"
	"fluentlauncher/internal/plugin/protocol"
	"fluentlauncher/locales"
)

// maxConsecutiveFailures is how many failed queries a plugin gets before the
// manager pauses it, so one broken package cannot slow every search down.
const maxConsecutiveFailures = 3

type session struct {
	client   *Client
	busy     int
	failures int
	// dropped counts results the launcher refused because they broke the
	// protocol, and dropNote keeps the first reason, which is what a plugin
	// author needs to see when a plugin "returns nothing".
	dropped     int
	dropNote    string
	activeViews map[string]bool
	idle        *time.Timer
	idleEpoch   uint64
}

// runtimeState is what survives a plugin process: the last numbers it
// reported, so the settings page can still say how slow it was after it has
// been recycled.
type runtimeState struct {
	stats    ClientStats
	failures int
	dropped  int
	dropNote string
}

// Manager owns plugin processes and exposes them as one search source.
type Manager struct {
	mu                sync.Mutex
	installed         []protocol.Registration
	options           settings.PluginOptions
	sessions          map[string]*session
	history           map[string]runtimeState
	paused            map[string]bool
	version           int64
	disposed          bool
	replacing         map[string]bool
	commandActive     map[string]bool
	onCommandsChanged func()
	onSessionClosed   func(pluginID string)
	theme             *protocol.Theme
	hostFactory       func(protocol.Registration) HostProvider
	openedAtLogin     bool
	loginStartupDone  bool
}

// SetHostProvider must be called during startup, before plugins are queried.
func (m *Manager) SetHostProvider(factory func(protocol.Registration) HostProvider) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hostFactory = factory
}

// SetOpenedAtLogin records whether the launcher started at Windows login so
// only the initial background startup passes openedAtLogin to plugins.
func (m *Manager) SetOpenedAtLogin(openedAtLogin bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.openedAtLogin = openedAtLogin
}

func (m *Manager) newClient(registration protocol.Registration) *Client {
	client := NewClient(registration.Path(), registration.Manifest.ID)
	client.requiresHost = len(registration.Manifest.RequiredHostServices) > 0
	client.desktopWidget = registration.Manifest.BackgroundStartup
	if m.hostFactory != nil {
		client.host = m.hostFactory(registration)
	}
	return client
}

func (m *Manager) OnCommandsChanged(fn func()) { m.mu.Lock(); m.onCommandsChanged = fn; m.mu.Unlock() }
func (m *Manager) OnSessionClosed(fn func(string)) {
	m.mu.Lock()
	m.onSessionClosed = fn
	m.mu.Unlock()
}
func (m *Manager) commandsChanged() {
	m.mu.Lock()
	fn := m.onCommandsChanged
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func NewManager() *Manager {
	return &Manager{
		sessions:      map[string]*session{},
		history:       map[string]runtimeState{},
		paused:        map[string]bool{},
		replacing:     map[string]bool{},
		commandActive: map[string]bool{},
		options:       settings.DefaultPluginOptions(),
	}
}

// Configure applies new settings. Sessions the settings no longer want are
// closed off this goroutine: the settings page calls Configure while a query
// may still be running, and stopping a process waits for that query, so the
// window would freeze for as long as a slow plugin takes.
func (m *Manager) Configure(installed []protocol.Registration, options settings.PluginOptions) {
	m.mu.Lock()
	m.installed = append([]protocol.Registration(nil), installed...)
	m.options = options
	// Pauses earned by consecutive failures survive reconfiguration — only a
	// Restart lifts them — but the ones whose plugin is gone or disabled go.
	kept := make(map[string]bool, len(m.paused))
	for id := range m.paused {
		if containsFold(options.EnabledIDs, id) && m.has(id) {
			kept[id] = true
		}
	}
	m.paused = kept
	closing := make([]detached, 0, len(m.sessions))
	for id, session := range m.sessions {
		if !containsFold(options.EnabledIDs, id) || !m.has(id) {
			closing = append(closing, m.detachLocked(id))
			continue
		}
		session.failures = 0
	}
	for id := range m.history {
		if !m.has(id) {
			delete(m.history, id)
		}
	}
	var autoStart []string
	loginAutoStart := false
	if !m.disposed {
		if m.openedAtLogin && !m.loginStartupDone {
			loginAutoStart = true
			m.loginStartupDone = true
		}
		for _, registration := range m.installed {
			id := registration.Manifest.ID
			if registration.Manifest.BackgroundStartup &&
				containsFold(options.EnabledIDs, id) &&
				!m.paused[id] &&
				!m.replacing[id] &&
				m.sessions[id] == nil {
				autoStart = append(autoStart, id)
			}
		}
	}
	m.mu.Unlock()
	for _, item := range closing {
		go m.closeSession(item, true)
	}
	for _, id := range autoStart {
		go m.startBackground(id, loginAutoStart)
	}
	m.commandsChanged()
}

func (m *Manager) startBackground(id string, openedAtLogin bool) {
	m.mu.Lock()
	if m.disposed || m.replacing[id] || m.paused[id] || !containsFold(m.options.EnabledIDs, id) {
		m.mu.Unlock()
		return
	}
	if m.sessions[id] != nil || len(m.sessions) >= m.options.MaxActiveProcesses {
		m.mu.Unlock()
		return
	}
	registration, ok := m.registrationLocked(id)
	if !ok || !registration.Manifest.BackgroundStartup {
		m.mu.Unlock()
		return
	}
	sess := &session{client: m.newClient(registration)}
	sess.client.openedAtLogin = openedAtLogin
	if m.theme != nil {
		sess.client.SetTheme(*m.theme)
	}
	sess.busy++
	m.sessions[id] = sess
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err := sess.client.Start(ctx)
	cancel()

	m.mu.Lock()
	sess.busy--
	if err != nil {
		slog.Warn("plugin_background_startup_failed", "plugin_id", id, "error_kind", diag.ErrorKind(err))
		if m.sessions[id] == sess {
			item := m.detachLocked(id)
			m.mu.Unlock()
			m.closeSession(item, true)
			return
		}
		m.mu.Unlock()
		return
	}
	sess.failures = 0
	if m.sessions[id] == sess {
		m.scheduleIdleLocked(id, sess)
	}
	m.mu.Unlock()
}

func (m *Manager) ID() string { return "plugins" }

func (m *Manager) Supports(q search.Query) bool {
	return (q.Scope == search.ScopeAll || q.Scope == search.ScopePlugins) && strings.TrimSpace(q.Text) != ""
}

// HasKeywordPrefix reports whether text explicitly invokes an enabled plugin
// via one of its manifest keywords (e.g. "fy", "fy hello", "en word").
func (m *Manager) HasKeywordPrefix(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, registration := range m.installed {
		if !containsFold(m.options.EnabledIDs, registration.Manifest.ID) {
			continue
		}
		if keyword, _ := matchKeyword(trimmed, registration.Manifest.Keywords); keyword != "" {
			return true
		}
	}
	return false
}

// Use the same boundary for routing and delivery. Only trim the edges of the
// argument so tabs and spaces inside JSON or translated text survive.
func matchKeyword(text string, keywords []string) (string, string) {
	for _, word := range keywords {
		if word == "" || len(text) < len(word) || !strings.EqualFold(text[:len(word)], word) {
			continue
		}
		rest := text[len(word):]
		if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
			return word, strings.TrimSpace(rest)
		}
	}
	return "", ""
}

func (m *Manager) Search(ctx context.Context, q search.Query, limit int) ([]model.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	installed := append([]protocol.Registration(nil), m.installed...)
	options := m.options
	version := m.version + 1
	m.version = version
	m.mu.Unlock()

	type route struct{ id, text, keyword string }
	var routes []route
	for _, registration := range installed {
		id := registration.Manifest.ID
		if !containsFold(options.EnabledIDs, id) {
			continue
		}
		keyword, text := matchKeyword(strings.TrimSpace(q.Text), registration.Manifest.Keywords)
		if keyword == "" {
			if q.Scope != search.ScopeAll || !containsFold(options.GlobalQueryIDs, id) {
				continue
			}
			text = q.Text
		}
		routes = append(routes, route{id, text, keyword})
	}
	results := make([]model.Result, 0)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, routeItem := range routes {
		wg.Add(1)
		go func(item route) {
			defer wg.Done()
			if q.Scope == search.ScopeAll && item.keyword == "" {
				timer := time.NewTimer(80 * time.Millisecond)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				}
			}
			batch := m.searchOne(ctx, item.id, item.text, item.keyword, limit, version)
			mu.Lock()
			results = append(results, batch...)
			mu.Unlock()
		}(routeItem)
	}
	wg.Wait()
	sort.SliceStable(results, func(i, j int) bool { return results[i].Score > results[j].Score })
	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

// A debounced request can outlive a configuration change or package swap.
// Only the currently enabled route may start a process or receive text.
func (m *Manager) queryTargetLocked(id, keyword string) (protocol.Registration, bool) {
	if m.disposed || m.replacing[id] || !containsFold(m.options.EnabledIDs, id) {
		return protocol.Registration{}, false
	}
	reg, ok := m.registrationLocked(id)
	if !ok {
		return protocol.Registration{}, false
	}
	if keyword == "" {
		return reg, containsFold(m.options.GlobalQueryIDs, id)
	}
	return reg, containsFold(reg.Manifest.Keywords, keyword)
}

func (m *Manager) searchOne(ctx context.Context, id, text, keyword string, limit int, version int64) []model.Result {
	m.mu.Lock()
	registration, ok := m.queryTargetLocked(id, keyword)
	if !ok || ctx.Err() != nil {
		m.mu.Unlock()
		return nil
	}
	options := m.options
	limit = min(limit, options.MaxResults)
	if m.paused[id] {
		m.mu.Unlock()
		return []model.Result{errorResult(id, registration.Manifest.Name, locales.PluginPausedByFailures())}
	}
	var evicted detached
	var hasEvicted bool
	sess := m.sessions[id]
	if sess == nil {
		if len(m.sessions) >= options.MaxActiveProcesses {
			evicted, hasEvicted = m.evictIdleLocked(id)
			if !hasEvicted {
				m.mu.Unlock()
				return []model.Result{errorResult(id, registration.Manifest.Name, locales.PluginActiveProcessLimit())}
			}
		}
		sess = &session{client: m.newClient(registration)}
		if m.theme != nil {
			sess.client.SetTheme(*m.theme)
		}
		m.sessions[id] = sess
	}
	if sess.idle != nil {
		sess.idle.Stop()
		sess.idle = nil
	}
	sess.busy++
	m.mu.Unlock()
	if hasEvicted {
		go m.closeSession(evicted, false)
	}

	queryStarted := time.Now()
	response, err := sess.client.Query(ctx, protocol.Query{
		Text: text, MaxResults: limit, QueryVersion: version, Keyword: keyword,
	}, time.Duration(options.QueryTimeoutMs)*time.Millisecond)
	if err == nil {
		slog.Debug("plugin_query", "plugin_id", id, "results", len(response.Results), "duration_ms", time.Since(queryStarted).Milliseconds())
	} else if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		slog.Debug("plugin_query_canceled", "plugin_id", id)
	} else {
		slog.Warn("plugin_query_failed", "plugin_id", id, "error_kind", diag.ErrorKind(err), "duration_ms", time.Since(queryStarted).Milliseconds())
	}

	m.mu.Lock()
	sess.busy--
	if m.sessions[id] != sess {
		m.mu.Unlock()
		return nil
	}
	if _, active := m.queryTargetLocked(id, keyword); !active || ctx.Err() != nil || errors.Is(err, context.Canceled) {
		m.scheduleIdleLocked(id, sess)
		m.mu.Unlock()
		return nil
	}
	if err != nil {
		sess.failures++
		failures := sess.failures
		paused := failures >= maxConsecutiveFailures
		if paused {
			m.paused[id] = true
		}
		m.scheduleIdleLocked(id, sess)
		m.mu.Unlock()
		message := err.Error()
		if paused {
			message = locales.PluginPausedWithErrors(failures, message)
			m.commandsChanged()
		}
		return []model.Result{errorResult(id, registration.Manifest.Name, message)}
	}
	sess.failures = 0
	results := make([]model.Result, 0, len(response.Results))
	rank := 0
	dropped := 0
	dropNote := ""
	for _, item := range response.Results {
		if reason, ok := validateResult(item); !ok {
			dropped++
			if dropNote == "" {
				dropNote = locales.PluginResultDropped(reason)
			}
			continue
		}
		actions := make([]model.Action, 0, len(item.Actions))
		for _, action := range item.Actions {
			if reason, ok := validateAction(action); !ok {
				dropped++
				if dropNote == "" {
					dropNote = locales.PluginActionDropped(reason)
				}
				continue
			}
			actions = append(actions, model.Action{ID: action.ID, Title: action.Title, Kind: action.Kind, Value: action.Value})
		}
		entry := model.Entry{
			ID:           "plugin:" + id + ":" + item.ID,
			Title:        item.Title,
			Subtitle:     item.Subtitle,
			Kind:         model.Plugin,
			SourceID:     "plugins",
			PluginID:     id,
			PluginResult: item.ID,
			Actions:      actions,
			PreviewText:  item.PreviewText,
		}
		for _, action := range actions {
			if action.Kind == protocol.KindCopyText {
				entry.CopyText = action.Value
				break
			}
		}
		results = append(results, model.Result{Entry: entry, Score: 13000 - rank})
		rank++
	}
	if dropped > 0 {
		sess.dropped += dropped
		sess.dropNote = dropNote
		slog.Warn("plugin_results_dropped", "plugin_id", id, "count", dropped)
	}
	m.scheduleIdleLocked(id, sess)
	m.mu.Unlock()
	return results
}

func (m *Manager) Execute(ctx context.Context, entry model.Entry, action model.Action) error {
	m.mu.Lock()
	sess := m.sessions[entry.PluginID]
	options := m.options
	if m.replacing[entry.PluginID] {
		m.mu.Unlock()
		return errors.New(locales.PluginProcessRecycled())
	}
	if !containsFold(options.EnabledIDs, entry.PluginID) {
		m.mu.Unlock()
		return errors.New(locales.PluginDisabledExecute(entry.PluginID))
	}
	if sess == nil {
		m.mu.Unlock()
		return errors.New(locales.PluginProcessRecycled())
	}
	sess.busy++
	if sess.idle != nil {
		sess.idle.Stop()
		sess.idle = nil
	}
	m.mu.Unlock()
	err := sess.client.Execute(ctx, protocol.ExecuteRequest{ResultID: entry.PluginResult, ActionID: action.ID},
		time.Duration(options.QueryTimeoutMs)*time.Millisecond)
	m.mu.Lock()
	sess.busy--
	m.scheduleIdleLocked(entry.PluginID, sess)
	m.mu.Unlock()
	return err
}

// ExecuteCommand starts an idle plugin on demand without fabricating a search
// result. It follows the same process budget, replacement and idle lifecycle.
func (m *Manager) ExecuteCommand(ctx context.Context, pluginID, commandID string) error {
	m.mu.Lock()
	if m.disposed || m.replacing[pluginID] {
		m.mu.Unlock()
		return errors.New(locales.PluginProcessRecycled())
	}
	if !containsFold(m.options.EnabledIDs, pluginID) {
		m.mu.Unlock()
		return errors.New(locales.PluginDisabledExecute(pluginID))
	}
	if m.paused[pluginID] {
		m.mu.Unlock()
		return errors.New(locales.PluginPausedByFailures())
	}
	registration, _ := m.registrationLocked(pluginID)
	found := false
	for _, command := range registration.Manifest.Commands {
		if command.ID == commandID && command.Activation == "invoke" {
			found = true
			break
		}
	}
	if !found {
		m.mu.Unlock()
		return fmt.Errorf("unknown plugin command: %s/%s", pluginID, commandID)
	}
	key := pluginID + "/" + commandID
	if m.commandActive[key] {
		m.mu.Unlock()
		return nil
	}
	var evicted detached
	var hasEvicted bool
	sess := m.sessions[pluginID]
	if sess == nil {
		if len(m.sessions) >= m.options.MaxActiveProcesses {
			evicted, hasEvicted = m.evictIdleLocked(pluginID)
			if !hasEvicted {
				m.mu.Unlock()
				return errors.New(locales.PluginActiveProcessLimit())
			}
		}
		sess = &session{client: m.newClient(registration)}
		if m.theme != nil {
			sess.client.SetTheme(*m.theme)
		}
		m.sessions[pluginID] = sess
	}
	m.commandActive[key] = true
	if sess.idle != nil {
		sess.idle.Stop()
		sess.idle = nil
	}
	sess.busy++
	timeout := time.Duration(m.options.QueryTimeoutMs) * time.Millisecond
	m.mu.Unlock()
	if hasEvicted {
		go m.closeSession(evicted, false)
	}
	err := sess.client.ExecuteCommand(ctx, commandID, timeout)
	m.mu.Lock()
	delete(m.commandActive, key)
	sess.busy--
	if m.sessions[pluginID] != sess {
		m.mu.Unlock()
		return err
	}
	if err != nil && ctx.Err() == nil {
		sess.failures++
		if sess.failures >= maxConsecutiveFailures {
			m.paused[pluginID] = true
		}
	} else if err == nil {
		sess.failures = 0
	}
	m.scheduleIdleLocked(pluginID, sess)
	m.mu.Unlock()
	if err != nil {
		m.commandsChanged()
	}
	return err
}

// OpenView starts the plugin on demand and opens a declarative view session.
func (m *Manager) OpenView(ctx context.Context, pluginID string, req protocol.ViewOpenRequest) (protocol.ViewModel, error) {
	sess, timeout, err := m.acquireViewSession(pluginID, true)
	if err != nil {
		return protocol.ViewModel{}, err
	}
	view, err := sess.client.OpenView(ctx, req, timeout)
	m.mu.Lock()
	sess.busy--
	if err == nil {
		if sess.activeViews == nil {
			sess.activeViews = map[string]bool{}
		}
		sess.activeViews[req.SessionID] = true
		sess.failures = 0
	}
	m.scheduleIdleLocked(pluginID, sess)
	m.mu.Unlock()
	return view, err
}

// SendViewEvent delivers a user interaction event to an active plugin view session.
func (m *Manager) SendViewEvent(ctx context.Context, pluginID string, event protocol.ViewEvent) (protocol.ViewEventResult, error) {
	sess, timeout, err := m.acquireViewSession(pluginID, false)
	if err != nil {
		return protocol.ViewEventResult{}, err
	}
	res, err := sess.client.SendViewEvent(ctx, event, timeout)
	m.mu.Lock()
	sess.busy--
	if err == nil && res.Close {
		delete(sess.activeViews, event.SessionID)
	}
	m.scheduleIdleLocked(pluginID, sess)
	m.mu.Unlock()
	return res, err
}

// CloseView ends an active plugin view session and releases idle hold.
func (m *Manager) CloseView(ctx context.Context, pluginID, sessionID string) {
	m.mu.Lock()
	sess := m.sessions[pluginID]
	if sess == nil {
		m.mu.Unlock()
		return
	}
	delete(sess.activeViews, sessionID)
	sess.busy++
	m.mu.Unlock()
	_ = sess.client.CloseView(ctx, sessionID)
	m.mu.Lock()
	sess.busy--
	m.scheduleIdleLocked(pluginID, sess)
	m.mu.Unlock()
}

// Registration returns the installed registration for pluginID, if present.
func (m *Manager) Registration(pluginID string) (protocol.Registration, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.registrationLocked(pluginID)
}

func (m *Manager) registrationLocked(pluginID string) (protocol.Registration, bool) {
	for _, r := range m.installed {
		if r.Manifest.ID == pluginID {
			return r, true
		}
	}
	return protocol.Registration{}, false
}

func (m *Manager) acquireViewSession(pluginID string, allowStart bool) (*session, time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.disposed || m.replacing[pluginID] {
		return nil, 0, errors.New(locales.PluginProcessRecycled())
	}
	if !containsFold(m.options.EnabledIDs, pluginID) {
		return nil, 0, errors.New(locales.PluginDisabledExecute(pluginID))
	}
	registration, found := m.registrationLocked(pluginID)
	if !found {
		return nil, 0, fmt.Errorf("unknown plugin: %s", pluginID)
	}
	sess := m.sessions[pluginID]
	if sess == nil {
		if !allowStart {
			return nil, 0, errors.New(locales.PluginProcessRecycled())
		}
		if len(m.sessions) >= m.options.MaxActiveProcesses {
			evicted, ok := m.evictIdleLocked(pluginID)
			if !ok {
				return nil, 0, errors.New(locales.PluginActiveProcessLimit())
			}
			go m.closeSession(evicted, false)
		}
		sess = &session{client: m.newClient(registration), activeViews: map[string]bool{}}
		if m.theme != nil {
			sess.client.SetTheme(*m.theme)
		}
		m.sessions[pluginID] = sess
	}
	if sess.idle != nil {
		sess.idle.Stop()
		sess.idle = nil
	}
	sess.busy++
	return sess, time.Duration(m.options.QueryTimeoutMs) * time.Millisecond, nil
}

// Statuses returns one row per installed plugin, in package order, including
// the plugins whose process is not running: those keep the numbers they last
// reported. The settings page draws these rows, so the call takes the
// manager's lock only to copy data and never waits for a plugin.
func (m *Manager) Statuses() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Status, 0, len(m.installed))
	for _, registration := range m.installed {
		id := registration.Manifest.ID
		row := Status{
			Registration: registration,
			Enabled:      containsFold(m.options.EnabledIDs, id),
			GlobalQuery:  containsFold(m.options.GlobalQueryIDs, id),
			Paused:       m.paused[id],
			Replacing:    m.replacing[id],
		}
		switch {
		case m.sessions[id] != nil:
			session := m.sessions[id]
			row.Failures = session.failures
			row.Dropped = session.dropped
			row.DropNote = session.dropNote
			row.ClientStats = session.client.Stats()
		case m.history[id] != (runtimeState{}):
			state := m.history[id]
			row.Failures = state.failures
			row.Dropped = state.dropped
			row.DropNote = state.dropNote
			row.ClientStats = state.stats
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Registration.Manifest.ID < out[j].Registration.Manifest.ID })
	return out
}

func errorResult(id, name, message string) model.Result {
	return model.Result{Entry: model.Entry{
		ID:       "plugin-error:" + id,
		Title:    locales.PluginUnavailableTitle(name),
		Subtitle: message,
		Kind:     model.Plugin,
		SourceID: "plugins",
	}, Score: -1}
}

// validateResult reports whether a plugin result may be shown, and when it may
// not, which rule it broke: the reason goes to the plugin's diagnostics, where
// it is the only feedback a plugin author gets for a result that silently does
// not appear.
func validateResult(result protocol.Result) (string, bool) {
	switch {
	case result.ID == "":
		return locales.PluginValidateResultNoID(), false
	case len(result.ID) > 512:
		return locales.PluginValidateResultIDTooLong(), false
	case strings.TrimSpace(result.Title) == "":
		return locales.PluginValidateResultNoTitle(), false
	case len(result.Title) > 1000:
		return locales.PluginValidateResultTitleTooLong(), false
	case len(result.Subtitle) > 4000:
		return locales.PluginValidateResultSubtitleTooLong(), false
	case len(result.Actions) > 10:
		return locales.PluginValidateResultActionsTooMany(), false
	case len(result.PreviewText) > 16000:
		return locales.PluginValidateResultPreviewTooLong(), false
	}
	return "", true
}

func validateAction(action protocol.Action) (string, bool) {
	switch {
	case action.ID == "":
		return locales.PluginValidateActionNoID(), false
	case len(action.ID) > 200:
		return locales.PluginValidateActionIDTooLong(), false
	case strings.TrimSpace(action.Title) == "":
		return locales.PluginValidateActionNoTitle(), false
	case len(action.Title) > 200:
		return locales.PluginValidateActionTitleTooLong(), false
	case len(action.Value) > 16000:
		return locales.PluginValidateActionValueTooLong(), false
	}
	switch action.Kind {
	case protocol.KindCopyText, protocol.KindInvoke:
		return "", true
	case protocol.KindOpenView:
		if strings.TrimSpace(action.Value) != "" {
			return "", true
		}
		return locales.PluginValidateActionKind(action.Kind), false
	case protocol.KindOpenURL:
		if strings.HasPrefix(action.Value, "http://") || strings.HasPrefix(action.Value, "https://") {
			return "", true
		}
		return locales.PluginValidateActionOpenURL(truncate(action.Value, 80)), false
	case protocol.KindOpenPath:
		if filepath.IsAbs(action.Value) {
			return "", true
		}
		return locales.PluginValidateActionOpenPath(truncate(action.Value, 80)), false
	default:
		return locales.PluginValidateActionKind(action.Kind), false
	}
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

func containsFold(items []string, value string) bool {
	for _, item := range items {
		if strings.EqualFold(item, value) {
			return true
		}
	}
	return false
}
