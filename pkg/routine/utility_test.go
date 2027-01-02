package routine

import (
	"errors"
	"testing"

	"github.com/br-lemes/golem/pkg/schemas"
)

func clearUtilitiesTestCharacter() schemas.CharacterSchema {
	return schemas.CharacterSchema{
		Name:              "hero",
		X:                 4,
		Y:                 1,
		MapId:             334,
		Layer:             "overworld",
		InventoryMaxItems: 100,
	}
}

func TestUtilityPolicyUsesSimulatedMinimum(t *testing.T) {
	character := clearUtilitiesTestCharacter()
	character.Utility1Slot = "health_boost_potion"
	character.Utility1SlotQuantity = 1
	opts := BankOptions{
		Utility1:        "health_boost_potion",
		Utility1Limit:   37,
		Utility1Minimum: 1,
	}
	needed, err := utilityCheck(character, opts, nil)
	if err != nil || needed {
		t.Fatalf("one remaining boost should be enough: needed=%t error=%v", needed, err)
	}
	character.Utility1SlotQuantity = 38
	needed, err = utilityCheck(character, opts, nil)
	if err != nil || !needed {
		t.Fatalf("stack above limit needs trimming: needed=%t error=%v", needed, err)
	}
	character.Utility1SlotQuantity = 37
	if needsUtilityTopUp(character, opts, map[string]int{
		"health_boost_potion": 100,
	}) {
		t.Fatal("stack at its configured limit should not be topped up")
	}
	character.Utility1SlotQuantity = 0
	_, err = utilityCheck(character, opts, nil)
	if err == nil {
		t.Fatal("expected depleted utility error")
	}
	character.Utility1SlotQuantity = 2
	opts.Utility1Minimum = 3
	_, err = utilityCheck(character, opts, nil)
	if err == nil {
		t.Fatal("expected error below simulated minimum")
	}
}

func TestUtilityPolicyTrimsEquippedStack(t *testing.T) {
	character := clearUtilitiesTestCharacter()
	character.Utility1Slot = "health_boost_potion"
	character.Utility1SlotQuantity = 100
	opts := BankOptions{
		Utility1:        "health_boost_potion",
		Utility1Limit:   37,
		Utility1Minimum: 1,
	}
	bank := map[string]int{}
	unequipped, deposited := 0, 0
	d := deps{
		myActionUnequip: func(name string, slots []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			unequipped += *slots[0].Quantity
			character.Utility1SlotQuantity -= *slots[0].Quantity
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
		myActionBankDepositItem: func(name string, items []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			deposited += items[0].Quantity
			return schemas.BankItemTransactionSchema{Character: character}, nil
		},
	}
	got, err := trimUtilityLimits(d, character, opts, bank)
	if err != nil || got.Utility1SlotQuantity != 37 || unequipped != 63 || deposited != 63 || bank[opts.Utility1] != 63 {
		t.Fatalf("character=%+v unequipped=%d deposited=%d bank=%v error=%v", got, unequipped, deposited, bank, err)
	}
}

func TestUtilityInventoryRestockRespectsLimit(t *testing.T) {
	items := []schemas.InventorySlotSchema{{
		Code:     "health_boost_potion",
		Quantity: 100,
	}}
	character := schemas.CharacterSchema{
		Inventory:            &items,
		Utility1Slot:         "health_boost_potion",
		Utility1SlotQuantity: 1,
	}
	opts := BankOptions{
		Utility1:        "health_boost_potion",
		Utility1Limit:   37,
		Utility1Minimum: 2,
	}
	d := deps{
		myActionEquip: func(_ string, equipment []schemas.EquipSchema) (schemas.EquipmentTransactionSchema, error) {
			if len(equipment) != 1 || *equipment[0].Quantity != 36 {
				t.Fatalf("unexpected quantity: %v", equipment)
			}
			character.Utility1SlotQuantity += *equipment[0].Quantity
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
	}
	got, err := utilityInventoryRestock(d, character, opts)
	if err != nil || got.Utility1SlotQuantity != 37 {
		t.Fatalf("character = %+v, error = %v", got, err)
	}
}

func TestClearUtilitiesSkipsSlotsWithoutItems(t *testing.T) {
	character := schemas.CharacterSchema{Utility2Slot: ""}
	got, err := clearUtilities(deps{}, character, []string{
		"utility1",
		"utility2",
	}, MoveOptions{})
	if err != nil || got != character {
		t.Fatalf("clearUtilities() = %#v, %v, want unchanged character", got, err)
	}
}

func TestClearUtilitiesUnequipsBothSlotsTogether(t *testing.T) {
	character := clearUtilitiesTestCharacter()
	character.Utility1Slot = "small_health_potion"
	character.Utility1SlotQuantity = 32
	character.Utility2Slot = "mana_potion"
	character.Utility2SlotQuantity = 15
	character.Inventory = &[]schemas.InventorySlotSchema{{
		Code:     "recall_potion",
		Quantity: 2,
	}}
	unequips := 0
	deposits := 0
	d := deps{
		myActionUnequip: func(_ string, items []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			unequips++
			if len(items) != 2 {
				t.Fatalf("unequips = %#v, want both utility slots", items)
			}
			if items[0].Slot != "utility1" || *items[0].Quantity != 32 {
				t.Fatalf("first unequip = %#v, want utility1 x32", items[0])
			}
			if items[1].Slot != "utility2" || *items[1].Quantity != 15 {
				t.Fatalf("second unequip = %#v, want utility2 x15", items[1])
			}
			character.Inventory = &[]schemas.InventorySlotSchema{
				{Code: "recall_potion", Quantity: 2},
				{Code: "small_health_potion", Quantity: 32},
				{Code: "mana_potion", Quantity: 15},
			}
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
		myActionMove: func(string, int, int) (schemas.CharacterMovementDataSchema, error) {
			return schemas.CharacterMovementDataSchema{Character: character}, nil
		},
		myActionBankDepositItem: func(string, []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			deposits++
			character.Inventory = nil
			return schemas.BankItemTransactionSchema{Character: character}, nil
		},
	}

	slots := []string{"utility1", "utility2"}
	movement := MoveOptions{NoTeleport: true}
	_, err := clearUtilities(d, character, slots, movement)
	if err != nil {
		t.Fatal(err)
	}
	if unequips != 1 || deposits != 1 {
		t.Fatalf("unequips = %d, deposits = %d, want 1 each", unequips, deposits)
	}
}

func TestClearUtilitiesSplitsBatchesByInventorySpace(t *testing.T) {
	character := clearUtilitiesTestCharacter()
	character.Utility1Slot = "small_health_potion"
	character.Utility1SlotQuantity = 100
	character.Utility2Slot = "mana_potion"
	character.Utility2SlotQuantity = 100
	var batches [][]schemas.UnequipSchema
	deposits := 0
	d := deps{
		myActionUnequip: func(_ string, items []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			total := 0
			inventory := make([]schemas.InventorySlotSchema, 0, len(items))
			for _, item := range items {
				total += *item.Quantity
				inventory = append(inventory, schemas.InventorySlotSchema{
					Code:     item.Slot,
					Quantity: *item.Quantity,
				})
			}
			if total > InventorySpace(character) {
				t.Fatalf("batch total = %d, space = %d", total, InventorySpace(character))
			}
			batches = append(batches, append([]schemas.UnequipSchema(nil), items...))
			character.Inventory = &inventory
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
		myActionMove: func(string, int, int) (schemas.CharacterMovementDataSchema, error) {
			return schemas.CharacterMovementDataSchema{Character: character}, nil
		},
		myActionBankDepositItem: func(string, []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			deposits++
			character.Inventory = nil
			return schemas.BankItemTransactionSchema{Character: character}, nil
		},
	}

	slots := []string{"utility1", "utility2"}
	movement := MoveOptions{NoTeleport: true}
	_, err := clearUtilities(d, character, slots, movement)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 2 || deposits != 2 {
		t.Fatalf("batches = %d, deposits = %d, want 2 each", len(batches), deposits)
	}
	if len(batches[0]) != 1 || *batches[0][0].Quantity != 100 {
		t.Fatalf("first batch = %#v, want utility1 x100", batches[0])
	}
	if len(batches[1]) != 1 || *batches[1][0].Quantity != 100 {
		t.Fatalf("second batch = %#v, want utility2 x100", batches[1])
	}
}

func TestClearUtilitiesFillsBatchAcrossSlots(t *testing.T) {
	character := clearUtilitiesTestCharacter()
	character.Utility1Slot = "small_health_potion"
	character.Utility1SlotQuantity = 60
	character.Utility2Slot = "mana_potion"
	character.Utility2SlotQuantity = 50
	character.Inventory = &[]schemas.InventorySlotSchema{{
		Code:     "recall_potion",
		Quantity: 5,
	}}
	var batches [][]schemas.UnequipSchema
	d := deps{
		myActionUnequip: func(_ string, items []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			batches = append(batches, append([]schemas.UnequipSchema(nil), items...))
			character.Inventory = nil
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
		myActionMove: func(string, int, int) (schemas.CharacterMovementDataSchema, error) {
			return schemas.CharacterMovementDataSchema{Character: character}, nil
		},
		myActionBankDepositItem: func(string, []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			character.Inventory = nil
			return schemas.BankItemTransactionSchema{Character: character}, nil
		},
	}

	slots := []string{"utility1", "utility2"}
	movement := MoveOptions{NoTeleport: true}
	_, err := clearUtilities(d, character, slots, movement)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 2 {
		t.Fatalf("batches = %d, want 2", len(batches))
	}
	if len(batches[0]) != 2 {
		t.Fatalf("first batch = %#v, want both slots", batches[0])
	}
	if *batches[0][0].Quantity != 60 || *batches[0][1].Quantity != 35 {
		t.Fatalf("first batch = %#v, want 60 + 35", batches[0])
	}
	if len(batches[1]) != 1 || *batches[1][0].Quantity != 15 {
		t.Fatalf("second batch = %#v, want utility2 x15", batches[1])
	}
}

func TestClearUtilitiesReturnsUnequipError(t *testing.T) {
	wantErr := errors.New("unequip failed")
	d := deps{
		myActionUnequip: func(string, []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			return schemas.EquipmentTransactionSchema{}, wantErr
		},
	}
	character := clearUtilitiesTestCharacter()
	character.Utility1Slot = "small_health_potion"
	character.Utility1SlotQuantity = 1

	_, err := clearUtilities(d, character, []string{"utility1"}, MoveOptions{})
	if !errors.Is(err, wantErr) {
		t.Fatalf("clearUtilities() error = %v, want %v", err, wantErr)
	}
}

func TestClearUtilitiesReturnsDepositError(t *testing.T) {
	wantErr := errors.New("deposit failed")
	character := clearUtilitiesTestCharacter()
	character.Utility1Slot = "small_health_potion"
	character.Utility1SlotQuantity = 1
	d := deps{
		myActionUnequip: func(_ string, items []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			character.Inventory = &[]schemas.InventorySlotSchema{{
				Code:     "small_health_potion",
				Quantity: *items[0].Quantity,
			}}
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
		myActionMove: func(string, int, int) (schemas.CharacterMovementDataSchema, error) {
			return schemas.CharacterMovementDataSchema{Character: character}, nil
		},
		myActionBankDepositItem: func(string, []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			return schemas.BankItemTransactionSchema{}, wantErr
		},
	}

	movement := MoveOptions{NoTeleport: true}
	_, err := clearUtilities(d, character, []string{"utility1"}, movement)
	if !errors.Is(err, wantErr) {
		t.Fatalf("clearUtilities() error = %v, want %v", err, wantErr)
	}
}

func TestUtilityCheck(t *testing.T) {
	completed := schemas.CharacterSchema{
		Utility1Slot:         "small_health_potion",
		Utility1SlotQuantity: utilityMinThreshold,
	}
	needs, err := utilityCheck(completed, BankOptions{
		Utility1: "small_health_potion",
	}, nil)
	if needs || err != nil {
		t.Fatalf("utilityCheck() = %t, %v, want no attention", needs, err)
	}

	needs, err = utilityCheck(schemas.CharacterSchema{}, BankOptions{
		Utility1: "small_health_potion",
	}, map[string]int{"small_health_potion": 1})
	if !needs || err != nil {
		t.Fatalf("utilityCheck() = %t, %v, want attention", needs, err)
	}
}

func TestUtilityInventoryRestockUsesRefillThreshold(t *testing.T) {
	items := []schemas.InventorySlotSchema{{Code: "antidote", Quantity: 20}}
	character := schemas.CharacterSchema{
		Inventory:            &items,
		Utility1Slot:         "antidote",
		Utility1SlotQuantity: utilityMinThreshold,
	}
	calls := 0
	d := deps{
		myActionEquip: func(_ string, equipment []schemas.EquipSchema) (schemas.EquipmentTransactionSchema, error) {
			calls++
			if len(equipment) != 1 || equipment[0].Slot != "utility1" || *equipment[0].Quantity != 20 {
				t.Fatalf("unexpected refill: %v", equipment)
			}
			character.Utility1SlotQuantity += *equipment[0].Quantity
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
	}
	_, err := utilityInventoryRestock(d, character, BankOptions{
		Utility1: "antidote",
	})
	if err != nil || calls != 0 {
		t.Fatalf("utility at threshold triggered refill: calls=%d error=%v", calls, err)
	}
	character.Utility1SlotQuantity--
	result, err := utilityInventoryRestock(d, character, BankOptions{
		Utility1: "antidote",
	})
	if err != nil || calls != 1 || result.Utility1SlotQuantity != utilityMinThreshold-1+20 {
		t.Fatalf("utility below threshold: result=%+v calls=%d error=%v", result, calls, err)
	}
}

func TestUtilityCheckReturnsDepletedErrors(t *testing.T) {
	_, err := utilityCheck(schemas.CharacterSchema{}, BankOptions{
		Utility1: "small_health_potion",
	}, nil)
	if err == nil {
		t.Fatal("utilityCheck() returned nil error, want depleted utility error")
	}

	_, err = utilityCheck(schemas.CharacterSchema{}, BankOptions{
		Utility1: "small_health_potion",
		Utility2: "small_health_potion",
	}, nil)
	if err == nil {
		t.Fatal("utilityCheck() returned nil error, want shared depleted utility error")
	}
}

func TestUtilityCheckHandlesUnavailableBankStock(t *testing.T) {
	character := schemas.CharacterSchema{
		Utility1Slot:         "small_health_potion",
		Utility1SlotQuantity: utilityMinThreshold - 1,
	}

	needs, err := utilityCheck(character, BankOptions{
		Utility1: "small_health_potion",
	}, nil)
	if needs || err != nil {
		t.Fatalf("utilityCheck() = %t, %v, want no restock", needs, err)
	}
}

func TestCheckDepletedSkipsEmptySlots(t *testing.T) {
	slots := utilitySlots(schemas.CharacterSchema{}, BankOptions{})
	err := checkDepleted("", "", slots, func(*utilitySlot) int { return 0 })
	if err != nil {
		t.Fatalf("checkDepleted() error = %v, want nil", err)
	}
}

func TestCheckDepletedAllowsSharedUtilityWithStock(t *testing.T) {
	character := schemas.CharacterSchema{
		Utility1Slot:         "small_health_potion",
		Utility1SlotQuantity: 1,
		Utility2Slot:         "small_health_potion",
	}
	slots := utilitySlots(character, BankOptions{
		Utility1: "small_health_potion",
		Utility2: "small_health_potion",
	})
	err := checkDepleted("small_health_potion", "small_health_potion", slots, func(slot *utilitySlot) int {
		return slot.curQty
	})
	if err != nil {
		t.Fatalf("checkDepleted() error = %v, want nil", err)
	}
}

func TestUtilityRestockUnequipsWithdrawsAndEquips(t *testing.T) {
	character := schemas.CharacterSchema{
		Name:              "hero",
		Utility1Slot:      "old_utility",
		InventoryMaxItems: 10,
	}
	unequipped, withdrawn, equipped := false, false, false
	d := deps{
		myActionUnequip: func(string, []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			unequipped = true
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
		myActionBankWithdrawItem: func(string, []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			withdrawn = true
			return schemas.BankItemTransactionSchema{Character: character}, nil
		},
		myActionEquip: func(string, []schemas.EquipSchema) (schemas.EquipmentTransactionSchema, error) {
			equipped = true
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
	}

	_, err := utilityRestock(d, character, BankOptions{
		Utility1: "small_health_potion",
	}, map[string]int{"small_health_potion": 2}, 0, 0)
	if err != nil || !unequipped || !withdrawn || !equipped {
		t.Fatalf("utilityRestock() error = %v, calls = %t/%t/%t", err, unequipped, withdrawn, equipped)
	}
}

func TestUtilityRestockStopsWithoutInventorySpace(t *testing.T) {
	inventory := []schemas.InventorySlotSchema{
		{Code: "copper_ore", Quantity: 1},
	}
	character := schemas.CharacterSchema{
		Inventory:         &inventory,
		InventoryMaxItems: 1,
	}

	got, err := utilityRestock(deps{}, character, BankOptions{
		Utility1: "small_health_potion",
	}, map[string]int{"small_health_potion": 1}, 0, 0)
	if err != nil || got != character {
		t.Fatalf("utilityRestock() = %#v, %v, want unchanged character", got, err)
	}
}

func TestUtilityRestockSkipsFullUtility(t *testing.T) {
	character := schemas.CharacterSchema{
		Utility1Slot:         "small_health_potion",
		Utility1SlotQuantity: utilityMaxStack,
	}
	d := deps{
		myActionUnequip: func(string, []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			t.Fatal("unequip should not be called")
			return schemas.EquipmentTransactionSchema{}, nil
		},
		myActionBankWithdrawItem: func(string, []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			t.Fatal("withdraw should not be called")
			return schemas.BankItemTransactionSchema{}, nil
		},
		myActionEquip: func(string, []schemas.EquipSchema) (schemas.EquipmentTransactionSchema, error) {
			t.Fatal("equip should not be called")
			return schemas.EquipmentTransactionSchema{}, nil
		},
	}

	got, err := utilityRestock(d, character, BankOptions{
		Utility1: "small_health_potion",
	}, map[string]int{"small_health_potion": 1}, 0, 0)
	if err != nil || got != character {
		t.Fatalf("utilityRestock() = %#v, %v, want unchanged character", got, err)
	}
}

func TestUtilityRestockLimitsChunkToInventorySpace(t *testing.T) {
	inventory := []schemas.InventorySlotSchema{
		{Code: "copper_ore", Quantity: 98},
	}
	character := schemas.CharacterSchema{
		Inventory:         &inventory,
		InventoryMaxItems: 100,
	}
	called := false
	d := deps{
		myActionBankWithdrawItem: func(_ string, items []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			called = true
			if items[0].Quantity != 2 {
				t.Fatalf("withdrawn quantity = %d, want 2", items[0].Quantity)
			}
			return schemas.BankItemTransactionSchema{Character: character}, nil
		},
		myActionEquip: func(string, []schemas.EquipSchema) (schemas.EquipmentTransactionSchema, error) {
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
	}

	_, err := utilityRestock(d, character, BankOptions{
		Utility1: "small_health_potion",
	}, map[string]int{"small_health_potion": 100}, 0, 0)
	if err != nil || !called {
		t.Fatalf("utilityRestock() error = %v, called = %t", err, called)
	}
}

func TestUtilityRestockReturnsErrors(t *testing.T) {
	checks := []struct {
		name string
		deps deps
		want error
	}{
		{
			name: "unequip",
			deps: deps{
				myActionUnequip: func(string, []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
					return schemas.EquipmentTransactionSchema{}, errors.New("unequip failed")
				},
			},
			want: errors.New("unequip failed"),
		},
		{
			name: "withdraw",
			deps: deps{
				myActionBankWithdrawItem: func(string, []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
					return schemas.BankItemTransactionSchema{}, errors.New("withdraw failed")
				},
			},
			want: errors.New("withdraw failed"),
		},
		{
			name: "equip",
			deps: deps{
				myActionBankWithdrawItem: func(string, []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
					return schemas.BankItemTransactionSchema{}, nil
				},
				myActionEquip: func(string, []schemas.EquipSchema) (schemas.EquipmentTransactionSchema, error) {
					return schemas.EquipmentTransactionSchema{}, errors.New("equip failed")
				},
			},
			want: errors.New("equip failed"),
		},
	}

	for _, test := range checks {
		t.Run(test.name, func(t *testing.T) {
			character := schemas.CharacterSchema{InventoryMaxItems: 10}
			if test.name == "unequip" {
				character.Utility1Slot = "old_utility"
			}
			_, err := utilityRestock(test.deps, character, BankOptions{
				Utility1: "small_health_potion",
			}, map[string]int{"small_health_potion": 1}, 0, 0)
			if err == nil || err.Error() != test.want.Error() {
				t.Fatalf("utilityRestock() error = %v, want %v", err, test.want)
			}
		})
	}
}
