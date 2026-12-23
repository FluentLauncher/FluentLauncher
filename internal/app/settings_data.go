package app

import (
	"context"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/store"
	"fluentlauncher/locales"
)

func (a *App) aboutPage(c *ui.Context) {
	settingCard(c, locales.SettingsAboutCard(), func(c *ui.Context) {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if logo := a.brandBitmap(); logo != nil {
				ui.Image(c, logo).Size(40, 40).Radius(9)
			}
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "FluentLauncher").FontSize(c.Theme().FontSize + 1).Bold().TextColor(c.Theme().Text)
				ui.Text(c, locales.SettingsAboutDataDir(a.dataDir)).FontSize(c.Theme().FontSize - 1).TextColor(c.Theme().TextMuted)
			})
		})
		ui.Text(c, locales.SettingsAboutHiddenCount(a.hiddenCount())).FontSize(c.Theme().FontSize - 1).TextColor(c.Theme().TextMuted)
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
			if compactButton(c, locales.SettingsRestoreHidden()).Disabled(a.importing).Clicked() {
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
				if db := a.db; db != nil && len(changed) > 0 {
					a.queueWrite("", func() error { return db.ImportProfiles(context.Background(), changed, true) })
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
		a.settingsWin.Update(func() {
			a.saveConfiguration(pkg, func(err error) {
				if err != nil {
					a.settingsNotice = ""
					a.settingsError = err.Error()
					return
				}
				a.settingsError = ""
				a.settingsNotice = locales.SettingsImportConfig()
			})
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
	if a.importing && a.deferUntilSaved(a.resetLearning) {
		return
	}
	if a.db == nil {
		return
	}
	db := a.db
	// Clear before accepting new launches, so subsequent snapshots start at zero.
	a.clearLearning()
	a.queueWrite("", func() error {
		if err := db.ResetLearning(context.Background()); err != nil {
			return err
		}
		a.publishUpdate(a.finishResetLearning)
		return nil
	})
}

func (a *App) finishResetLearning() {
	a.settingsError = ""
	a.settingsNotice = locales.SettingsLearningResetDone()
}

// clearLearning runs on the UI thread.
func (a *App) clearLearning() {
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
	a.learning.ClearAffinities()
	a.updateResults()
}
