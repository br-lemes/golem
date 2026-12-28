package routine

import (
	"fmt"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/br-lemes/golem/pkg/schemas"
)

func TestTeamUnequipsChangedAndEmptySlots(t *testing.T) {
	character := schemas.CharacterSchema{
		WeaponSlot: "iron_sword",
		ShieldSlot: "wooden_shield",
		Ring1Slot:  "copper_ring",
	}
	desired := map[string]string{"weapon": "iron_sword", "ring1": "iron_ring"}
	got := teamUnequips(character, desired)
	slots := make([]string, 0, len(got))
	for _, item := range got {
		slots = append(slots, item.Slot)
	}
	sort.Strings(slots)
	if !reflect.DeepEqual(slots, []string{"ring1", "shield"}) {
		t.Fatalf("unequip slots = %v", slots)
	}
}

func TestTeamUtilitiesPreserveEmptyAndMissingSlots(t *testing.T) {
	equipment := map[string]string{
		"weapon":   "iron_sword",
		"utility1": "",
		"utility2": "health_potion",
	}
	got := teamUtilities(equipment)
	want := map[string]string{"utility1": "", "utility2": "health_potion"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("utilities = %v, want %v", got, want)
	}
	character := schemas.CharacterSchema{
		Utility1Slot: "small_health_potion",
		Utility2Slot: "health_potion",
	}
	slots := changedUtilitySlots(character, got)
	if !reflect.DeepEqual(slots, []string{"utility1"}) {
		t.Fatalf("changed slots = %v, want utility1", slots)
	}
	delete(equipment, "utility1")
	slots = changedUtilitySlots(character, teamUtilities(equipment))
	if len(slots) != 0 {
		t.Fatalf("missing slot should remain unchanged: %v", slots)
	}
}

func TestEquipTeamMemberSkipsUtilityEquipment(t *testing.T) {
	character := schemas.CharacterSchema{
		Name:         "hero",
		Level:        50,
		WeaponSlot:   "iron_sword",
		Utility1Slot: "health_potion",
	}
	member := TeamEquipment{
		Character: character,
		Equipment: map[string]string{
			"weapon":   "iron_sword",
			"utility1": "health_potion",
			"utility2": "",
		},
	}
	d := deps{
		characters: func(string) (schemas.CharacterSchema, error) {
			return character, nil
		},
	}
	result, err := equipTeamMember(d, member, MoveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Utility1Slot != "health_potion" || member.Equipment["utility1"] != "health_potion" {
		t.Fatalf("utility was changed: result=%v, equipment=%v", result.Utility1Slot, member.Equipment)
	}
}

func TestReleaseTeamEquipmentClearsOnlyChangedUtility(t *testing.T) {
	character := clearUtilitiesTestCharacter()
	character.Utility1Slot = "small_health_potion"
	character.Utility1SlotQuantity = 5
	character.Utility2Slot = "health_potion"
	character.Utility2SlotQuantity = 3
	member := TeamEquipment{
		Character: character,
		Equipment: map[string]string{
			"utility1": "",
			"utility2": "health_potion",
		},
	}
	calls := 0
	d := deps{
		characters: func(string) (schemas.CharacterSchema, error) {
			return character, nil
		},
		myActionUnequip: func(_ string, slots []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			calls++
			if len(slots) != 1 || slots[0].Slot != "utility1" || *slots[0].Quantity != 5 {
				t.Fatalf("unexpected unequips: %v", slots)
			}
			character.Utility1Slot = ""
			character.Utility1SlotQuantity = 0
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
	}
	result, err := releaseTeamEquipment(d, member, MoveOptions{NoTeleport: true})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || result.Utility1Slot != "" || result.Utility2Slot != "health_potion" {
		t.Fatalf("unexpected utilities after %d unequips: %+v", calls, result)
	}
}

func TestEquipTeamSwapsItemsBetweenMembers(t *testing.T) {
	characters := map[string]schemas.CharacterSchema{
		"one": {
			Name:              "one",
			Level:             50,
			Hp:                1000,
			MapId:             334,
			X:                 4,
			Y:                 1,
			Layer:             "overworld",
			InventoryMaxItems: 100,
			WeaponSlot:        "iron_sword",
		},
		"two": {
			Name:              "two",
			Level:             50,
			Hp:                1000,
			MapId:             334,
			X:                 4,
			Y:                 1,
			Layer:             "overworld",
			InventoryMaxItems: 100,
			WeaponSlot:        "copper_dagger",
		},
	}
	bank := map[string]int{}
	unequipped := 0
	var mu sync.Mutex
	d := deps{
		characters: func(name string) (schemas.CharacterSchema, error) {
			mu.Lock()
			defer mu.Unlock()
			return characters[name], nil
		},
		myActionUnequip: func(name string, slots []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			mu.Lock()
			defer mu.Unlock()
			character := characters[name]
			if len(slots) != 1 || slots[0].Slot != "weapon" {
				return schemas.EquipmentTransactionSchema{}, fmt.Errorf("unexpected slots: %v", slots)
			}
			inventory := []schemas.InventorySlotSchema{{
				Code:     character.WeaponSlot,
				Quantity: 1,
			}}
			character.Inventory = &inventory
			character.WeaponSlot = ""
			characters[name] = character
			unequipped++
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
		myActionBankDepositItem: func(name string, items []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			mu.Lock()
			defer mu.Unlock()
			for _, item := range items {
				bank[item.Code] += item.Quantity
			}
			character := characters[name]
			character.Inventory = nil
			characters[name] = character
			return schemas.BankItemTransactionSchema{Character: character}, nil
		},
		myBankItems: func() ([]schemas.SimpleItemSchema, error) {
			mu.Lock()
			defer mu.Unlock()
			items := make([]schemas.SimpleItemSchema, 0, len(bank))
			for code, quantity := range bank {
				items = append(items, schemas.SimpleItemSchema{
					Code:     code,
					Quantity: quantity,
				})
			}
			return items, nil
		},
		myActionBankWithdrawItem: func(name string, items []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			mu.Lock()
			defer mu.Unlock()
			if unequipped != 2 {
				return schemas.BankItemTransactionSchema{}, fmt.Errorf("not all members unequipped")
			}
			character := characters[name]
			inventory := make([]schemas.InventorySlotSchema, 0, len(items))
			for _, item := range items {
				bank[item.Code] -= item.Quantity
				inventory = append(inventory, schemas.InventorySlotSchema{
					Code:     item.Code,
					Quantity: item.Quantity,
				})
			}
			character.Inventory = &inventory
			characters[name] = character
			return schemas.BankItemTransactionSchema{Character: character}, nil
		},
		myActionEquip: func(name string, items []schemas.EquipSchema) (schemas.EquipmentTransactionSchema, error) {
			mu.Lock()
			defer mu.Unlock()
			character := characters[name]
			character.WeaponSlot = items[0].Code
			character.Inventory = nil
			characters[name] = character
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
	}
	team := []TeamEquipment{
		{
			Character: characters["one"],
			Equipment: map[string]string{"weapon": "copper_dagger"},
		},
		{
			Character: characters["two"],
			Equipment: map[string]string{"weapon": "iron_sword"},
		},
	}
	movement := MoveOptions{NoTeleport: true}
	result, err := prepareTeamEquipment(d, team, movement)
	if err != nil {
		t.Fatal(err)
	}
	for i := range team {
		team[i].Character = result[i]
		result[i], err = equipTeamMember(d, team[i], movement)
		if err != nil {
			t.Fatal(err)
		}
	}
	if result[0].WeaponSlot != "copper_dagger" || result[1].WeaponSlot != "iron_sword" {
		t.Fatalf("unexpected equipment: %+v", result)
	}
}

func TestPrepareTeamEquipmentRunsMembersConcurrently(t *testing.T) {
	entered := make(chan string, 2)
	release := make(chan struct{})
	d := deps{
		characters: func(name string) (schemas.CharacterSchema, error) {
			entered <- name
			<-release
			return schemas.CharacterSchema{}, fmt.Errorf("stop after synchronization")
		},
	}
	team := []TeamEquipment{
		{Character: schemas.CharacterSchema{Name: "one"}},
		{Character: schemas.CharacterSchema{Name: "two"}},
	}
	done := make(chan error, 1)
	go func() {
		_, err := prepareTeamEquipment(d, team, MoveOptions{})
		done <- err
	}()
	for range team {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("team members did not start concurrently")
		}
	}
	close(release)
	err := <-done
	if err == nil {
		t.Fatal("expected preparation error")
	}
}
