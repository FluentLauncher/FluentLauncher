package app

import (
	"fmt"
	"strings"
	"unicode"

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
		ui.Text(c, title).FontSize(theme.FontSize - 1).Bold().TextColor(theme.Text).Grow(1).SingleLine()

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
				ui.Text(c, sess.errText).FontSize(theme.FontSize - 1).TextColor(theme.Danger).Grow(1)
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
								txt := ui.Text(c, tab.Title).FontSize(theme.FontSize - 1).TextColor(theme.Text).SingleLine()
								if active {
									txt.Bold()
								}
								if tab.Badge != "" {
									ui.Badge(c, tab.Badge).FontSize(theme.FontSize - 3)
								}
							})
						})
						if btn.Clicked() && !active {
							a.dispatchPluginViewEvent(sess, protocol.ViewEventTab, tab.ID, "")
						}
					}
				})
			} else {
				ui.Text(c, vm.Title).FontSize(theme.FontSize + 1).Bold().TextColor(theme.Text).Grow(1).MinWidth(0).SingleLine()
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
					ui.Icon(c, searchIcon).FontSize(theme.FontSize + 2).TextColor(theme.TextMuted)
					in := ui.TextInputBase(c, &sess.searchText).Bind(&sess.searchHandle).Grow(1).MinWidth(0).FontSize(theme.FontSize).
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
			ui.Text(c, *ptr).FontSize(theme.FontSize - 1).TextColor(theme.Text).SingleLine()
			ui.Icon(c, chevronIcon).FontSize(theme.FontSize - 3).TextColor(theme.TextMuted)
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
						ui.Text(c, opt).FontSize(theme.FontSize - 1).TextColor(fg).SingleLine()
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
						ui.Text(c, item.Title).FontSize(theme.FontSize).TextColor(theme.Text).SingleLine()
						if item.Subtitle != "" {
							ui.Text(c, item.Subtitle).FontSize(theme.FontSize - 2).TextColor(theme.TextMuted).SingleLine()
						}
					})
					if item.Badge != "" {
						ui.Badge(c, item.Badge).FontSize(theme.FontSize - 3).Shrink(0)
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
			ui.Text(c, vm.InputLabel).FontSize(theme.FontSize - 2).Bold().TextColor(theme.TextMuted)
		}
		c.Key("pv-split-input")
		ta := ui.TextArea(c, &sess.inputText).Bind(&sess.inputHandle).FontSize(theme.FontSize).MinHeight(0).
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
			headingSize := theme.FontSize * 1.7
			if compactH {
				headingSize = theme.FontSize * 1.4
			}
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				if blk.Title != "" {
					if len(blk.Badges) > 0 {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, blk.Title).FontSize(headingSize).Bold().TextColor(theme.Text)
							for j, b := range blk.Badges {
								c.Key(fmt.Sprintf("hbadge:%d:%d", i, j))
								badge := ui.Badge(c, b).FontSize(theme.FontSize - 2).Shrink(0)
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
					ui.Text(c, blk.Subtitle).FontSize(theme.FontSize - 1).TextColor(theme.TextMuted)
				}
			})
		case "badges":
			if len(blk.Badges) > 0 {
				ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
					for j, b := range blk.Badges {
						c.Key(fmt.Sprintf("badge:%d:%d", i, j))
						ui.Badge(c, b).FontSize(theme.FontSize - 2)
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
					ui.Text(c, blk.Title).FontSize(theme.FontSize - 1).Bold().TextColor(theme.TextMuted)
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
						ui.TextArea(c, ptr).ReadOnly(true).FontSize(theme.FontSize).MinHeight(0).Lines(1, maxLines).FillWidth().Label(blk.Title)
					} else {
						ui.Text(c, blk.Text).FontSize(theme.FontSize).TextColor(theme.Text)
					}
				}
				if blk.Muted != "" {
					ui.Text(c, blk.Muted).FontSize(theme.FontSize - 1).TextColor(theme.TextMuted)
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
					ui.Text(c, blk.Title).FontSize(theme.FontSize).Bold().TextColor(fg)
				}
				if blk.Text != "" {
					ui.Text(c, blk.Text).FontSize(theme.FontSize - 1).TextColor(theme.Text)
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
	fontSize := theme.FontSize - 1
	if compact {
		padV, padH = 4, 8
		fontSize = theme.FontSize - 2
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
			ui.Text(c, vm.InlineInputLabel).FontSize(theme.FontSize - 1).Bold().TextColor(theme.TextMuted)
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
				ui.Text(c, submitTitle).FontSize(theme.FontSize - 1).TextColor(theme.AccentText).SingleLine()
			})
			if btn.Clicked() {
				sess.lastSyncedInline = sess.inlineText
				a.dispatchPluginViewEvent(sess, protocol.ViewEventAction, submitID, sess.inlineText)
			}
		})
	})
}
