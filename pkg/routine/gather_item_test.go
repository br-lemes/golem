package routine

import (
	"errors"
	"testing"

	"github.com/br-lemes/golem/pkg/best"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestGatherItemCountsActualDrops(t *testing.T) {
	character := schemas.CharacterSchema{
		Name:              "hero",
		Layer:             "overworld",
		MiningLevel:       1,
		InventoryMaxItems: 100,
	}
	actions := 0
	d := deps{
		characters: func(string) (schemas.CharacterSchema, error) {
			return character, nil
		},
		findEquipmentSchemas: func(_ schemas.CharacterSchema, options best.EquipmentOptions) ([]schemas.EquipSchema, error) {
			if len(options.Priorities) == 0 || options.Priorities[0] != "mining_gathering" {
				t.Fatalf("priorities = %v", options.Priorities)
			}
			return nil, nil
		},
		myActionMove: func(_ string, x, y int) (schemas.CharacterMovementDataSchema, error) {
			character.X, character.Y = x, y
			return schemas.CharacterMovementDataSchema{Character: character}, nil
		},
		myActionGathering: func(string) (schemas.SkillDataSchema, error) {
			actions++
			code := "copper_ore"
			if actions == 1 {
				code = "other"
			}
			return schemas.SkillDataSchema{
				Character: character,
				Details: schemas.SkillInfoSchema{
					Items: []schemas.DropSchema{{Code: code, Quantity: 1}},
				},
			}, nil
		},
	}
	_, found, err := gatherItem(d, character, "copper_ore", 2, MoveOptions{
		NoTeleport: true,
	})
	if err != nil || !found || actions != 3 {
		t.Fatalf("found = %t, actions = %d, error = %v", found, actions, err)
	}
}

func TestGatherItemUnavailable(t *testing.T) {
	character := schemas.CharacterSchema{Layer: "overworld"}
	_, found, err := gatherItem(deps{}, character, "not_an_item", 1, MoveOptions{})
	if err != nil || found {
		t.Fatalf("found = %t, error = %v", found, err)
	}
}

func TestGatherItemReturnsEquipmentError(t *testing.T) {
	want := errors.New("equipment unavailable")
	character := schemas.CharacterSchema{Layer: "overworld", MiningLevel: 1}
	d := deps{
		findEquipmentSchemas: func(schemas.CharacterSchema, best.EquipmentOptions) ([]schemas.EquipSchema, error) {
			return nil, want
		},
	}
	_, found, err := gatherItem(d, character, "copper_ore", 1, MoveOptions{})
	if !found || !errors.Is(err, want) {
		t.Fatalf("found = %t, error = %v", found, err)
	}
}

func TestGatherItemReturnsGatheringError(t *testing.T) {
	want := errors.New("gathering failed")
	character := schemas.CharacterSchema{
		Name:              "hero",
		Layer:             "overworld",
		MiningLevel:       1,
		InventoryMaxItems: 100,
	}
	d := deps{
		characters: func(string) (schemas.CharacterSchema, error) {
			return character, nil
		},
		findEquipmentSchemas: func(schemas.CharacterSchema, best.EquipmentOptions) ([]schemas.EquipSchema, error) {
			return nil, nil
		},
		myActionMove: func(_ string, x, y int) (schemas.CharacterMovementDataSchema, error) {
			character.X, character.Y = x, y
			return schemas.CharacterMovementDataSchema{Character: character}, nil
		},
		myActionGathering: func(string) (schemas.SkillDataSchema, error) {
			return schemas.SkillDataSchema{}, want
		},
	}
	_, found, err := gatherItem(d, character, "copper_ore", 1, MoveOptions{
		NoTeleport: true,
	})
	if !found || !errors.Is(err, want) {
		t.Fatalf("found = %t, error = %v", found, err)
	}
}
