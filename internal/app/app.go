// Package app wires the launcher's sources, search, views and Windows
// integrations together.
package app

import (
	"context"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"fluentlauncher/internal/bundled"
	"fluentlauncher/internal/core/layout"
	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/core/shortcuts"
	"fluentlauncher/internal/diag"
	"fluentlauncher/internal/plugin"
	"fluentlauncher/internal/plugin/hostservices"
	"fluentlauncher/internal/store"
	"fluentlauncher/internal/winapi/apps"
	"fluentlauncher/internal/winapi/everything"
	"fluentlauncher/internal/winapi/sysinfo"
	"fluentlauncher/internal/winapi/volume"
	"fluentlauncher/locales"
)

type App struct {
	dataDir string
	// workArea is the primary display's work area in DIPs, which the size
	// preview draws the panel on.
	workArea layout.WorkArea

	config       *store.ConfigStore
	themes       *store.ThemeStore
	db           *store.DB
	settings     settings.LauncherSettings
	settingsSnap atomic.Pointer[settings.LauncherSettings]
	profiles     map[string]model.Profile
	profilesMu   sync.Mutex
	writes       writeQueue
	learning     search.Learning

	appEngine       *search.Engine
	fileEngine      *search.Engine
	customEngine    *search.Engine
	workspaceEngine *search.Engine

	catalog    *apps.Catalog
	fileIndex  *store.FileIndex
	everything *everything.Provider
	pluginRepo *plugin.Repository
	plugins    *plugin.Manager
	pluginData *hostservices.Store
	providers  []search.Provider

	panel          *mygo.Window
	settingsWin    *mygo.Window
	workspaceWin   *mygo.Window
	panelView      *pluginViewSession
	pluginWins     map[string]*pluginViewSession
	viewSeq        atomic.Uint64
	workspaceName  string
	workspaceSteps []settings.WorkspaceStep
	tray           *mygo.Tray
	volumeWin      *mygo.Window
	volume         *volume.Controller
	volumePct      int
	volumeMuted    bool
	volumeHovered  bool
	// volumePinned keeps the debug overlay on screen, so that a build can be
	// checked without a wheel gesture.
	volumePinned bool

	input ui.Handle
	list  ui.ListState

	query             string
	resultsQuery      string
	results           []model.Result
	chosen            int
	preferredResultID string
	resultsReady      bool
	notice               string
	status               string
	transientStatus      string
	transientStatusUntil time.Time
	transientStatusGen   uint64
	transientStatusTimer *time.Timer
	composing            bool
	settingsError     string
	settingsNotice    string
	loading           atomic.Bool
	lastDiscovery     time.Time

	icons           *iconLoader
	iconSize        int
	iconPixels      int
	scaleFactor     float64
	mem             string
	background      *ui.Bitmap
	backgroundImage backgroundLoader

	settingsPage   int
	settingsDraft  settings.LauncherSettings
	lineDrafts     map[string]*string
	toolFilter     string
	toolRowHandles map[string]*ui.Handle
	everythingBusy bool
	appliedTheme   settings.ThemeSettings

	globalShortcuts   shortcuts.Registry
	shortcutEdit      shortcutEditor
	shortcutFilter    string
	pluginCommandBusy map[string]bool
	shortcutsCache    shortcutCache
	pluginCmdEpoch    atomic.Uint64
	winProvider       *windowProvider

	hotkeyActive string
	hotkeyNotice string
	pendingOpen  bool

	settingsHover int
	listHover     int
	listHoverNext int
	brandIcon     *ui.Bitmap

	selectOpen          string
	confirmKey          string
	confirmAt           time.Time
	fileIndexBusy       bool
	market              marketplaceState
	official            officialState
	lastPreview         settings.ThemeSettings
	blurSlider          float64
	blurSliderInt       int
	trayClickAt         time.Time
	anchorTimer         *time.Timer
	settingsSaveTimer   *time.Timer
	settingsSavePending bool
	saving              bool
	importing           bool
	afterSave           []func()
	settingsScheduled   settings.LauncherSettings

	actionsOpen      bool
	actions          []search.CommandItem
	actionIndex      int
	actionsFocus     ui.Handle
	actionsHover     int
	actionsHoverNext int

	promptOpen     bool
	promptTitle    string
	promptValue    string
	promptEntry    string
	promptReadOnly bool

	quitting     bool
	updates      updateState
	updateCancel context.CancelFunc

	queryCancel     context.CancelFunc
	fileIndexCancel context.CancelFunc
	queryGeneration atomic.Int64
	lastBatches     []search.Batch
	catalogTimer    *time.Timer
	volumeTimer     *time.Timer
	diagnostics     *diag.Recorder
	diagnosticBusy  bool
	diagnosticRaw   bool
	diagnosticTimer *time.Timer
	queryUpdates    latestQueryUpdate
}

// Run starts the single-instance launcher.
func Run() (runErr error) {
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	a := &App{}
	data := filepath.Join(os.Getenv("LOCALAPPDATA"), "FluentLauncher")
	recorder, err := diag.Open(filepath.Join(data, "logs"))
	if err != nil {
		log.Print("local diagnostics unavailable")
	} else {
		a.diagnostics = recorder
		restoreLogging := recorder.Install()
		defer func() {
			if runErr != nil {
				recorder.Logger.Error("startup_failed", "error_kind", diag.ErrorKind(runErr))
			}
			recorder.Logger.Info("shutdown")
			restoreLogging()
			recorder.Close()
		}()
	}
	diag.Init()
	slog.Info("application", "version", appVersion(), "windows_version", sysinfo.Version())
	library, err := bundled.SQLiteLibrary(filepath.Join(data, "cache"))
	if err != nil {
		return err
	}
	if err := os.Setenv("MYGO_NATIVE_SQLITECORE", library); err != nil {
		return err
	}
	mygo.App.SetName("FluentLauncher")
	// Follow the system's languages until the settings load and apply the
	// user's choice; the language also picks the fonts the text system draws
	// Han characters with, and the date and number formats.
	mygo.App.SetLocale("")
	mygo.App.SetPath(mygo.PathUserData, data)
	mygo.App.SetPath(mygo.PathCache, filepath.Join(data, "cache"))
	mygo.App.SetPath(mygo.PathLogs, filepath.Join(data, "logs"))
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) {
		if a.panel != nil {
			a.show()
		}
	})
	mygo.App.OnBeforeQuit(a.beforeQuit)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.close() })
	mygo.App.WhenReady(func() {
		version := appVersion()
		// Until ready is posted, the loader owns the settings, database and engines.
		a.writes.submit("", func() {
			a.loadInitialState(version)
			mygo.App.WhenReady(func() {
				if !a.quitting {
					a.ready()
				}
			})
		})
	})
	return mygo.App.Run()
}

func (a *App) beforeQuit(event *mygo.QuitEvent) {
	if a.panel != nil && a.settingsWin != nil && a.settingsSavePending && !a.saving {
		a.flushSettingsDraft()
	}
	if a.saving && !event.SessionEnding {
		event.PreventDefault()
		a.afterSave = append(a.afterSave, mygo.App.Quit)
		return
	}
	a.quitting = true
}

func (a *App) loadInitialState(version string) {
	diag.Mark("ready")
	a.dataDir = filepath.Join(os.Getenv("LOCALAPPDATA"), "FluentLauncher")
	a.profiles = map[string]model.Profile{}
	a.settings = settings.Default()
	a.appEngine = search.NewEngineWithLearning(&a.learning)
	a.fileEngine = search.NewEngineWithLearning(&a.learning)
	a.customEngine = search.NewEngineWithLearning(&a.learning)
	a.workspaceEngine = search.NewEngineWithLearning(&a.learning)

	a.config = store.NewConfigStore(a.dataDir)
	a.themes = store.NewThemeStore(filepath.Join(a.dataDir, "themes"))
	if value, err := a.config.Load(); err != nil {
		slog.Warn("settings_load_failed", "error_kind", diag.ErrorKind(err))
		a.notice = locales.AppCannotReadSettings(err)
	} else {
		a.settings = value
		if value.UpdateChannel == settings.UpdateChannelDefault {
			// Resolve once so a nightly user stays on preview updates even
			// after installing the next stable release.
			a.settings.UpdateChannel = value.EffectiveUpdateChannel(version)
			if err := a.config.Save(a.settings); err != nil {
				a.notice = err.Error()
			}
		}
	}
	a.settingsDraft = cloneSettings(a.settings)
	a.publishSettings()
	a.loadDatabase()
	a.replaceCustom(customEntries(a.settings))
}

func (a *App) ready() {
	a.applyLanguage()
	// Views rebuild themselves when the language changes; what the app set
	// once — window titles and the tray menu — it sets again here.
	mygo.App.OnLocaleChanged(func(loc string) {
		a.invalidateShortcutCache()
		if a.settingsWin != nil {
			a.settingsWin.SetTitle(locales.SettingsWindowTitle())
		}
		if a.workspaceWin != nil {
			a.workspaceWin.SetTitle(locales.WorkspaceResultTitle())
		}
		if a.tray != nil {
			a.tray.SetMenu(a.trayMenu())
		}
		if a.plugins != nil {
			if loc == "" {
				loc = i18n.Locale()
			}
			a.plugins.SetLocale(loc)
		}
	})

	a.catalog = apps.NewCatalog(a.settings.Applications)
	a.catalog.SetChanged(a.catalogChanged)
	a.fileIndex = store.NewFileIndex(a.db)
	a.fileIndex.SetOnUpdate(func(entries []model.Entry) {
		// The engine is thread-safe; rebuilding up to MaxEntries entries on
		// the UI thread would stall typing for hundreds of milliseconds.
		a.fileEngine.ReplaceEntries(entries, a.profileMap())
		if a.panel != nil {
			a.panel.Update(func() { a.updateResults() })
		}
	})
	a.everything = everything.NewProvider(func() settings.FileIndexOptions { return a.currentSettings().Files }, func() {
		a.publishUpdate(func() {})
	})
	a.everything.Rules = func(query string) map[string]search.FileRule {
		a.profilesMu.Lock()
		var files []model.Profile
		for _, profile := range a.profiles {
			if strings.HasPrefix(profile.EntryID, "file:") {
				files = append(files, profile)
			}
		}
		a.profilesMu.Unlock()
		return a.fileEngine.FileRules(query, files)
	}
	a.pluginRepo = plugin.NewRepository(filepath.Join(a.dataDir, "plugins"))
	a.plugins = plugin.NewManager()
	a.pluginData = hostservices.NewStore(a.dataDir)
	a.plugins.SetHostProvider(a.newPluginHost)
	a.plugins.OnSessionClosed(a.handlePluginStopped)
	a.official.client = plugin.NewCatalogClient(filepath.Join(a.dataDir, "cache", "official-catalog.json"))
	// The result rows draw the icons in DIPs; the shell renders them in device
	// pixels, so they are asked for at the display's scale: a 28 DIP icon on a
	// display at 150% needs 42 pixels, and asking for 28 and stretching them is
	// what made the icons look soft next to the desktop's.
	a.iconSize = 32
	a.refreshDisplayMetrics()
	mygo.Screen.OnDisplaysChanged(func() {
		a.publishUpdate(func() { a.refreshDisplayMetrics() })
	})
	a.winProvider = &windowProvider{}
	a.providers = []search.Provider{
		indexedProvider{id: "applications", engine: a.appEngine, scope: search.ScopeApplications, bonus: 500},
		indexedProvider{id: "files", engine: a.fileEngine, scope: search.ScopeFiles},
		indexedProvider{id: settings.CustomSourceID, engine: a.customEngine, scope: search.ScopeApplications},
		indexedProvider{id: settings.WorkspaceSourceID, engine: a.workspaceEngine, scope: search.ScopeApplications},
		search.UtilityProvider{Settings: a.currentSettings},
		search.SiteSearchProvider{Settings: a.currentSettings},
		search.LauncherCommands{},
		search.PowerCommandsProvider{Settings: a.currentSettings},
		search.SystemProvider{Resolve: apps.ResolveSystemTarget},
		a.winProvider,
		a.everything,
		a.plugins,
	}
	// Warm Windows system target resolution off the first-keystroke path.
	go apps.WarmSystemTargets()

	a.panel = mygo.NewWindow(mygo.WindowOptions{
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		Vibrancy:      mygo.VibrancyMica,
		CornerRadius:  max(int(a.settings.Theme.CornerRadius), 0),
		Width:         a.settings.Width,
		Height:        a.settings.Height,
		DisableResize: true,
		Content:       ui.View(a.view),
	})
	a.panel.OnClose(func(e *mygo.CloseEvent) {
		if a.quitting {
			return
		}
		e.PreventDefault()
		a.hidePanel()
	})
	a.panel.OnBlur(a.hidePanel)
	a.panel.OnShow(func() { slog.Debug("panel_shown") })
	a.panel.OnMove(a.scheduleAnchorCapture)
	a.setUpTray()
	a.plugins.OnCommandsChanged(func() {
		a.invalidateShortcutCache()
		a.publishUpdate(func() {
			a.registerHotkey()
			a.updateResults()
		})
	})
	// Attach the window and command callbacks before background plugins start.
	a.plugins.SetOpenedAtLogin(mygo.App.WasOpenedAtLogin())
	go func() {
		if err := a.pluginRepo.Refresh(); err != nil {
			slog.Warn("plugin scan failed", "err", err)
			return
		}
		a.publishUpdate(func() {
			installed := a.pluginRepo.Installed()
			a.plugins.Configure(installed, a.settings.Plugins)
			slog.Info("plugins_configured", "installed", len(installed), "enabled", len(a.settings.Plugins.EnabledIDs))
		})
	}()
	a.applyTheme()
	mygo.Theme.OnUpdated(func() { a.syncPluginTheme(a.displayTheme()) })
	a.registerHotkey()
	a.applyVolumeSettings()
	a.applyOpenAtLogin()
	a.applyWindowSize()
	a.startUpdateChecks()

	diag.Mark("windows ready")
	a.loadFileCache()
	a.refreshApps()
	a.catalog.Watch(context.Background())
	if !a.settings.HideOnStartup && !mygo.App.WasOpenedAtLogin() {
		a.show()
	}
	if query := os.Getenv("FL_DEBUG_QUERY"); query != "" {
		// After show: opening the panel clears the query, so a query set
		// before it would never be seen.
		time.AfterFunc(2*time.Second, func() {
			a.panel.Update(func() {
				a.query = query
				a.updateResults()
			})
		})
	}
	if os.Getenv("FL_DEBUG_SHOW") == "1" {
		a.show()
	}
	if os.Getenv("FL_DEBUG_OPEN_SETTINGS") == "1" {
		if value := os.Getenv("FL_DEBUG_SETTINGS_PAGE"); value != "" {
			if page, err := strconv.Atoi(value); err == nil {
				a.settingsPage = min(max(page, 0), len(settingPages())-1)
			}
		}
		a.openSettings()
	}
	if os.Getenv("FL_DEBUG_TRAY_MENU") == "1" {
		time.AfterFunc(2*time.Second, func() {
			a.panel.Update(func() {
				if a.tray != nil {
					a.tray.PopUpMenu()
				}
			})
		})
	}
	if value := os.Getenv("FL_DEBUG_VOLUME"); value != "" {
		if percent, err := strconv.Atoi(value); err == nil {
			a.volumePinned = true
			a.volumePct = min(max(percent, 0), 100)
			a.volumeMuted = os.Getenv("FL_DEBUG_VOLUME_MUTED") == "1"
			a.showVolumeOverlay()
		}
	}
	if value := os.Getenv("FL_DEBUG_EXIT_MS"); value != "" {
		if milliseconds, err := strconv.Atoi(value); err == nil && milliseconds > 0 {
			time.AfterFunc(time.Duration(milliseconds)*time.Millisecond, mygo.App.Quit)
		}
	}
	if os.Getenv("FL_DEBUG_MEMORY") == "1" {
		go a.memLoop()
	}
}

func (a *App) loadDatabase() {
	path := filepath.Join(a.dataDir, "data", "launcher.db")
	db, err := store.OpenDB(context.Background(), path)
	if err != nil {
		a.notice = locales.AppCannotOpenDatabase(err)
		return
	}
	a.db = db
	profiles, err := db.LoadProfiles(context.Background())
	if err != nil {
		a.notice = locales.AppCannotReadProfiles(err)
		return
	}
	a.profiles = profiles
	if affinities, err := db.LoadQueryAffinities(context.Background()); err == nil && len(affinities) > 0 {
		a.learning.ReplaceAffinities(affinities)
	}
}

func (a *App) memLoop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		if a.panel == nil || a.panel.IsDestroyed() {
			return
		}
		m := diag.Mem()
		a.panel.Update(func() { a.mem = m })
	}
}

func (a *App) openSettings() {
	if !a.official.loaded {
		a.refreshOfficialCatalog(false)
	}
	// A plugin package copied into the directory while the app ran appears
	// when the settings open, without a restart.
	if a.pluginRepo != nil && a.plugins != nil {
		// Directory enumeration plus a manifest read per plugin; the page
		// shows last known list and refreshes when the scan lands.
		go func() {
			if err := a.pluginRepo.Refresh(); err == nil {
				a.publishUpdate(func() { a.plugins.Configure(a.pluginRepo.Installed(), a.settingsDraft.Plugins) })
			}
		}()
	}
	if a.settingsWin != nil {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}
	a.settingsDraft = cloneSettings(a.settings)
	a.settingsError, a.settingsNotice = "", ""
	a.lastPreview = a.settingsDraft.Theme
	// No system title bar: the window draws its own, so that it matches the
	// theme instead of cutting a pale Windows frame across it. The view keeps
	// the resizing edges and the shadow of a titled window. The default is
	// wider than tall: the pages read as a column of cards, and a window the
	// height of the whole screen wasted the width.
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Hidden:            true,
		Title:             locales.SettingsWindowTitle(),
		Width:             1180,
		Height:            840,
		MinWidth:          820,
		MinHeight:         560,
		Transparent:       true,
		Vibrancy:          mygo.VibrancyMica,
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		DisableMaximize:   true,
		StateKey:          "settings-layout-v3",
		Content:           ui.View(a.settingsView),
	})
	a.clampToWorkArea(a.settingsWin)
	a.settingsWin.OnClose(func(e *mygo.CloseEvent) {
		if a.quitting {
			return
		}
		e.PreventDefault()
		// Everything applies as it is set; closing keeps what is valid.
		a.shortcutEdit = shortcutEditor{}
		a.flushSettingsDraft()
		a.flushPluginSettings()
		a.closeEmbeddedSettingsView()
		a.settingsWin.Hide()
	})
	a.settingsWin.OnBlur(func() {
		if a.shortcutEdit.ID != "" {
			a.shortcutEdit = shortcutEditor{}
			a.settingsWin.Invalidate()
		}
	})
	if icon := windowIconPNG(); icon != nil {
		if err := a.settingsWin.SetIcon(icon); err != nil {
			log.Printf("settings icon: %v", err)
		}
	}
	a.applyWindowBackdrop(a.settingsWin, a.displayTheme())
	a.settingsWin.Show()
}

// clampToWorkArea pulls a window back inside the work area of the display it
// sits on. The bounds a StateKey restores can name a size or a place of
// another monitor setup, which would open the window off the screen.
func (a *App) clampToWorkArea(win *mygo.Window) {
	b := win.Bounds()
	area := a.workArea
	for _, display := range mygo.Screen.Displays() {
		w := display.WorkArea
		cx, cy := b.X+b.Width/2, b.Y+b.Height/2
		if cx >= w.X && cx < w.X+w.Width && cy >= w.Y && cy < w.Y+w.Height {
			area = layout.WorkArea{X: w.X, Y: w.Y, Width: w.Width, Height: w.Height}
			break
		}
	}
	width := min(b.Width, area.Width)
	height := min(b.Height, area.Height)
	x := min(max(b.X, area.X), area.X+area.Width-width)
	y := min(max(b.Y, area.Y), area.Y+area.Height-height)
	if x != b.X || y != b.Y || width != b.Width || height != b.Height {
		win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: width, Height: height})
	}
}

func (a *App) close() {
	a.writes.wait()
	a.closeAllPluginViews()
	a.flushPluginSettings()
	if a.catalogTimer != nil {
		a.catalogTimer.Stop()
	}
	if a.anchorTimer != nil {
		a.anchorTimer.Stop()
	}
	if a.settingsSaveTimer != nil {
		a.settingsSaveTimer.Stop()
	}
	if a.diagnosticTimer != nil {
		a.diagnosticTimer.Stop()
	}
	if a.transientStatusTimer != nil {
		a.transientStatusTimer.Stop()
	}
	if a.icons != nil {
		a.icons.close()
	}
	if a.fileIndexCancel != nil {
		a.fileIndexCancel()
	}
	if a.backgroundImage.cancel != nil {
		a.backgroundImage.cancel()
	}
	if a.globalShortcuts.Unregister != nil {
		_ = a.globalShortcuts.Apply(map[string]string{}, false)
	}
	if a.updateCancel != nil {
		a.updateCancel()
	}
	if a.queryCancel != nil {
		a.queryCancel()
	}
	if a.fileIndex != nil {
		a.fileIndex.Close()
	}
	if a.db != nil {
		a.db.Close()
	}
	if a.catalog != nil {
		a.catalog.Close()
	}
	if a.plugins != nil {
		a.plugins.Dispose()
	}
}

func (a *App) isConfirming(key string) bool {
	if a.confirmKey != key {
		return false
	}
	if time.Since(a.confirmAt) > 5*time.Second {
		a.confirmKey = ""
		return false
	}
	return true
}

func (a *App) armOrConfirm(key string) bool {
	if a.isConfirming(key) {
		a.confirmKey = ""
		return true
	}
	a.confirmKey = key
	a.confirmAt = time.Now()
	return false
}
