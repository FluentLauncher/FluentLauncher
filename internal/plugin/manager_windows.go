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
}

// SetHostProvider must be called during startup, before plugins are queried.
func (m *Manager) SetHostProvider(factory func(protocol.Registration) HostProvider) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hostFactory = factory
}

func (m *Manager) newClient(registration protocol.Registration) *Client {
	client := NewClient(registration.Path(), registration.Manifest.ID)
	client.requiresHost = len(registration.Manifest.RequiredHostServices) > 0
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
	var autoStart []protocol.Registration
	if !m.disposed {
		for _, registration := range m.installed {
			id := registration.Manifest.ID
			if registration.Manifest.BackgroundStartup &&
				containsFold(options.EnabledIDs, id) &&
				!m.paused[id] &&
				!m.replacing[id] &&
				m.sessions[id] == nil {
				autoStart = append(autoStart, registration)
			}
		}
	}
	m.mu.Unlock()
	for _, item := range closing {
		go m.closeSession(item, true)
	}
	for _, registration := range autoStart {
		go m.startBackground(registration)
	}
	m.commandsChanged()
}

func (m *Manager) startBackground(registration protocol.Registration) {
	id := registration.Manifest.ID
	m.mu.Lock()
	if m.disposed || m.replacing[id] || m.paused[id] || !containsFold(m.options.EnabledIDs, id) {
		m.mu.Unlock()
		return
	}
	if m.sessions[id] != nil || len(m.sessions) >= m.options.MaxActiveProcesses {
		m.mu.Unlock()
		return
	}
	current := false
	for _, installed := range m.installed {
		if installed.Manifest.ID == id && installed.Manifest.BackgroundStartup {
			registration, current = installed, true
			break
		}
	}
	if !current {
		m.mu.Unlock()
		return
	}
	sess := &session{client: m.newClient(registration)}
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
		for _, keyword := range registration.Manifest.Keywords {
			if keyword == "" {
				continue
			}
			if strings.EqualFold(trimmed, keyword) {
				return true
			}
			if len(trimmed) > len(keyword) && strings.EqualFold(trimmed[:len(keyword)], keyword) && trimmed[len(keyword)] == ' ' {
				return true
			}
		}
	}
	return false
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

	type route struct {
		registration protocol.Registration
		text         string
		keyword      string
	}
	routes := make([]route, 0)
	for _, registration := range installed {
		if !containsFold(options.EnabledIDs, registration.Manifest.ID) {
			continue
		}
		if text, keyword, ok := m.route(registration, q, options); ok {
			routes = append(routes, route{registration, text, keyword})
		}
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
			batch := m.searchOne(ctx, item.registration, item.text, item.keyword, min(limit, options.MaxResults), version, options)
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

func (m *Manager) route(registration protocol.Registration, q search.Query, options settings.PluginOptions) (string, string, bool) {
	for _, keyword := range registration.Manifest.Keywords {
		if strings.EqualFold(q.Text, keyword) {
			return "", keyword, true
		}
		if len(q.Text) > len(keyword) && strings.EqualFold(q.Text[:len(keyword)], keyword) && q.Text[len(keyword)] == ' ' {
			return strings.TrimSpace(q.Text[len(keyword)+1:]), keyword, true
		}
	}
	if q.Scope == search.ScopeAll && containsFold(options.GlobalQueryIDs, registration.Manifest.ID) {
		return q.Text, "", true
	}
	return "", "", false
}

func (m *Manager) searchOne(ctx context.Context, registration protocol.Registration, text, keyword string,
	limit int, version int64, options settings.PluginOptions) []model.Result {
	if ctx.Err() != nil {
		return nil
	}
	id := registration.Manifest.ID
	m.mu.Lock()
	if m.disposed || m.replacing[id] {
		m.mu.Unlock()
		return nil
	}
	// A routed query may have been queued just before replacement. Use the
	// current manifest/path after the replacement unblocks, not that snapshot.
	current := false
	for _, installed := range m.installed {
		if installed.Manifest.ID == id {
			registration, current = installed, true
			break
		}
	}
	if !current {
		m.mu.Unlock()
		return nil
	}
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
	if err != nil {
		sess.busy--
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			// A search replaced by the next keystroke is not a plugin failure:
			// counting it would pause a plugin the user is merely typing at.
			m.scheduleIdleLocked(id, sess)
			m.mu.Unlock()
			return nil
		}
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
	sess.busy--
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
	var registration protocol.Registration
	found := false
	for _, installed := range m.installed {
		if installed.Manifest.ID == pluginID {
			registration = installed
			for _, command := range installed.Manifest.Commands {
				if command.ID == commandID && command.Activation == "invoke" {
					found = true
				}
			}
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
	var registration protocol.Registration
	found := false
	for _, installed := range m.installed {
		if installed.Manifest.ID == pluginID {
			registration = installed
			found = true
			break
		}
	}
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

// Restart stops a plugin's process and clears the pause that consecutive
// failures set, so the next search starts it again with a clean slate. The
// settings page offers it on a paused plugin, which is the only way back
// without editing the configuration file.
func (m *Manager) Restart(id string) {
	m.mu.Lock()
	item := m.detachLocked(id)
	delete(m.paused, id)
	delete(m.history, id)
	var bgReg *protocol.Registration
	if !m.disposed && containsFold(m.options.EnabledIDs, id) {
		for _, reg := range m.installed {
			if reg.Manifest.ID == id && reg.Manifest.BackgroundStartup {
				r := reg
				bgReg = &r
				break
			}
		}
	}
	m.mu.Unlock()
	// No history: a restart is a clean slate, including the page's numbers.
	m.closeSession(item, false)
	if bgReg != nil {
		go m.startBackground(*bgReg)
	}
	m.commandsChanged()
}

// SetLocale broadcasts a launcher UI language change to every running plugin
// that advertises the "locale" capability without waking stopped plugins.
func (m *Manager) SetLocale(locale string) {
	if locale == "" {
		return
	}
	m.mu.Lock()
	clients := make([]*Client, 0, len(m.sessions))
	for _, sess := range m.sessions {
		clients = append(clients, sess.client)
	}
	m.mu.Unlock()
	for _, client := range clients {
		go func(c *Client) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			c.NotifyLocale(ctx, locale)
		}(client)
	}
}

// evictIdleLocked detaches the least-recently-used idle session (busy == 0 and
// no open views) so a new plugin can start without failing on MaxActiveProcesses.
// Background-startup plugins are spared unless no non-background idle session exists.
func (m *Manager) evictIdleLocked(excludeID string) (detached, bool) {
	bgIDs := make(map[string]bool, len(m.installed))
	for _, reg := range m.installed {
		if reg.Manifest.BackgroundStartup {
			bgIDs[reg.Manifest.ID] = true
		}
	}
	pick := func(allowBackground bool) string {
		var victimID string
		var oldest time.Time
		for id, sess := range m.sessions {
			if id == excludeID || sess.busy > 0 || len(sess.activeViews) > 0 {
				continue
			}
			if !allowBackground && bgIDs[id] {
				continue
			}
			lastUsed := sess.client.Stats().LastUsed
			if victimID == "" || lastUsed.Before(oldest) {
				victimID = id
				oldest = lastUsed
			}
		}
		return victimID
	}
	victim := pick(false)
	if victim == "" {
		victim = pick(true)
	}
	if victim == "" {
		return detached{}, false
	}
	return m.detachLocked(victim), true
}

// Stop ends a plugin's process. It waits for a query in flight to finish,
// because the uninstall path deletes the package right after: a process still
// running from that directory would keep the files locked on Windows.
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	item := m.detachLocked(id)
	delete(m.paused, id)
	m.mu.Unlock()
	m.closeSession(item, true)
}

// ReplacePackage blocks new queries/actions while replacing an installed
// executable. Download and verification must finish before calling this, so
// the current version remains usable during network requests. It waits for
// the detached process to exit before the installer touches its files.
func (m *Manager) ReplacePackage(id string, apply func() ([]protocol.Registration, error)) error {
	m.mu.Lock()
	if m.disposed || m.replacing[id] {
		m.mu.Unlock()
		return errors.New("plugin manager is closing or already replacing this package")
	}
	m.replacing[id] = true
	item := m.detachLocked(id)
	m.mu.Unlock()
	m.commandsChanged()
	m.closeSession(item, true)
	installed, err := apply()
	m.mu.Lock()
	var restart *protocol.Registration
	if err == nil {
		m.installed = installed
		delete(m.paused, id)
		if !m.disposed && containsFold(m.options.EnabledIDs, id) {
			for i := range installed {
				if installed[i].Manifest.ID == id && installed[i].Manifest.BackgroundStartup {
					reg := installed[i]
					restart = &reg
					break
				}
			}
		}
	}
	delete(m.replacing, id)
	m.mu.Unlock()
	if restart != nil {
		go m.startBackground(*restart)
	}
	m.commandsChanged()
	return err
}

func (m *Manager) Dispose() {
	m.mu.Lock()
	m.disposed = true
	items := make([]detached, 0, len(m.sessions))
	for id := range m.sessions {
		items = append(items, m.detachLocked(id))
	}
	m.mu.Unlock()
	for _, item := range items {
		m.closeSession(item, false)
	}
}

func (m *Manager) scheduleIdleLocked(id string, session *session) {
	session.idleEpoch++
	if session.busy != 0 || len(session.activeViews) > 0 || m.disposed {
		return
	}
	seconds := m.options.IdleSeconds
	if seconds <= 0 {
		seconds = 120
	}
	if session.idle != nil {
		session.idle.Stop()
	}
	epoch := session.idleEpoch
	session.idle = time.AfterFunc(time.Duration(seconds)*time.Second, func() { m.recycleIdle(id, session, epoch) })
}

func (m *Manager) recycleIdle(id string, sess *session, epoch uint64) {
	m.mu.Lock()
	if m.sessions[id] != sess || sess.busy != 0 || len(sess.activeViews) > 0 || m.disposed || epoch != sess.idleEpoch {
		m.mu.Unlock()
		return
	}
	// Checking activity participates in the same busy count as user requests.
	// A request arriving during the check must keep the session alive as well.
	sess.busy++
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	active, err := sess.client.HasActivity(ctx)
	cancel()
	m.mu.Lock()
	sess.busy--
	if m.sessions[id] != sess || m.disposed {
		m.mu.Unlock()
		return
	}
	if (err == nil && active) || sess.busy != 0 || len(sess.activeViews) > 0 || epoch != sess.idleEpoch {
		m.scheduleIdleLocked(id, sess)
		m.mu.Unlock()
		return
	}
	item := m.detachLocked(id)
	m.mu.Unlock()
	m.closeSession(item, true)
}

// detached pairs a session with its plugin id, so it can be closed after the
// manager's lock is released.
type detached struct {
	id      string
	session *session
}

// detachLocked takes a session out of the maps without stopping its process;
// the caller closes it once the lock is free.
func (m *Manager) detachLocked(id string) detached {
	session, ok := m.sessions[id]
	if !ok {
		return detached{}
	}
	delete(m.sessions, id)
	if session.idle != nil {
		session.idle.Stop()
	}
	return detached{id: id, session: session}
}

// closeSession stops one detached process and, when asked, keeps the numbers it
// last reported, so the page can still say how fast a plugin was, and why it
// failed, after the process is gone. It must not be called with the manager's
// lock held: closing waits for a query in flight.
func (m *Manager) closeSession(item detached, record bool) {
	if item.session == nil {
		return
	}
	item.session.client.Close()
	m.mu.Lock()
	cb := m.onSessionClosed
	m.mu.Unlock()
	if cb != nil {
		cb(item.id)
	}
	if !record {
		return
	}
	m.mu.Lock()
	m.history[item.id] = runtimeState{
		stats:    item.session.client.Stats(),
		failures: item.session.failures,
		dropped:  item.session.dropped,
		dropNote: item.session.dropNote,
	}
	m.mu.Unlock()
}

func (m *Manager) has(id string) bool {
	for _, registration := range m.installed {
		if registration.Manifest.ID == id {
			return true
		}
	}
	return false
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
