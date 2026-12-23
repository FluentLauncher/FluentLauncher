//go:build windows

package plugin

import (
	"context"
	"errors"
	"time"

	"fluentlauncher/internal/plugin/protocol"
)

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
