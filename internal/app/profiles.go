package app

import (
	"context"
	"time"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
)

// hiddenCount counts hidden profiles under the profiles lock, without
// copying the map the way profileMap would.
func (a *App) hiddenCount() int {
	a.profilesMu.Lock()
	defer a.profilesMu.Unlock()
	n := 0
	for _, profile := range a.profiles {
		if profile.Hidden {
			n++
		}
	}
	return n
}

func (a *App) profileMap() map[string]model.Profile {
	a.profilesMu.Lock()
	defer a.profilesMu.Unlock()
	out := make(map[string]model.Profile, len(a.profiles))
	for key, profile := range a.profiles {
		out[key] = profile
	}
	return out
}

func (a *App) profileSlice() []model.Profile {
	a.profilesMu.Lock()
	defer a.profilesMu.Unlock()
	out := make([]model.Profile, 0, len(a.profiles))
	for _, profile := range a.profiles {
		out = append(out, profile)
	}
	return out
}

// recordUse updates the personal profile and the search snapshots.
func (a *App) recordUse(id string) {
	a.recordUseForQuery(id, "")
}

// recordUseForQuery updates both the entry's global usage profile and the
// (Query -> Entry) learning affinity when the launch originated from a query.
func (a *App) recordUseForQuery(id, rawQuery string) {
	if a.importing && a.deferUntilSaved(func() { a.recordUseForQuery(id, rawQuery) }) {
		return
	}
	a.profilesMu.Lock()
	profile := a.profiles[id]
	profile.EntryID = id
	profile.UseCount++
	now := time.Now()
	profile.LastUsedAt = &now
	a.profiles[id] = profile
	a.profilesMu.Unlock()
	a.updateProfile(profile)
	query := ""
	if a.settings.LearnSearchQueries {
		query = search.NormalizeAffinityQuery(rawQuery)
	}
	if query != "" {
		a.learning.RecordAffinity(model.QueryAffinity{Query: rawQuery, EntryID: id, LastUsedAt: &now})
	}
	if db := a.db; db != nil {
		a.queueWrite("", func() error { return db.SaveUsage(context.Background(), profile, query) })
	}
}

func (a *App) updateProfile(profile model.Profile) {
	a.appEngine.UpdateProfile(profile)
	a.fileEngine.UpdateProfile(profile)
	a.customEngine.UpdateProfile(profile)
	a.workspaceEngine.UpdateProfile(profile)
}

func (a *App) changeProfile(id string, update func(model.Profile) model.Profile) {
	if a.importing && a.deferUntilSaved(func() { a.changeProfile(id, update) }) {
		return
	}
	a.profilesMu.Lock()
	profile := update(a.profiles[id])
	profile.EntryID = id
	a.profiles[id] = profile
	a.profilesMu.Unlock()
	if db := a.db; db != nil {
		a.queueWrite("profile:"+id, func() error { return db.SaveProfile(context.Background(), profile) })
	}
	a.updateProfile(profile)
	a.updateResults()
}

func (a *App) profile(id string) model.Profile {
	a.profilesMu.Lock()
	defer a.profilesMu.Unlock()
	if profile, ok := a.profiles[id]; ok {
		return profile
	}
	return model.Profile{EntryID: id}
}

func (a *App) findEntry(id string) (model.Entry, bool) {
	for _, engine := range []*search.Engine{a.appEngine, a.customEngine, a.workspaceEngine, a.fileEngine} {
		if entry, ok := engine.Find(id); ok {
			return entry, true
		}
	}
	return model.Entry{}, false
}
