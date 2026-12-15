package cmd

import (
	"testing"

	"github.com/br-lemes/golem/pkg/models"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestDependenciesFilterRoots(t *testing.T) {
	tree := map[string]any{
		"bank":      1,
		"needed":    2,
		"possible":  3,
		"satisfied": 4,
	}
	bank := []schemas.SimpleItemSchema{{Code: "bank", Quantity: 1}}
	dependenciesFilterRoots(tree, bank, map[string]int{"satisfied": 2}, map[string]int{
		"needed":    3,
		"satisfied": 2,
	})
	if len(tree) != 2 || tree["bank"] != 1 || tree["needed"] != 2 {
		t.Fatalf("filtered roots = %#v", tree)
	}
}

func TestDependencyTreeIncludesOnlyRequestedPaths(t *testing.T) {
	tree := dependencyTree([]string{"copper_ore"}, nil, false, false, nil)
	ore := dependencyChild(t, tree, "copper_ore")
	dependencyNoQuantity(t, ore)
	if len(ore) != 0 {
		t.Fatalf("ore descendants = %#v, want none", ore)
	}
}

func TestDependenciesValidate(t *testing.T) {
	err := dependenciesValidate([]string{"ash_wood"})
	if err != nil {
		t.Fatal(err)
	}
	err = dependenciesValidate([]string{"unknown"})
	if err == nil {
		t.Fatal("dependenciesValidate() accepted an unknown item")
	}
}

func TestDependencyTreeIncludesBankQuantities(t *testing.T) {
	tree := dependencyTree([]string{"copper_ore"}, map[string]int{
		"copper_ore": 42,
		"copper_bar": 8,
	}, false, false, nil)
	ore := dependencyChild(t, tree, "copper_ore")
	dependencyQuantity(t, ore, 42)
	if len(ore) != 1 {
		t.Fatalf("ore descendants = %#v, want only quantity", ore)
	}
}

func TestDependencyTreeResolvesToCurrencySource(t *testing.T) {
	tree := dependencyTree([]string{"powerful_rune"}, nil, false, false, nil)
	coins := dependencyChild(t, tree, "sonnengott_coin")
	dependencyChild(t, coins, "powerful_rune")
	_, exists := coins["sonnengott_cloak"]
	if exists {
		t.Fatalf("unexpected sibling = %#v", coins["sonnengott_cloak"])
	}
}

func TestDependencyTreeExcludesNonItemCurrencies(t *testing.T) {
	tree := dependencyTree([]string{"cultist_boots"}, nil, false, false, nil)
	if tree["gold"] != nil {
		t.Fatalf("gold = %#v, want absent", tree["gold"])
	}
}

func TestDependencyTreeIncludesZeroBankQuantities(t *testing.T) {
	tree := dependencyTree([]string{"powerful_rune"}, map[string]int{}, false, false, nil)
	coins := dependencyChild(t, tree, "sonnengott_coin")
	dependencyQuantity(t, coins, 0)
	rune := dependencyChild(t, coins, "powerful_rune")
	dependencyQuantity(t, rune, 0)
}

func TestDependencyTreeExpandsSourceUses(t *testing.T) {
	tree := dependencyTree([]string{"powerful_rune"}, map[string]int{}, true, false, nil)
	coins := dependencyChild(t, tree, "sonnengott_coin")
	dependencyQuantity(t, coins, 0)
	rune := dependencyChild(t, coins, "powerful_rune")
	dependencyQuantity(t, rune, 0)
	cloak := dependencyChild(t, coins, "sonnengott_cloak")
	dependencyQuantity(t, cloak, 0)
}

func TestDependencyTreeExcludesExactZeroProducts(t *testing.T) {
	tree := dependencyTree([]string{"powerful_rune"}, nil, true, false, map[string]bool{
		"powerful_rune": true,
	})
	coins := dependencyChild(t, tree, "sonnengott_coin")
	_, exists := coins["powerful_rune"]
	if exists {
		t.Fatalf("exact zero product = %#v", coins["powerful_rune"])
	}
	dependencyChild(t, coins, "sonnengott_cloak")
}

func TestDependencyTreeKeepsSatisfiedIntermediate(t *testing.T) {
	tree := dependencyTree([]string{"topaz_stone"}, nil, true, false, map[string]bool{
		"topaz":      true,
		"topaz_ring": true,
	})
	stone := dependencyChild(t, tree, "topaz_stone")
	topaz := dependencyChild(t, stone, "topaz")
	dependencyChild(t, topaz, "topaz_amulet")
	_, exists := topaz["topaz_ring"]
	if exists {
		t.Fatal("satisfied leaf should be omitted")
	}
}

func TestDependencyPathsKeepSatisfiedIntermediate(t *testing.T) {
	tree := dependencyTree([]string{"topaz_amulet"}, nil, false, false, map[string]bool{
		"topaz": true,
	})
	stone := dependencyChild(t, tree, "topaz_stone")
	topaz := dependencyChild(t, stone, "topaz")
	dependencyChild(t, topaz, "topaz_amulet")
}

func TestDependencyPathsExcludeExactZeroProducts(t *testing.T) {
	tree := dependencyTree([]string{"powerful_rune"}, nil, false, false, map[string]bool{
		"powerful_rune": true,
	})
	coins := dependencyChild(t, tree, "sonnengott_coin")
	if len(coins) != 0 {
		t.Fatalf("exact zero path = %#v", coins)
	}
}

func TestDependenciesIgnoredStockCodes(t *testing.T) {
	stocks := []models.Stock{
		{
			Code:    "zero",
			Mode:    models.StockModeExact,
			Enabled: true,
		},
		{
			Code:     "satisfied",
			Quantity: 2,
			Mode:     models.StockModeExact,
			Enabled:  true,
		},
		{
			Code:     "missing",
			Quantity: 3,
			Mode:     models.StockModeExact,
			Enabled:  true,
		},
		{
			Code: "disabled",
			Mode: models.StockModeExact,
		},
		{
			Code:    "safety",
			Mode:    models.StockModeSafety,
			Enabled: true,
		},
	}
	quantities := map[string]int{"satisfied": 2, "missing": 1}

	result := dependenciesIgnoredStockCodes(stocks, quantities, map[string]int{
		"satisfied": 2,
		"missing":   3,
	})
	if len(result) != 2 || !result["zero"] || !result["satisfied"] {
		t.Fatalf("dependenciesIgnoredStockCodes() = %#v", result)
	}
}

func TestDependencyProductsPrunesSatisfiedEmptyBranches(t *testing.T) {
	products := map[string][]string{"wool": {"cloth"}, "cloth": {"armor"}}
	ignored := map[string]bool{"wool": true, "cloth": true, "armor": true}
	result := dependencyProducts("wool", products, map[string]int{}, nil, ignored, map[string]bool{})
	if result != nil {
		t.Fatalf("fully satisfied branch = %#v, want nil", result)
	}
	delete(ignored, "armor")
	result = dependencyProducts("wool", products, nil, nil, ignored, map[string]bool{})
	cloth := dependencyChild(t, result, "cloth")
	dependencyChild(t, cloth, "armor")
}

func TestDependenciesIgnoredStockCodesReservesDemand(t *testing.T) {
	stocks := []models.Stock{
		{Code: "ore", Quantity: 5, Mode: models.StockModeExact, Enabled: true},
	}
	result := dependenciesIgnoredStockCodes(stocks, map[string]int{"ore": 7}, map[string]int{
		"ore": 8,
	})
	if result["ore"] {
		t.Fatal("ore with unmet demand should not be ignored")
	}
	result = dependenciesIgnoredStockCodes(stocks, map[string]int{"ore": 8}, map[string]int{
		"ore": 8,
	})
	if !result["ore"] {
		t.Fatal("ore with satisfied demand should be ignored")
	}
}

func TestDependencyTreeResolvesToCraftingSource(t *testing.T) {
	tree := dependencyTree([]string{"copper_bar"}, nil, false, false, nil)
	ore := dependencyChild(t, tree, "copper_ore")
	dependencyChild(t, ore, "copper_bar")
}

func dependencyChild(t *testing.T, tree map[string]any, code string) map[string]any {
	t.Helper()
	next, ok := tree[code].(map[string]any)
	if !ok {
		t.Fatalf("%s = %#v, want map", code, tree[code])
	}
	return next
}

func dependencyQuantity(t *testing.T, tree map[string]any, want int) {
	t.Helper()
	got, ok := tree["_quantity"].(int)
	if !ok || got != want {
		t.Fatalf("_quantity = %#v, want %d", tree["_quantity"], want)
	}
}

func dependencyNoQuantity(t *testing.T, tree map[string]any) {
	t.Helper()
	_, exists := tree["_quantity"]
	if exists {
		t.Fatalf("_quantity = %#v, want absent", tree["_quantity"])
	}
}

func TestDependencyTreeIncludesItemLevels(t *testing.T) {
	tree := dependencyTree([]string{"copper_ore"}, nil, false, true, nil)
	dependencyLevel(t, dependencyChild(t, tree, "copper_ore"), 1)

	tree = dependencyTree([]string{"copper_ore"}, nil, true, true, nil)
	dependencyLevel(t, dependencyChild(t, tree, "copper_ore"), 1)
}

func dependencyLevel(t *testing.T, tree map[string]any, want int) {
	t.Helper()
	got, ok := tree["_level"].(int)
	if !ok || got != want {
		t.Fatalf("_level = %#v, want %d", tree["_level"], want)
	}
}
