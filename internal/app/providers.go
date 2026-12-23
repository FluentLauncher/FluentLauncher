package app

import (
	"context"
	"log"
	"log/slog"
	"sync"
	"time"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/winapi/windowlist"
	"fluentlauncher/locales"
)

func customEntries(value settings.LauncherSettings) []model.Entry {
	items := make([]model.Entry, 0, len(value.CustomItems))
	for _, item := range value.CustomItems {
		if item.Enabled {
			items = append(items, item.ToEntry())
		}
	}
	return items
}

func (a *App) replaceCustom(items []model.Entry) {
	profiles := a.profileMap()
	workspaces := make([]model.Entry, 0, len(a.settings.Workspaces))
	for _, workspace := range a.settings.Workspaces {
		if workspace.Enabled {
			workspaces = append(workspaces, workspace.ToEntry(len(workspace.ItemIDs)))
		}
	}
	a.customEngine.ReplaceEntries(items, profiles)
	a.workspaceEngine.ReplaceEntries(workspaces, profiles)
}

func (a *App) loadFileCache() {
	if a.db == nil {
		return
	}
	// Up to MaxEntries rows from SQLite plus a full engine rebuild: all of
	// it stays off the path to the first frame.
	fileOptions := a.settings.Files
	ctx := a.restartFileIndexContext()
	go func() {
		cached, err := a.fileIndex.LoadCached(ctx, fileOptions)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if a.panel != nil {
				a.panel.Update(func() { a.notice = locales.AppCannotReadFileIndex(err) })
			}
			return
		}
		a.fileEngine.ReplaceEntries(cached, a.profileMap())
		if a.panel != nil {
			a.panel.Update(func() { a.updateResults() })
		}
		if err := a.fileIndex.Configure(ctx, fileOptions); err != nil && ctx.Err() == nil {
			log.Printf("file index: %v", err)
		}
	}()
}

func (a *App) refreshApps() {
	// Runs on the catalog watcher's debounce timer. The guard and the flag
	// are atomic because the timer goroutine and the UI thread both touch
	// them; the index rebuild happens off the UI thread like the file one.
	if !a.loading.CompareAndSwap(false, true) {
		return
	}
	start := time.Now()
	go func() {
		entries, err := a.catalog.Discover(context.Background())
		ms := time.Since(start).Milliseconds()
		if err == nil {
			a.appEngine.ReplaceEntries(entries, a.profileMap())
			a.rememberEverything(entries)
		}
		if a.panel == nil || a.panel.IsDestroyed() {
			return
		}
		a.panel.Update(func() {
			a.loading.Store(false)
			a.lastDiscovery = time.Now()
			if err != nil {
				a.notice = locales.AppDiscoveryFailed(err)
				return
			}
			a.status = locales.AppDiscoveredApps(len(entries))
			slog.Info("applications_discovered", "count", len(entries), "duration_ms", ms)
			a.updateResults()
		})
	}()
}

func (a *App) catalogChanged() {
	// Watcher goroutines call this; the timer lives on the UI thread.
	if a.panel == nil {
		return
	}
	a.panel.Update(func() {
		if a.catalogTimer != nil {
			a.catalogTimer.Stop()
		}
		a.catalogTimer = time.AfterFunc(2*time.Second, a.refreshApps)
	})
}

func (a *App) refreshIfStale() {
	if time.Since(a.lastDiscovery) > time.Hour {
		a.refreshApps()
	}
}

// indexedProvider adapts one in-memory engine to the provider protocol.
type indexedProvider struct {
	id     string
	engine *search.Engine
	scope  search.Scope
	bonus  int
}

func (p indexedProvider) ID() string { return p.id }

func (p indexedProvider) Supports(q search.Query) bool {
	return q.Scope == p.scope || q.Scope == search.ScopeAll
}

func (p indexedProvider) Search(ctx context.Context, q search.Query, limit int) ([]model.Result, error) {
	results := p.engine.Search(ctx, q.Text, limit)
	if p.scope == search.ScopeApplications && p.bonus != 0 {
		for i := range results {
			results[i].Score += p.bonus
		}
	}
	return results, nil
}

const windowSnapshotTTL = 2 * time.Second

type windowProvider struct {
	mu      sync.Mutex
	engine  *search.Engine
	builtAt time.Time
}

func (p *windowProvider) ID() string { return "windows" }

func (p *windowProvider) Supports(q search.Query) bool { return q.Scope == search.ScopeWindows }

func (p *windowProvider) invalidate() {
	p.mu.Lock()
	p.engine = nil
	p.builtAt = time.Time{}
	p.mu.Unlock()
}

func (p *windowProvider) Search(ctx context.Context, q search.Query, limit int) ([]model.Result, error) {
	p.mu.Lock()
	engine := p.engine
	fresh := engine != nil && time.Since(p.builtAt) < windowSnapshotTTL
	p.mu.Unlock()

	if !fresh {
		entries, err := windowlist.List(ctx)
		if err != nil {
			return nil, err
		}
		built := search.NewEngine()
		built.ReplaceEntries(entries, nil)
		p.mu.Lock()
		p.engine = built
		p.builtAt = time.Now()
		p.mu.Unlock()
		engine = built
	}
	results := engine.Search(ctx, q.Text, limit)
	for i := range results {
		results[i].Score++
	}
	return results, nil
}
