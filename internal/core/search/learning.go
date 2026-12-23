package search

import (
	"fluentlauncher/internal/core/model"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// NormalizeAffinityQuery cleans a raw search query (removing scope prefixes like
// "app " or "file ") into a canonical key for (Query -> Entry) learning.
func NormalizeAffinityQuery(raw string) string {
	parsed := ParseQuery(raw)
	norm := strings.Join(strings.Fields(Normalize(parsed.Text)), " ")
	if norm == "" || utf8.RuneCountInString(norm) > 64 {
		return ""
	}
	return norm
}

type affinityKey struct{ query, id string }

// Learning is shared across all providers in a launcher. The zero value is ready for use.
type Learning struct {
	mu       sync.RWMutex
	disabled bool
	items    map[affinityKey]model.QueryAffinity
}

func (e *Learning) SetEnabled(enabled bool) { e.mu.Lock(); e.disabled = !enabled; e.mu.Unlock() }

func (e *Learning) ReplaceAffinities(items []model.QueryAffinity) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.items = make(map[affinityKey]model.QueryAffinity, len(items))
	for _, item := range items {
		if item.UseCount > 0 {
			e.put(item)
		}
	}
}

func (e *Learning) RecordAffinity(item model.QueryAffinity) {
	item.Query = NormalizeAffinityQuery(item.Query)
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.disabled {
		e.put(item)
	}
}

func (e *Learning) put(item model.QueryAffinity) {
	item.EntryID = strings.ToLower(strings.TrimSpace(item.EntryID))
	if item.Query == "" || item.EntryID == "" {
		return
	}
	if e.items == nil {
		e.items = make(map[affinityKey]model.QueryAffinity)
	}
	key := affinityKey{item.Query, item.EntryID}
	prev := e.items[key]
	if item.UseCount <= 0 {
		item.UseCount = prev.UseCount + 1
	}
	e.items[key] = item
	if len(e.items) > model.MaxQueryAffinities {
		oldest := key
		for k, other := range e.items {
			if olderAffinity(other, e.items[oldest]) {
				oldest = k
			}
		}
		delete(e.items, oldest)
	}
}

func olderAffinity(a, b model.QueryAffinity) bool {
	if a.LastUsedAt == nil || b.LastUsedAt == nil {
		return a.LastUsedAt == nil && b.LastUsedAt != nil
	}
	if !a.LastUsedAt.Equal(*b.LastUsedAt) {
		return a.LastUsedAt.Before(*b.LastUsedAt)
	}
	if a.UseCount != b.UseCount {
		return a.UseCount < b.UseCount
	}
	if a.Query != b.Query {
		return a.Query > b.Query
	}
	return a.EntryID > b.EntryID
}

func (e *Learning) ClearAffinities() { e.mu.Lock(); e.items = nil; e.mu.Unlock() }

func (e *Learning) queryAffinityScores(query string, now time.Time) map[string]int {
	if query == "" {
		return nil
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.disabled {
		return nil
	}
	prefix := utf8.RuneCountInString(query) >= 2
	var scores map[string]int
	for key, item := range e.items {
		exact := key.query == query
		if exact || (prefix && strings.HasPrefix(key.query, query)) {
			if scores == nil {
				scores = make(map[string]int, 4)
			}
			scores[key.id] = max(scores[key.id], AffinityBonus(item, now, exact))
		}
	}
	return scores
}

// AffinityBonus scores a (Query -> Entry) learning record with recency decay.
// Exact query matches can promote the user's habitual pick above lexicographically
// closer competitors (up to +3200), while prefix matches give a gentler boost.
func AffinityBonus(a model.QueryAffinity, now time.Time, exact bool) int {
	if a.UseCount <= 0 {
		return 0
	}
	base := min(a.UseCount, 10) * 260
	recency := 0
	if a.LastUsedAt != nil {
		hours := now.Sub(*a.LastUsedAt).Hours()
		switch {
		case hours < 24:
			recency = 600
		case hours < 24*7:
			recency = 380
		case hours < 24*30:
			recency = 180
		case hours < 24*90:
			recency = 60
		}
	}
	total := base + recency
	if !exact {
		return min(total/2, 1200)
	}
	return min(total, 3200)
}
