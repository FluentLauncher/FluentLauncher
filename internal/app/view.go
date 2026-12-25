package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/locales"
)

var searchIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`))

func (a *App) view(c *ui.Context) {
	if a.diagnostics != nil && a.diagnostics.Active() {
		started := time.Now()
		defer func() { a.diagnostics.Measure("ui_build", time.Since(started)) }()
	}
	theme := *c.Theme()
	a.applyUITheme(&theme)
	c.SetTheme(&theme)

	if a.promptOpen {
		a.drawShell(c, &theme, func() { a.drawPrompt(c, &theme) })
		return
	}
	if a.actionsOpen {
		a.drawShell(c, &theme, func() { a.drawActions(c, &theme) })
		return
	}
	if a.panelView != nil {
		// Plugin forms use the settings typography at the default panel scale.
		theme.FontSize = max(settingsFontSize*0.85, theme.FontSize*settingsFontSize/float32(settings.DefaultTheme().FontSize))
		c.SetTheme(&theme)
		a.drawShell(c, &theme, func() { a.drawPluginView(c, &theme, a.panelView, false) })
		return
	}
	if a.pendingOpen {
		a.pendingOpen = false
		a.executeSelected(model.Open)
	}

	// Ctrl chords can reach window shortcuts while the IME owns Enter.
	if !a.composing {
		for _, id := range []string{"search.dismiss", "search.execute", "search.next", "search.previous", "search.actions"} {
			if a.shortcut(c, id) {
				a.runSearchCommand(id)
			}
		}
		a.pluginShortcuts(c)
	}

	a.drawShell(c, &theme, func() {
		ui.Column(c).Fill().Children(func() {
			value := a.displayTheme()
			searchRow := ui.Row(c).Height(float32(clampFloat(value.SearchHeight, 36, 120))).
				Padding(0, 18).Gap(12).AlignItems(ui.Center)
			focused := a.input.Focused(c)
			searchRow.Children(func() {
				icon := ui.Icon(c, searchIcon).FontSize(theme.FontSize * 1.25)
				color := theme.TextMuted
				if focused {
					color = theme.Accent
				}
				icon.TextColor(icon.AnimateColor("focus", color, feedbackMotion))
				in := ui.TextInputBase(c, &a.query).Bind(&a.input).Grow(1).FontSize(theme.FontSize * 1.375).
					Placeholder(locales.PanelSearchPlaceholder()).Label(locales.PanelSearchLabel()).OnTextKey(a.searchTextKey)
				if in.Changed() {
					a.notice = ""
					a.clearTransientStatus()
					a.updateResults()
				}
				a.composing = in.Composing()
				a.panelGrip(c, &theme)
			})
			ui.Divider(c)
			a.resultsArea(c, &theme)
			ui.Divider(c)
			a.footer(c, &theme)
		})
	})
}

// panelGrip is the handle that drags the panel around the desktop: the
// window moves with the pointer, and the app remembers where it was left so
// that the next one opens there.
func (a *App) panelGrip(c *ui.Context, theme *ui.Theme) {
	grip := ui.Box(c).Size(16, 22).Radius(4).Label(locales.PanelGripLabel()).Tooltip(locales.PanelGripLabel()).Cursor(ui.CursorMove)
	grip.Draw(func(p *ui.Painter, r ui.Rect) {
		color := theme.TextMuted.Alpha(0.65)
		for row := 0; row < 3; row++ {
			for column := 0; column < 2; column++ {
				p.Fill(ui.Rect{
					X: r.X + r.W/2 - 3 + float32(column)*4,
					Y: r.Y + r.H/2 - 6 + float32(row)*5,
					W: 2, H: 2,
				}, color, 1)
			}
		}
	})
	if grip.Hovered() {
		grip.Background(theme.Surface.Alpha(0.6))
	}
	grip.DragWindow()
}

func (a *App) resultsArea(c *ui.Context, theme *ui.Theme) {
	a.listHover = a.listHoverNext
	a.listHoverNext = -1
	if a.hotkeyNotice != "" {
		ui.Row(c).Padding(12, 16).Children(func() {
			ui.Text(c, a.hotkeyNotice).FontSize(theme.FontSize * 0.78).TextColor(theme.Warning)
		})
		ui.Divider(c)
	}
	if a.notice != "" {
		ui.Row(c).Padding(12, 16).Children(func() {
			ui.Text(c, a.notice).FontSize(theme.FontSize * 0.78).TextColor(theme.Danger)
		})
		ui.Divider(c)
	}
	// Selection belongs to our configurable commands. Giving List.Selected a
	// pointer also enables MyGo's fixed navigation keys, bypassing remapping.
	a.list.Selected = nil
	a.list.Key = func(i int) any { return a.results[i].Entry.ID }
	a.list.Label = func(i int) string { return a.results[i].Entry.Title }
	// Without Selected the list paints no chosen row; a.row draws the
	// translucent selectionTint itself, so the theme needs no override.
	ui.List(c, &a.list, len(a.results), func(i int) { a.row(c, theme, i) }).Focusable().Grow(1).Padding(6).HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown {
			for _, id := range []string{"search.dismiss", "search.execute", "search.next", "search.previous", "search.actions"} {
				if a.matchesShortcut(id, ev.Mods, ev.Key) {
					a.runSearchCommand(id)
					return true
				}
			}
		}
		return false
	}).Children(func() {
		if len(a.results) == 0 {
			message := locales.PanelEmptySearch()
			if strings.TrimSpace(a.query) == "" {
				message = locales.PanelEmptyQuery()
			}
			if a.loading.Load() {
				message = locales.PanelLoading()
			}
			ui.Text(c, message).TextColor(theme.TextMuted).Padding(16)
		}
	})
}

func (a *App) row(c *ui.Context, theme *ui.Theme, index int) {
	item := a.results[index]
	background := ui.Transparent
	text, muted := theme.Text, theme.TextMuted
	switch {
	case index == a.chosen:
		background = selectionTint(theme)
		text, muted = theme.Text, theme.TextMuted
	case index == a.listHover:
		background = theme.Surface.Alpha(0.8)
	}
	vertical := float32(a.displayTheme().RowPadding) / 2
	if vertical < 3 {
		vertical = 3
	}
	c.Key(item.Entry.ID)
	row := ui.Row(c).Padding(vertical, 10).Gap(12).AlignItems(ui.Center).Radius(8).Background(background).Transition(feedbackTransition).
		Role(ui.RoleListItem).Selected(index == a.chosen)
	row.Children(func() {
		if bitmap := a.resultIcon(item.Entry); bitmap != nil {
			ui.Image(c, bitmap).Size(float32(a.iconSize), float32(a.iconSize))
		} else if svg := builtinIcon(item.Entry); svg != nil {
			ui.Icon(c, svg).FontSize(float32(a.iconSize) * 0.66).TextColor(muted)
		} else {
			ui.Avatar(c, item.Entry.Title, nil).Size(float32(a.iconSize), float32(a.iconSize))
		}
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Text(c, item.Entry.Title).TextColor(text).SingleLine()
			if item.Entry.Subtitle != "" {
				ui.Text(c, item.Entry.Subtitle).FontSize(theme.FontSize * 0.72).TextColor(muted).SingleLine()
			}
		})
		if item.Entry.Kind == model.Workspace {
			ui.Text(c, locales.PanelWorkspaceBadge()).FontSize(theme.FontSize * 0.65).TextColor(muted)
		}
		if index == a.chosen {
			ui.Text(c, a.primaryShortcutHint("search.actions")).FontSize(theme.FontSize * 0.75).
				TextColor(muted).SingleLine().Tooltip(a.shortcutHint("search.actions"))
		}
	})
	if row.RightClicked() && a.canActOnResults() {
		a.selectResult(index)
		a.openActions()
	}
	if row.Clicked() && a.canActOnResults() {
		a.selectResult(index)
		a.pendingOpen = true
	}
	if row.Hovered() {
		a.listHoverNext = index
	}
}

func (a *App) footer(c *ui.Context, theme *ui.Theme) {
	a.expireTransientStatus(time.Now())
	parts := []string{}
	status := a.transientStatus
	if status == "" {
		status = a.status
	}
	if status != "" {
		parts = append(parts, status)
	}
	parts = append(parts, a.statusParts(a.lastBatches)...)
	if a.mem != "" {
		parts = append(parts, a.mem)
	}
	ui.Row(c).Padding(8, 16).Gap(12).Children(func() {
		ui.Text(c, strings.Join(parts, " · ")).FontSize(theme.FontSize * 0.72).TextColor(theme.TextMuted).Grow(1).SingleLine()
		hints := []string{}
		if a.hotkeyActive != "" {
			hints = append(hints, a.hotkeyActive)
		}
		for _, id := range []string{"search.previous", "search.next", "search.execute", "search.actions", "search.dismiss"} {
			if key := a.primaryShortcutHint(id); key != "" {
				hints = append(hints, key)
			}
		}
		ui.Text(c, strings.Join(hints, " · ")).FontSize(theme.FontSize * 0.72).TextColor(theme.TextMuted).SingleLine()
	})
}

func (a *App) drawPrompt(c *ui.Context, theme *ui.Theme) {
	if a.shortcut(c, "prompt.cancel") {
		a.promptOpen = false
		a.input.Focus()
		return
	}
	ui.Column(c).Fill().Padding(20).Gap(12).Children(func() {
		ui.Text(c, a.promptTitle).FontSize(theme.FontSize * 1.15).Bold().TextColor(theme.Text)
		if a.promptReadOnly {
			ui.TextArea(c, &a.promptValue).ReadOnly(true).Grow(1).MinHeight(80)
		} else {
			ui.TextInput(c, &a.promptValue).AutoFocus().FontSize(theme.FontSize * 1.125).OnTextKey(func(k ui.TextKey) bool {
				if a.matchesShortcut("prompt.confirm", k.Mods, k.Key) {
					a.savePrompt()
					return true
				}
				if a.matchesShortcut("prompt.cancel", k.Mods, k.Key) {
					a.promptOpen = false
					a.input.Focus()
					return true
				}
				return false
			})
			if a.shortcut(c, "prompt.confirm") {
				a.savePrompt()
				return
			}
		}
		ui.Row(c).Gap(8).Children(func() {
			if a.promptReadOnly {
				if ui.PrimaryButton(c, locales.CommonCopyAll()).Clicked() {
					mygo.Clipboard.WriteText(a.promptValue)
					a.promptOpen = false
					a.input.Focus()
				}
				if ui.Button(c, locales.CommonClose()).Clicked() {
					a.promptOpen = false
					a.input.Focus()
				}
			} else {
				if ui.PrimaryButton(c, locales.CommonSave()).Clicked() {
					a.savePrompt()
				}
				if ui.Button(c, locales.CommonCancel()).Clicked() {
					a.promptOpen = false
					a.input.Focus()
				}
			}
		})
	})
}

func (a *App) drawActions(c *ui.Context, theme *ui.Theme) {
	if a.shortcut(c, "actions.dismiss") {
		a.hideActions()
		return
	}
	// Numbered shortcuts follow the displayed order, including plugin and
	// tool actions. Longer menus remain navigable with the arrow keys.
	for i := 0; i < min(len(a.actions), 9); i++ {
		if a.shortcut(c, "actions.slot."+strconv.Itoa(i+1)) {
			a.actionIndex = i
			a.runAction()
			return
		}
	}
	// The menu scrolls when it is taller than the panel; a row chosen with
	// the keyboard is brought into view in that frame only, so the wheel
	// can still scroll it away afterwards.
	reveal := false
	if a.shortcut(c, "actions.next") {
		a.actionIndex = min(a.actionIndex+1, len(a.actions)-1)
		reveal = true
	}
	if a.shortcut(c, "actions.previous") {
		a.actionIndex = max(a.actionIndex-1, 0)
		reveal = true
	}
	if a.shortcut(c, "actions.execute") {
		a.runAction()
		return
	}
	entry, _ := a.selected()
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Padding(16, 18).Children(func() {
			ui.Text(c, entry.Title).FontSize(theme.FontSize * 1.15).Bold().TextColor(theme.Text)
		})
		ui.Divider(c)
		ui.Scroll(c).Grow(1).Children(func() {
			a.drawActionRows(c, theme, reveal)
		})
		ui.Divider(c)
		ui.Row(c).Padding(8, 16).Children(func() {
			ui.Text(c, strings.Join([]string{a.shortcutHint("actions.previous") + " / " + a.shortcutHint("actions.next"), a.shortcutHint("actions.execute"), a.shortcutHint("actions.dismiss")}, " · ")).FontSize(theme.FontSize * 0.72).TextColor(theme.TextMuted)
		})
	})
}

func (a *App) drawActionRows(c *ui.Context, theme *ui.Theme, reveal bool) {
	ui.Column(c).Padding(6).Bind(&a.actionsFocus).Focusable().AutoFocus().Children(func() {
		a.actionsHover = a.actionsHoverNext
		a.actionsHoverNext = -1
		for i, command := range a.actions {
			background := ui.Transparent
			text := theme.Text
			switch {
			case i == a.actionIndex:
				background = selectionTint(theme)
				text = theme.Text
			case i == a.actionsHover:
				background = theme.Surface.Alpha(0.8)
			}
			row := ui.Row(c).Padding(10, 14).Radius(6).Background(background).Children(func() {
				ui.Text(c, command.Title).TextColor(text).Grow(1)
				if i < 9 {
					ui.Text(c, a.shortcutHint("actions.slot."+strconv.Itoa(i+1))).FontSize(theme.FontSize * 0.8).TextColor(theme.TextMuted)
				}
			})
			if reveal && i == a.actionIndex {
				row.ScrollIntoView()
			}
			if row.Clicked() {
				a.actionIndex = i
				a.runAction()
				return
			}
			if row.Hovered() {
				a.actionsHoverNext = i
			}
		}
	})
}

func (a *App) applyUITheme(t *ui.Theme) {
	applyThemeSettings(t, a.displayTheme())
}

func applyThemeSettings(t *ui.Theme, value settings.ThemeSettings) {
	if value.FontFamily != "" {
		t.Font = value.FontFamily
	}
	if value.FontSize > 0 {
		t.FontSize = float32(value.FontSize)
	}
	if value.CornerRadius > 0 {
		t.Radius = float32(value.CornerRadius)
	}
	if colorValue, ok := parseColor(value.AccentColor); ok {
		t.Accent = colorValue
		t.AccentHover = colorValue
		t.AccentPressed = colorValue
	}
	if colorValue, ok := parseColor(value.ForegroundColor); ok {
		t.Text = colorValue
	}
	if value.Background != settings.BackgroundMica {
		if colorValue, ok := parseOpaqueColor(value.BackgroundColor); ok {
			t.Background = colorValue
		}
	}
	// The fields, buttons and cards take a translucent plate of their own, so
	// that they read as part of the glass instead of opaque holes cut in it.
	// The plate stays visible at any window opacity, and follows the slider:
	// the more see-through the window, the lighter the plate. Native mica
	// uses a fixed plate because its appearance has no opacity control.
	opacity := float32(clampFloat(value.Opacity, 0, 1))
	if value.Background == settings.BackgroundMica {
		opacity = 1
	}
	plate := 0.35 + 0.45*opacity
	t.Surface = t.Surface.Alpha(plate)
	t.SurfaceHover = t.SurfaceHover.Alpha(min(plate+0.08, 1))
	t.SurfacePressed = t.SurfacePressed.Alpha(min(plate+0.16, 1))
	t.Border = t.Border.Alpha(min(plate+0.3, 1))
}

// drawShell paints the window's background behind its content: both go in
// the same cell of a grid, where a later sibling paints over an earlier one.
func (a *App) drawShell(c *ui.Context, theme *ui.Theme, content func()) {
	ui.Grid(c).Fill().ColumnTracks(ui.Fr(1)).RowTracks(ui.Fr(1)).Children(func() {
		a.drawBackground(c, theme)
		ui.Column(c).ColumnStart(1).RowStart(1).Fill().Children(content)
	})
}

// drawBackground paints the window's background behind the content: the
// image, the mask over it, and the plate of color or material, in that
// order. All three layers are built every time, even empty, so that changing
// a theme value never changes the view tree under the scroll: a child count
// that shifts would give the content a new identity and jump the scroll back
// to the top.
func (a *App) drawBackground(c *ui.Context, theme *ui.Theme) {
	value := a.displayTheme()
	opacity := float32(clampFloat(value.Opacity, 0, 1))
	// The window has per-pixel alpha: whatever the view leaves unpainted
	// exposes the native mica material, or the desktop for other modes
	// (blurred for acrylic). Controls and text keep their own opacity.
	c.Root().Background(ui.Transparent)
	image := value.Background == settings.BackgroundImage
	layer := func() ui.Element {
		return ui.Box(c).ColumnStart(1).RowStart(1).Fill().IgnoreInput(true)
	}

	// 1. The image, at the window's opacity: the picture itself shows what is
	// behind the window, beyond the mask over it.
	imageLayer := layer()
	if image && a.background != nil {
		if value.ImageBlur > 0 {
			imageLayer.Blur(float32(value.ImageBlur)).Cache()
		}
		imageLayer.Opacity(opacity)
		imageLayer.Draw(func(p *ui.Painter, r ui.Rect) {
			if value.ImageCover {
				p.Image(a.background, r, ui.Cover)
			} else {
				p.Image(a.background, r, ui.Contain)
			}
		})
	}

	// 2. The mask over the image: the more opaque it is, the paler the image,
	// and at zero the image shows as it is.
	maskLayer := layer()
	if image {
		maskLayer.Background(theme.Background.Alpha(float32(clampFloat(value.ImageMaskOpacity, 0, 1))))
	}

	// 3. The plate of color: the solid, the gradient, or the tint of a
	// material over the blur the window turns on. Mica leaves the system
	// material unpainted; other modes use the opacity slider and ignore a
	// color's own alpha so it cannot make the window translucent twice.
	plate := layer()
	nativeMica := c.Vibrancy()
	plate.Draw(func(p *ui.Painter, r ui.Rect) {
		a.drawBackgroundPlate(p, r, theme, value, nativeMica)
	})
}

// Native mica paints nothing over DWM's material. The theme's opaque base is
// used only when the system material is unavailable, including the miniature.
func (a *App) drawBackgroundPlate(p *ui.Painter, r ui.Rect, theme *ui.Theme, value settings.ThemeSettings, nativeMica bool) {
	opacity := float32(clampFloat(value.Opacity, 0, 1))
	tint := theme.Background
	if parsed, ok := parseOpaqueColor(value.BackgroundColor); ok {
		tint = parsed
	}
	switch value.Background {
	case settings.BackgroundImage:
	case settings.BackgroundGradient:
		to := theme.Surface
		if parsed, ok := parseOpaqueColor(value.GradientColor); ok {
			to = parsed
		}
		p.FillGradient(r, ui.LinearGradient{From: withAlpha(tint, opacity), To: withAlpha(to, opacity), Angle: 180}, 0)
	case settings.BackgroundMica:
		if !nativeMica {
			p.Fill(r, theme.Background.Alpha(1), 0)
		}
	default:
		p.Fill(r, withAlpha(tint, opacity), 0)
	}
}

// withAlpha scales a color's alpha by factor, for the theme's opacity.
func withAlpha(col ui.Color, factor float32) ui.Color {
	return col.Alpha(float32(col.A) / 255 * factor)
}

// selectionTint is the plate of the item that is selected, in the results, the
// action panel, the settings sidebar and the dropdowns: a tint of the theme's
// accent rather than a solid fill, so that the window's own transparency shows
// through it. The text keeps the theme's color, so a light accent stays
// readable and the selection follows light and dark appearances.
func selectionTint(theme *ui.Theme) ui.Color {
	tint := theme.Accent
	if tint.A > 0x6B {
		tint.A = 0x6B
	}
	return tint
}

func parseColor(value string) (ui.Color, bool) {
	argb, ok := settings.TryParseColor(value)
	if !ok {
		return ui.Color{}, false
	}
	return ui.RGBA(uint8(argb>>16), uint8(argb>>8), uint8(argb), float32(argb>>24)/255), true
}

// parseOpaqueColor parses a theme color but ignores its alpha: the opacity
// slider is the only control over how transparent a background is, so a
// color with alpha of its own cannot make it translucent twice.
func parseOpaqueColor(value string) (ui.Color, bool) {
	color, ok := parseColor(value)
	if ok {
		color.A = 255
	}
	return color, ok
}

func clampFloat(v, low, high float64) float64 {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}
