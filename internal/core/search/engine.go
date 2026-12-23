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
	aliases   []string
	rule      *atomic.Pointer[personalRule]
	sortTitle string
}

type personalRule struct {
	profile model.Profile
	aliases []string
}

// Engine publishes immutable entry snapshots. Each entry's personal rule is
// independently replaced, so recording a launch never copies the whole index.
type Engine struct {
	mu      sync.RWMutex
	entries []indexedEntry
	byID    map[string]int // lowered entry ID -> index in entries
	rebuild sync.Mutex
	// Most file indexes have no personal aliases. In that case a lexical
	// miss can skip loading its separate rule altogether. This flag remains
	// enabled after alias removal, avoiding coordination with active queries.
	hasAliasRules atomic.Bool

	affinityMu sync.RWMutex
	// affinities maps normalized query -> lowered entry ID -> learning stats.
	affinities map[string]map[string]model.QueryAffinity
}

func NewEngine() *Engine {
	return &Engine{}
}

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
		next = append(next, prepare(key, entry, profile, old))
		if profile.Alias != "" {
			e.hasAliasRules.Store(true)
		}
	}
	e.mu.Lock()
	e.entries = next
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

// ReplaceAffinities loads a full snapshot of (Query -> Entry) learning records.
func (e *Engine) ReplaceAffinities(items []model.QueryAffinity) {
	next := make(map[string]map[string]model.QueryAffinity, len(items))
	for _, item := range items {
		q := NormalizeAffinityQuery(item.Query)
		id := strings.ToLower(strings.TrimSpace(item.EntryID))
		if q == "" || id == "" || item.UseCount <= 0 {
			continue
		}
		bucket := next[q]
		if bucket == nil {
			bucket = make(map[string]model.QueryAffinity, 2)
			next[q] = bucket
		}
		item.Query = q
		item.EntryID = id
		bucket[id] = item
	}
	e.affinityMu.Lock()
	e.affinities = next
	e.affinityMu.Unlock()
}

// RecordAffinity updates one (Query -> Entry) association in memory.
func (e *Engine) RecordAffinity(item model.QueryAffinity) {
	q := NormalizeAffinityQuery(item.Query)
	id := strings.ToLower(strings.TrimSpace(item.EntryID))
	if q == "" || id == "" {
		return
	}
	e.affinityMu.Lock()
	defer e.affinityMu.Unlock()
	if e.affinities == nil {
		e.affinities = make(map[string]map[string]model.QueryAffinity)
	}
	bucket := e.affinities[q]
	if bucket == nil {
		bucket = make(map[string]model.QueryAffinity, 2)
		e.affinities[q] = bucket
	}
	prev := bucket[id]
	if item.UseCount <= 0 {
		item.UseCount = prev.UseCount + 1
	} else if item.UseCount < prev.UseCount {
		item.UseCount = prev.UseCount
	}
	item.Query = q
	item.EntryID = id
	bucket[id] = item
}

// ClearAffinities drops all in-memory (Query -> Entry) associations.
func (e *Engine) ClearAffinities() {
	e.affinityMu.Lock()
	e.affinities = nil
	e.affinityMu.Unlock()
}

// queryAffinityScores computes per-entry ranking bonuses for the normalized query.
// Exact query matches get a strong boost; learned queries sharing this prefix
// contribute a softer boost so progressive typing surfaces habits early.
func (e *Engine) queryAffinityScores(normQuery string, now time.Time) map[string]int {
	if normQuery == "" {
		return nil
	}
	e.affinityMu.RLock()
	defer e.affinityMu.RUnlock()
	if len(e.affinities) == 0 {
		return nil
	}
	var scores map[string]int
	add := func(id string, bonus int) {
		if bonus <= 0 {
			return
		}
		if scores == nil {
			scores = make(map[string]int, 4)
		}
		if bonus > scores[id] {
			scores[id] = bonus
		}
	}
	if exact, ok := e.affinities[normQuery]; ok {
		for id, a := range exact {
			add(id, AffinityBonus(a, now, true))
		}
	}
	if utf8.RuneCountInString(normQuery) >= 2 {
		for learnedQ, bucket := range e.affinities {
			if learnedQ == normQuery || !strings.HasPrefix(learnedQ, normQuery) {
				continue
			}
			for id, a := range bucket {
				add(id, AffinityBonus(a, now, false))
			}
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
	// The subsequence fallback only applies to tokens of 3+ runes; decide
	// once per token, not once per entry.
	subseqOK := make([]bool, len(tokens))
	for i, token := range tokens {
		subseqOK[i] = utf8.RuneCountInString(token) >= 3
	}
	now := time.Now()
	affinityScores := e.queryAffinityScores(normQuery, now)

	e.mu.RLock()
	entries := e.entries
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
		score := scoreEntry(entry, rule, tokens, subseqOK)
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
		result := candidate{entry: entry, score: score}
		if len(h) < limit {
			h.push(result)
		} else if candidateBetter(result, h[0]) {
			h[0] = result
			h.siftDown(0)
		}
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

func prepareAliases(entry model.Entry, profile model.Profile) []string {
	all := append([]string{}, entry.Aliases...)
	all = append(all, strings.FieldsFunc(profile.Alias, func(r rune) bool { return r == ';' || r == '；' })...)
	out := make([]string, 0, len(all))
	seen := map[string]bool{}
	for _, alias := range all {
		alias = Normalize(strings.TrimSpace(alias))
		if alias == "" || seen[alias] {
			continue
		}
		seen[alias] = true
		out = append(out, alias)
	}
	return out
}

func scoreEntry(entry *indexedEntry, rule *personalRule, tokens []string, subseqOK []bool) int {
	total := 0
	for j, token := range tokens {
		best := match(entry.title, token, 11000)
		for _, alias := range entry.aliases {
			if best >= 12000 {
				break
			}
			best = max(best, match(alias, token, 12000))
		}
		if rule != nil && best < 12000 {
			for _, alias := range rule.aliases {
				if best >= 12000 {
					break
				}
				best = max(best, match(alias, token, 12000))
			}
		}
		if best < 8500 && entry.pinyin != entry.title {
			best = max(best, match(entry.pinyin, token, 8500))
		}
		if best < 8000 && entry.initials != entry.title {
			best = max(best, match(entry.initials, token, 8000))
		}
		if best < 8000 && len(entry.acronym) > 1 && entry.acronym != entry.title && entry.acronym != entry.initials {
			best = max(best, match(entry.acronym, token, 8000))
		}
		if best < 1000 && strings.Contains(entry.subtitle, token) {
			best = 1000
		}
		if best == 0 && subseqOK[j] && subsequence(entry.title, token) {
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

func (h *candidateHeap) push(c candidate) {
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
