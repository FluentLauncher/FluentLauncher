package app

import (
	"log"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"fluentlauncher/internal/core/layout"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/winapi/glass"
	"fluentlauncher/internal/winapi/windowlist"
)

func (a *App) show() {
	a.showWithQuery("")
}

func (a *App) showWithQuery(initialQuery string) {
	a.positionPanel()
	if initialQuery != "" {
		a.query = initialQuery
	} else if !a.settings.KeepLastQuery {
		a.query = ""
	}
	a.notice = ""
	a.expireTransientStatus(time.Now())
	a.pendingOpen = false
	a.hideActions()
	a.input.Focus()
	a.panel.Show()
	a.refreshIfStale()
	a.updateResults()
}

func (a *App) hidePanel() {
	a.resultsReady = false
	a.pendingOpen = false
	a.composing = false
	a.clearTransientStatus()
	a.clearSystemCommandConfirmIfMoved("")
	if a.queryCancel != nil {
		a.queryCancel()
		a.queryGeneration.Add(1)
	}
	if a.winProvider != nil {
		a.winProvider.invalidate()
	}
	if a.panel != nil {
		a.panel.Hide()
	}
}

// finishPanel hides the panel after the user acted on a result. The query
// has served its purpose, so it is cleared even when KeepLastQuery keeps it
// across a plain hide such as switching to another window.
func (a *App) finishPanel() {
	a.query = ""
	a.hidePanel()
}

const transientStatusTTL = 5 * time.Second

func (a *App) setTransientStatus(text string, ttl time.Duration) {
	if a.transientStatusTimer != nil {
		a.transientStatusTimer.Stop()
		a.transientStatusTimer = nil
	}
	a.transientStatusGen++
	gen := a.transientStatusGen
	a.transientStatus = text
	if text == "" || ttl <= 0 {
		a.transientStatusUntil = time.Time{}
		return
	}
	a.transientStatusUntil = time.Now().Add(ttl)
	a.transientStatusTimer = time.AfterFunc(ttl, func() {
		a.publishUpdate(func() {
			if a.transientStatusGen != gen {
				return
			}
			a.transientStatus = ""
			a.transientStatusUntil = time.Time{}
			a.transientStatusTimer = nil
		})
	})
}

func (a *App) expireTransientStatus(now time.Time) {
	if a.transientStatus != "" && !a.transientStatusUntil.IsZero() && !now.Before(a.transientStatusUntil) {
		a.clearTransientStatus()
	}
}

func (a *App) clearTransientStatus() {
	a.setTransientStatus("", 0)
}

func (a *App) toggle() {
	if a.panel.IsVisible() {
		a.hidePanel()
	} else {
		a.show()
	}
}

func (a *App) positionPanel() {
	a.positionPanelSize(a.settings.Width, a.settings.Height, a.settings.AnchorX, a.settings.AnchorY)
}

func (a *App) positionPanelSize(width, height int, anchorX, anchorY float64) {
	if a.panel == nil {
		return
	}
	// MyGo 0.11 maps every monitor into one DIP space without overlaps, and
	// SetBounds converts with the scale of the monitor the rectangle is on,
	// so a work area in DIPs places the panel right across mixed scales.
	var display mygo.Display
	switch a.settings.Placement {
	case settings.PlacementPrimaryScreen:
		display = mygo.Screen.PrimaryDisplay()
	case settings.PlacementActiveScreen:
		display = activeWindowDisplay()
	default:
		display = mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	}
	work := display.WorkArea
	if work.Width <= 0 || work.Height <= 0 {
		work = mygo.Rectangle{X: a.workArea.X, Y: a.workArea.Y, Width: a.workArea.Width, Height: a.workArea.Height}
	}
	if work.Width <= 0 || work.Height <= 0 {
		return
	}
	rect := layout.Calculate(layout.WorkArea{X: work.X, Y: work.Y, Width: work.Width, Height: work.Height},
		1, float64(width), float64(height), &layout.Anchor{X: anchorX, Y: anchorY})
	target := mygo.Rectangle{X: rect.X, Y: rect.Y, Width: rect.Width, Height: rect.Height}
	if a.panel.Bounds() != target {
		a.panel.SetBounds(target)
	}
}

// previewPanelSize applies the draft size to the panel while the settings
// preview resizes it, so that the real window already has the size the
// preview shows when it next opens.
func (a *App) previewPanelSize() {
	if a.panel == nil {
		return
	}
	a.panel.SetSize(a.settingsDraft.Width, a.settingsDraft.Height)
	a.positionPanelSize(a.settingsDraft.Width, a.settingsDraft.Height, a.settingsDraft.AnchorX, a.settingsDraft.AnchorY)
}

// scheduleAnchorCapture stores the panel's place once the user stops moving
// it, so that the next one opens where this one was left. The settings
// preview moves the panel too, but its place belongs to the draft until it
// is saved.
func (a *App) scheduleAnchorCapture() {
	if a.panel == nil || (a.settingsWin != nil && a.settingsWin.IsVisible()) {
		return
	}
	if a.anchorTimer != nil {
		a.anchorTimer.Stop()
	}
	a.anchorTimer = time.AfterFunc(400*time.Millisecond, func() {
		if a.panel != nil {
			a.panel.Update(func() { a.rememberPanelAnchor() })
		}
	})
}

// rememberPanelAnchor records where the panel is as the share of the room
// around it in the work area, and saves the settings.
func (a *App) rememberPanelAnchor() {
	if a.deferUntilSaved(a.rememberPanelAnchor) {
		return
	}
	if a.panel == nil || (a.settingsWin != nil && a.settingsWin.IsVisible()) {
		return
	}
	bounds := a.panel.Bounds()
	work := mygo.Screen.DisplayMatching(bounds).WorkArea
	if bounds.Width <= 0 || bounds.Height <= 0 || work.Width <= 0 || work.Height <= 0 {
		return
	}
	anchor := layout.Capture(layout.WorkArea{X: work.X, Y: work.Y, Width: work.Width, Height: work.Height},
		bounds.X, bounds.Y, bounds.Width, bounds.Height)
	// A move of a few pixels is the rounding of a placement, not the user
	// dragging the panel: do not rewrite the settings for it.
	if math.Abs(anchor.X-a.settings.AnchorX) < 0.002 && math.Abs(anchor.Y-a.settings.AnchorY) < 0.002 {
		return
	}
	a.settings.AnchorX, a.settings.AnchorY = anchor.X, anchor.Y
	a.settingsDraft.AnchorX, a.settingsDraft.AnchorY = anchor.X, anchor.Y
	a.persistCurrentSettings()
}

func (a *App) applyWindowSize() {
	if a.panel == nil {
		return
	}
	a.panel.SetSize(a.settings.Width, a.settings.Height)
}

// applyTheme switches the system appearance, window material and image.
func (a *App) applyTheme() {
	a.applyThemeFrom(a.settings.Theme)
}

// displayTheme is what the views draw: while the settings window shows,
// the draft, so appearance edits preview live; otherwise the saved theme.
func (a *App) displayTheme() settings.ThemeSettings {
	if a.settingsWin != nil && a.settingsWin.IsVisible() {
		return a.settingsDraft.Theme
	}
	return a.settings.Theme
}

// applyThemeFrom applies a theme value to both windows without persisting
// it, which the appearance page uses to preview the draft.
func (a *App) applyThemeFrom(value settings.ThemeSettings) {
	switch value.Mode {
	case settings.ThemeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case settings.ThemeDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
	if a.appliedTheme == (settings.ThemeSettings{}) || backdropMaterial(value) != backdropMaterial(a.appliedTheme) || blursBehind(value) != blursBehind(a.appliedTheme) {
		a.applyBackdrop(value)
	}
	a.loadBackground(value)
	if a.panel != nil {
		a.panel.Update(func() {})
	}
	if a.settingsWin != nil {
		a.settingsWin.Update(func() {})
	}
	for _, sess := range a.pluginWins {
		if sess.win != nil {
			sess.win.Update(func() {})
		}
	}
	a.appliedTheme = value
	a.syncPluginTheme(value)
}

// Mica uses the unmodified system backdrop. Clear live desktop blur before
// enabling it, and clear the system backdrop before enabling acrylic blur.
func (a *App) applyBackdrop(value settings.ThemeSettings) {
	windows := []*mygo.Window{a.panel, a.settingsWin, a.workspaceWin}
	for _, sess := range a.pluginWins {
		if sess.win != nil {
			windows = append(windows, sess.win)
		}
	}
	for _, win := range windows {
		a.applyWindowBackdrop(win, value)
	}
}

func (a *App) applyWindowBackdrop(win *mygo.Window, value settings.ThemeSettings) {
	if win == nil {
		return
	}
	blur := blursBehind(value)
	if blur {
		win.SetVibrancy(mygo.VibrancyNone)
	}
	if err := glass.SetBlur(win.NativeHandle(), blur); err != nil {
		log.Printf("theme: %v", err)
	}
	if !blur {
		win.SetVibrancy(backdropMaterial(value))
	}
}

func backdropMaterial(value settings.ThemeSettings) mygo.Vibrancy {
	if value.Background == settings.BackgroundMica {
		return mygo.VibrancyMica
	}
	return mygo.VibrancyNone
}

// blursBehind selects live desktop blur, independently of native mica.
func blursBehind(value settings.ThemeSettings) bool {
	return value.Background == settings.BackgroundAcrylic
}

func (a *App) refreshDisplayMetrics() {
	if a.iconSize <= 0 {
		a.iconSize = 32
	}
	scale := 1.0
	for _, display := range mygo.Screen.Displays() {
		if display.ScaleFactor > scale {
			scale = display.ScaleFactor
		}
	}
	a.scaleFactor = scale
	pixels := int(float64(a.iconSize)*a.scaleFactor + 0.5)
	a.iconPixels = min(max(pixels, a.iconSize), 256)
	if a.workArea.Width <= 0 || a.workArea.Height <= 0 {
		a.workArea = layout.WorkArea{Width: 1920, Height: 1080}
	}
	if display := mygo.Screen.PrimaryDisplay(); display.WorkArea.Width > 0 && display.WorkArea.Height > 0 {
		a.workArea = layout.WorkArea{
			X: display.WorkArea.X, Y: display.WorkArea.Y,
			Width: display.WorkArea.Width, Height: display.WorkArea.Height,
		}
	}
}

func activeWindowDisplay() mygo.Display {
	if hmon, device, cx, cy, ok := windowlist.ForegroundMonitor(); ok {
		for _, d := range mygo.Screen.Displays() {
			if (hmon != 0 && d.ID == int64(hmon)) || (device != "" && strings.EqualFold(d.Label, device)) {
				return d
			}
		}
		if d := mygo.Screen.DisplayNearestPoint(mygo.Point{X: cx, Y: cy}); d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
			return d
		}
	}
	return mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
}
