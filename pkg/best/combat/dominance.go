package combat

import (
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/surplus"
)

// pruneSoloItemLevels is an optional heuristic, not a dominance guarantee.
func pruneSoloItemLevels(items []schemas.ItemSchema, level int, options FightOptions) []schemas.ItemSchema {
	minimum := max(1, ((level-16)/5)*5)
	explicit := make(map[string]bool, len(options.With)+len(options.Use))
	for _, code := range options.With {
		explicit[code] = true
	}
	for _, code := range options.Use {
		explicit[code] = true
	}
	filtered := make([]schemas.ItemSchema, 0, len(items))
	for _, item := range items {
		if item.Level >= minimum || item.Type == "rune" || item.Type == "artifact" || item.Type == "utility" || explicit[item.Code] {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

// nonDominatedSolo retains replacements needed to fill repeated solo slots.
// Utilities are never pruned here; their production costs are not modeled.
func nonDominatedSolo(items []schemas.ItemSchema, character schemas.CharacterSchema, available map[string]int, allowDuplicateAdeptRing bool) []schemas.ItemSchema {
	result := make([]schemas.ItemSchema, 0, len(items))
	for _, item := range items {
		if item.Type == "utility" {
			result = append(result, item)
			continue
		}
		required := 1
		switch item.Type {
		case "ring":
			required = 2
		case "artifact":
			required = 3
		}
		replacements := 0
		for _, other := range items {
			if other.Code == item.Code || !surplus.CanReplace(other, item, character) {
				continue
			}
			count := available[other.Code]
			if item.Type == "artifact" {
				count = min(count, 1)
			}
			if other.Code == "ring_of_the_adept" && !allowDuplicateAdeptRing {
				count = min(count, adeptRingLimit(character))
			}
			replacements += max(count, 0)
			if replacements >= required {
				break
			}
		}
		if replacements < required {
			result = append(result, item)
		}
	}
	return result
}
