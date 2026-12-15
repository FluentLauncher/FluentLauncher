package app

import (
	"log/slog"
	"strings"

	"github.com/egoist/mygo"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/winapi/power"
	"fluentlauncher/locales"
)

// runSystemCommandFn is swapped in unit tests so dangerous commands never affect
// the developer or CI machine.
var runSystemCommandFn = executeSystemCommandOS

func (a *App) executeSystemCommand(entry model.Entry) {
	if search.IsDangerousSystemCommand(entry.ID) && a.currentSettings().ConfirmDangerousCommands {
		key := "sys.cmd:" + entry.ID
		if !a.armOrConfirm(key) {
			a.notice = locales.SysCmdConfirmPrompt(entry.Title)
			return
		}
	}
	a.notice = ""
	a.finishPanel()

	if entry.ID == search.SysToggleMuteID {
		a.toggleVolumeMute()
		return
	}

	id, title := entry.ID, entry.Title
	go func() {
		err := runSystemCommandFn(id)
		if err != nil {
			slog.Warn("system_command_failed", "id", id, "err", err)
			msg := locales.SysCmdFailed(title, err.Error())
			_ = mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: msg}).Show()
			if a.panel != nil {
				a.panel.Update(func() { a.notice = msg })
			}
			return
		}
		if shouldNotifySystemCommandDone(id) {
			_ = mygo.NewNotification(mygo.NotificationOptions{
				Title: title,
				Body:  locales.SysCmdDone(title),
			}).Show()
		}
	}()
}

func shouldNotifySystemCommandDone(id string) bool {
	switch id {
	case search.SysEmptyRecycleBinID, search.SysFlushDNSID, search.SysToggleThemeID:
		return true
	default:
		return false
	}
}

func executeSystemCommandOS(id string) error {
	switch id {
	case search.PowerLockID:
		return power.Lock()
	case search.PowerSleepID:
		return power.Sleep()
	case search.PowerHibernateID:
		return power.Hibernate()
	case search.PowerRestartID:
		return power.Restart()
	case search.PowerShutdownID:
		return power.Shutdown()
	case search.PowerSignOutID:
		return power.SignOut()
	case search.PowerScreenOffID:
		return power.TurnOffDisplay()
	case search.SysEmptyRecycleBinID:
		return power.EmptyRecycleBin()
	case search.SysOpenRecycleBinID:
		return power.OpenRecycleBin()
	case search.SysToggleThemeID:
		_, err := power.ToggleWindowsTheme()
		return err
	case search.SysFlushDNSID:
		return power.FlushDNS()
	default:
		return nil
	}
}

func (a *App) clearSystemCommandConfirmIfMoved(nextID string) {
	if strings.HasPrefix(a.confirmKey, "sys.cmd:") && a.confirmKey != "sys.cmd:"+nextID {
		a.confirmKey = ""
		a.notice = ""
	}
}
