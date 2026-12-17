package combat

import (
	"slices"
	"testing"

	"github.com/br-lemes/golem/pkg/schemas"
)

func dominanceItem(code, itemType string, hp int) schemas.ItemSchema {
	effects := []schemas.SimpleEffectSchema{{Code: "hp", Value: hp}}
	return schemas.ItemSchema{
		Code:    code,
		Type:    itemType,
		Level:   1,
		Effects: &effects,
	}
}

func TestNonDominatedSoloRepeatedSlots(t *testing.T) {
	tests := []struct {
		name       string
		itemType   string
		quantities []int
		keep       bool
	}{
		{"one superior ring", "ring", []int{1}, true},
		{"two copies of superior ring", "ring", []int{2}, false},
		{"two distinct superior rings", "ring", []int{1, 1}, false},
		{"two distinct superior artifacts", "artifact", []int{4, 4}, true},
		{"three distinct superior artifacts", "artifact", []int{1, 1, 1}, false},
		{"one superior helmet", "helmet", []int{1}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			items := []schemas.ItemSchema{dominanceItem("inferior", test.itemType, 1)}
			available := map[string]int{"inferior": 1}
			for i, quantity := range test.quantities {
				code := string(rune('a' + i))
				items = append(items, dominanceItem(code, test.itemType, 2))
				available[code] = quantity
			}
			got := nonDominatedSolo(items, schemas.CharacterSchema{Level: 40}, available, false)
			found := slices.ContainsFunc(got, func(item schemas.ItemSchema) bool {
				return item.Code == "inferior"
			})
			if found != test.keep {
				t.Fatalf("inferior retained = %t, want %t", found, test.keep)
			}
		})
	}
}

func TestNonDominatedSoloAdeptRingLimit(t *testing.T) {
	items := []schemas.ItemSchema{
		dominanceItem("inferior", "ring", 1),
		dominanceItem("ring_of_the_adept", "ring", 2),
	}
	available := map[string]int{"inferior": 1, "ring_of_the_adept": 2}
	character := schemas.CharacterSchema{Level: 40}
	got := nonDominatedSolo(items, character, available, false)
	if len(got) != 2 {
		t.Fatalf("one legal adept ring cannot fill both slots: %v", got)
	}
	got = nonDominatedSolo(items, character, available, true)
	if len(got) != 1 || got[0].Code != "ring_of_the_adept" {
		t.Fatalf("duplicate adept ring allowed: %v", got)
	}
}

func TestNonDominatedSoloPreservesUtilitiesAndExplicitItems(t *testing.T) {
	items := []schemas.ItemSchema{
		dominanceItem("inferior", "helmet", 1),
		dominanceItem("superior", "helmet", 2),
		dominanceItem("utility_low", "utility", 1),
		dominanceItem("utility_high", "utility", 2),
	}
	available := map[string]int{
		"inferior":     1,
		"superior":     1,
		"utility_low":  1,
		"utility_high": 1,
	}
	got := nonDominatedSolo(items, schemas.CharacterSchema{Level: 40}, available, false)
	got = ensureFightCandidates(got, items, FightOptions{
		With: []string{"inferior"},
	})
	for _, item := range items {
		if !slices.ContainsFunc(got, func(candidate schemas.ItemSchema) bool { return candidate.Code == item.Code }) {
			t.Errorf("missing %s", item.Code)
		}
	}
}

func TestPruneSoloItemLevelsThresholds(t *testing.T) {
	tests := []struct {
		level   int
		minimum int
	}{
		{1, 1},
		{20, 1},
		{30, 10},
		{40, 20},
		{50, 30},
	}
	for _, test := range tests {
		items := []schemas.ItemSchema{
			{Code: "below", Type: "helmet", Level: test.minimum - 1},
			{Code: "at", Type: "helmet", Level: test.minimum},
		}
		got := pruneSoloItemLevels(items, test.level, FightOptions{})
		if len(got) != 1 || got[0].Code != "at" {
			t.Fatalf("level %d: items = %v", test.level, got)
		}
	}
}

func TestPruneSoloItemLevelsExceptions(t *testing.T) {
	items := []schemas.ItemSchema{
		{Code: "rune", Type: "rune", Level: 1},
		{Code: "artifact", Type: "artifact", Level: 1},
		{Code: "utility", Type: "utility", Level: 1},
		{Code: "with", Type: "helmet", Level: 1},
		{Code: "use", Type: "weapon", Level: 1},
		{Code: "old", Type: "boots", Level: 1},
	}
	got := pruneSoloItemLevels(items, 50, FightOptions{
		With: []string{"with"},
		Use:  []string{"use"},
	})
	if len(got) != 5 {
		t.Fatalf("filtered items = %v", got)
	}
	if slices.ContainsFunc(got, func(item schemas.ItemSchema) bool { return item.Code == "old" }) {
		t.Fatal("non-exempt item below threshold was retained")
	}
}

func TestNonDominatedPartySharedQuantities(t *testing.T) {
	characters := []schemas.CharacterSchema{
		{Level: 50},
		{Level: 50},
		{Level: 50},
	}
	tests := []struct {
		name       string
		itemType   string
		quantities []int
		keep       bool
	}{
		{"two helmets for three characters", "helmet", []int{2}, true},
		{"three helmets for three characters", "helmet", []int{3}, false},
		{"five rings for six slots", "ring", []int{5}, true},
		{"six rings for six slots", "ring", []int{6}, false},
		{"two artifact codes", "artifact", []int{9, 9}, true},
		{"three artifact codes", "artifact", []int{3, 3, 3}, false},
		{"insufficient artifact quantities", "artifact", []int{3, 3, 2}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			items := []schemas.ItemSchema{dominanceItem("inferior", test.itemType, 1)}
			available := map[string]int{"inferior": 1}
			for i, quantity := range test.quantities {
				code := string(rune('a' + i))
				items = append(items, dominanceItem(code, test.itemType, 2))
				available[code] = quantity
			}
			got := nonDominatedParty(items, characters, available, FightOptions{})
			found := slices.ContainsFunc(got, func(item schemas.ItemSchema) bool {
				return item.Code == "inferior"
			})
			if found != test.keep {
				t.Fatalf("inferior retained = %t, want %t", found, test.keep)
			}
		})
	}
}

func TestNonDominatedPartyAdeptAndExplicitItems(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 50}, {Level: 50}}
	items := []schemas.ItemSchema{
		dominanceItem("inferior", "ring", 1),
		dominanceItem("ring_of_the_adept", "ring", 2),
		dominanceItem("utility_low", "utility", 1),
		dominanceItem("utility_high", "utility", 2),
	}
	available := map[string]int{
		"inferior":          1,
		"ring_of_the_adept": 4,
		"utility_low":       1,
		"utility_high":      1,
	}
	got := nonDominatedParty(items, characters, available, FightOptions{})
	if len(got) != len(items) {
		t.Fatalf("adept limit or utility preservation: %v", got)
	}
	got = nonDominatedParty(items, characters, available, FightOptions{
		AdeptRing: true,
	})
	if len(got) != len(items)-1 {
		t.Fatalf("duplicate adept allowed: %v", got)
	}
	got = nonDominatedParty(items, characters, available, FightOptions{
		AdeptRing: true,
		With:      []string{"inferior"},
	})
	if len(got) != len(items) {
		t.Fatalf("explicit item not preserved: %v", got)
	}
}

func TestNonDominatedPartyRespectsCharacterLevels(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 50}}
	inferior := dominanceItem("inferior", "helmet", 1)
	superior := dominanceItem("superior", "helmet", 2)
	superior.Level = 45
	got := nonDominatedParty([]schemas.ItemSchema{inferior, superior}, characters, map[string]int{
		"inferior": 1,
		"superior": 2,
	}, FightOptions{})
	if !slices.ContainsFunc(got, func(item schemas.ItemSchema) bool { return item.Code == "inferior" }) {
		t.Fatal("superior item unavailable to one character")
	}
}
