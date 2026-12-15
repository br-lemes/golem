package stock

import (
	"testing"

	"github.com/br-lemes/golem/pkg/models"
)

func TestExcess(t *testing.T) {
	stocks := []models.Stock{
		{
			Code:     "raw_chicken",
			Quantity: 0,
			Mode:     models.StockModeExact,
			Enabled:  true,
		},
		{
			Code:     "iron_sword",
			Quantity: 5,
			Mode:     models.StockModeExact,
			Enabled:  true,
		},
		{
			Code:     "golden_egg",
			Quantity: 0,
			Mode:     models.StockModeExact,
			Enabled:  true,
		},
		{
			Code:     "wolf_ears",
			Quantity: 5,
			Mode:     models.StockModeExact,
			Enabled:  true,
		},
		{
			Code:     "ash_wood",
			Quantity: 100,
			Mode:     models.StockModeSafety,
			Enabled:  true,
		},
		{
			Code:     "copper",
			Quantity: 0,
			Mode:     models.StockModeExact,
			Enabled:  false,
		},
	}
	quantities := map[string]int{
		"raw_chicken": 4,
		"iron_sword":  7,
		"golden_egg":  2,
		"wolf_ears":   8,
		"ash_wood":    200,
		"copper":      2,
	}
	sellable := func(code, npc string) bool {
		return (code == "golden_egg" || code == "wolf_ears") && (npc == "" || npc == "all" || npc == "monk")
	}

	result := excess(stocks, quantities, "", sellable)
	if len(result) != 2 || result["raw_chicken"].Excess != 4 || result["iron_sword"].Excess != 2 {
		t.Fatalf("excess() = %#v", result)
	}

	result = excess(stocks, quantities, "all", sellable)
	if len(result) != 2 || result["golden_egg"].Excess != 2 || result["wolf_ears"].Excess != 3 {
		t.Fatalf("sell excess() = %#v", result)
	}
}

func TestExcessReservesRecipeDemand(t *testing.T) {
	stocks := []models.Stock{
		{
			Code:     "gold_ore",
			Quantity: 5,
			Mode:     models.StockModeExact,
			Enabled:  true,
		},
		{
			Code:     "gold_bar",
			Quantity: 1,
			Mode:     models.StockModeExact,
			Enabled:  true,
		},
	}
	sellable := func(string, string) bool { return false }
	result := excess(stocks, map[string]int{"gold_ore": 20}, "", sellable)
	if result["gold_ore"].Excess != 5 {
		t.Fatalf("excess with demand = %#v", result)
	}
	result = excess(stocks, map[string]int{"gold_ore": 15}, "", sellable)
	_, exists := result["gold_ore"]
	if exists {
		t.Fatalf("fully reserved ore = %#v", result)
	}
	result = excess(stocks[:1], map[string]int{"gold_ore": 10}, "", sellable)
	if result["gold_ore"].Excess != 5 {
		t.Fatalf("excess without demand = %#v", result)
	}
}
