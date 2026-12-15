package app

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/store"
	"fluentlauncher/locales"
)

const (
	pageGeneral = iota
	pageShortcuts
	pageAppearance
	pageFiles
	pageVolume
	pageSites
	pageLaunchItems
	pagePlugins
	pageTools
	pageOther
)

// settingPages returns the sidebar's page titles, localized per frame so a
// language change shows at once.
func settingPages() []string {
	return []string{
		locales.SettingsPageGeneral(),
		locales.SettingsPageShortcuts(),
		locales.SettingsPageAppearance(),
		locales.SettingsPageFiles(),
		locales.SettingsPageVolume(),
		locales.SettingsPageSites(),
		locales.SettingsPageLaunchItems(),
		locales.SettingsPagePlugins(),
		locales.SettingsPageTools(),
		locales.SettingsPageOther(),
	}
}

// pageIcons are the sidebar's line icons, one per settings page.
var pageIcons = []*ui.SVG{
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="4" y1="7" x2="20" y2="7"/><circle cx="9" cy="7" r="2.5"/><line x1="4" y1="15" x2="20" y2="15"/><circle cx="15" cy="15" r="2.5"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="5" width="20" height="14" rx="2"/><path d="M6 9h.01M10 9h.01M14 9h.01M18 9h.01M6 13h.01M10 13h.01M14 13h.01M18 13h.01M8 16h8"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3a9 9 0 1 0 0 18c1.5 0 2-.9 2-2s-.7-2 .3-2.8c.8-.6 2.2-.2 3.5-.2 1.8 0 3.2-1.2 3.2-3C21 7.6 17 3 12 3z"/><circle cx="7.5" cy="10.5" r="1"/><circle cx="12" cy="7.5" r="1"/><circle cx="16.5" cy="10.5" r="1"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"><path d="M11 5 6 9H3v6h3l5 4z"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/><path d="M18.5 5.5a9 9 0 0 1 0 13"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a14 14 0 0 1 0 18"/><path d="M12 3a14 14 0 0 0 0 18"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M13 2 4 14h6l-1 8 9-12h-6z"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 7V3"/><path d="M15 7V3"/><path d="M18 7v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V7z"/><path d="M12 16v5"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><rect x="4" y="3" width="16" height="18" rx="2"/><path d="M8 7h8M8 12h2m4 0h2M8 17h2m4 0h2"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 7.5h.01"/></svg>`)),
}

var chevronIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`))

// settingsFontSize is the type size of the settings window, apart from the
// theme's own: that one sizes the search panel, where a large line reads at a
// glance, and would make every field of the settings dense pages oversized.
const settingsFontSize float32 = 13

const settingsSidebarRowHeight float32 = 36

func (a *App) settingsView(c *ui.Context) {
	theme := *c.Theme()
	a.applyUITheme(&theme)
	theme.FontSize = settingsFontSize
	c.SetTheme(&theme)
	pages := settingPages()
	a.settingsPage = min(max(a.settingsPage, 0), len(pages)-1)

	a.drawShell(c, &theme, func() {
		a.captionBar(c, &theme, locales.SettingsWindowTitle(), a.settingsWin)
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			a.settingsSidebar(c, &theme, pages)
			ui.Column(c).Grow(1).FillHeight().Children(func() {
				ui.Row(c).Padding(20, 24).AlignItems(ui.Center).Children(func() {
					ui.Text(c, pages[a.settingsPage]).FontSize(20).Bold().TextColor(theme.Text).Grow(1).
						ContentTransition(ui.ContentTransition{Animation: &feedbackMotion})
				})
				ui.Divider(c)
				scroll := ui.Scroll(c).Grow(1)
				if a.settingsPage == pagePlugins {
					if a.market.detail != "" {
						scroll.TrackScroll(&a.market.detailScroll)
					} else {
						scroll.TrackScroll(&a.market.browseScroll[min(max(a.market.view, 0), 2)])
					}
				}
				scroll.Children(func() {
					c.Key(a.settingsPage)
					content := ui.Column(c).Padding(20, 24).Gap(16)
					// Replace only the content, leaving the window, sidebar and
					// input handling ready while the new page settles into place.
					content.Transition(ui.ElementTransition{
						Colors: true, Animation: &navigationMotion,
						Enter: &ui.Motion{X: 8, Opacity: 0.65},
					})
					if a.settingsPage == pageShortcuts {
						content.Padding(12, 24).Gap(0)
					}
					content.Children(func() {
						switch a.settingsPage {
						case pageShortcuts:
							a.shortcutsPage(c)
						case pageGeneral:
							a.generalPage(c)
						case pageAppearance:
							a.appearancePage(c)
						case pageFiles:
							a.filesPage(c)
						case pageVolume:
							a.volumePage(c)
						case pageSites:
							a.sitesPage(c)
						case pageLaunchItems:
							a.launchItemsPage(c)
						case pagePlugins:
							a.pluginsPage(c)
						case pageTools:
							a.toolsPage(c)
						default:
							a.aboutPage(c)
						}
					})
				})
				ui.Divider(c)
				// No save or cancel buttons: every change applies and is
				// saved a moment later, so this row only reports what went
				// wrong or reassures that there is nothing to do.
				ui.Row(c).Padding(8, 24).AlignItems(ui.Center).Children(func() {
					switch {
					case a.settingsError != "":
						ui.Text(c, a.settingsError).FontSize(12).TextColor(theme.Danger)
					case a.settingsNotice != "":
						ui.Text(c, a.settingsNotice).FontSize(12).TextColor(theme.Success)
					default:
						ui.Text(c, locales.SettingsAutoSave()).FontSize(11).TextColor(theme.TextMuted)
					}
				})
			})
		})
	})
	a.updateNotesDialog(c)
	a.marketToast(c)
	if a.settingsWin != nil {
		a.maybeScheduleSettingsSave()
	}
}

// settingsSidebar is the navigation column: transparent over the window
// material, with the same selected/hover treatment as the result rows. The
// mark and the window buttons live in the caption bar above it.
func (a *App) settingsSidebar(c *ui.Context, theme *ui.Theme, pages []string) {
	hover := a.settingsHover
	next := -1
	ui.Grid(c).Width(208).FillHeight().ColumnTracks(ui.Fr(1)).RowTracks(ui.Fr(1)).Children(func() {
		// Paint one moving selection plate behind all rows so it never
		// moves or paints over their icons, labels or pointer targets.
		plate := ui.Box(c).ColumnStart(1).RowStart(1).Fill().IgnoreInput(true)
		y := plate.AnimateTo("selection-y", float32(a.settingsPage)*(settingsSidebarRowHeight+2), navigationMotion)
		color := plate.AnimateColor("selection-color", selectionTint(theme), feedbackMotion)
		plate.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + 12, Y: r.Y + 8 + y, W: r.W - 24, H: settingsSidebarRowHeight}, color, 8)
		})
		ui.Column(c).ColumnStart(1).RowStart(1).Fill().Padding(8, 12).Gap(2).Children(func() {
			for i, name := range pages {
				background := ui.Transparent
				text := theme.Text
				if i != a.settingsPage && i == hover {
					background = theme.Surface.Alpha(0.7)
				}
				c.Key(i)
				row := ui.Row(c).Height(settingsSidebarRowHeight).Padding(9, 12).Gap(10).AlignItems(ui.Center).Radius(8).Background(background).
					Transition(feedbackTransition)
				row.Children(func() {
					ui.Icon(c, pageIcons[i]).FontSize(16).TextColor(text)
					ui.Text(c, name).FontSize(13).TextColor(text).Grow(1)
				})
				if row.Clicked() {
					a.shortcutEdit = shortcutEditor{}
					a.settingsPage = i
				}
				if row.Hovered() {
					next = i
				}
			}
		})
	})
	a.settingsHover = next
}

// settingCard groups related controls on a translucent plate, so the
// window material stays visible between groups.
func settingCard(c *ui.Context, title string, body func(c *ui.Context)) {
	theme := c.Theme()
	ui.Column(c).Gap(12).Padding(16, 18).Radius(10).Background(theme.Surface.Alpha(0.8)).Children(func() {
		ui.Text(c, title).FontSize(14).Bold().TextColor(theme.Text)
		body(c)
	})
}

// settingRow puts a visible label and hint left of a control; every
// control in the settings pages goes through it.
func settingRow(c *ui.Context, label, hint string, control func(c *ui.Context)) {
	theme := c.Theme()
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(13).TextColor(theme.Text)
			if hint != "" {
				ui.Text(c, hint).FontSize(11).TextColor(theme.TextMuted)
			}
		})
		control(c)
	})
}

func (a *App) switchRow(c *ui.Context, label, hint string, value *bool) {
	settingRow(c, label, hint, func(c *ui.Context) {
		ui.Switch(c, value)
	})
}

func (a *App) numberRow(c *ui.Context, label, hint string, value *int, low, high, step int) {
	settingRow(c, label, hint, func(c *ui.Context) {
		row := ui.Row(c).Gap(10).AlignItems(ui.Center)
		text := ui.Local[string](row, "text", func() string { return strconv.Itoa(*value) })
		row.Children(func() {
			field := ui.TextInput(c, text).Width(72).FontSize(13)
			if field.Changed() {
				if parsed, err := strconv.Atoi(strings.TrimSpace(*text)); err == nil && parsed >= low && parsed <= high {
					*value = parsed
				}
			}
			if !field.Focused() {
				*text = strconv.Itoa(*value)
			}
			current := float64(*value)
			if ui.Slider(c, &current, float64(low), float64(high)).Width(150).Changed() {
				rounded := int(math.Round(current/float64(step))) * step
				*value = clampInt(rounded, low, high)
			}
		})
	})
}

// floatRow edits a float with a small field for the exact value and a slider
// for the coarse change: the number input's own plus and minus buttons were
// heavy next to the labels.
func (a *App) floatRow(c *ui.Context, label, hint string, value *float64, low, high, step float64) {
	settingRow(c, label, hint, func(c *ui.Context) {
		row := ui.Row(c).Gap(10).AlignItems(ui.Center)
		digits := 0
		if step < 1 {
			digits = 1
		}
		format := func(v float64) string { return strconv.FormatFloat(v, 'f', digits, 64) }
		text := ui.Local[string](row, "text", func() string { return format(*value) })
		row.Children(func() {
			field := ui.TextInput(c, text).Width(72).FontSize(13)
			if field.Changed() {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(*text), 64); err == nil && parsed >= low && parsed <= high {
					*value = math.Round(parsed/step) * step
				}
			}
			if !field.Focused() {
				*text = format(*value)
			}
			current := *value
			if ui.Slider(c, &current, low, high).Width(150).Changed() {
				*value = math.Round(current/step) * step
			}
		})
	})
}

func (a *App) textRow(c *ui.Context, label, hint, placeholder string, value *string, width float32) {
	settingRow(c, label, hint, func(c *ui.Context) {
		ui.TextInput(c, value).Placeholder(placeholder).Width(width)
	})
}

// themedSelect is a dropdown drawn in the window, so its field and popup
// carry the theme like every other control; ui.Select's popup is a plain
// system-styled list.
// themedSelectInline draws a theme-matched dropdown without a settingRow wrapper,
// reusable across static plugin settings and declarative form blocks.
func (a *App) themedSelectInline(c *ui.Context, key, label string, options []string, current string, width float32, disabled bool, choose func(label string)) {
	theme := c.Theme()
	open := !disabled && a.selectOpen == key
	anchor := ui.Row(c).Width(width).Padding(theme.Space(1.5), theme.Space(2.5)).Gap(8).
		AlignItems(ui.Center).Radius(theme.Radius).Background(theme.Surface).Border(1, theme.Border).
		Label(label).Disabled(disabled).Transition(feedbackTransition)
	if !disabled && anchor.Hovered() {
		anchor.Background(theme.SurfaceHover)
	}
	if open {
		anchor.Border(1, theme.Accent)
	}
	anchor.Children(func() {
		ui.Text(c, current).TextColor(theme.Text).Grow(1).SingleLine()
		chevron := ui.Icon(c, chevronIcon).FontSize(theme.FontSize * 0.9).TextColor(theme.TextMuted)
		angle := float32(0)
		if open {
			angle = 180
		}
		chevron.Rotate(chevron.AnimateTo("open", angle, feedbackMotion))
	})
	if !disabled && anchor.Clicked() {
		if open {
			a.selectOpen = ""
		} else {
			a.selectOpen = key
		}
		open = a.selectOpen == key
	}
	ui.Popover(c, anchor, &open, func() {
		ui.Scroll(c).MaxHeight(240).Children(func() {
			ui.Column(c).Width(width).Padding(4).Gap(2).Children(func() {
				for _, option := range options {
					background := ui.Transparent
					if option == current {
						background = selectionTint(theme)
					}
					row := ui.Row(c).Padding(7, 10).Radius(6).Background(background)
					row.Children(func() {
						ui.Text(c, option).FontSize(theme.FontSize).TextColor(theme.Text).Grow(1).SingleLine()
					})
					if row.Clicked() {
						choose(option)
						a.selectOpen = ""
						open = false
					}
				}
			})
		})
	})
	if !open && a.selectOpen == key {
		a.selectOpen = ""
	}
}

func (a *App) themedSelect(c *ui.Context, key, label, hint string, options []string, current string, choose func(label string)) {
	settingRow(c, label, hint, func(c *ui.Context) {
		a.themedSelectInline(c, key, label, options, current, 220, false, choose)
	})
}

// colorRow edits an optional hex color with a color well; an empty value
// keeps the system color and can be restored with the reset button. A background color
// is stored without alpha: the opacity slider is what makes the window
// see-through, so a color of its own cannot make it translucent twice.
func (a *App) colorRow(c *ui.Context, label, hint string, value *string, fallback ui.Color, opaque bool) {
	settingRow(c, label, hint, func(c *ui.Context) {
		theme := c.Theme()
		picked := fallback
		if parsed, ok := parseColor(*value); ok {
			picked = parsed
		}
		if opaque {
			picked.A = 255
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if ui.ColorWell(c, &picked).Changed() {
				if opaque {
					picked.A = 255
				}
				*value = hexOf(picked)
			}
			shown := locales.SettingsFollowSystem()
			if *value != "" {
				shown = hexOf(picked)
			}
			ui.Text(c, shown).FontSize(12).TextColor(theme.TextMuted).Width(90).SingleLine()
			if *value != "" && compactButton(c, locales.CommonReset()).Clicked() {
				*value = ""
			}
		})
	})
}

// compactButton is a settings button at a smaller size than the widget's
// default: the settings window is dense, and a default button next to
// thirteen-pixel labels reads as heavy.
func compactButton(c *ui.Context, label string) ui.Element {
	return ui.Button(c, label).Padding(4, 10).FontSize(13)
}

// compactPrimaryButton is compactButton for the action the page saves with.
func compactPrimaryButton(c *ui.Context, label string) ui.Element {
	return ui.PrimaryButton(c, label).Padding(4, 10).FontSize(13)
}

func hexOf(col ui.Color) string {
	if col.A == 255 {
		return fmt.Sprintf("#%02X%02X%02X", col.R, col.G, col.B)
	}
	return fmt.Sprintf("#%02X%02X%02X%02X", col.A, col.R, col.G, col.B)
}

// sliderRow edits a float with a slider and shows its current value.
func (a *App) sliderRow(c *ui.Context, label, hint string, value *float64, lo, hi float64, format func(float64) string) {
	settingRow(c, label, hint, func(c *ui.Context) {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Slider(c, value, lo, hi).Width(200)
			ui.Text(c, format(*value)).FontSize(12).TextColor(c.Theme().TextMuted).Width(52).SingleLine()
		})
	})
}

// placementChoices returns the popup position options with labels for the
// current language; building them per frame keeps the label of each value in
// the same slice position.
func placementChoices() []struct {
	label string
	value settings.WindowPlacement
} {
	return []struct {
		label string
		value settings.WindowPlacement
	}{
		{locales.SettingsPlacementActiveScreen(), settings.PlacementActiveScreen},
		{locales.SettingsPlacementMouseScreen(), settings.PlacementMouseScreen},
		{locales.SettingsPlacementPrimaryScreen(), settings.PlacementPrimaryScreen},
	}
}

func themeModeChoices() []struct {
	label string
	value settings.ThemeMode
} {
	return []struct {
		label string
		value settings.ThemeMode
	}{
		{locales.SettingsFollowSystem(), settings.ThemeSystem},
		{locales.SettingsThemeLight(), settings.ThemeLight},
		{locales.SettingsThemeDark(), settings.ThemeDark},
	}
}

func backgroundChoices() []struct {
	label string
	value settings.BackgroundMode
} {
	return []struct {
		label string
		value settings.BackgroundMode
	}{
		{locales.SettingsBackgroundAcrylic(), settings.BackgroundAcrylic},
		{locales.SettingsBackgroundMica(), settings.BackgroundMica},
		{locales.SettingsBackgroundSolid(), settings.BackgroundSolid},
		{locales.SettingsBackgroundGradient(), settings.BackgroundGradient},
		{locales.SettingsBackgroundImage(), settings.BackgroundImage},
	}
}

func choiceLabels[T any](choices []struct {
	label string
	value T
}) []string {
	labels := make([]string, len(choices))
	for i, choice := range choices {
		labels[i] = choice.label
	}
	return labels
}

// languageChoices lists the interface languages, each named in itself.
var languageChoices = []struct {
	tag   string
	label string
}{
	{settings.LanguageZhHans, i18n.Autonym(settings.LanguageZhHans)},
	{settings.LanguageZhHant, i18n.Autonym(settings.LanguageZhHant)},
	{settings.LanguageEn, i18n.Autonym(settings.LanguageEn)},
}

func (a *App) generalPage(c *ui.Context) {
	settingCard(c, locales.SettingsLanguageCard(), func(c *ui.Context) {
		labels := make([]string, 0, len(languageChoices)+1)
		labels = append(labels, locales.SettingsLanguageSystem())
		for _, choice := range languageChoices {
			labels = append(labels, choice.label)
		}
		current := locales.SettingsLanguageSystem()
		for i, choice := range languageChoices {
			if choice.tag == a.settingsDraft.Language {
				current = labels[i+1]
			}
		}
		a.themedSelect(c, "language", locales.SettingsLanguage(), locales.SettingsLanguageHint(), labels, current, func(label string) {
			a.settingsDraft.Language = settings.LanguageSystem
			for i, choice := range languageChoices {
				if labels[i+1] == label {
					a.settingsDraft.Language = choice.tag
				}
			}
		})
	})
	settingCard(c, locales.SettingsGeneralWakeCard(), func(c *ui.Context) {

		a.switchRow(c, locales.SettingsHideOnStartup(), locales.SettingsHideOnStartupHint(), &a.settingsDraft.HideOnStartup)
		a.switchRow(c, locales.SettingsRunAtLogin(), locales.SettingsRunAtLoginHint(), &a.settingsDraft.RunAtLogin)
	})
	settingCard(c, locales.SettingsGeneralWindowCard(), func(c *ui.Context) {
		placements := placementChoices()
		placementLabel := placements[0].label
		for _, choice := range placements {
			if choice.value == a.settingsDraft.Placement {
				placementLabel = choice.label
			}
		}
		a.themedSelect(c, "placement", locales.SettingsPlacement(), locales.SettingsPlacementHint(), choiceLabels(placements), placementLabel, func(label string) {
			for _, choice := range placements {
				if choice.label == label {
					a.settingsDraft.Placement = choice.value
				}
			}
		})
		a.panelSizePreview(c)
		a.numberRow(c, locales.SettingsMaxResults(), locales.SettingsMaxResultsHint(), &a.settingsDraft.MaxResults, 5, 200, 5)
		a.switchRow(c, locales.SettingsShowRecent(), locales.SettingsShowRecentHint(), &a.settingsDraft.ShowRecentEntries)
		a.switchRow(c, locales.SettingsKeepLastQuery(), locales.SettingsKeepLastQueryHint(), &a.settingsDraft.KeepLastQuery)
	})
}

func (a *App) appearancePage(c *ui.Context) {
	draft := &a.settingsDraft.Theme
	background := draft.Background
	settingCard(c, locales.SettingsPresetCard(), func(c *ui.Context) {
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if compactButton(c, locales.SettingsPresetLight()).Clicked() {
				*draft = settings.Preset("Light")
			}
			if compactButton(c, locales.SettingsPresetDark()).Clicked() {
				*draft = settings.Preset("Dark")
			}
			if compactButton(c, locales.SettingsPresetCompact()).Clicked() {
				*draft = settings.Preset("Compact")
			}
		})
	})
	settingCard(c, locales.SettingsThemeModeCard(), func(c *ui.Context) {
		modes := themeModeChoices()
		modeLabel := modes[0].label
		for _, choice := range modes {
			if choice.value == draft.Mode {
				modeLabel = choice.label
			}
		}
		a.themedSelect(c, "mode", locales.SettingsThemeMode(), locales.SettingsThemeModeHint(), choiceLabels(modes), modeLabel, func(label string) {
			for _, choice := range modes {
				if choice.label == label {
					draft.Mode = choice.value
				}
			}
		})
		backgrounds := backgroundChoices()
		backgroundLabel := backgrounds[0].label
		for _, choice := range backgrounds {
			if choice.value == background {
				backgroundLabel = choice.label
			}
		}
		a.themedSelect(c, "background", locales.SettingsThemeBackground(), locales.SettingsThemeBackgroundHint(), choiceLabels(backgrounds), backgroundLabel, func(label string) {
			for _, choice := range backgrounds {
				if choice.label == label {
					draft.Background = choice.value
				}
			}
		})
	})
	settingCard(c, locales.SettingsThemeColorsCard(), func(c *ui.Context) {
		theme := c.Theme()
		a.colorRow(c, locales.SettingsAccentColor(), locales.SettingsAccentColorHint(), &draft.AccentColor, theme.Accent, false)
		a.colorRow(c, locales.SettingsTextColor(), locales.SettingsTextColorHint(), &draft.ForegroundColor, theme.Text, false)
		switch background {
		case settings.BackgroundSolid, settings.BackgroundGradient:
			a.colorRow(c, locales.SettingsBackgroundColor(), locales.SettingsBackgroundColorSolidHint(), &draft.BackgroundColor, theme.Background, true)
		case settings.BackgroundAcrylic:
			a.colorRow(c, locales.SettingsBackgroundColor(), locales.SettingsBackgroundColorBlurHint(), &draft.BackgroundColor, theme.Background, true)
		}
		if background == settings.BackgroundGradient {
			a.colorRow(c, locales.SettingsGradientEnd(), locales.SettingsGradientEndHint(), &draft.GradientColor, theme.Surface, true)
		}
	})
	if background == settings.BackgroundMica {
		settingCard(c, locales.SettingsBackgroundMica(), func(c *ui.Context) {
			ui.Text(c, locales.SettingsMicaNativeHint()).TextColor(c.Theme().TextMuted)
		})
	} else {
		settingCard(c, locales.SettingsOpacity(), func(c *ui.Context) {
			hint := locales.SettingsOpacityHint()
			switch background {
			case settings.BackgroundAcrylic:
				hint = locales.SettingsOpacityBlurHint()
			case settings.BackgroundImage:
				hint = locales.SettingsOpacityImageHint()
			}
			a.sliderRow(c, locales.SettingsOpacity(), hint, &draft.Opacity, 0, 1, func(v float64) string {
				return fmt.Sprintf("%.0f%%", v*100)
			})
		})
	}
	if background == settings.BackgroundImage {
		settingCard(c, locales.SettingsImageCard(), func(c *ui.Context) {
			settingRow(c, locales.SettingsImagePath(), locales.SettingsImagePathHint(), func(c *ui.Context) {
				ui.Row(c).Gap(8).Children(func() {
					ui.TextInput(c, &draft.ImagePath).Placeholder(locales.SettingsImagePlaceholder()).Width(260).FontSize(13)
					if compactButton(c, locales.SettingsImageChoose()).Clicked() {
						go func() {
							path, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
								Title:   locales.SettingsDialogBackgroundImage(),
								Filters: []mygo.FileFilter{{Name: "Images", Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp"}}},
							})
							if err == nil && len(path) > 0 {
								a.settingsWin.Update(func() { draft.ImagePath = path[0] })
							}
						}()
					}
				})
			})
			a.switchRow(c, locales.SettingsImageCover(), locales.SettingsImageCoverHint(), &draft.ImageCover)
			a.sliderRow(c, locales.SettingsImageMask(), locales.SettingsImageMaskHint(), &draft.ImageMaskOpacity, 0, 0.9, func(v float64) string {
				return fmt.Sprintf("%.0f%%", v*100)
			})
			if draft.ImageBlur != a.blurSliderInt {
				a.blurSlider = float64(draft.ImageBlur)
				a.blurSliderInt = draft.ImageBlur
			} else {
				a.blurSliderInt = int(a.blurSlider)
				draft.ImageBlur = a.blurSliderInt
			}
			a.sliderRow(c, locales.SettingsImageBlur(), locales.SettingsImageBlurHint(), &a.blurSlider, 0, 24, func(v float64) string {
				return fmt.Sprintf("%.0f", v)
			})
		})
	}
	settingCard(c, locales.SettingsFontCard(), func(c *ui.Context) {
		a.textRow(c, locales.SettingsFont(), locales.SettingsFontHint(), "Segoe UI Variable", &draft.FontFamily, 240)
		a.floatRow(c, locales.SettingsFontSizeLabel(), locales.SettingsFontSizeHint(), &draft.FontSize, 12, 32, 1)
		a.floatRow(c, locales.SettingsSearchHeight(), locales.SettingsSearchHeightHint(), &draft.SearchHeight, 36, 120, 2)
		a.floatRow(c, locales.SettingsRowPadding(), locales.SettingsRowPaddingHint(), &draft.RowPadding, 2, 24, 1)
		a.floatRow(c, locales.SettingsCornerRadius(), locales.SettingsCornerRadiusHint(), &draft.CornerRadius, 0, 32, 1)
	})
	settingCard(c, locales.SettingsThemeFileCard(), func(c *ui.Context) {
		ui.Row(c).Gap(8).Children(func() {
			if compactButton(c, locales.SettingsExportTheme()).Clicked() {
				snapshot := a.settingsDraft.Theme
				go a.exportTheme(snapshot)
			}
			if compactButton(c, locales.SettingsImportTheme()).Clicked() {
				a.importTheme()
			}
		})
	})
	// Preview the draft as it changes: both windows redraw with it until
	// the dialog is saved or cancelled. Skipped headless, where theme
	// changes have no main loop to apply them on.
	if a.panel != nil && a.settingsDraft.Theme != a.lastPreview {
		a.lastPreview = a.settingsDraft.Theme
		a.applyThemeFrom(a.settingsDraft.Theme)
	}
}

func (a *App) filesPage(c *ui.Context) {
	a.everythingCard(c)
	settingCard(c, locales.SettingsCatalogCard(), func(c *ui.Context) {
		a.switchRow(c, locales.SettingsCatalogStoreApps(), locales.SettingsCatalogStoreAppsHint(), &a.settingsDraft.Applications.IncludeStoreApps)
		a.switchRow(c, locales.SettingsCatalogPath(), locales.SettingsCatalogPathHint(), &a.settingsDraft.Applications.IncludePath)
		ui.Column(c).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.SettingsCatalogPortableHint()).FontSize(c.Theme().FontSize * 0.92).TextColor(c.Theme().TextMuted).Grow(1).Wrap()
				if compactButton(c, locales.SettingsFilesAddFolder()).Clicked() {
					a.browseAppendFolder(locales.SettingsCatalogPortable(), &a.settingsDraft.Applications.PortableDirectories, "apps.portable")
				}
			})
			portable := a.lineText("apps.portable", a.settingsDraft.Applications.PortableDirectories)
			if ui.TextArea(c, portable).Lines(2, 6).Height(70).Label(locales.SettingsCatalogPortable()).Changed() {
				a.settingsDraft.Applications.PortableDirectories = splitLines(*portable)
			}
		})
	})
	settingCard(c, locales.SettingsFilesIndexCard(), func(c *ui.Context) {
		ui.Column(c).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.SettingsFilesDirectoriesHint()).FontSize(c.Theme().FontSize * 0.92).TextColor(c.Theme().TextMuted).Grow(1).Wrap()
				if compactButton(c, locales.SettingsFilesAddFolder()).Clicked() {
					a.browseAppendFolder(locales.SettingsFilesIndexCard(), &a.settingsDraft.Files.Directories, "files.directories")
				}
			})
			directories := a.lineText("files.directories", a.settingsDraft.Files.Directories)
			if ui.TextArea(c, directories).Lines(4, 8).Height(110).Changed() {
				a.settingsDraft.Files.Directories = splitLines(*directories)
			}
		})
		ui.Column(c).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.SettingsFilesExcluded()).FontSize(c.Theme().FontSize * 0.92).TextColor(c.Theme().TextMuted).Grow(1).Wrap()
				if compactButton(c, locales.SettingsFilesAddFolder()).Clicked() {
					a.browseAppendFolder(locales.SettingsFilesExcluded(), &a.settingsDraft.Files.ExcludedDirectories, "files.excluded")
				}
			})
			excluded := a.lineText("files.excluded", a.settingsDraft.Files.ExcludedDirectories)
			if ui.TextArea(c, excluded).Lines(2, 6).Height(70).Changed() {
				a.settingsDraft.Files.ExcludedDirectories = splitLines(*excluded)
			}
		})
		a.numberRow(c, locales.SettingsFilesMaxEntries(), locales.SettingsFilesMaxEntriesHint(), &a.settingsDraft.Files.MaxEntries, 1000, 500000, 1000)
		a.switchRow(c, locales.SettingsFilesIncludeDirectories(), locales.SettingsFilesIncludeDirectoriesHint(), &a.settingsDraft.Files.IncludeDirectories)
		if a.fileEngine != nil {
			ui.Text(c, locales.SettingsFilesIndexedCount(a.fileEngine.Count())).FontSize(c.Theme().FontSize * 0.92).TextColor(c.Theme().TextMuted)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			rebuildLabel := locales.SettingsFilesLocalRebuild()
			if a.fileIndexBusy {
				rebuildLabel = locales.SettingsFilesRebuilding()
			}
			if compactButton(c, rebuildLabel).Disabled(a.fileIndexBusy || a.fileIndex == nil).Clicked() && a.fileIndex != nil {
				a.fileIndexBusy = true
				go func() {
					err := a.fileIndex.Rebuild(context.Background())
					a.publishUpdate(func() {
						a.fileIndexBusy = false
						if err != nil {
							a.settingsError = err.Error()
						} else {
							a.settingsError = ""
							a.settingsNotice = locales.SettingsFilesRebuilt()
						}
					})
				}()
			}
			if a.fileIndex != nil && a.fileIndex.Warning() != "" {
				ui.Text(c, a.fileIndex.Warning()).FontSize(c.Theme().FontSize * 0.85).TextColor(c.Theme().Danger)
			}
		})
	})
}

func (a *App) browseAppendFolder(title string, target *[]string, lineKey string) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: title, Directory: true})
		if err != nil || len(paths) == 0 || paths[0] == "" {
			return
		}
		chosen := paths[0]
		a.publishUpdate(func() {
			if !containsFold(*target, chosen) {
				*target = append(*target, chosen)
				if a.lineDrafts != nil {
					delete(a.lineDrafts, lineKey)
				}
			}
		})
	}()
}

func (a *App) volumePage(c *ui.Context) {
	settingCard(c, locales.SettingsVolumeCard(), func(c *ui.Context) {
		a.switchRow(c, locales.CommonEnable(), locales.SettingsVolumeEnableHint(), &a.settingsDraft.VolumeWheel.Enabled)
		edges := a.settingsDraft.VolumeWheel.Edges
		top, bottom := edges&settings.EdgeTop != 0, edges&settings.EdgeBottom != 0
		left, right := edges&settings.EdgeLeft != 0, edges&settings.EdgeRight != 0
		settingRow(c, locales.SettingsVolumeEdges(), locales.SettingsVolumeEdgesHint(), func(c *ui.Context) {
			ui.Row(c).Gap(16).Children(func() {
				ui.Checkbox(c, &top, locales.SettingsVolumeEdgeTop())
				ui.Checkbox(c, &bottom, locales.SettingsVolumeEdgeBottom())
				ui.Checkbox(c, &left, locales.SettingsVolumeEdgeLeft())
				ui.Checkbox(c, &right, locales.SettingsVolumeEdgeRight())
			})
		})
		a.settingsDraft.VolumeWheel.Edges = edgeMask(top, bottom, left, right)
		a.numberRow(c, locales.SettingsVolumeThickness(), locales.SettingsVolumeThicknessHint(), &a.settingsDraft.VolumeWheel.ThicknessDip, 1, 32, 1)
		a.numberRow(c, locales.SettingsVolumeStep(), locales.SettingsVolumeStepHint(), &a.settingsDraft.VolumeWheel.StepPercent, 1, 10, 1)
	})
}

func (a *App) sitesPage(c *ui.Context) {
	settingCard(c, locales.SettingsSitesCard(), func(c *ui.Context) {
		theme := c.Theme()
		ui.Text(c, locales.SettingsSitesHint()).
			FontSize(theme.FontSize * 0.92).TextColor(theme.TextMuted)
		if len(a.settingsDraft.WebSites) == 0 {
			ui.Text(c, locales.SettingsSitesEmpty()).FontSize(theme.FontSize * 0.92).TextColor(theme.TextMuted)
		}
		if conflicts := settings.SiteConflicts(a.settingsDraft.WebSites, a.enabledPluginKeywords()); len(conflicts) > 0 {
			for _, msg := range conflicts {
				ui.Text(c, msg).FontSize(theme.FontSize * 0.9).TextColor(theme.Warning).Wrap()
			}
		}
		remove := -1
		for i := range a.settingsDraft.WebSites {
			site := &a.settingsDraft.WebSites[i]
			c.Key(fmt.Sprintf("site:%d", i))
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &site.Keyword).Placeholder(locales.SettingsSitesKeyword()).Width(90)
				ui.TextInput(c, &site.Name).Placeholder(locales.SettingsSitesName()).Width(130)
				ui.TextInput(c, &site.URLTemplate).Placeholder(locales.SettingsSitesURLPlaceholder()).Grow(1)
				ui.Switch(c, &site.Enabled)
				if compactButton(c, locales.CommonDelete()).Clicked() {
					remove = i
					return
				}
			})
			if remove >= 0 {
				break
			}
		}
		if remove >= 0 {
			a.settingsDraft.WebSites = append(a.settingsDraft.WebSites[:remove], a.settingsDraft.WebSites[remove+1:]...)
		}
		if compactButton(c, locales.SettingsSitesAdd()).Clicked() {
			a.settingsDraft.WebSites = append(a.settingsDraft.WebSites, settings.WebSearchSite{Enabled: true})
		}
	})
}

func (a *App) launchItemsPage(c *ui.Context) {
	theme := c.Theme()
	settingCard(c, locales.SettingsItemsCard(), func(c *ui.Context) {
		if len(a.settingsDraft.CustomItems) == 0 {
			ui.Text(c, locales.SettingsItemsEmpty()).FontSize(theme.FontSize * 0.92).TextColor(theme.TextMuted)
		}
		remove := -1
		for i := range a.settingsDraft.CustomItems {
			item := &a.settingsDraft.CustomItems[i]
			itemID := item.ID
			c.Key("custom:" + itemID)
			ui.Column(c).FillWidth().Gap(6).Padding(8, 10).Radius(theme.Radius).Background(theme.Surface.Alpha(0.5)).Border(1, theme.Border).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &item.Name).Placeholder(locales.SettingsItemsName()).Width(140)
					ui.TextInput(c, &item.Target).Placeholder(locales.SettingsItemsTarget()).Grow(1)
					if compactButton(c, locales.CommonBrowse()).Clicked() {
						go func(id string) {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.SettingsItemsTarget()})
							if err != nil || len(paths) == 0 {
								return
							}
							a.publishUpdate(func() {
								for j := range a.settingsDraft.CustomItems {
									if a.settingsDraft.CustomItems[j].ID == id {
										a.settingsDraft.CustomItems[j].Target = paths[0]
										break
									}
								}
							})
						}(itemID)
					}
					ui.Switch(c, &item.Enabled)
					if compactButton(c, locales.CommonDelete()).Clicked() {
						remove = i
					}
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &item.Arguments).Placeholder(locales.SettingsItemsArguments()).Width(140)
					ui.TextInput(c, &item.WorkingDirectory).Placeholder(locales.SettingsItemsWorkingDir()).Grow(1)
					if compactButton(c, locales.CommonBrowse()).Clicked() {
						go func(id string) {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.SettingsItemsWorkingDir(), Directory: true})
							if err != nil || len(paths) == 0 {
								return
							}
							a.publishUpdate(func() {
								for j := range a.settingsDraft.CustomItems {
									if a.settingsDraft.CustomItems[j].ID == id {
										a.settingsDraft.CustomItems[j].WorkingDirectory = paths[0]
										break
									}
								}
							})
						}(itemID)
					}
					ui.TextInput(c, &item.Aliases).Placeholder(locales.SettingsItemsAliases()).Width(130)
					ui.Checkbox(c, &item.RunAsAdministrator, locales.SettingsItemsAdmin())
				})
			})
			if remove >= 0 {
				break
			}
		}
		if remove >= 0 {
			removedID := a.settingsDraft.CustomItems[remove].ID
			a.settingsDraft.CustomItems = append(a.settingsDraft.CustomItems[:remove], a.settingsDraft.CustomItems[remove+1:]...)
			for wi := range a.settingsDraft.Workspaces {
				a.settingsDraft.Workspaces[wi].ItemIDs = toggleID(a.settingsDraft.Workspaces[wi].ItemIDs, removedID, false)
			}
		}
		if compactButton(c, locales.SettingsItemsAdd()).Clicked() {
			a.settingsDraft.CustomItems = append(a.settingsDraft.CustomItems, settings.CustomLaunchItem{
				ID: settings.NewCustomItemID(), Enabled: true,
			})
		}
	})
	settingCard(c, locales.SettingsWorkspacesCard(), func(c *ui.Context) {
		ui.Text(c, locales.SettingsWorkspacesHint()).FontSize(theme.FontSize * 0.92).TextColor(theme.TextMuted)
		if len(a.settingsDraft.Workspaces) == 0 {
			ui.Text(c, locales.SettingsWorkspacesEmpty()).FontSize(theme.FontSize * 0.92).TextColor(theme.TextMuted)
		}
		remove := -1
		for i := range a.settingsDraft.Workspaces {
			workspace := &a.settingsDraft.Workspaces[i]
			c.Key("ws:" + workspace.ID)
			ui.Column(c).FillWidth().Gap(8).Padding(8, 10).Radius(theme.Radius).Background(theme.Surface.Alpha(0.5)).Border(1, theme.Border).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &workspace.Name).Placeholder(locales.SettingsWorkspacesName()).Width(160)
					ui.TextInput(c, &workspace.Aliases).Placeholder(locales.SettingsWorkspacesAliases()).Grow(1)
					ui.Switch(c, &workspace.Enabled)
					if compactButton(c, locales.CommonDelete()).Clicked() {
						remove = i
					}
				})
				if len(a.settingsDraft.CustomItems) == 0 {
					ui.Text(c, locales.SettingsWorkspacesNoItems()).FontSize(theme.FontSize * 0.88).TextColor(theme.TextMuted)
				} else {
					ui.Row(c).Gap(12).Wrap().AlignItems(ui.Center).Children(func() {
						for _, item := range a.settingsDraft.CustomItems {
							item := item
							label := item.Name
							if strings.TrimSpace(label) == "" {
								label = item.Target
							}
							if strings.TrimSpace(label) == "" {
								label = item.ID
							}
							checked := containsFold(workspace.ItemIDs, item.ID)
							c.Key("ws-pick:" + workspace.ID + ":" + item.ID)
							if ui.Checkbox(c, &checked, label).Changed() {
								workspace.ItemIDs = toggleID(workspace.ItemIDs, item.ID, checked)
							}
						}
					})
					if len(workspace.ItemIDs) > 1 {
						ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
							for idx, id := range workspace.ItemIDs {
								name := a.customItemDisplayName(id)
								c.Key(fmt.Sprintf("ws-ord:%s:%d:%s", workspace.ID, idx, id))
								ui.Row(c).Gap(4).Padding(2, 6).Radius(4).Background(theme.Surface).Border(1, theme.Border).AlignItems(ui.Center).Children(func() {
									ui.Text(c, fmt.Sprintf("%d. %s", idx+1, name)).FontSize(theme.FontSize * 0.85).TextColor(theme.Text)
									if idx > 0 && compactButton(c, "↑").Clicked() {
										workspace.ItemIDs[idx-1], workspace.ItemIDs[idx] = workspace.ItemIDs[idx], workspace.ItemIDs[idx-1]
									}
									if idx < len(workspace.ItemIDs)-1 && compactButton(c, "↓").Clicked() {
										workspace.ItemIDs[idx], workspace.ItemIDs[idx+1] = workspace.ItemIDs[idx+1], workspace.ItemIDs[idx]
									}
								})
							}
						})
					}
				}
			})
			if remove >= 0 {
				break
			}
		}
		if remove >= 0 {
			a.settingsDraft.Workspaces = append(a.settingsDraft.Workspaces[:remove], a.settingsDraft.Workspaces[remove+1:]...)
		}
		if compactButton(c, locales.SettingsWorkspacesAdd()).Clicked() {
			a.settingsDraft.Workspaces = append(a.settingsDraft.Workspaces, settings.Workspace{ID: settings.NewWorkspaceID(), Enabled: true})
		}
	})
}

func (a *App) enabledPluginKeywords() []string {
	if a.plugins == nil {
		return nil
	}
	var out []string
	for _, status := range a.plugins.Statuses() {
		if status.Enabled {
			out = append(out, status.Registration.Manifest.Keywords...)
		}
	}
	return out
}

func (a *App) customItemDisplayName(id string) string {
	for _, item := range a.settingsDraft.CustomItems {
		if strings.EqualFold(item.ID, id) {
			if strings.TrimSpace(item.Name) != "" {
				return item.Name
			}
			if strings.TrimSpace(item.Target) != "" {
				return item.Target
			}
		}
	}
	return id
}

// tailText keeps the end of a long message, where the actual error is, and
// marks what it cut.
func tailText(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return "…" + string(runes[len(runes)-limit:])
}

func (a *App) aboutPage(c *ui.Context) {
	settingCard(c, locales.SettingsAboutCard(), func(c *ui.Context) {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if logo := a.brandBitmap(); logo != nil {
				ui.Image(c, logo).Size(40, 40).Radius(9)
			}
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "FluentLauncher").FontSize(14).Bold().TextColor(c.Theme().Text)
				ui.Text(c, locales.SettingsAboutDataDir(a.dataDir)).FontSize(12).TextColor(c.Theme().TextMuted)
			})
		})
		ui.Text(c, locales.SettingsAboutHiddenCount(a.hiddenCount())).FontSize(12).TextColor(c.Theme().TextMuted)
	})
	a.updateCard(c)
	settingCard(c, locales.SettingsDataCard(), func(c *ui.Context) {
		ui.Row(c).Gap(8).Children(func() {
			if compactButton(c, locales.SettingsExportConfig()).Clicked() {
				snapshot := a.settings
				profiles := a.profileSlice()
				go a.exportConfig(snapshot, profiles)
			}
			if compactButton(c, locales.SettingsImportConfig()).Clicked() {
				a.importConfig()
			}
			resetLabel := locales.SettingsResetLearning()
			if a.isConfirming("data.resetLearning") {
				resetLabel = locales.SettingsConfirmAgain()
			}
			if compactButton(c, resetLabel).Clicked() {
				if a.armOrConfirm("data.resetLearning") {
					a.resetLearning()
				}
			}
			if compactButton(c, locales.SettingsRestoreHidden()).Clicked() {
				// One pass over the profiles, one engine refresh, one save
				// burst: per-entry changeProfile would scan every engine and
				// restart the search once per hidden entry.
				a.profilesMu.Lock()
				changed := make([]model.Profile, 0)
				for id, profile := range a.profiles {
					if profile.Hidden {
						profile.Hidden = false
						a.profiles[id] = profile
						changed = append(changed, profile)
					}
				}
				a.profilesMu.Unlock()
				if a.db != nil {
					go func() {
						for _, profile := range changed {
							_ = a.db.SaveProfile(context.Background(), profile)
						}
					}()
				}
				m := a.profileMap()
				a.appEngine.UpdateProfiles(m)
				a.fileEngine.UpdateProfiles(m)
				a.customEngine.UpdateProfiles(m)
				a.workspaceEngine.UpdateProfiles(m)
				a.settingsError = ""
				a.settingsNotice = locales.SettingsHiddenRestored(len(changed))
				a.updateResults()
			}
		})
	})
	a.diagnosticsCard(c)
}

func containsFold(items []string, value string) bool {
	for _, item := range items {
		if strings.EqualFold(item, value) {
			return true
		}
	}
	return false
}

func toggleID(items []string, id string, enabled bool) []string {
	out := make([]string, 0, len(items)+1)
	for _, item := range items {
		if !strings.EqualFold(item, id) {
			out = append(out, item)
		}
	}
	if enabled {
		out = append(out, id)
	}
	return out
}

func (a *App) exportConfig(snapshot settings.LauncherSettings, profiles []model.Profile) {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: locales.SettingsDialogExportConfig(), DefaultPath: "FluentLauncher-config.json"})
	if err != nil || path == "" {
		return
	}
	pkg := store.ConfigurationPackage{Settings: snapshot, Profiles: profiles, IncludesLearning: true}
	if err := a.config.Export(path, pkg); err != nil {
		a.settingsWin.Update(func() { a.settingsError = err.Error() })
		return
	}
	a.settingsWin.Update(func() {
		a.settingsError = ""
		a.settingsNotice = locales.SettingsExportConfig()
	})
}

func (a *App) importConfig() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.SettingsDialogImportConfig(), Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		pkg, err := a.config.Import(paths[0])
		if err != nil {
			a.settingsWin.Update(func() { a.settingsError = err.Error() })
			return
		}
		var profiles map[string]model.Profile
		if a.db != nil {
			if err := a.db.ImportProfiles(context.Background(), pkg.Profiles, pkg.IncludesLearning); err == nil {
				profiles, _ = a.db.LoadProfiles(context.Background())
			}
		}
		a.settingsWin.Update(func() {
			if err := a.applySettings(pkg.Settings); err != nil {
				a.settingsError = err.Error()
				return
			}
			if profiles != nil {
				a.profilesMu.Lock()
				a.profiles = profiles
				a.profilesMu.Unlock()
				m := a.profileMap()
				a.appEngine.UpdateProfiles(m)
				a.fileEngine.UpdateProfiles(m)
				a.customEngine.UpdateProfiles(m)
				a.workspaceEngine.UpdateProfiles(m)
				a.updateResults()
			}
			a.settingsError = ""
			a.settingsNotice = locales.SettingsImportConfig()
		})
	}()
}

func (a *App) exportTheme(theme settings.ThemeSettings) {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: locales.SettingsDialogExportTheme(), DefaultPath: "FluentLauncher-theme.zip",
		Filters: []mygo.FileFilter{{Name: locales.SettingsDialogThemePackageFilter(), Extensions: []string{"zip"}}}})
	if err != nil || path == "" {
		return
	}
	if err := a.themes.Export(theme, path); err != nil {
		a.settingsWin.Update(func() { a.settingsError = err.Error() })
		return
	}
	a.settingsWin.Update(func() {
		a.settingsError = ""
		a.settingsNotice = locales.SettingsExportTheme()
	})
}

func (a *App) importTheme() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.SettingsDialogImportTheme(),
			Filters: []mygo.FileFilter{{Name: locales.SettingsDialogThemePackageFilter(), Extensions: []string{"zip"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		theme, err := a.themes.Import(paths[0])
		if err != nil {
			a.settingsWin.Update(func() { a.settingsError = err.Error() })
			return
		}
		a.settingsWin.Update(func() {
			a.settingsDraft.Theme = theme
			a.settingsError = ""
			a.settingsNotice = locales.SettingsImportTheme()
		})
	}()
}

func (a *App) resetLearning() {
	if a.db == nil {
		return
	}
	db := a.db
	go func() {
		if err := db.ResetLearning(context.Background()); err != nil {
			a.settingsWin.Update(func() { a.settingsError = err.Error() })
			return
		}
		a.settingsWin.Update(a.finishResetLearning)
	}()
}

// finishResetLearning clears the learned profiles in memory, refreshes the
// engines and reports the outcome. It runs on the UI thread.
func (a *App) finishResetLearning() {
	a.profilesMu.Lock()
	for id, profile := range a.profiles {
		profile.UseCount = 0
		profile.LastUsedAt = nil
		a.profiles[id] = profile
	}
	a.profilesMu.Unlock()
	m := a.profileMap()
	a.appEngine.UpdateProfiles(m)
	a.fileEngine.UpdateProfiles(m)
	a.customEngine.UpdateProfiles(m)
	a.workspaceEngine.UpdateProfiles(m)
	a.appEngine.ClearAffinities()
	a.fileEngine.ClearAffinities()
	a.customEngine.ClearAffinities()
	a.workspaceEngine.ClearAffinities()
	a.settingsError = ""
	a.settingsNotice = locales.SettingsLearningResetDone()
	a.updateResults()
}

func cloneSettings(value settings.LauncherSettings) settings.LauncherSettings {
	return value.Clone()
}

func splitComma(text string) []string {
	parts := strings.Split(text, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// lineText returns the text buffer behind a one-entry-per-line TextArea.
// The typed text persists between frames so blank and trailing lines (such
// as the one Enter just inserted) survive; it is rebuilt from list only when
// list changed elsewhere, e.g. the dialog reopened or was reset.
func (a *App) lineText(key string, list []string) *string {
	if a.lineDrafts == nil {
		a.lineDrafts = map[string]*string{}
	}
	text := a.lineDrafts[key]
	if text == nil {
		text = new(string)
		a.lineDrafts[key] = text
	}
	if !slices.Equal(splitLines(*text), list) {
		*text = strings.Join(list, "\n")
	}
	return text
}

func splitLines(text string) []string {
	lines := strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' })
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func edgeMask(top, bottom, left, right bool) settings.ScreenEdges {
	var edges settings.ScreenEdges
	if top {
		edges |= settings.EdgeTop
	}
	if bottom {
		edges |= settings.EdgeBottom
	}
	if left {
		edges |= settings.EdgeLeft
	}
	if right {
		edges |= settings.EdgeRight
	}
	return edges
}
