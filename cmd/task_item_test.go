package cmd

import (
	"testing"

	"github.com/br-lemes/golem/pkg/schemas"
)

func TestTaskItemCraftQuantity(t *testing.T) {
	skill, level, output := "cooking", 5, 2
	item := schemas.ItemSchema{
		Craft: &schemas.CraftSchema{
			Skill:    &skill,
			Level:    &level,
			Quantity: &output,
			Items: &[]schemas.SimpleItemSchema{
				{Code: "herb", Quantity: 3},
				{Code: "water", Quantity: 1},
			},
		},
	}
	slots := []schemas.InventorySlotSchema{{Code: "herb", Quantity: 3}}
	character := schemas.CharacterSchema{CookingLevel: 5, Inventory: &slots}
	bank := []schemas.SimpleItemSchema{
		{Code: "herb", Quantity: 3},
		{Code: "water", Quantity: 2},
	}
	tests := []struct {
		name      string
		character schemas.CharacterSchema
		item      schemas.ItemSchema
		bank      []schemas.SimpleItemSchema
		missing   int
		want      int
	}{
		{
			name:      "rounds up and combines stock",
			character: character,
			item:      item,
			bank:      bank,
			missing:   3,
			want:      4,
		},
		{
			name:      "exact output",
			character: character,
			item:      item,
			bank:      bank,
			missing:   2,
			want:      2,
		},
		{
			name:      "insufficient materials",
			character: character,
			item:      item,
			bank:      bank,
			missing:   5,
		},
		{
			name:      "insufficient level",
			character: schemas.CharacterSchema{CookingLevel: 4},
			item:      item,
			bank:      bank,
			missing:   2,
		},
		{
			name:      "not craftable",
			character: character,
			item:      schemas.ItemSchema{},
			bank:      bank,
			missing:   2,
		},
		{
			name:      "missing recipe output",
			character: character,
			item: schemas.ItemSchema{
				Craft: &schemas.CraftSchema{
					Skill: &skill,
					Level: &level,
					Items: item.Craft.Items,
				},
			},
			bank:    bank,
			missing: 2,
		},
		{
			name:      "nothing missing",
			character: character,
			item:      item,
			bank:      bank,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := taskItemCraftQuantity(test.character, test.item, test.bank, test.missing)
			if got != test.want {
				t.Fatalf("taskItemCraftQuantity() = %d, want %d", got, test.want)
			}
		})
	}
}
