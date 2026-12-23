// Package search contains the launcher's matching, query routing, actions
// and built-in utility results. It does not touch the UI, storage or Windows.
package search

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/phonetic"
	"fluentlauncher/internal/core/settings"
)

const pinnedBonus = 800

type indexedEntry struct {
	entry model.Entry
	id    string // strings.ToLower(entry.ID), computed once
	// Keep the lexical fields together: misses do not need the sort key.
	title     string
	pinyin    string
	initials  string
	acronym   string
	subtitle  string
	aliases   []aliasKey
	rule      *atomic.Pointer[personalRule]
	sortTitle string
}

type personalRule struct {
	profile model.Profile
	aliases []aliasKey
}

// Engine publishes immutable entry snapshots. Each entry's personal rule is
// independently replaced, so recording a launch never copies the whole index.
type Engine struct {
	mu        sync.RWMutex
	entries   []indexedEntry
	spellings []appSpelling
	byID      map[string]int // lowered entry ID -> index in entries
	rebuild   sync.Mutex
	// Most file indexes have no personal aliases. In that case a lexical
	// miss can skip loading its separate rule altogether. This flag remains
	// enabled after alias removal, avoiding coordination with active queries.
	hasAliasRules atomic.Bool

	*Learning
}

func NewEngine() *Engine { return NewEngineWithLearning(&Learning{}) }

func NewEngineWithLearning(learning *Learning) *Engine { return &Engine{Learning: learning} }

// Count reports the current snapshot size without copying index entries.
func (e *Engine) Count() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.entries)
}

// ReplaceEntries swaps the whole snapshot. Phonetics are reused when the
// title did not change. Existing personal rules survive refreshes; callers use
// UpdateProfiles when replacing rules, including resetting learning.
func (e *Engine) ReplaceEntries(entries []model.Entry, profiles map[string]model.Profile) {
	e.rebuild.Lock()
	defer e.rebuild.Unlock()
	e.mu.RLock()
	previous, previousIDs := e.entries, e.byID
	e.mu.RUnlock()

	normProfiles := normalizeProfiles(profiles)
	next := make([]indexedEntry, 0, len(entries))
	var spellings []appSpelling
	byID := make(map[string]int, len(entries))
	for _, entry := range entries {
		key := strings.ToLower(entry.ID)
		if _, exists := byID[key]; exists {
			continue
		}
		var old indexedEntry
		if i, ok := previousIDs[key]; ok {
			old = previous[i]
		}
		byID[key] = len(next)
		profile := normProfiles[key]
		item := prepare(key, entry, profile, old)
		if entry.Kind == model.Application && entry.SourceID == "applications" {
			spellings = append(spellings, appSpelling{index: len(next), names: applicationNames(item)})
		}
		next = append(next, item)
		if profile.Alias != "" {
			e.hasAliasRules.Store(true)
		}
	}
	e.mu.Lock()
	e.entries = next
	e.spellings = spellings
	e.byID = byID
	e.mu.Unlock()
}

// UpdateProfile replaces one entry's personal rule without rebuilding the
// phonetics of the rest of the snapshot.
func (e *Engine) UpdateProfile(profile model.Profile) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	i, ok := e.byID[strings.ToLower(profile.EntryID)]
	if !ok {
		return
	}
	if profile.Alias != "" {
		e.hasAliasRules.Store(true)
	}
	e.entries[i].rule.Store(makePersonalRule(profile))
}

func (e *Engine) UpdateProfiles(profiles map[string]model.Profile) {
	normProfiles := normalizeProfiles(profiles)
	e.mu.RLock()
	defer e.mu.RUnlock()
	for i := range e.entries {
		entry := &e.entries[i]
		profile := normProfiles[entry.id]
		if profile.Alias != "" {
			e.hasAliasRules.Store(true)
		}
		entry.rule.Store(makePersonalRule(profile))
	}
}

func normalizeProfiles(profiles map[string]model.Profile) map[string]model.Profile {
	if len(profiles) == 0 {
		return nil
	}
	norm := make(map[string]model.Profile, len(profiles))
	for k, v := range profiles {
		key := strings.ToLower(k)
		if key == "" && v.EntryID != "" {
			key = strings.ToLower(v.EntryID)
		}
		norm[key] = v
	}
	return norm
}

// Search returns the best matches, hidden entries excluded.
func (e *Engine) Search(ctx context.Context, query string, limit int) []model.Result {
	if limit <= 0 {
		return nil
	}
	tokens := strings.Fields(Normalize(query))
	normQuery := strings.Join(tokens, " ")
	terms := searchTerms(tokens)
	now := time.Now()
	affinityScores := e.queryAffinityScores(normQuery, now)

	e.mu.RLock()
	entries, spellings := e.entries, e.spellings
	e.mu.RUnlock()

	h := make(candidateHeap, 0, min(limit, len(entries)))
	hasAliases := e.hasAliasRules.Load()
	for i := range entries {
		if i&1023 == 0 && ctx.Err() != nil {
			return nil
		}
		entry := &entries[i]
		var rule *personalRule
		if hasAliases {
			rule = entry.rule.Load()
		}
		score := scoreEntry(entry, rule, terms)
		affinity := affinityScores[entry.id]
		if len(tokens) > 0 && score == 0 {
			// Allow strong exact query affinity (learned >= 2 times) to recall
			// an entry even if the user used a personal shorthand.
			if affinity < 1000 {
				continue
			}
			score = 4000
		}
		if !hasAliases {
			rule = entry.rule.Load()
		}
		if rule != nil {
			if rule.profile.Hidden {
				continue
			}
			score += ProfileBonus(rule.profile, now, len(tokens) == 0)
		}
		score += affinity
		h.offer(candidate{entry: entry, score: score}, limit)
	}
	if len(h) == 0 && len(spellings) > 0 && correctable(normQuery) {
		h.suggestApplications(ctx, entries, spellings, normQuery, min(limit, 3), now)
	}
	if ctx.Err() != nil {
		return nil
	}
	sort.Slice(h, func(i, j int) bool { return candidateBetter(h[i], h[j]) })
	out := make([]model.Result, len(h))
	for i, result := range h {
		out[i] = model.Result{Entry: result.entry.entry, Score: result.score}
	}
	return out
}

func (e *Engine) Find(id string) (model.Entry, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if i, ok := e.byID[strings.ToLower(id)]; ok {
		return e.entries[i].entry, true
	}
	return model.Entry{}, false
}

func prepare(id string, entry model.Entry, profile model.Profile, previous indexedEntry) indexedEntry {
	var title, py, initials, acronym, sortTitle string
	if previous.entry.Title == entry.Title && previous.entry.ID != "" {
		title, py, initials, acronym = previous.title, previous.pinyin, previous.initials, previous.acronym
		sortTitle = previous.sortTitle
	} else {
		title, py, initials, acronym = Phonetics(entry.Title)
		sortTitle = strings.ToLower(entry.Title)
	}
	rule := previous.rule
	if rule == nil {
		rule = &atomic.Pointer[personalRule]{}
		rule.Store(makePersonalRule(profile))
	}
	subtitle, aliases := previous.subtitle, previous.aliases
	if previous.entry.ID == "" || previous.entry.Subtitle != entry.Subtitle {
		subtitle = Normalize(entry.Subtitle)
	}
	if previous.entry.ID == "" || !slices.Equal(previous.entry.Aliases, entry.Aliases) {
		aliases = prepareAliases(entry, model.Profile{})
	}
	return indexedEntry{
		entry:     entry,
		id:        id,
		title:     title,
		sortTitle: sortTitle,
		pinyin:    py,
		initials:  initials,
		acronym:   acronym,
		subtitle:  subtitle,
		aliases:   aliases,
		rule:      rule,
	}
}

func makePersonalRule(profile model.Profile) *personalRule {
	if profile.Alias == "" && !profile.Hidden && !profile.Pinned && profile.UseCount == 0 && profile.LastUsedAt == nil {
		return nil
	}
	return &personalRule{profile: profile, aliases: prepareAliases(model.Entry{}, profile)}
}

type searchTerm struct {
	text           string
	full, initials string
	subsequence    bool
}

func searchTerms(tokens []string) []searchTerm {
	terms := make([]searchTerm, len(tokens))
	for i, token := range tokens {
		full, initials := phonetic.Query(token)
		terms[i] = searchTerm{text: token, full: full, initials: initials, subsequence: utf8.RuneCountInString(token) >= 3}
	}
	return terms
}

type aliasKey struct {
	text string
	keys phonetic.Keys
}

func (a *aliasKey) score(term *searchTerm) int {
	best := match(a.text, term.text, 12000)
	if a.keys.Full != "" && best < 8500 {
		best = max(best, phoneticScore(a.text, a.keys.Full, a.keys.Initials, term))
	}
	return best
}

func phoneticScore(field, full, initials string, term *searchTerm) int {
	if term.full == "" {
		return 0
	}
	score := max(match(full, term.full, 8500), match(initials, term.initials, 8000))
	if score > 0 && !phonetic.MatchesHan(term.text, field) {
		return 0
	}
	return score
}

func prepareAliases(entry model.Entry, profile model.Profile) []aliasKey {
	all := append([]string{}, entry.Aliases...)
	all = append(all, strings.FieldsFunc(profile.Alias, func(r rune) bool { return r == ';' || r == '；' })...)
	out := make([]aliasKey, 0, len(all))
	seen := map[string]bool{}
	for _, alias := range all {
		alias = Normalize(strings.TrimSpace(alias))
		if alias == "" || seen[alias] {
			continue
		}
		seen[alias] = true
		key := aliasKey{text: alias}
		if phonetic.HasHan(alias) {
			key.keys = phonetic.Read(alias)
		}
		out = append(out, key)
	}
	return out
}

func scoreEntry(entry *indexedEntry, rule *personalRule, terms []searchTerm) int {
	total := 0
	for j := range terms {
		term := &terms[j]
		token := term.text
		best := match(entry.title, token, 11000)
		for _, alias := range entry.aliases {
			if best >= 12000 {
				break
			}
			best = max(best, alias.score(term))
		}
		if rule != nil && best < 12000 {
			for _, alias := range rule.aliases {
				if best >= 12000 {
					break
				}
				best = max(best, alias.score(term))
			}
		}
		if best < 8500 && term.full != "" && entry.pinyin != entry.title {
			best = max(best, phoneticScore(entry.title, entry.pinyin, entry.initials, term))
		}
		if best < 8000 && len(entry.acronym) > 1 && entry.acronym != entry.title && entry.acronym != entry.initials {
			best = max(best, match(entry.acronym, token, 8000))
		}
		if best < 1000 && strings.Contains(entry.subtitle, token) {
			best = 1000
		}
		if best == 0 && term.subsequence && subsequence(entry.title, token) {
			best = 2000
		}
		if best == 0 {
			return 0
		}
		total += best
	}
	return total
}

func match(value, token string, exact int) int {
	i := strings.Index(value, token)
	if i < 0 {
		return 0
	}
	if i == 0 {
		if len(value) == len(token) {
			return exact
		}
		return exact - 2000
	}
	return exact - 4000
}

func subsequence(text, token string) bool {
	if isPureASCII(token) {
		rest := text
		for i := 0; i < len(token); i++ {
			idx := strings.IndexByte(rest, token[i])
			if idx < 0 {
				return false
			}
			rest = rest[idx+1:]
		}
		return true
	}
	rest := text
	for _, r := range token {
		i := strings.IndexRune(rest, r)
		if i < 0 {
			return false
		}
		rest = rest[i+utf8.RuneLen(r):]
	}
	return true
}

func ProfileBonus(profile model.Profile, now time.Time, empty bool) int {
	bonus := PersonalBonus(profile, now)
	if profile.Pinned {
		if empty {
			return bonus + 5000
		}
		bonus += pinnedBonus
	}
	return bonus
}

// PersonalBonus favors recent use within a match band; its maximum is below
// the 2000-point gap between bands.
func PersonalBonus(profile model.Profile, now time.Time) int {
	bonus := min(profile.UseCount, 20) * 8
	if profile.LastUsedAt == nil {
		return bonus
	}
	minutes := now.Sub(*profile.LastUsedAt).Minutes()
	switch {
	case minutes < 5:
		return bonus + 400
	case minutes < 60:
		return bonus + 300
	case minutes < 60*24:
		return bonus + 200
	case minutes < 60*24*7:
		return bonus + 120
	case minutes < 60*24*30:
		return bonus + 60
	}
	return bonus
}

func better(a, b model.Result) bool {
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	at, bt := strings.ToLower(a.Entry.Title), strings.ToLower(b.Entry.Title)
	if at != bt {
		return at < bt
	}
	return a.Entry.ID < b.Entry.ID
}

type candidate struct {
	entry *indexedEntry
	score int
}

func candidateBetter(a, b candidate) bool {
	if a.score != b.score {
		return a.score > b.score
	}
	if a.entry.sortTitle != b.entry.sortTitle {
		return a.entry.sortTitle < b.entry.sortTitle
	}
	return a.entry.entry.ID < b.entry.entry.ID
}

// candidateHeap is a non-boxing min-heap (worst retained candidate at index 0).
type candidateHeap []candidate

func (h *candidateHeap) offer(c candidate, limit int) {
	if len(*h) == limit {
		if candidateBetter(c, (*h)[0]) {
			(*h)[0] = c
			(*h).siftDown(0)
		}
		return
	}
	*h = append(*h, c)
	i := len(*h) - 1
	for i > 0 {
		parent := (i - 1) / 2
		if !candidateBetter((*h)[parent], (*h)[i]) {
			break
		}
		(*h)[parent], (*h)[i] = (*h)[i], (*h)[parent]
		i = parent
	}
}

func (h candidateHeap) siftDown(i int) {
	n := len(h)
	for {
		left := 2*i + 1
		if left >= n {
			break
		}
		worst := left
		if right := left + 1; right < n && candidateBetter(h[left], h[right]) {
			worst = right
		}
		if !candidateBetter(h[i], h[worst]) {
			break
		}
		h[i], h[worst] = h[worst], h[i]
		i = worst
	}
}

// Settings is used by providers that read the current configuration.
type Settings func() settings.LauncherSettings
