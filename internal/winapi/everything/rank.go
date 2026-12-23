//go:build windows

package everything

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"golang.org/x/sys/windows/registry"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/search"
)

const (
	// Everything returns matches in its index order, not by relevance, so a
	// wider candidate set is ranked locally. Name-prefix matches are fetched
	// separately because a broad query can push them past the first page.
	prefixLimit    = 300
	candidateLimit = 200
	// Base scores stay in 100–800, below every local match band (the
	// weakest local hit, a subtitle match, scores 1000), so applications,
	// system entries and the local index always come first.
	exactScore  = 600
	prefixScore = 450
	wordScore   = 350
	partScore   = 250
	otherScore  = 150
)

var (
	excludeSuffixMu     sync.Mutex
	cachedExcludesInput []string
	cachedExcludeSuffix string
)

func excludeSuffix(excludes []string) string {
	if len(excludes) == 0 {
		return ""
	}
	excludeSuffixMu.Lock()
	if slices.Equal(cachedExcludesInput, excludes) {
		suffix := cachedExcludeSuffix
		excludeSuffixMu.Unlock()
		return suffix
	}
	excludeSuffixMu.Unlock()

	var b strings.Builder
	for _, exclude := range excludes {
		exclude = strings.TrimSpace(exclude)
		if expanded, err := registry.ExpandString(exclude); err == nil {
			exclude = expanded
		}
		if exclude == "" || strings.ContainsRune(exclude, '"') {
			continue
		}
		b.WriteString(` !"`)
		b.WriteString(exclude)
		b.WriteString(`"`)
	}
	suffix := b.String()

	excludeSuffixMu.Lock()
	cachedExcludesInput = slices.Clone(excludes)
	cachedExcludeSuffix = suffix
	excludeSuffixMu.Unlock()
	return suffix
}

// queryText appends the configured exclusions to a user query.
func queryText(text string, excludes []string) string {
	suffix := excludeSuffix(excludes)
	if suffix == "" {
		return text
	}
	return text + suffix
}

// prefixQuery restricts a plain single word to file names starting with it.
// Queries using Everything syntax are passed through untouched.
func prefixQuery(text string) (string, bool) {
	if text == "" || strings.ContainsAny(text, " \t:\"|!<>*?\\/") {
		return "", false
	}
	return "startwith:" + text, true
}

// rankResults removes duplicate paths, scores each result by how its name
// matches the query and returns the best limit results.
func rankResults(results []model.Result, text string, limit int, rules map[string]search.FileRule) []model.Result {
	tokens := queryTokens(text)
	seen := make(map[string]bool, len(results))
	type rankedItem struct {
		result     model.Result
		lowerTitle string
	}
	ranked := make([]rankedItem, 0, len(results))
	for _, result := range results {
		rule := rules[strings.ToLower(result.Entry.ID)]
		if rule.Hidden {
			continue
		}
		key := strings.ToLower(result.Entry.LaunchTarget)
		if seen[key] {
			continue
		}
		seen[key] = true
		lowerName := strings.ToLower(result.Entry.Title)
		result.Score = fileScoreLower(result.Entry, lowerName, tokens) + rule.Bonus
		ranked = append(ranked, rankedItem{result: result, lowerTitle: lowerName})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].result.Score != ranked[j].result.Score {
			return ranked[i].result.Score > ranked[j].result.Score
		}
		return ranked[i].lowerTitle < ranked[j].lowerTitle
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	out := make([]model.Result, len(ranked))
	for i, item := range ranked {
		out[i] = item.result
	}
	return out
}

// queryTokens keeps the plain words; Everything functions and exclusions
// say nothing about how well a name matches.
func queryTokens(text string) []string {
	var tokens []string
	for _, token := range strings.Fields(strings.ToLower(text)) {
		token = strings.Trim(token, `"`)
		if token == "" || strings.ContainsAny(token, `:!<>|*?\/`) {
			continue
		}
		tokens = append(tokens, token)
	}
	return tokens
}

func fileScoreLower(entry model.Entry, name string, tokens []string) int {
	ext := ""
	stem := name
	if entry.Kind != model.Directory {
		ext = filepath.Ext(name)
		if ext != "" {
			stem = name[:len(name)-len(ext)]
		}
	}
	score := otherScore
	if len(tokens) > 0 {
		score = exactScore
		for _, token := range tokens {
			score = min(score, nameMatch(name, stem, token))
		}
	}
	switch {
	case entry.Kind == model.Directory:
		score += 150
	case isLaunchableExt(ext):
		score += 200
	}
	return score - min(strings.Count(entry.LaunchTarget, `\`), 10)*5
}

func nameMatch(name, stem, token string) int {
	switch {
	case name == token || stem == token:
		return exactScore
	case strings.HasPrefix(name, token):
		return prefixScore
	}
	i := strings.Index(name, token)
	switch {
	case i > 0 && strings.ContainsRune(" ._-()[]", rune(name[i-1])):
		return wordScore
	case i > 0:
		return partScore
	}
	return otherScore
}

func isLaunchableExt(ext string) bool {
	switch ext {
	case ".exe", ".lnk", ".com", ".bat", ".cmd", ".msc", ".cpl", ".appref-ms", ".url":
		return true
	}
	return false
}
