package account

import (
	"errors"
	"reflect"
	"testing"

	"github.com/br-lemes/golem/pkg/schemas"
)

func TestItemsLocationsAndTotals(t *testing.T) {
	oldBank, oldCharacters := BankItems, Characters
	t.Cleanup(func() { BankItems, Characters = oldBank, oldCharacters })
	BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return []schemas.SimpleItemSchema{
			{Code: "ore", Quantity: 2},
			{Code: "ore", Quantity: 3},
			{Code: "", Quantity: 1},
		}, nil
	}
	inventory := []schemas.InventorySlotSchema{
		{Code: "ore", Quantity: 4},
		{Code: "bad", Quantity: 0},
	}
	Characters = func() ([]schemas.CharacterSchema, error) {
		return []schemas.CharacterSchema{
			{
				Name:                 "hero",
				Inventory:            &inventory,
				Ring1Slot:            "ring",
				Ring2Slot:            "ring",
				RuneSlot:             "rune",
				BagSlot:              "bag",
				Utility1Slot:         "potion",
				Utility1SlotQuantity: 3,
			},
			{
				Name:       "other",
				WeaponSlot: "sword",
			},
		}, nil
	}
	got, err := Items(ItemsOptions{
		Bank:       true,
		Inventory:  true,
		Equipped:   true,
		Characters: []string{"hero"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := ItemLocations{
		Bank: map[string]int{"ore": 5},
		Characters: map[string]CharacterItems{
			"hero": {
				Inventory: map[string]int{"ore": 4},
				Equipped: map[string]int{
					"ring":   2,
					"rune":   1,
					"bag":    1,
					"potion": 3,
				},
			},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Items() = %#v, want %#v", got, want)
	}
	if got.Total("ore") != 9 || got.Total("missing") != 0 {
		t.Fatalf("unexpected totals: %#v", got.Totals())
	}
	wantTotals := map[string]int{
		"ore":    9,
		"ring":   2,
		"rune":   1,
		"bag":    1,
		"potion": 3,
	}
	if !reflect.DeepEqual(got.Totals(), wantTotals) {
		t.Fatalf("Totals() = %#v, want %#v", got.Totals(), wantTotals)
	}
}

func TestItemsSelectionAndErrors(t *testing.T) {
	oldBank, oldCharacters := BankItems, Characters
	t.Cleanup(func() { BankItems, Characters = oldBank, oldCharacters })
	failure := errors.New("unavailable")
	bankCalls, characterCalls := 0, 0
	BankItems = func() ([]schemas.SimpleItemSchema, error) { bankCalls++; return nil, failure }
	Characters = func() ([]schemas.CharacterSchema, error) { characterCalls++; return nil, failure }
	_, err := Items(ItemsOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Items(ItemsOptions{Inventory: true, Characters: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if bankCalls != 0 || characterCalls != 0 {
		t.Fatal("unexpected API call for unselected locations")
	}
	_, err = Items(ItemsOptions{Bank: true})
	if !errors.Is(err, failure) {
		t.Fatalf("bank error = %v", err)
	}
	_, err = Items(ItemsOptions{Equipped: true})
	if !errors.Is(err, failure) {
		t.Fatalf("characters error = %v", err)
	}
}
