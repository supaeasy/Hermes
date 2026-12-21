package database

import (
	"strings"
	"unicode"
)

// UniverseRuleVersion identifies the built-in classification rules.
// Increase this value when automatic classification behavior changes.
const UniverseRuleVersion = 4

// UniverseClassificationInput contains descriptive metadata
// used to suggest franchise membership.
type UniverseClassificationInput struct {
	Series    string
	Publisher string
}

// UniverseSuggestion describes a provisional franchise assignment.
// It does not establish a canonical fictional continuity.
type UniverseSuggestion struct {
	UniverseID string `json:"universeId"`
	Evidence   string `json:"evidence"`
}

// universeFranchiseRule contains recognized franchise names
// and aliases that can appear within a comic series title.
type universeFranchiseRule struct {
	ID      string
	Aliases []string
}

// universeFranchiseRules take precedence over publisher suggestions.
var universeFranchiseRules = []universeFranchiseRule{
	{"star-wars", []string{"star wars"}},
	{"transformers", []string{"transformers"}},
	{"tmnt", []string{"teenage mutant ninja turtles", "tmnt"}},
	{"hellboy", []string{"hellboy", "bprd", "b p r d"}},
	{"gi-joe", []string{"g i joe", "gi joe"}},
	{"power-rangers", []string{"power rangers"}},
	{"alien", []string{"aliens", "alien"}},
	{"predator", []string{"predator", "predators"}},
	{"sonic", []string{"sonic the hedgehog"}},
	{"godzilla", []string{"godzilla"}},
	{"doctor-who", []string{"doctor who"}},
	{"star-trek", []string{"star trek"}},
	{"spawn", []string{"spawn"}},
	{"invincible", []string{"invincible"}},
	{"walking-dead", []string{"the walking dead", "walking dead"}},
}

// normalizeUniverseText normalizes punctuation and whitespace
// while retaining whole-word matching boundaries.
func normalizeUniverseText(value string) string {
	value = strings.Map(func(ch rune) rune {
		if unicode.IsLetter(ch) || unicode.IsNumber(ch) {
			return unicode.ToLower(ch)
		}

		return ' '
	}, value)

	return strings.Join(strings.Fields(value), " ")
}

// containsUniversePhrase matches complete normalized words
// rather than arbitrary substrings.
func containsUniversePhrase(value, phrase string) bool {
	return strings.Contains(
		" "+value+" ",
		" "+phrase+" ",
	)
}

// matchesUniverseAlias applies conservative prefix matching
// for ambiguous single-word franchise names.
func matchesUniverseAlias(value, alias string) bool {
	switch alias {
	case "alien", "aliens", "predator", "predators",
		"spawn", "invincible":

		return value == alias ||
			strings.HasPrefix(value, alias+" ")

	default:
		return containsUniversePhrase(value, alias)
	}
}

// ClassifyComicUniverse suggests franchise memberships using
// series metadata before falling back to publisher hints.
//
// Multiple recognized franchises may indicate a crossover.
// No result is treated as verified fictional chronology.
func ClassifyComicUniverse(
	input UniverseClassificationInput,
) []UniverseSuggestion {
	result := make([]UniverseSuggestion, 0)

	series := normalizeUniverseText(input.Series)

	if series == "" {
		return result
	}

	publisher := normalizeUniverseText(input.Publisher)

	for _, rule := range universeFranchiseRules {
		for _, alias := range rule.Aliases {
			matched := matchesUniverseAlias(series, alias)

			// Recognize explicitly named Alien/Predator crossovers.
			if rule.ID == "alien" || rule.ID == "predator" {
				if containsUniversePhrase(series, "alien vs predator") ||
					containsUniversePhrase(series, "aliens vs predator") ||
					containsUniversePhrase(series, "avp") {
					matched = true
				}
			}

			if !matched {
				continue
			}

			result = append(result, UniverseSuggestion{
				UniverseID: rule.ID,
				Evidence:   "series_franchise_hint",
			})

			break
		}
	}

	if len(result) > 0 {
		return result
	}

	// Publisher-based classifications are explicitly provisional.
	// Licensed properties and standalone titles can be exceptions.
	switch publisher {
	case "marvel", "marvel comics", "marvel entertainment":
		result = append(result, UniverseSuggestion{
			UniverseID: "marvel",
			Evidence:   "publisher_hint",
		})

	case "dc", "dc comics", "dc entertainment":
		result = append(result, UniverseSuggestion{
			UniverseID: "dc",
			Evidence:   "publisher_hint",
		})
	}

	return result
}
