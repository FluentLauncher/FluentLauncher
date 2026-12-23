package app

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/diag"
	"fluentlauncher/internal/winapi/apps"
	"fluentlauncher/locales"
)

func (a *App) updateResults() {
	if a.query != a.resultsQuery {
		a.clearSystemCommandConfirmIfMoved("")
	}
	// Keep the old rows painted while waiting for the first batch, but
	// invalidate their input handlers and late callbacks immediately.
	a.resultsReady = false
	a.pendingOpen = false
	if a.queryCancel != nil {
		a.queryCancel()
		a.queryCancel = nil
	}
	generation := a.queryGeneration.Add(1)
	if a.panel == nil || !a.panel.IsVisible() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.queryCancel = cancel
	started := time.Now()
	query := a.query
	// The query goroutine must not read fields the UI thread replaces on
	// save; take everything it needs now.
	snap := a.currentSettings()
	providers := a.providers

	if strings.TrimSpace(query) == "" {
		go func() {
			results := search.RecentEntries(snap.ShowRecentEntries, a.profileSlice(), a.findEntry, snap.MaxResults)
			if ctx.Err() == nil {
				a.queryUpdates.publish(queryDelivery{generation, search.Update{Results: results}, query, started, time.Now()}, a.panel.Update, a.deliverQuery)
			}
		}()
		return
	}
	q := search.RouteTools(search.ParseQuery(query), snap)
	if q.Scope == search.ScopeAll && a.plugins != nil && a.plugins.HasKeywordPrefix(q.Text) {
		if _, _, matchedSite := settings.MatchSite(snap.WebSites, q.Text); !matchedSite {
			q.Scope = search.ScopePlugins
		}
	}
	if q.Scope == search.ScopeAll || q.Scope == search.ScopePlugins {
		providers = append(slices.Clone(providers), a.ensureShortcutCache().catalog)
	}
	providers = a.measuredProviders(providers, q, generation)
	go func() {
		publications := 0
		search.Collect(ctx, search.Run(ctx, providers, q, snap.MaxResults), snap.MaxResults, 16*time.Millisecond, func(update search.Update) {
			publications++
			if publications == 1 && a.diagnostics != nil {
				a.diagnostics.Measure("first_computed", time.Since(started), "query_id", generation, "results", len(update.Results))
			}
			a.queryUpdates.publish(queryDelivery{generation, update, query, started, time.Now()}, a.panel.Update, a.deliverQuery)
		})
		if a.diagnostics != nil {
			a.diagnostics.Measure("query_complete", time.Since(started), "query_id", generation, "status", diag.ErrorKind(ctx.Err()), "publications", publications)
		}
	}()
}

func (a *App) setResults(results []model.Result) {
	previousIndex := a.chosen
	previous, _ := a.selected()
	a.results = results
	a.chosen = 0
	if a.preferredResultID != "" {
		for i, result := range results {
			if result.Entry.ID == a.preferredResultID {
				a.chosen = i
				break
			}
		}
	}
	selected, ok := a.selected()
	a.clearSystemCommandConfirmIfMoved(selected.ID)
	if (a.actionsOpen || a.pendingOpen) && (!ok || !search.EntriesEqual(previous, selected)) {
		a.pendingOpen = false
		a.hideActions()
	}
	if !ok || selected.ID != a.preferredResultID {
		a.preferredResultID = ""
	}
	if ok && (a.chosen != previousIndex || selected.ID != previous.ID) {
		a.list.ScrollIntoView(a.chosen)
	}
}

// statusParts composes the footer's middle section from the batches of the
// last query: the result count, provider errors and source warnings. It
// never reads its own previous output; the one-shot hints (app discovery,
// plugin actions) live in a.status and the footer prepends them.
func (a *App) statusParts(batches []search.Batch) []string {
	parts := []string{locales.StatusShowingResults(len(a.results))}
	for _, batch := range batches {
		if batch.Error != "" {
			parts = append(parts, batch.SourceID+": "+batch.Error)
		}
	}
	if a.catalog != nil {
		if warning := a.catalog.Warning(); warning != "" {
			parts = append(parts, warning)
		}
	}
	if a.fileIndex != nil {
		if warning := a.fileIndex.Warning(); warning != "" {
			parts = append(parts, warning)
		}
	}
	return parts
}

func (a *App) choose(offset int) {
	if len(a.results) == 0 {
		return
	}
	a.selectResult(min(max(a.chosen+offset, 0), len(a.results)-1))
	a.list.ScrollIntoView(a.chosen)
}

func (a *App) selectResult(index int) {
	a.chosen = index
	a.preferredResultID = a.results[index].Entry.ID
	a.clearSystemCommandConfirmIfMoved(a.preferredResultID)
}

func (a *App) selected() (model.Entry, bool) {
	if a.chosen < 0 || a.chosen >= len(a.results) {
		return model.Entry{}, false
	}
	return a.results[a.chosen].Entry, true
}

func (a *App) canActOnResults() bool { return a.resultsReady && !a.composing }

func (a *App) executeSelected(action model.EntryAction) {
	if !a.canActOnResults() {
		return
	}
	entry, ok := a.selected()
	if !ok {
		return
	}
	if action == model.Open && entry.Kind == model.Command && entry.PluginID != "" {
		a.executeCatalogCommand(entry)
		return
	}
	if action == model.Open && strings.HasPrefix(entry.ID, "tool-query:") {
		a.query = entry.LaunchTarget
		a.updateResults()
		a.input.Focus()
		return
	}
	if action == model.Open && entry.ID == search.SettingsID {
		a.openSettings()
		return
	}
	if action == model.Open && search.IsSystemCommand(entry.ID) {
		a.executeSystemCommand(entry)
		return
	}
	if action == model.Open && entry.Kind == model.Workspace {
		a.runWorkspace(entry.LaunchTarget)
		return
	}
	if action == model.CopyPath {
		if entry.LaunchTarget == "" {
			a.notice = locales.AppNoPathToCopy()
			return
		}
		mygo.Clipboard.WriteText(entry.LaunchTarget)
		a.finishPanel()
		return
	}
	if action == model.CopyText || (action == model.Open && entry.Kind == model.Calculation) {
		text := entry.CopyText
		if text == "" {
			text = entry.LaunchTarget
		}
		mygo.Clipboard.WriteText(text)
		a.finishPanel()
		return
	}
	if entry.Kind == model.Plugin {
		if len(entry.Actions) == 0 {
			a.notice = locales.AppNoPluginAction()
			return
		}
		a.executePluginAction(entry, entry.Actions[0])
		return
	}
	// The shell call waits for the launch to finish and, for runas, for the
	// UAC prompt; the UI thread only hears the outcome.
	originQuery := a.query
	a.finishPanel()
	go func() {
		outcome := apps.Launch(context.Background(), entry, action)
		if a.panel == nil {
			return
		}
		a.panel.Update(func() {
			if outcome.Succeeded {
				if (action == model.Open || action == model.RunAsAdministrator) && learnableKind(entry.Kind) {
					a.recordUseForQuery(entry.ID, originQuery)
				}
				return
			}
			if outcome.Canceled {
				a.notice = locales.AppCanceled()
				return
			}
			a.notice = locales.AppCannotOpenEntry(entry.Title, outcome.Error)
			if entry.Kind == model.Setting {
				slog.Warn("system_target_open_failed", "id", entry.ID, "error", outcome.Error)
				_ = mygo.NewNotification(mygo.NotificationOptions{Title: entry.Title, Body: a.notice}).Show()
			}
			a.updateResults()
		})
	}()
}

// learnableKind mirrors search.learns: only real launch targets take part in
// the use-count learning, so window and system entries cannot fill the
// profile table with keys that never repeat.
func learnableKind(kind model.Kind) bool {
	switch kind {
	case model.Application, model.File, model.Directory:
		return true
	}
	return false
}
