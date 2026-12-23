package search

import (
	"context"
	"sort"
	"strings"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/locales"
)

const SettingsID = "launcher:settings"

// LauncherCommands exposes the built-in "设置" result.
type LauncherCommands struct{}

func (LauncherCommands) ID() string { return "launcher" }

func (LauncherCommands) Supports(q Query) bool {
	return q.Scope == ScopeAll || q.Scope == ScopeApplications
}

func (LauncherCommands) Search(ctx context.Context, q Query, limit int) ([]model.Result, error) {
	text := strings.TrimSpace(q.Text)
	if text == "" {
		return nil, nil
	}
	lower := Normalize(text)
	allowPrefix := len([]rune(lower)) >= 2 || hasNonASCII(lower)
	score := 0
	for _, keyword := range []string{"设置", "设置中心", "配置", "設定", "設置", "settings", "setting", "shezhizhongxin", "szzx", "peizhi", "pz", "shezhi", "sz"} {
		kw := strings.ToLower(keyword)
		if kw == lower {
			score = 30000
			break
		}
		if allowPrefix && strings.HasPrefix(kw, lower) && score < 11000 {
			score = 11000
		}
	}
	if score > 0 {
		return []model.Result{{Entry: model.Entry{
			ID:       SettingsID,
			Title:    locales.ResultSettings(),
			Subtitle: "FluentLauncher",
			Kind:     model.Command,
			SourceID: "launcher",
		}, Score: score}}, nil
	}
	return nil, nil
}

func hasNonASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return true
		}
	}
	return false
}

const MaxRecent = 10

// RecentEntries returns the most recently opened entries. It reads only
// profiles; it never stores a separate query history.
func RecentEntries(enabled bool, profiles []model.Profile,
	find func(string) (model.Entry, bool), limit int) []model.Result {
	if !enabled || limit <= 0 {
		return nil
	}
	sorted := make([]model.Profile, 0, len(profiles))
	for _, profile := range profiles {
		if !profile.Hidden && profile.LastUsedAt != nil {
			sorted = append(sorted, profile)
		}
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].LastUsedAt.After(*sorted[j].LastUsedAt)
	})
	results := make([]model.Result, 0, min(limit, MaxRecent))
	for _, profile := range sorted {
		if len(results) >= min(limit, MaxRecent) {
			break
		}
		entry, ok := find(profile.EntryID)
		if !ok {
			continue
		}
		results = append(results, model.Result{Entry: entry, Score: 10000 - len(results)})
	}
	return results
}
