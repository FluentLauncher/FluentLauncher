package app

import (
	"encoding/json"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/plugin/protocol"
	"fluentlauncher/locales"
)

type pluginSettingValue struct {
	text    string
	number  float64
	enabled bool
}

type pluginSettingWrite struct {
	manifest protocol.Manifest
	key      string
	value    json.RawMessage
	epoch    *atomic.Uint64
	timer    *time.Timer
}

type pluginSettingGroup struct {
	title string
	items []protocol.SettingDefinition
}

func groupPluginSettings(defs []protocol.SettingDefinition) []pluginSettingGroup {
	var groups []pluginSettingGroup
	index := map[string]int{}
	for _, d := range defs {
		g := strings.TrimSpace(d.Group)
		if idx, ok := index[g]; ok {
			groups[idx].items = append(groups[idx].items, d)
		} else {
			index[g] = len(groups)
			groups = append(groups, pluginSettingGroup{title: g, items: []protocol.SettingDefinition{d}})
		}
	}
	return groups
}

func pluginSettingNumberStep(def protocol.SettingDefinition) float64 {
	if def.Min != nil && def.Max != nil {
		span := *def.Max - *def.Min
		if span > 0 && span <= 2.0 {
			return 0.05
		}
		if span > 0 && span <= 10.0 {
			return 0.1
		}
	}
	return 1
}

func (a *App) pluginSettings(c *ui.Context, manifest protocol.Manifest) {
	if len(manifest.Settings) == 0 || a.pluginData == nil {
		return
	}
	key := manifest.ID + ":" + manifest.Version
	if a.market.configKey != key {
		a.market.configKey = key
		a.market.configValues = nil
		a.market.configLoading = true
		store := a.pluginData
		go func() {
			values, err := store.Get(manifest)
			a.publishUpdate(func() {
				if a.market.configKey != key {
					return
				}
				a.market.configLoading = false
				if err != nil {
					a.market.feedback = err.Error()
					a.market.failed = true
					return
				}
				a.market.configValues = map[string]*pluginSettingValue{}
				for _, pending := range a.market.configWrites {
					if pending.manifest.ID == manifest.ID {
						values[pending.key] = pending.value
					}
				}
				for _, setting := range manifest.Settings {
					value := &pluginSettingValue{}
					switch setting.Type {
					case "bool":
						_ = json.Unmarshal(values[setting.ID], &value.enabled)
					case "number":
						_ = json.Unmarshal(values[setting.ID], &value.number)
					default:
						_ = json.Unmarshal(values[setting.ID], &value.text)
					}
					a.market.configValues[setting.ID] = value
				}
			})
		}()
	}

	theme := c.Theme()
	ui.Text(c, locales.MarketConfig()).Bold().TextColor(theme.Text)
	if a.market.configLoading {
		ui.Text(c, locales.PluginCatalogLoading()).TextColor(theme.TextMuted)
		return
	}

	groups := groupPluginSettings(manifest.Settings)
	ui.Column(c).Gap(theme.Space(3)).Children(func() {
		for gi, grp := range groups {
			c.Key(manifest.ID + ":grp:" + grp.title)
			ui.Column(c).Gap(theme.Space(2)).Children(func() {
				if grp.title != "" {
					if gi > 0 {
						ui.Box(c).Height(theme.Space(1))
					}
					ui.Text(c, grp.title).FontSize(theme.FontSize * 0.95).Bold().TextColor(theme.Accent)
				}
				// Lay out settings in compact 2-column rows so rich plugin configs stay scannable.
				for i := 0; i < len(grp.items); i += 2 {
					left := grp.items[i]
					hasRight := i+1 < len(grp.items)
					c.Key(manifest.ID + ":row:" + left.ID)
					ui.Row(c).Gap(theme.Space(2.5)).AlignItems(ui.Stretch).Children(func() {
						a.pluginSettingCard(c, manifest, left)
						if hasRight {
							a.pluginSettingCard(c, manifest, grp.items[i+1])
						} else {
							ui.Box(c).Grow(1).Shrink(1).MinWidth(0)
						}
					})
				}
			})
		}
	})
}

func (a *App) pluginSettingCard(c *ui.Context, manifest protocol.Manifest, definition protocol.SettingDefinition) {
	theme := c.Theme()
	value := a.market.configValues[definition.ID]
	if value == nil {
		ui.Box(c).Grow(1).Shrink(1).MinWidth(0)
		return
	}
	c.Key(definition.ID)
	changed := func() {
		var next any
		switch definition.Type {
		case "bool":
			next = value.enabled
		case "number":
			next = value.number
		case "choice":
			next = value.text
		default:
			next = value.text
		}
		data, _ := json.Marshal(next)
		a.savePluginSetting(manifest, definition.ID, data)
	}

	ui.Column(c).
		Grow(1).Shrink(1).MinWidth(0).
		Padding(theme.Space(2.5), theme.Space(3)).
		Background(theme.Surface).
		Border(1, theme.Border).
		Radius(theme.Radius).
		Gap(theme.Space(1.5)).
		Children(func() {
			if definition.Type == "bool" {
				ui.Row(c).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, definition.Title).Bold().FontSize(theme.FontSize * 0.95).TextColor(theme.Text).Grow(1).MinWidth(0).Wrap()
					ui.Switch(c, &value.enabled).Label(definition.Title).OnChange(changed)
				})
				if definition.Description != "" {
					ui.Text(c, definition.Description).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Wrap()
				}
				return
			}

			ui.Row(c).Gap(theme.Space(2)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, definition.Title).Bold().FontSize(theme.FontSize * 0.95).TextColor(theme.Text).Grow(1).MinWidth(0).Wrap()
				switch definition.Type {
				case "choice":
					a.themedSelectInline(c, "ps-sel:"+manifest.ID+":"+definition.ID, definition.Title, definition.Options, value.text, 165, false, func(chosen string) {
						value.text = chosen
						changed()
					})
				case "number":
					minV, maxV := -1e9, 1e9
					if definition.Min != nil {
						minV = *definition.Min
					}
					if definition.Max != nil {
						maxV = *definition.Max
					}
					ui.NumberInput(c, &value.number, minV, maxV, pluginSettingNumberStep(definition)).Width(110).Label(definition.Title).OnChange(changed)
				default:
					ui.TextInput(c, &value.text).Width(155).Label(definition.Title).OnChange(changed)
				}
			})
			if definition.Description != "" {
				ui.Text(c, definition.Description).FontSize(theme.FontSize * 0.85).TextColor(theme.TextMuted).Wrap()
			}
		})
}

func (a *App) savePluginSetting(manifest protocol.Manifest, key string, value json.RawMessage) {
	if a.market.configEdits == nil {
		a.market.configEdits = map[string]*atomic.Uint64{}
	}
	id := manifest.ID + ":" + key
	epoch := a.market.configEdits[id]
	if epoch == nil {
		epoch = &atomic.Uint64{}
		a.market.configEdits[id] = epoch
	}
	version := epoch.Add(1)
	if a.market.configWrites == nil {
		a.market.configWrites = map[string]*pluginSettingWrite{}
	}
	if previous := a.market.configWrites[id]; previous != nil {
		previous.timer.Stop()
	}
	job := &pluginSettingWrite{manifest: manifest, key: key, value: append(json.RawMessage(nil), value...), epoch: epoch}
	a.market.configWrites[id] = job
	store := a.pluginData
	job.timer = time.AfterFunc(400*time.Millisecond, func() {
		err := store.SetIf(manifest, key, job.value, func() bool { return epoch.Load() == version })
		if err == nil && epoch.Load() == version {
			a.plugins.SettingsChanged(manifest.ID)
		}
		if a.panel != nil {
			a.publishUpdate(func() {
				if epoch.Load() != version {
					return
				}
				if err != nil {
					a.market.feedback = manifest.Name + ": " + err.Error()
					a.market.failed = true
					return
				}
				if a.market.configWrites[id] == job {
					delete(a.market.configWrites, id)
				}
			})
		}
	})
}

// Like the main settings draft, pending plugin edits are durable before the
// settings window or application closes. The bounded writes never wait on a
// plugin; bumping the epoch prevents an older worker from overwriting them.
func (a *App) flushPluginSettings() {
	for id, job := range a.market.configWrites {
		job.timer.Stop()
		job.epoch.Add(1)
		if err := a.pluginData.Set(job.manifest, job.key, job.value); err != nil {
			a.market.feedback = job.manifest.Name + ": " + err.Error()
			a.market.failed = true
			continue
		}
		delete(a.market.configWrites, id)
		a.plugins.SettingsChanged(job.manifest.ID)
	}
}
