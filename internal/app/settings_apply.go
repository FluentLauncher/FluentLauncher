package app

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"reflect"
	"slices"
	"time"

	"github.com/egoist/mygo"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/core/shortcuts"
	"fluentlauncher/internal/diag"
	"fluentlauncher/internal/store"
	"fluentlauncher/locales"
)

func (a *App) currentSettings() settings.LauncherSettings {
	// Provider goroutines read the settings through here while the UI
	// thread replaces the whole struct on save; the atomic snapshot keeps
	// them from ever seeing a torn copy.
	if snap := a.settingsSnap.Load(); snap != nil {
		return *snap
	}
	return a.settings
}

// publishSettings makes the current settings visible to provider goroutines.
func (a *App) publishSettings() {
	snap := a.settings
	a.learning.SetEnabled(snap.LearnSearchQueries)
	a.settingsSnap.Store(&snap)
}

// applyLanguage shows the app in the settings' language; the empty tag
// follows the system's languages again.
func (a *App) applyLanguage() {
	mygo.App.SetLocale(a.settings.Language)
}

// Defer only UI operations that depend on the current durable settings.
// The write worker never waits for a window callback.
func (a *App) deferUntilSaved(fn func()) bool {
	if !a.saving {
		return false
	}
	a.afterSave = append(a.afterSave, fn)
	return true
}

func (a *App) validateSettings(value settings.LauncherSettings, shortcutsChanged bool) error {
	if err := value.Validate(); err != nil {
		return err
	}
	if err := a.validateToolPluginConflicts(value); err != nil {
		return err
	}
	commands := a.shortcutCommands(value)
	for _, command := range commands {
		binding := shortcuts.Effective(command.Command, value.Shortcuts)
		if command.Available {
			for _, key := range binding.Keys {
				if _, err := shortcuts.ValidateKey(key, command.Scope); err != nil {
					return err
				}
			}
		}
	}

	if conflicts := shortcuts.Conflicts(commandDefinitions(commands), value.Shortcuts); shortcutsChanged && len(conflicts) > 0 {
		return fmt.Errorf("%s: %s (%s / %s)", locales.ShortcutsConflict(), conflicts[0].Key, conflicts[0].First, conflicts[0].Second)
	}
	if shortcutsChanged {
		if err := a.syncGlobalShortcuts(value, true); err != nil {
			return fmt.Errorf("%s: %w", locales.ShortcutsRegisterFailed(), err)
		}
	}
	return nil
}

func (a *App) saveConfiguration(pkg store.ConfigurationPackage, done func(error)) {
	if a.deferUntilSaved(func() { a.saveConfiguration(pkg, done) }) {
		return
	}
	value := cloneSettings(pkg.Settings)
	shortcutsChanged := !reflect.DeepEqual(value.Shortcuts, a.settings.Shortcuts) || !reflect.DeepEqual(value.Plugins.EnabledIDs, a.settings.Plugins.EnabledIDs)
	if err := a.validateSettings(value, shortcutsChanged); err != nil {
		done(err)
		return
	}
	pkg.Settings = value
	before := cloneSettings(a.settingsDraft)

	rebuild := !reflect.DeepEqual(value.CustomItems, a.settings.CustomItems) || !reflect.DeepEqual(value.Workspaces, a.settings.Workspaces)
	a.saving = true
	a.importing = len(pkg.Profiles) > 0
	db := a.db
	save := func() func() {
		var items []model.Entry
		if rebuild {
			items = customEntries(value)
		}
		err := a.config.ImportSettings(db, pkg)
		finish := func() {
			a.saving = false
			a.importing = false
			if err == nil {
				// Edits made while the worker was saving belong to the next snapshot.
				edited := !reflect.DeepEqual(a.settingsDraft, before)
				if !edited {
					a.settingsDraft = cloneSettings(value)
				}
				a.commitSettings(pkg, shortcutsChanged, rebuild, items)
				if edited {
					a.maybeScheduleSettingsSave()
				}
			} else if shortcutsChanged {
				_ = a.syncGlobalShortcuts(a.settings, false)
			}
			done(err)
			for !a.saving && len(a.afterSave) > 0 {
				next := a.afterSave[0]
				a.afterSave = a.afterSave[1:]
				next()
			}
		}
		return finish
	}
	if a.panel == nil {
		finish := save()
		finish()
		return
	}
	a.writes.submit("", func() { a.publishUpdate(save()) })
}

func (a *App) commitSettings(pkg store.ConfigurationPackage, shortcutsChanged, rebuild bool, items []model.Entry) {
	value := pkg.Settings
	if a.settings.EffectiveUpdateChannel(appVersion()) != value.EffectiveUpdateChannel(appVersion()) {
		a.updates.available = nil
		a.updates.notesOpen = false
		a.updates.message = ""
	}
	if len(pkg.Profiles) > 0 {
		a.profilesMu.Lock()
		for _, p := range pkg.Profiles {
			if !pkg.IncludesLearning {
				old := a.profiles[p.EntryID]
				p.UseCount = old.UseCount
				p.LastUsedAt = old.LastUsedAt
			}
			a.profiles[p.EntryID] = p
		}
		a.profilesMu.Unlock()
		profiles := a.profileMap()
		for _, engine := range []*search.Engine{a.appEngine, a.fileEngine, a.customEngine, a.workspaceEngine} {
			engine.UpdateProfiles(profiles)
		}
	}
	previous := a.settings
	a.settings = value
	a.invalidateShortcutCache()
	a.publishSettings()
	a.settingsSavePending = false
	a.lastPreview = value.Theme
	if value.Language != previous.Language {
		a.applyLanguage()
	}
	if value.Applications.IncludeStoreApps != previous.Applications.IncludeStoreApps || value.Applications.IncludePath != previous.Applications.IncludePath || !slices.Equal(value.Applications.PortableDirectories, previous.Applications.PortableDirectories) {
		a.catalog.SetOptions(value.Applications)
		a.catalog.Close()
		a.catalog.Watch(context.Background())
		a.refreshApps()
	}
	if a.plugins != nil && !reflect.DeepEqual(value.Plugins, previous.Plugins) {
		a.plugins.Configure(a.pluginRepo.Installed(), value.Plugins)
	}
	if rebuild {
		a.replaceCustom(items)
	}
	if value.Theme != a.appliedTheme {
		a.applyTheme()
	}
	if value.Width != previous.Width || value.Height != previous.Height {
		a.applyWindowSize()
		a.loadBackground(value.Theme)
	}
	if value.Width != previous.Width || value.Height != previous.Height || value.Placement != previous.Placement || value.AnchorX != previous.AnchorX || value.AnchorY != previous.AnchorY {
		a.positionPanel()
	}
	if shortcutsChanged {
		_ = a.syncGlobalShortcuts(a.settings, false)
	}
	if value.VolumeWheel != previous.VolumeWheel {
		a.applyVolumeSettings()
	}
	if value.RunAtLogin != previous.RunAtLogin {
		a.applyOpenAtLogin()
	}
	if a.db != nil && !value.Files.SameIndex(previous.Files) {
		ctx := a.restartFileIndexContext()
		go func() {
			if err := a.fileIndex.Configure(ctx, value.Files); err != nil && ctx.Err() == nil {
				log.Printf("file index: %v", err)
			}
		}()
	}
	a.updateResults()
}

// draftChanged reports whether the settings window shows changes that are not
// saved yet.
func (a *App) draftChanged() bool {
	return !reflect.DeepEqual(a.settingsDraft, a.settings)
}

// maybeScheduleSettingsSave schedules auto-save only when the draft actually
// changed relative to the last scheduled snapshot, preventing hover/animation
// repaints from starving the 600ms debounce timer.
func (a *App) maybeScheduleSettingsSave() {
	if a.saving {
		return
	}
	if !a.draftChanged() {
		a.settingsSavePending = false
		if a.settingsSaveTimer != nil {
			a.settingsSaveTimer.Stop()
			a.settingsSaveTimer = nil
		}
		return
	}
	if a.settingsSavePending && reflect.DeepEqual(a.settingsDraft, a.settingsScheduled) {
		return
	}
	a.settingsScheduled = cloneSettings(a.settingsDraft)
	a.settingsSavePending = true
	a.scheduleSettingsSave()
}

// scheduleSettingsSave applies and saves the settings a moment after the last
// change: the settings window has no save button, so every control takes
// effect as it is set.
func (a *App) scheduleSettingsSave() {
	if a.settingsSaveTimer != nil {
		a.settingsSaveTimer.Stop()
	}
	scheduled := a.settingsScheduled
	a.settingsSaveTimer = time.AfterFunc(600*time.Millisecond, func() {
		if a.settingsWin != nil {
			a.settingsWin.Update(func() {
				if !a.settingsSavePending || !reflect.DeepEqual(scheduled, a.settingsScheduled) {
					return
				}
				a.settingsSavePending = false
				a.flushSettingsDraft()
			})
		}
	})
}

// flushSettingsDraft applies the draft when it differs from the saved
// settings. Values that do not validate are reported instead of saved, and
// the saved ones are put back, so that the window never shows a look that was
// not kept.
func (a *App) flushSettingsDraft() {
	if a.deferUntilSaved(a.flushSettingsDraft) {
		return
	}
	if !a.draftChanged() {
		return
	}
	a.settingsSavePending = false
	a.saveConfiguration(store.ConfigurationPackage{Settings: a.settingsDraft}, a.finishSettingsSave)
}

func (a *App) finishSettingsSave(err error) {
	if err != nil {
		slog.Warn("settings_apply_failed", "error_kind", diag.ErrorKind(err))
		a.settingsError = err.Error()
		a.settingsNotice = ""
		// Failed shortcut edits must not keep unregistering/retrying every
		// autosave tick. Keep the active bindings and unrelated draft edits.
		pluginEnableChanged := !reflect.DeepEqual(a.settingsDraft.Plugins.EnabledIDs, a.settings.Plugins.EnabledIDs)
		saved := cloneSettings(a.settings)
		a.settingsDraft.Shortcuts = saved.Shortcuts
		a.settingsDraft.Plugins.EnabledIDs = saved.Plugins.EnabledIDs
		if pluginEnableChanged && a.plugins != nil && a.pluginRepo != nil {
			a.plugins.Configure(a.pluginRepo.Installed(), a.settings.Plugins)
		}
		// Roll the preview back to the saved look — but only when it is not
		// there already: an invalid draft keeps failing every 600 ms, and
		// re-applying the same theme would re-read and re-decode the
		// background image on every cycle.
		if a.appliedTheme != a.settings.Theme {
			a.applyThemeFrom(a.settings.Theme)
		}
		a.applyWindowSize()
		a.positionPanel()
	} else {
		a.settingsError = ""
	}
	if a.settingsWin != nil {
		a.settingsWin.Update(func() {})
	}
}
