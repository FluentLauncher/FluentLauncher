package app

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/plugin"
	"fluentlauncher/internal/plugin/protocol"
	"fluentlauncher/locales"
)

func (s *pluginViewSession) syncControlState(blocks []protocol.ViewBlock) {
	if s.ctrlBools == nil {
		s.ctrlBools = map[string]*bool{}
	}
	if s.ctrlNums == nil {
		s.ctrlNums = map[string]*float64{}
	}
	if s.ctrlTexts == nil {
		s.ctrlTexts = map[string]*string{}
	}
	if s.ctrlCollapsibles == nil {
		s.ctrlCollapsibles = map[string]*bool{}
	}
	var walk func(items []protocol.ViewBlock)
	walk = func(items []protocol.ViewBlock) {
		for _, blk := range items {
			switch blk.Kind {
			case "collapsible":
				id := blk.ID
				if id == "" {
					id = blk.Title
				}
				if id != "" {
					if _, exists := s.ctrlCollapsibles[id]; !exists {
						open := !blk.Collapsed
						s.ctrlCollapsibles[id] = &open
					}
				}
				walk(blk.Children)
			case "grid":
				walk(blk.Children)
			case "control":
				if blk.Control == nil || blk.Control.ID == "" {
					continue
				}
				ctrl := blk.Control
				if s.inFlightControls[ctrl.ID] {
					continue
				}
				if _, pending := s.pendingControlChanges[ctrl.ID]; pending {
					continue
				}
				switch ctrl.Kind {
				case protocol.ControlSwitch:
					if p, ok := s.ctrlBools[ctrl.ID]; ok {
						*p = ctrl.BoolValue
					} else {
						v := ctrl.BoolValue
						s.ctrlBools[ctrl.ID] = &v
					}
				case protocol.ControlSlider, protocol.ControlNumber:
					if p, ok := s.ctrlNums[ctrl.ID]; ok {
						*p = ctrl.NumberValue
					} else {
						v := ctrl.NumberValue
						s.ctrlNums[ctrl.ID] = &v
					}
					delete(s.lastSliderSent, ctrl.ID)
				case protocol.ControlSelect:
					label := optionLabelForValue(ctrl.Options, ctrl.TextValue)
					if p, ok := s.ctrlTexts[ctrl.ID]; ok {
						*p = label
					} else {
						s.ctrlTexts[ctrl.ID] = &label
					}
				case protocol.ControlText, protocol.ControlColor:
					if s.lastSyncedCtrlTexts == nil {
						s.lastSyncedCtrlTexts = map[string]string{}
					}
					lastSynced, hasSynced := s.lastSyncedCtrlTexts[ctrl.ID]
					if p, ok := s.ctrlTexts[ctrl.ID]; ok {
						if !hasSynced || (ctrl.TextValue != lastSynced && strings.TrimSpace(*p) != ctrl.TextValue) {
							*p = ctrl.TextValue
						}
						s.lastSyncedCtrlTexts[ctrl.ID] = ctrl.TextValue
					} else {
						v := ctrl.TextValue
						s.ctrlTexts[ctrl.ID] = &v
						s.lastSyncedCtrlTexts[ctrl.ID] = ctrl.TextValue
					}
				}
			}
		}
	}
	walk(blocks)
}

func optionLabelForValue(opts []protocol.ViewControlOption, value string) string {
	for _, o := range opts {
		if o.Value == value {
			if o.Label != "" {
				return o.Label
			}
			return o.Value
		}
	}
	return value
}

func optionValueForLabel(opts []protocol.ViewControlOption, label string) string {
	for _, o := range opts {
		if o.Label == label || o.Value == label {
			return o.Value
		}
	}
	return label
}

func (a *App) drawGridBlock(c *ui.Context, theme *ui.Theme, sess *pluginViewSession, blk protocol.ViewBlock) {
	cols := blk.Columns
	if cols < 1 {
		cols = 2
	}
	if cols > 3 {
		cols = 3
	}
	ui.Column(c).FillWidth().Gap(theme.Space(2)).Children(func() {
		if blk.Title != "" {
			ui.Text(c, blk.Title).FontSize(theme.FontSize * 0.95).Bold().TextColor(theme.Accent)
		}
		// Pack child blocks into rows respecting optional Control.Span (1..cols).
		i := 0
		for i < len(blk.Children) {
			var rowItems []protocol.ViewBlock
			used := 0
			for i < len(blk.Children) {
				child := blk.Children[i]
				span := 1
				if child.Kind == "control" && child.Control != nil && child.Control.Span > 1 {
					span = min(child.Control.Span, cols)
				} else if child.Kind != "control" {
					span = cols
				}
				if used > 0 && used+span > cols {
					break
				}
				rowItems = append(rowItems, child)
				used += span
				i++
				if used >= cols {
					break
				}
			}
			rowIdx := i
			c.Key(fmt.Sprintf("gridrow:%s:%d", blk.ID, rowIdx))
			ui.Row(c).FillWidth().Gap(theme.Space(2.5)).AlignItems(ui.Stretch).Children(func() {
				for j, item := range rowItems {
					span := 1
					if item.Kind == "control" && item.Control != nil && item.Control.Span > 1 {
						span = min(item.Control.Span, cols)
					} else if item.Kind != "control" {
						span = cols
					}
					c.Key(fmt.Sprintf("gridcell:%d:%d", rowIdx, j))
					ui.Column(c).Grow(float32(span)).Shrink(1).MinWidth(0).Children(func() {
						a.drawViewBlocks(c, theme, sess, []protocol.ViewBlock{item})
					})
				}
				if used < cols {
					ui.Box(c).Grow(float32(cols - used)).Shrink(1).MinWidth(0)
				}
			})
		}
	})
}

func (a *App) drawCollapsibleBlock(c *ui.Context, theme *ui.Theme, sess *pluginViewSession, blk protocol.ViewBlock) {
	id := blk.ID
	if id == "" {
		id = blk.Title
	}
	if sess.ctrlCollapsibles == nil {
		sess.ctrlCollapsibles = map[string]*bool{}
	}
	openPtr, ok := sess.ctrlCollapsibles[id]
	if !ok {
		open := !blk.Collapsed
		openPtr = &open
		sess.ctrlCollapsibles[id] = openPtr
	}
	c.Key("coll:" + id)
	ui.Collapsible(c, blk.Title, openPtr, func() {
		ui.Column(c).FillWidth().Gap(theme.Space(2.5)).Padding(theme.Space(1), 0).Children(func() {
			a.drawViewBlocks(c, theme, sess, blk.Children)
		})
	})
}

func (a *App) drawControlBlock(c *ui.Context, theme *ui.Theme, sess *pluginViewSession, ctrl *protocol.ViewControl) {
	if ctrl == nil || ctrl.ID == "" {
		return
	}
	c.Key("ctrl:" + ctrl.ID)

	ui.Column(c).
		FillWidth().MinWidth(0).
		Padding(theme.Space(2.5), theme.Space(3)).
		Background(theme.Surface).
		Border(1, theme.Border).
		Radius(theme.Radius).
		Gap(theme.Space(1.5)).
		Children(func() {
			switch ctrl.Kind {
			case protocol.ControlSwitch:
				if sess.ctrlBools == nil {
					sess.ctrlBools = map[string]*bool{}
				}
				ptr, ok := sess.ctrlBools[ctrl.ID]
				if !ok {
					v := ctrl.BoolValue
					ptr = &v
					sess.ctrlBools[ctrl.ID] = ptr
				}
				ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, ctrl.Title).Bold().FontSize(theme.FontSize * 0.95).TextColor(theme.Text).Grow(1).MinWidth(0).Wrap()
					ui.Switch(c, ptr).Label(ctrl.Title).Disabled(ctrl.Disabled).OnChange(func() {
						a.dispatchPluginViewEvent(sess, protocol.ViewEventChange, ctrl.ID, strconv.FormatBool(*ptr))
					})
				})
				if ctrl.Description != "" {
					ui.Text(c, ctrl.Description).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Wrap()
				}

			case protocol.ControlSlider:
				if sess.ctrlNums == nil {
					sess.ctrlNums = map[string]*float64{}
				}
				ptr, ok := sess.ctrlNums[ctrl.ID]
				if !ok {
					v := ctrl.NumberValue
					ptr = &v
					sess.ctrlNums[ctrl.ID] = ptr
				}
				minV, maxV, step := 0.0, 100.0, 1.0
				if ctrl.Min != nil {
					minV = *ctrl.Min
				}
				if ctrl.Max != nil {
					maxV = *ctrl.Max
				}
				if ctrl.Step != nil && *ctrl.Step > 0 {
					step = *ctrl.Step
				} else if maxV-minV <= 2.0 {
					step = 0.05
				}
				valLabel := formatControlNumber(*ptr, step) + ctrl.Unit
				ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, ctrl.Title).Bold().FontSize(theme.FontSize * 0.95).TextColor(theme.Text).Grow(1).MinWidth(0).Wrap()
					ui.Text(c, valLabel).FontSize(theme.FontSize * 0.9).Bold().TextColor(theme.Accent).Shrink(0)
				})
				if ui.Slider(c, ptr, minV, maxV).FillWidth().Disabled(ctrl.Disabled).Changed() {
					snapped := snapToStep(*ptr, minV, maxV, step)
					*ptr = snapped
					valStr := formatControlNumber(snapped, step)
					if sess.lastSliderSent == nil {
						sess.lastSliderSent = map[string]string{}
					}
					if sess.lastSliderSent[ctrl.ID] != valStr {
						sess.lastSliderSent[ctrl.ID] = valStr
						a.dispatchCoalescedControlChange(sess, ctrl.ID, valStr)
					}
				}
				if ctrl.Description != "" {
					ui.Text(c, ctrl.Description).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Wrap()
				}

			case protocol.ControlNumber:
				if sess.ctrlNums == nil {
					sess.ctrlNums = map[string]*float64{}
				}
				ptr, ok := sess.ctrlNums[ctrl.ID]
				if !ok {
					v := ctrl.NumberValue
					ptr = &v
					sess.ctrlNums[ctrl.ID] = ptr
				}
				minV, maxV, step := -1e9, 1e9, 1.0
				if ctrl.Min != nil {
					minV = *ctrl.Min
				}
				if ctrl.Max != nil {
					maxV = *ctrl.Max
				}
				if ctrl.Step != nil && *ctrl.Step > 0 {
					step = *ctrl.Step
				} else if ctrl.Min != nil && ctrl.Max != nil && maxV-minV <= 2.0 {
					step = 0.05
				}
				ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, ctrl.Title).Bold().FontSize(theme.FontSize * 0.95).TextColor(theme.Text).Grow(1).MinWidth(0).Wrap()
					ui.NumberInput(c, ptr, minV, maxV, step).Width(110).Label(ctrl.Title).Disabled(ctrl.Disabled).OnChange(func() {
						a.dispatchPluginViewEvent(sess, protocol.ViewEventChange, ctrl.ID, formatControlNumber(*ptr, step))
					})
					if ctrl.Unit != "" {
						ui.Text(c, ctrl.Unit).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Shrink(0)
					}
				})
				if ctrl.Description != "" {
					ui.Text(c, ctrl.Description).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Wrap()
				}

			case protocol.ControlSelect:
				if sess.ctrlTexts == nil {
					sess.ctrlTexts = map[string]*string{}
				}
				ptr, ok := sess.ctrlTexts[ctrl.ID]
				if !ok {
					lbl := optionLabelForValue(ctrl.Options, ctrl.TextValue)
					ptr = &lbl
					sess.ctrlTexts[ctrl.ID] = ptr
				}
				labels := make([]string, 0, len(ctrl.Options))
				for _, o := range ctrl.Options {
					if o.Label != "" {
						labels = append(labels, o.Label)
					} else {
						labels = append(labels, o.Value)
					}
				}
				ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, ctrl.Title).Bold().FontSize(theme.FontSize * 0.95).TextColor(theme.Text).Grow(1).MinWidth(0).Wrap()
					a.themedSelectInline(c, "pv-sel:"+sess.id+":"+ctrl.ID, ctrl.Title, labels, *ptr, 180, ctrl.Disabled, func(chosen string) {
						*ptr = chosen
						val := optionValueForLabel(ctrl.Options, chosen)
						a.dispatchPluginViewEvent(sess, protocol.ViewEventChange, ctrl.ID, val)
					})
				})
				if ctrl.Description != "" {
					ui.Text(c, ctrl.Description).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Wrap()
				}

			case protocol.ControlText, protocol.ControlSecret:
				if sess.ctrlTexts == nil {
					sess.ctrlTexts = map[string]*string{}
				}
				ptr, ok := sess.ctrlTexts[ctrl.ID]
				if !ok {
					v := ctrl.TextValue
					ptr = &v
					sess.ctrlTexts[ctrl.ID] = ptr
				}
				isSecret := ctrl.Kind == protocol.ControlSecret
				if ctrl.Span >= 2 {
					ui.Text(c, ctrl.Title).Bold().FontSize(theme.FontSize * 0.95).TextColor(theme.Text).Wrap()
					in := ui.TextInput(c, ptr).FillWidth().Placeholder(ctrl.Placeholder).Label(ctrl.Title).Disabled(ctrl.Disabled)
					if isSecret {
						in.Password()
					}
					in.OnChange(func() {
						a.dispatchCoalescedControlChange(sess, ctrl.ID, *ptr)
					})
				} else {
					ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
						ui.Text(c, ctrl.Title).Bold().FontSize(theme.FontSize * 0.95).TextColor(theme.Text).Grow(1).MinWidth(0).Wrap()
						in := ui.TextInput(c, ptr).Width(180).Placeholder(ctrl.Placeholder).Label(ctrl.Title).Disabled(ctrl.Disabled)
						if isSecret {
							in.Password()
						}
						in.OnChange(func() {
							a.dispatchCoalescedControlChange(sess, ctrl.ID, *ptr)
						})
					})
				}
				if ctrl.Description != "" {
					ui.Text(c, ctrl.Description).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Wrap()
				}

			case protocol.ControlChips:
				ui.Text(c, ctrl.Title).Bold().FontSize(theme.FontSize * 0.95).TextColor(theme.Text).Wrap()
				if ctrl.Description != "" {
					ui.Text(c, ctrl.Description).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Wrap()
				}
				ui.Row(c).FillWidth().Gap(theme.Space(1.5)).Wrap().Children(func() {
					for _, opt := range ctrl.Options {
						opt := opt
						selected := slices.Contains(ctrl.Selected, opt.Value)
						label := opt.Label
						if label == "" {
							label = opt.Value
						}
						c.Key("chip:" + ctrl.ID + ":" + opt.Value)
						btn := ui.ButtonBase(c).Padding(4, 10).Radius(theme.Radius).Shrink(0).Label(label).Disabled(ctrl.Disabled)
						fg := theme.Text
						if selected {
							btn.Background(theme.Accent.Alpha(0.22)).Border(1, theme.Accent)
						} else if btn.Hovered() {
							btn.Background(theme.SurfaceHover).Border(1, theme.Border)
						} else {
							btn.Background(theme.Background).Border(1, theme.Border)
							fg = theme.TextMuted
						}
						btn.OnClick(func() {
							next := make([]string, 0, len(ctrl.Selected)+1)
							if selected {
								for _, v := range ctrl.Selected {
									if v != opt.Value {
										next = append(next, v)
									}
								}
							} else {
								next = append(next, ctrl.Selected...)
								next = append(next, opt.Value)
							}
							raw, _ := json.Marshal(next)
							a.dispatchPluginViewEvent(sess, protocol.ViewEventChange, ctrl.ID, string(raw))
						}).Children(func() {
							prefix := ""
							if selected {
								prefix = "✓ "
							}
							ui.Text(c, prefix+label).FontSize(theme.FontSize * 0.88).Bold().TextColor(fg)
						})
					}
				})

			case protocol.ControlColor:
				if sess.ctrlTexts == nil {
					sess.ctrlTexts = map[string]*string{}
				}
				ptr, ok := sess.ctrlTexts[ctrl.ID]
				if !ok {
					v := ctrl.TextValue
					ptr = &v
					sess.ctrlTexts[ctrl.ID] = ptr
				}
				ui.Row(c).FillWidth().Gap(theme.Space(1.5)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, ctrl.Title).Bold().FontSize(theme.FontSize * 0.95).TextColor(theme.Text).Grow(1).MinWidth(0).Wrap()
					// Live color dot preview
					dotColor := theme.SurfaceHover
					if parsed, ok := settings.TryParseColor(strings.TrimSpace(*ptr)); ok {
						dotColor = ui.RGB(uint8((parsed>>16)&0xFF), uint8((parsed>>8)&0xFF), uint8(parsed&0xFF))
					}
					ui.Box(c).Size(18, 18).Radius(9).Shrink(0).Background(dotColor).Border(1, theme.Border)
					in := ui.TextInput(c, ptr).Width(92).Placeholder(ctrl.Placeholder).Label(ctrl.Title).Disabled(ctrl.Disabled)
					in.OnChange(func() {
						v := strings.TrimSpace(*ptr)
						if v == "" {
							a.dispatchCoalescedControlChange(sess, ctrl.ID, "")
							return
						}
						if _, ok := settings.TryParseColor(v); ok {
							a.dispatchCoalescedControlChange(sess, ctrl.ID, v)
						}
					})
					if strings.TrimSpace(*ptr) != "" {
						clr := ui.ButtonBase(c).Padding(3, 6).Radius(6).Shrink(0).Label("×").Disabled(ctrl.Disabled)
						if clr.Hovered() {
							clr.Background(theme.SurfaceHover)
						}
						clr.OnClick(func() {
							*ptr = ""
							a.dispatchCoalescedControlChange(sess, ctrl.ID, "")
						}).Children(func() {
							ui.Text(c, "×").FontSize(theme.FontSize - 1).TextColor(theme.TextMuted)
						})
					}
				})
				if len(ctrl.Swatches) > 0 {
					ui.Row(c).FillWidth().Gap(theme.Space(1.5)).Wrap().Children(func() {
						for _, sw := range ctrl.Swatches {
							sw := sw
							parsed, ok := settings.TryParseColor(sw)
							if !ok {
								continue
							}
							swColor := ui.RGB(uint8((parsed>>16)&0xFF), uint8((parsed>>8)&0xFF), uint8(parsed&0xFF))
							active := strings.EqualFold(strings.TrimSpace(*ptr), sw)
							c.Key("sw:" + ctrl.ID + ":" + sw)
							btn := ui.ButtonBase(c).Size(20, 20).Radius(10).Shrink(0).Label(sw).Tooltip(sw).Disabled(ctrl.Disabled).Background(swColor)
							if active {
								btn.Border(2, theme.Text)
							} else {
								btn.Border(1, theme.Border)
							}
							btn.OnClick(func() {
								*ptr = sw
								a.dispatchPluginViewEvent(sess, protocol.ViewEventChange, ctrl.ID, sw)
							})
						}
					})
				}
				if ctrl.Description != "" {
					ui.Text(c, ctrl.Description).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Wrap()
				}
			}
		})
}

func snapToStep(v, minV, maxV, step float64) float64 {
	if v < minV {
		v = minV
	}
	if v > maxV {
		v = maxV
	}
	if step > 0 {
		v = minV + math.Round((v-minV)/step)*step
		if v < minV {
			v = minV
		}
		if v > maxV {
			v = maxV
		}
	}
	return math.Round(v*1000) / 1000
}

func formatControlNumber(v, step float64) string {
	if step >= 1 && math.Abs(v-math.Round(v)) < 1e-6 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

// --- Embedded Settings View Lifecycle (L2) & Custom Settings Command (L3) ---

func (a *App) closeEmbeddedSettingsView() {
	sess := a.market.settingsSess
	a.market.settingsSess = nil
	a.market.settingsSessKey = ""
	if sess != nil {
		sess.stopTimers()
		if a.plugins != nil {
			go a.plugins.CloseView(context.Background(), sess.pluginID, sess.id)
		}
	}
}

// pluginSettingsSection renders the plugin's settings according to the 3-tier
// priority: L2 settingsView > L3 settingsCommand > L1 static manifest settings.
func (a *App) pluginSettingsSection(c *ui.Context, status plugin.Status, manifest protocol.Manifest) {
	theme := c.Theme()

	// L2: Embedded Dynamic Settings View (when plugin is enabled).
	if manifest.SettingsView != "" {
		if !status.Enabled {
			a.closeEmbeddedSettingsView()
			if len(manifest.Settings) > 0 {
				a.pluginSettings(c, manifest)
			}
			return
		}
		a.renderEmbeddedSettingsView(c, theme, manifest)
		return
	}

	// Ensure any prior embedded session is cleaned up when viewing a non-settingsView plugin.
	if a.market.settingsSess != nil {
		a.closeEmbeddedSettingsView()
	}

	// L3: Plugin-owned Custom Settings Window Command.
	if manifest.SettingsCommand != "" {
		ui.Column(c).FillWidth().Gap(theme.Space(2)).Children(func() {
			ui.Text(c, locales.MarketConfig()).Bold().TextColor(theme.Text)
			compactButton(c, locales.MarketConfig()).AlignSelf(ui.Start).Disabled(!status.Enabled || a.official.installing).OnClick(func() {
				pid, cmdID := manifest.ID, manifest.SettingsCommand
				go func() {
					err := a.plugins.ExecuteCommand(context.Background(), pid, cmdID)
					if err != nil {
						a.publishUpdate(func() {
							a.market.feedback = manifest.Name + ": " + err.Error()
							a.market.failed = true
						})
					}
				}()
			})
		})
		return
	}

	// L1: Static grouped 2-column schema settings.
	a.pluginSettings(c, manifest)
}

func (a *App) renderEmbeddedSettingsView(c *ui.Context, theme *ui.Theme, manifest protocol.Manifest) {
	key := manifest.ID + ":" + manifest.Version + ":" + manifest.SettingsView
	if a.market.settingsSess == nil || a.market.settingsSessKey != key {
		a.closeEmbeddedSettingsView()
		sess := &pluginViewSession{
			id:         a.nextPluginViewSessionID(),
			pluginID:   manifest.ID,
			pluginName: manifest.Name,
			embedded:   true,
			busy:       true,
			view: protocol.ViewModel{
				ViewID:     manifest.SettingsView,
				Title:      manifest.Name,
				Layout:     protocol.ViewLayoutCard,
				Detachable: true,
				Loading:    true,
			},
			dropdownValues:   map[string]*string{},
			ctrlBools:        map[string]*bool{},
			ctrlNums:         map[string]*float64{},
			ctrlTexts:        map[string]*string{},
			ctrlCollapsibles: map[string]*bool{},
			listHover:        -1,
			listHoverNext:    -1,
		}
		a.market.settingsSess = sess
		a.market.settingsSessKey = key
		go a.fetchOpenViewInto(manifest.ID, sess.id, manifest.SettingsView, map[string]string{"embedded": "true"})
	}

	sess := a.market.settingsSess
	vm := sess.view

	ui.Column(c).FillWidth().Gap(theme.Space(2.5)).Children(func() {
		// Header row: "Config" label + plugin HeaderActions + Detach into floating window button.
		ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
			title := locales.MarketConfig()
			if vm.Title != "" && vm.Title != manifest.Name {
				title = vm.Title
			}
			ui.Text(c, title).Bold().TextColor(theme.Text).Grow(1).MinWidth(0)
			for _, act := range vm.HeaderActions {
				act := act
				c.Key("esv-hdr:" + act.ID)
				a.drawViewActionButton(c, theme, sess, act, true)
			}
			if vm.Detachable {
				pop := ui.ButtonBase(c).Padding(4, 9).Radius(6).Shrink(0).Label(locales.PluginViewDetach()).Tooltip(locales.PluginViewDetachTooltip())
				if pop.Hovered() {
					pop.Background(theme.SurfaceHover)
				} else {
					pop.Background(theme.Surface).Border(1, theme.Border)
				}
				pop.OnClick(func() {
					a.openPluginView(manifest.ID, manifest.SettingsView, nil, true)
				}).Children(func() {
					ui.Text(c, "↗").FontSize(theme.FontSize - 2).TextColor(theme.TextMuted)
				})
			}
		})

		// Tabs bar (if plugin uses multi-tab settings).
		if len(vm.Tabs) > 0 {
			ui.Row(c).FillWidth().Gap(theme.Space(1.5)).Wrap().Children(func() {
				for _, tab := range vm.Tabs {
					tab := tab
					active := tab.ID == vm.ActiveTab
					c.Key("esv-tab:" + tab.ID)
					btn := ui.ButtonBase(c).Padding(5, 11).Radius(theme.Radius).Shrink(0).Label(tab.Title)
					fg := theme.TextMuted
					if active {
						btn.Background(theme.Accent.Alpha(0.22)).Border(1, theme.Accent)
						fg = theme.Text
					} else if btn.Hovered() {
						btn.Background(theme.SurfaceHover).Border(1, theme.Border)
						fg = theme.Text
					} else {
						btn.Background(theme.Surface).Border(1, theme.Border)
					}
					btn.OnClick(func() {
						if !active {
							a.dispatchPluginViewEvent(sess, protocol.ViewEventTab, tab.ID, "")
						}
					}).Children(func() {
						ui.Text(c, tab.Title).FontSize(theme.FontSize * 0.92).Bold().TextColor(fg)
					})
				}
			})
		}

		if sess.errText != "" {
			ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, sess.errText).TextColor(theme.Danger).Grow(1).MinWidth(0).Wrap()
				compactButton(c, locales.SettingsPluginsRestart()).Shrink(0).OnClick(func() {
					a.market.settingsSess = nil
					a.market.settingsSessKey = ""
					if a.settingsWin != nil {
						a.settingsWin.Invalidate()
					}
				})
			})
			// Fall back to static L1 settings if available and dynamic view failed.
			if len(manifest.Settings) > 0 {
				a.pluginSettings(c, manifest)
			}
			return
		}

		if vm.Loading && len(vm.Blocks) == 0 {
			ui.Text(c, locales.PluginCatalogLoading()).TextColor(theme.TextMuted)
			return
		}

		// Render plugin-defined layout tree directly.
		ui.Column(c).FillWidth().Gap(theme.Space(2.5)).Children(func() {
			a.drawViewBlocks(c, theme, sess, vm.Blocks)
		})

		// Optional footer status + actions.
		if vm.StatusText != "" || len(vm.FooterActions) > 0 {
			ui.Row(c).FillWidth().Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, vm.StatusText).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Grow(1).MinWidth(0)
				for _, act := range vm.FooterActions {
					act := act
					c.Key("esv-ftr:" + act.ID)
					a.drawViewActionButton(c, theme, sess, act, true)
				}
			})
		}
	})
}
