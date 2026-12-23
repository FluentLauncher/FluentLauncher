package search

import (
	"context"
	"strings"
	"time"
)

// Only the installed application index carries spelling candidates. Each
// application can contribute at most one result, even with multiple names.
type appSpelling struct {
	index int
	names []string
}

func applicationNames(item indexedEntry) []string {
	names := []string{item.pinyin}
	words := strings.Fields(item.title)
	if len(words) > 1 {
		last := words[len(words)-1]
		names = append(names, last, strings.Join(words, ""))
		// Visual Studio Code -> vscode. Only abbreviate plain Latin words.
		if len(words) >= 3 && len(item.acronym) == len(words) && isPureASCII(item.acronym) {
			names = append(names, item.acronym[:len(words)-1]+last)
		}
	}
	for _, alias := range item.aliases {
		names = append(names, alias.text)
	}
	return names
}

func correctable(query string) bool {
	if len(query) < 5 || len(query) > 48 {
		return false
	}
	for i := 0; i < len(query); i++ {
		if query[i] < 'a' || query[i] > 'z' {
			return false
		}
	}
	return true
}

// oneEdit accepts one insertion, deletion, substitution or adjacent swap.
// All comparisons are bounded by the query length and need no edit matrix.
func oneEdit(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) != len(b) {
		return a[i:] == b[i+1:]
	}
	if i == len(a) {
		return false
	}
	if a[i+1:] == b[i+1:] {
		return true
	}
	return i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:]
}

func (h *candidateHeap) suggestApplications(ctx context.Context, entries []indexedEntry, spellings []appSpelling, query string, limit int, now time.Time) {
	for _, app := range spellings {
		if ctx.Err() != nil {
			return
		}
		entry := &entries[app.index]
		// After the launcher application bonus, stay below a literal subtitle hit.
		score := 350
		if rule := entry.rule.Load(); rule != nil {
			if rule.profile.Hidden {
				continue
			}
			score += min(ProfileBonus(rule.profile, now, false), 100)
		}
		for _, name := range app.names {
			if oneEdit(query, name) && correctable(name) {
				h.offer(candidate{entry: entry, score: score}, limit)
				break
			}
		}
	}
}
