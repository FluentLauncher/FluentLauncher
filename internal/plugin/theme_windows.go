//go:build windows

package plugin

import (
	"context"
	"time"

	"fluentlauncher/internal/plugin/protocol"
)

// SetTheme records the palette without starting a process or blocking the UI.
func (c *Client) SetTheme(theme protocol.Theme) {
	cloned := theme.Clone()
	c.themeMu.Lock()
	c.theme = &cloned
	c.themeMu.Unlock()
	c.themeDirty.Store(true)
}

func (c *Client) syncThemeLocked(ctx context.Context) error {
	if c.cmd == nil || !c.hasCapability("theme") {
		c.themeDirty.Store(false)
		return nil
	}
	c.themeMu.Lock()
	theme := c.theme
	c.themeMu.Unlock()
	if theme == nil || (c.sentTheme != nil && c.sentTheme.Equal(*theme)) {
		c.themeDirty.Store(false)
		return nil
	}
	if _, err := c.requestLocked(ctx, "setTheme", reqExecute, *theme, 2*time.Second); err != nil {
		return err
	}
	sent := theme.Clone()
	c.sentTheme = &sent
	c.themeDirty.Store(false)
	return nil
}

func (c *Client) syncTheme(ctx context.Context) {
	if err := c.lock(ctx); err != nil {
		return
	}
	defer func() { <-c.opGate }()
	if err := c.syncThemeLocked(ctx); err != nil {
		c.fail(err, ctx)
	}
}

func (m *Manager) SetTheme(theme protocol.Theme) {
	m.mu.Lock()
	if m.theme != nil && m.theme.Equal(theme) {
		m.mu.Unlock()
		return
	}
	cloned := theme.Clone()
	m.theme = &cloned
	for _, sess := range m.sessions {
		sess.client.SetTheme(cloned)
		go func(client *Client) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			client.syncTheme(ctx)
		}(sess.client)
	}
	m.mu.Unlock()
}
