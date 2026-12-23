package app

import (
	"log"
	"time"

	"github.com/egoist/mygo"

	"fluentlauncher/locales"
)

func (a *App) setUpTray() {
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: trayIconPNG(), ToolTip: "FluentLauncher"})
	if err != nil {
		log.Printf("tray: %v", err)
		return
	}
	a.tray = tray
	a.tray.SetMenu(a.trayMenu())
	// A double click on the icon shows the panel, as the notification area
	// of a launcher does; a right click opens the menu.
	a.tray.OnClick(a.trayClicked)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.stopVolume()
		tray.Destroy()
	})
}

// trayMenu builds the notification area menu. The menu follows the app's
// light or dark appearance, which the theme tells the system (mygo forces
// its preferred app mode when the theme source changes). Checkable items are
// plain rows whose label states the value: a check box would reserve a mark
// column that leaves an empty gutter beside every item.
func (a *App) trayMenu() *mygo.Menu {
	loginLabel := locales.TrayRunAtLoginOff()
	if a.settings.RunAtLogin {
		loginLabel = locales.TrayRunAtLoginOn()
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: locales.TrayShowSearch(), Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
		{Label: locales.TraySettings(), Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings() }},
		{Label: locales.UpdateCheck(), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.settingsPage = len(settingPages()) - 1
			a.openSettings()
			a.checkForUpdates()
		}},
		mygo.Separator(),
		{Label: loginLabel, Click: func(*mygo.MenuItem, *mygo.Window) {
			a.toggleRunAtLogin()
		}},
		mygo.Separator(),
		{Label: locales.TrayQuit(), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
}

// trayClicked shows the panel on a double click of the notification area
// icon. A single click does nothing: it gives the double click a first click
// to pair with, and the menu keeps the right button.
func (a *App) trayClicked() {
	if isDoubleClick(&a.trayClickAt, time.Now()) {
		a.show()
	}
}

// trayDoubleClick is how long after a first click on the notification area
// icon a second click opens the panel.
const trayDoubleClick = 500 * time.Millisecond

// isDoubleClick reports whether now follows the click at *last closely
// enough to be a double click, keeping *last for the next click.
func isDoubleClick(last *time.Time, now time.Time) bool {
	if !last.IsZero() && now.Sub(*last) <= trayDoubleClick {
		*last = time.Time{}
		return true
	}
	*last = now
	return false
}

func (a *App) persistCurrentSettings() {
	value := cloneSettings(a.settings)
	a.publishSettings()
	a.queueWrite("settings", func() error { return a.config.Save(value) })
}

func (a *App) toggleRunAtLogin() {
	if a.deferUntilSaved(a.toggleRunAtLogin) {
		return
	}
	a.settings.RunAtLogin = !a.settings.RunAtLogin
	a.settingsDraft.RunAtLogin = a.settings.RunAtLogin
	a.persistCurrentSettings()
	a.applyOpenAtLogin()
	if a.tray != nil {
		a.tray.SetMenu(a.trayMenu())
	}
}

func (a *App) applyOpenAtLogin() {
	if err := mygo.App.SetOpenAtLogin(a.settings.RunAtLogin); err != nil {
		log.Printf("open at login: %v", err)
	}
}
