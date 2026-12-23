package search

import (
	"fluentlauncher/internal/core/model"
	"strings"
	"time"
)

// FileRule applies to a dynamic file result before the provider truncates it.
type FileRule struct {
	Hidden bool
	Bonus  int
	Recall bool
}

func (e *Engine) FileRules(query string, profiles []model.Profile) map[string]FileRule {
	now := time.Now()
	tokens := strings.Fields(Normalize(query))
	terms := searchTerms(tokens)
	affinity := e.queryAffinityScores(strings.Join(tokens, " "), now)
	rules := make(map[string]FileRule, len(profiles))
	for _, profile := range profiles {
		id := strings.ToLower(profile.EntryID)
		rule := FileRule{Hidden: profile.Hidden, Bonus: ProfileBonus(profile, now, false) + affinity[id], Recall: affinity[id] >= 1000}
		if !rule.Hidden && profile.Alias != "" && len(tokens) > 0 {
			aliases := prepareAliases(model.Entry{}, profile)
			score := 0
			for _, term := range terms {
				best := 0
				for _, alias := range aliases {
					best = max(best, alias.score(&term))
				}
				if best == 0 {
					score = 0
					break
				}
				score += best
			}
			if score > 0 {
				rule.Bonus += score
				rule.Recall = true
			}
		}
		rules[id] = rule
	}
	return rules
}
