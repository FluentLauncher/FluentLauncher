package search

import (
	"context"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/phonetic"
	"fluentlauncher/internal/core/settings"
)

// CommandCatalog is a snapshot of discoverable commands. Only the search
// worker builds the title index; listing commands never calls a plugin.
type CommandCatalog struct {
	index func() []catalogCommand
}

type catalogCommand struct {
	entry   model.Entry
	title   string
	keys    phonetic.Keys
	subject *phonetic.Keys
}

func NewCommandCatalog(plugins []model.Entry, cfg settings.LauncherSettings) *CommandCatalog {
	return &CommandCatalog{index: sync.OnceValue(func() []catalogCommand {
		entries := toolCommandsForSettings(cfg)
		entries = append(entries, plugins...)
		index := make([]catalogCommand, 0, len(entries))
		for _, entry := range entries {
			// Keep both the complete name and the subject of e.g. 打开剪贴板历史.
			command := catalogCommand{entry: entry, title: Normalize(entry.Title), keys: phonetic.Read(entry.Title)}
			subject := strings.TrimPrefix(strings.TrimPrefix(entry.Title, "打开"), "開啟")
			if subject != entry.Title {
				keys := phonetic.Read(subject)
				command.subject = &keys
			}
			index = append(index, command)
		}
		return index
	})}
}

func (*CommandCatalog) ID() string { return "commands" }
func (*CommandCatalog) Supports(q Query) bool {
	if q.Scope != ScopeAll && q.Scope != ScopePlugins {
		return false
	}
	if q.Scope == ScopePlugins && strings.ContainsAny(q.Text, " \t") {
		return false
	}
	return utf8.RuneCountInString(strings.TrimSpace(q.Text)) >= 2
}

func (p *CommandCatalog) Search(ctx context.Context, q Query, limit int) ([]model.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !p.Supports(q) || limit <= 0 {
		return nil, nil
	}
	text := Normalize(strings.TrimSpace(q.Text))
	terms := searchTerms(strings.Fields(text))
	var hits []model.Result
	index := p.index()
	for i := range index {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		item := &index[i]
		entry := item.entry
		// A keyword such as "fy" must not pull in unrelated initial matches.
		if q.Scope == ScopePlugins && (entry.PluginID == "" || !strings.Contains(item.title, text)) {
			continue
		}
		if entry.LaunchTarget != "" && strings.EqualFold(strings.TrimSpace(entry.LaunchTarget), text) {
			continue
		}
		score := item.score(terms)
		if score == 0 {
			continue
		}
		// Live plugin results use the same stable IDs and take precedence on merge.
		hits = append(hits, model.Result{Entry: entry, Score: min(score, 12000)})
	}
	sort.SliceStable(hits, func(i, j int) bool { return better(hits[i], hits[j]) })
	return hits[:min(len(hits), limit)], nil
}

// Two-letter runs inside a syllable (e.g. "in" in "ting") are much too
// common for commands. Keep prefixes and short initial suffixes like "jt".
func (c *catalogCommand) score(terms []searchTerm) int {
	total := 0
	for _, term := range terms {
		best := match(c.title, term.text, 11000)
		if term.full != "" && phonetic.MatchesHan(term.text, c.title) {
			best = max(best, commandReadingScore(&c.keys, term.full, term.initials))
			if c.subject != nil && len(term.initials) >= 3 {
				best = max(best, commandReadingScore(c.subject, term.full, term.initials))
			}
		}
		if best == 0 {
			return 0
		}
		total += best
	}
	return total
}

func commandReadingScore(keys *phonetic.Keys, full, initials string) int {
	best := 0
	if len(full) >= 4 || strings.HasPrefix(keys.Full, full) {
		best = match(keys.Full, full, 8500)
	}
	if len(initials) >= 3 || strings.HasPrefix(keys.Initials, initials) || strings.HasSuffix(keys.Initials, initials) {
		best = max(best, match(keys.Initials, initials, 8000))
	}
	if len(keys.Acronym) > 1 && strings.HasPrefix(keys.Acronym, initials) {
		best = max(best, match(keys.Acronym, initials, 8000))
	}
	return best
}
