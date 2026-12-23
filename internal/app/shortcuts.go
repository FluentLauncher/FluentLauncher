package app

import (
	"fmt"
	"strconv"
	"strings"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/core/shortcuts"
	"fluentlauncher/internal/plugin/protocol"
	"fluentlauncher/locales"
	"github.com/egoist/mygo/ui"
)

type shortcutCommand struct {
	shortcuts.Command
	Title, Group, Description string
	PluginCommand             protocol.Command
	PluginEnabled             bool
}

type shortcutEditor struct {
	ID              string
	Keys            []string
	Recorded, Error string
	Focus           ui.Handle
}

func shortcutTitle(id string) string {
	switch id {
	case shortcuts.Toggle:
		return locales.ShortcutsToggle()
	case "search.previous", "actions.previous":
		return locales.ShortcutsPrevious()
	case "search.next", "actions.next":
		return locales.ShortcutsNext()
	case "search.execute", "actions.execute":
		return locales.ShortcutsExecute()
	case "search.dismiss":
		return locales.ShortcutsDismissSearch()
	case "search.actions":
		return locales.ShortcutsOpenActions()
	case "actions.dismiss":
		return locales.ShortcutsBack()
	case "prompt.confirm":
		return locales.CommonConfirm()
	case "prompt.cancel":
		return locales.CommonCancel()
	case "preview.left":
		return locales.ShortcutsLeft()
	case "preview.right":
		return locales.ShortcutsRight()
	case "preview.up":
		return locales.ShortcutsUp()
	case "preview.down":
		return locales.ShortcutsDown()
	}
	if strings.HasPrefix(id, "actions.slot.") {
		n, _ := strconv.Atoi(strings.TrimPrefix(id, "actions.slot."))
		return fmt.Sprintf(locales.ShortcutsSlot(), n)
	}
	return id
}

func shortcutScope(scope shortcuts.Scope) string {
	switch scope {
	case shortcuts.Global:
		return locales.ShortcutsGlobal()
	case shortcuts.Search:
		return locales.ShortcutsSearch()
	case shortcuts.Actions:
		return locales.ShortcutsActions()
	case shortcuts.Prompt:
		return locales.ShortcutsPrompt()
	default:
		return locales.ShortcutsPreview()
	}
}

func (a *App) shortcutCommands(value settings.LauncherSettings) []shortcutCommand {
	var commands []shortcutCommand
	for _, command := range shortcuts.Builtins() {
		commands = append(commands, shortcutCommand{Command: command, Title: shortcutTitle(command.ID), Group: shortcutScope(command.Scope)})
	}
	if a.plugins != nil {
		for _, status := range a.plugins.Statuses() {
			manifest := status.Registration.Manifest
			for _, command := range manifest.Commands {
				commands = append(commands, shortcutCommand{
					Command: shortcuts.Command{ID: "plugin:" + manifest.ID + ":" + command.ID, Scope: command.Scope, Defaults: command.DefaultShortcuts, PluginID: manifest.ID,
						Available: containsFold(value.Plugins.EnabledIDs, manifest.ID) && !status.Paused && !status.Replacing},
					Title: command.Title, Group: manifest.Name, Description: command.Description, PluginCommand: command, PluginEnabled: status.Enabled,
				})
			}
		}
	}
	return commands
}

func pluginCommandEntry(command shortcutCommand) model.Entry {
	return model.Entry{ID: command.ID, Title: command.Title, Subtitle: command.Group, Kind: model.Command,
		SourceID: "commands", PluginID: command.PluginID, PluginResult: command.PluginCommand.ID,
		LaunchTarget: command.PluginCommand.Query}
}

func commandDefinitions(commands []shortcutCommand) []shortcuts.Command {
	definitions := make([]shortcuts.Command, 0, len(commands))
	for _, command := range commands {
		definitions = append(definitions, command.Command)
	}
	return definitions
}

type uiChord struct {
	mods ui.Modifiers
	key  ui.Key
}

type compiledShortcut struct {
	binding     shortcuts.Binding
	chords      []uiChord
	primaryHint string
	fullHint    string
}

type shortcutCache struct {
	valid        bool
	fingerprint  uint64
	pluginEpoch  uint64
	byID         map[string]compiledShortcut
	pluginSearch []shortcutCommand
	catalog      *search.CommandCatalog
}

func shortcutSettingsFingerprint(value settings.LauncherSettings) uint64 {
	// Order-independent XOR/add fingerprint over the small shortcut override map
	// plus enabled plugin IDs so direct test edits invalidate the cache without allocations.
	const offset64 = 14695981039346656037
	const prime64 = 1099511628211
	hashStr := func(h uint64, s string) uint64 {
		for i := 0; i < len(s); i++ {
			h ^= uint64(s[i])
			h *= prime64
		}
		return h
	}
	var acc uint64
	for id, b := range value.Shortcuts {
		h := hashStr(offset64, id)
		if b.Enabled {
			h ^= 1
		}
		h *= prime64
		for _, k := range b.Keys {
			h = hashStr(h, k)
			h ^= 0xff
			h *= prime64
		}
		acc += h
	}
	var enabledAcc uint64
	for _, id := range value.Plugins.EnabledIDs {
		enabledAcc += hashStr(offset64, id)
	}
	return acc ^ (enabledAcc * prime64) ^ uint64(len(value.Shortcuts)<<32) ^ uint64(len(value.Plugins.EnabledIDs)<<16)
}

func (a *App) invalidateShortcutCache() {
	// A plugin worker can invalidate this cache. Only the UI reads or writes the snapshot.
	a.pluginCmdEpoch.Add(1)
}

func (a *App) ensureShortcutCache() *shortcutCache {
	fp := shortcutSettingsFingerprint(a.settings)
	epoch := a.pluginCmdEpoch.Load()
	if a.shortcutsCache.valid && a.shortcutsCache.fingerprint == fp && a.shortcutsCache.pluginEpoch == epoch {
		return &a.shortcutsCache
	}
	commands := a.shortcutCommands(a.settings)
	conflicted := map[string]bool{}
	for _, conflict := range shortcuts.Conflicts(commandDefinitions(commands), a.settings.Shortcuts) {
		conflicted[conflict.Second] = true
	}
	byID := make(map[string]compiledShortcut, len(commands))
	var pluginSearch []shortcutCommand
	var entries []model.Entry
	for _, cmd := range commands {
		binding := shortcuts.Effective(cmd.Command, a.settings.Shortcuts)
		if !cmd.Available || (cmd.PluginID != "" && conflicted[cmd.ID]) {
			binding.Enabled = false
		}
		var chords []uiChord
		if binding.Enabled {
			chords = make([]uiChord, 0, len(binding.Keys))
			for _, value := range binding.Keys {
				chord, err := shortcuts.Parse(value)
				if err != nil {
					continue
				}
				m, k := shortcutUI(chord)
				chords = append(chords, uiChord{mods: m, key: k})
			}
		}
		var primaryHint, fullHint string
		if binding.Enabled && len(binding.Keys) > 0 {
			primaryHint = binding.Keys[0]
			fullHint = strings.Join(binding.Keys, " / ")
		}
		byID[cmd.ID] = compiledShortcut{
			binding:     binding,
			chords:      chords,
			primaryHint: primaryHint,
			fullHint:    fullHint,
		}
		if cmd.PluginEnabled && cmd.Available {
			entries = append(entries, pluginCommandEntry(cmd))
		}
		if cmd.PluginID != "" && cmd.Scope == shortcuts.Search && cmd.Available && binding.Enabled {
			pluginSearch = append(pluginSearch, cmd)
		}
	}
	a.shortcutsCache = shortcutCache{
		valid:        true,
		fingerprint:  fp,
		pluginEpoch:  epoch,
		byID:         byID,
		pluginSearch: pluginSearch,
		catalog:      search.NewCommandCatalog(entries, a.settings),
	}
	return &a.shortcutsCache
}

func (a *App) commandBinding(id string) shortcuts.Binding {
	return a.ensureShortcutCache().byID[id].binding
}

func (a *App) primaryShortcutHint(id string) string {
	return a.ensureShortcutCache().byID[id].primaryHint
}

func (a *App) shortcutHint(id string) string {
	return a.ensureShortcutCache().byID[id].fullHint
}

var shortcutSpecialKeys = map[string]ui.Key{
	"Enter": ui.KeyEnter, "Escape": ui.KeyEscape, "Space": ui.KeySpace, "Backspace": ui.KeyBackspace, "Delete": ui.KeyDelete, "Insert": ui.KeyInsert,
	"Home": ui.KeyHome, "End": ui.KeyEnd, "PageUp": ui.KeyPageUp, "PageDown": ui.KeyPageDown, "Left": ui.KeyLeft, "Right": ui.KeyRight, "Up": ui.KeyUp, "Down": ui.KeyDown, "Menu": ui.KeyContextMenu,
	"Minus": ui.KeyMinus, "Equal": ui.KeyEqual, "Comma": ui.KeyComma, "Period": ui.KeyPeriod, "Slash": ui.KeySlash, "Semicolon": ui.KeySemicolon, "Quote": ui.KeyQuote, "BracketLeft": ui.KeyBracketLeft, "BracketRight": ui.KeyBracketRight, "Backslash": ui.KeyBackslash, "Backquote": ui.KeyBackquote,
}

func shortcutUI(chord shortcuts.Chord) (ui.Modifiers, ui.Key) {
	var mods ui.Modifiers
	if chord.Ctrl {
		mods |= ui.Ctrl
	}
	if chord.Alt {
		mods |= ui.Alt
	}
	if chord.Shift {
		mods |= ui.Shift
	}
	if chord.Win {
		mods |= ui.Super
	}
	key := shortcutSpecialKeys[chord.Key]
	if len(chord.Key) == 1 {
		ch := chord.Key[0]
		if ch >= 'A' && ch <= 'Z' {
			key = ui.KeyA + ui.Key(ch-'A')
		}
		if ch >= '0' && ch <= '9' {
			key = ui.Key0 + ui.Key(ch-'0')
		}
	} else if strings.HasPrefix(chord.Key, "F") {
		n, _ := strconv.Atoi(chord.Key[1:])
		if n >= 1 && n <= 12 {
			key = ui.KeyF1 + ui.Key(n-1)
		}
	}
	return mods, key
}

func chordFromUI(mods ui.Modifiers, key ui.Key) (string, bool) {
	for _, name := range shortcuts.KeyNames() {
		_, candidate := shortcutUI(shortcuts.Chord{Key: name})
		if candidate == key {
			return (shortcuts.Chord{Ctrl: mods&ui.Ctrl != 0, Alt: mods&ui.Alt != 0, Shift: mods&ui.Shift != 0, Win: mods&ui.Super != 0, Key: name}).String(), true
		}
	}
	return "", false
}

func (a *App) matchesShortcut(id string, mods ui.Modifiers, key ui.Key) bool {
	if a.shortcutEdit.ID != "" {
		return false
	}
	compiled := a.ensureShortcutCache().byID[id]
	if !compiled.binding.Enabled {
		return false
	}
	for _, ch := range compiled.chords {
		if ch.mods == mods && ch.key == key {
			return true
		}
	}
	return false
}

func (a *App) shortcut(c *ui.Context, id string) bool {
	if a.shortcutEdit.ID != "" {
		return false
	}
	compiled := a.ensureShortcutCache().byID[id]
	if !compiled.binding.Enabled {
		return false
	}
	for _, ch := range compiled.chords {
		if c.Shortcut(ch.mods, ch.key) {
			return true
		}
	}
	return false
}

func (a *App) elementShortcut(c *ui.Context, element ui.Element, id string) bool {
	if a.shortcutEdit.ID != "" {
		return false
	}
	compiled := a.ensureShortcutCache().byID[id]
	if !compiled.binding.Enabled {
		return false
	}
	for _, ch := range compiled.chords {
		if element.Shortcut(ch.mods, ch.key) {
			return true
		}
	}
	return false
}

// Search input uses this before its editor consumes Enter, arrows or Menu.
func (a *App) searchTextKey(k ui.TextKey) bool {
	if a.composing {
		return false
	}
	for _, id := range []string{"search.dismiss", "search.execute", "search.next", "search.previous", "search.actions"} {
		if a.matchesShortcut(id, k.Mods, k.Key) {
			a.runSearchCommand(id)
			return true
		}
	}
	for _, command := range a.ensureShortcutCache().pluginSearch {
		if a.matchesShortcut(command.ID, k.Mods, k.Key) {
			a.runPluginCommand(command)
			return true
		}
	}
	return false
}

func (a *App) runSearchCommand(id string) {
	switch id {
	case "search.dismiss":
		if a.query != "" {
			a.query = ""
			a.notice = ""
			a.updateResults()
		} else {
			a.hidePanel()
		}
	case "search.execute":
		a.executeSelected(model.Open)
	case "search.next":
		a.choose(1)
	case "search.previous":
		a.choose(-1)
	case "search.actions":
		a.openActions()
	}
}
