package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/core/settings"
	"fluentlauncher/locales"
)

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
