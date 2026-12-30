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
	team := []TeamEquipment{{
		Character: character,
		Equipment: planTeamSlots(character, desired),
	}}
	plans, err := planTeamEquipment(team, []schemas.SimpleItemSchema{{
		Code:     "iron_ring",
		Quantity: 1,
	}})
	if err != nil {
		t.Fatal(err)
	}
	got := plans[0]
	slots := make([]string, 0, len(got))
	for _, item := range got {
		slots = append(slots, item.Slot)
	}
	sort.Strings(slots)
	if !reflect.DeepEqual(slots, []string{"shield"}) {
		t.Fatalf("unequip slots = %v", slots)
	}
}

func TestTeamEquipmentKeepsEquivalentSlots(t *testing.T) {
	character := schemas.CharacterSchema{
		Name:          "hero",
		Level:         40,
		Ring2Slot:     "mithril_ring",
		Artifact1Slot: "life_crystal",
		Artifact3Slot: "altar_totem",
	}
	desired := map[string]string{
		"ring1":     "mithril_ring",
		"ring2":     "",
		"artifact1": "altar_totem",
		"artifact2": "life_crystal",
		"artifact3": "",
	}
	member := TeamEquipment{
		Character: character,
		Equipment: planTeamSlots(character, desired),
	}
	plans, err := planTeamEquipment([]TeamEquipment{member}, nil)
	if err != nil || len(plans[0]) != 0 {
		t.Fatalf("equivalent equipment release = %v, error = %v", plans, err)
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
	if result.Ring2Slot != "mithril_ring" || result.Artifact3Slot != "altar_totem" {
		t.Fatalf("equivalent equipment changed: %+v", result)
	}
	if desired["ring1"] != "mithril_ring" || desired["artifact1"] != "altar_totem" {
		t.Fatalf("desired loadout was modified: %v", desired)
	}
}

func TestTeamEquipmentKeepsInterchangeableUtilities(t *testing.T) {
	character := schemas.CharacterSchema{
		Utility1Slot: "health_potion",
		Utility2Slot: "diabolic_elixir",
	}
	desired := map[string]string{
		"utility1": "diabolic_elixir",
		"utility2": "health_potion",
	}
	member := TeamEquipment{
		Character: character,
		Equipment: planTeamSlots(character, desired),
	}
	if teamNeedsPreparation([]TeamEquipment{member}) {
		t.Fatalf("equivalent utilities should not require preparation: %v", member.Equipment)
	}
	if member.Equipment["utility1"] != "health_potion" || member.Equipment["utility2"] != "diabolic_elixir" {
		t.Fatalf("existing utility slots were not kept: %v", member.Equipment)
	}
	if desired["utility1"] != "diabolic_elixir" {
		t.Fatalf("desired loadout was modified: %v", desired)
	}
}

func TestTeamEquipmentPreservesCompetingUtilityOrder(t *testing.T) {
	character := schemas.CharacterSchema{
		Utility1Slot: "small_health_potion",
		Utility2Slot: "health_potion",
	}
	desired := map[string]string{
		"utility1": "health_potion",
		"utility2": "small_health_potion",
	}
	equipment := planTeamSlots(character, desired)
	if !reflect.DeepEqual(teamUtilities(equipment), desired) {
		t.Fatalf("competing utilities changed order: %v", equipment)
	}
	if !teamNeedsPreparation([]TeamEquipment{{
		Character: character,
		Equipment: equipment,
	}}) {
		t.Fatal("competing utilities require a slot change")
	}
}

func TestPlanTeamEquipmentUsesBankBeforeReleasingItems(t *testing.T) {
	team := []TeamEquipment{
		{
			Character: schemas.CharacterSchema{WeaponSlot: "iron_sword"},
			Equipment: map[string]string{"weapon": "copper_dagger"},
		},
		{
			Character: schemas.CharacterSchema{WeaponSlot: "copper_dagger"},
			Equipment: map[string]string{"weapon": "iron_sword"},
		},
	}
	plans, err := planTeamEquipment(team, []schemas.SimpleItemSchema{
		{Code: "iron_sword", Quantity: 1},
		{Code: "copper_dagger", Quantity: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans[0]) != 0 || len(plans[1]) != 0 {
		t.Fatalf("available bank stock should avoid early unequips: %v", plans)
	}
	plans, err = planTeamEquipment(team, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, slots := range plans {
		if len(slots) != 1 || slots[0].Slot != "weapon" {
			t.Fatalf("cross-member swap requires both weapons: %v", plans)
		}
	}
}

func TestPlanTeamEquipmentUsesReleasedEmptySlot(t *testing.T) {
	team := []TeamEquipment{
		{
			Character: schemas.CharacterSchema{WeaponSlot: "iron_sword"},
			Equipment: map[string]string{"weapon": ""},
		},
		{
			Character: schemas.CharacterSchema{WeaponSlot: "copper_dagger"},
			Equipment: map[string]string{"weapon": "iron_sword"},
		},
	}
	plans, err := planTeamEquipment(team, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans[0]) != 1 || plans[0][0].Slot != "weapon" || len(plans[1]) != 0 {
		t.Fatalf("unexpected release plan: %v", plans)
	}
}

func TestPlanTeamEquipmentReleasesOnlyMissingCopies(t *testing.T) {
	team := []TeamEquipment{
		{
			Character: schemas.CharacterSchema{Ring1Slot: "mithril_ring"},
			Equipment: map[string]string{"ring1": "gold_ring"},
		},
		{
			Character: schemas.CharacterSchema{Ring1Slot: "mithril_ring"},
			Equipment: map[string]string{"ring1": "gold_ring"},
		},
		{
			Equipment: map[string]string{"ring1": "mithril_ring"},
		},
	}
	plans, err := planTeamEquipment(team, []schemas.SimpleItemSchema{{
		Code:     "gold_ring",
		Quantity: 2,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans[0])+len(plans[1]) != 1 || len(plans[2]) != 0 {
		t.Fatalf("expected exactly one released ring: %v", plans)
	}
}

func TestPlanTeamEquipmentRejectsMissingCopies(t *testing.T) {
	team := []TeamEquipment{{
		Equipment: map[string]string{
			"ring1": "mithril_ring",
			"ring2": "mithril_ring",
		},
	}}
	_, err := planTeamEquipment(team, []schemas.SimpleItemSchema{{
		Code:     "mithril_ring",
		Quantity: 1,
	}})
	if err == nil {
		t.Fatal("expected insufficient stock error")
	}
}

func TestPrepareTeamEquipmentKeepsReplacedItemWhenBankHasReplacement(t *testing.T) {
	character := clearUtilitiesTestCharacter()
	character.Level = 40
	character.WeaponSlot = "iron_sword"
	team := []TeamEquipment{{
		Character: character,
		Equipment: map[string]string{"weapon": "mithril_sword"},
	}}
	d := deps{
		characters: func(string) (schemas.CharacterSchema, error) {
			return character, nil
		},
		myBankItems: func() ([]schemas.SimpleItemSchema, error) {
			return []schemas.SimpleItemSchema{{
				Code:     "mithril_sword",
				Quantity: 1,
			}}, nil
		},
		myActionUnequip: func(string, []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			t.Fatal("weapon should remain equipped until the replacement")
			return schemas.EquipmentTransactionSchema{}, nil
		},
	}
	prepared, err := prepareTeamEquipment(d, team, MoveOptions{NoTeleport: true})
	if err != nil {
		t.Fatal(err)
	}
	if prepared[0].Character.WeaponSlot != "iron_sword" {
		t.Fatalf("weapon was unequipped: %+v", prepared[0].Character)
	}
}

func TestReadyTeamDoesNotRepeatPreparationActions(t *testing.T) {
	items := []schemas.InventorySlotSchema{
		{Code: "apple", Quantity: 30},
		{Code: "health_potion", Quantity: 20},
	}
	character := schemas.CharacterSchema{
		Name:                 "hero",
		Level:                40,
		Hp:                   1000,
		MaxHp:                1000,
		X:                    7,
		Y:                    1,
		Layer:                "underground",
		InventoryMaxItems:    100,
		Inventory:            &items,
		WeaponSlot:           "mithril_sword",
		Ring2Slot:            "mithril_ring",
		Artifact3Slot:        "altar_totem",
		Utility1Slot:         "health_potion",
		Utility1SlotQuantity: 99,
		Utility2Slot:         "diabolic_elixir",
		Utility2SlotQuantity: 75,
	}
	team := []TeamEquipment{{
		Character: character,
		Equipment: map[string]string{
			"weapon":    "mithril_sword",
			"ring1":     "mithril_ring",
			"artifact1": "altar_totem",
			"utility1":  "diabolic_elixir",
			"utility2":  "health_potion",
		},
	}}
	bankReads := 0
	d := deps{
		characters: func(string) (schemas.CharacterSchema, error) {
			return character, nil
		},
		myBankItems: func() ([]schemas.SimpleItemSchema, error) {
			bankReads++
			return []schemas.SimpleItemSchema{
				{Code: "health_potion", Quantity: 100},
				{Code: "recall_potion", Quantity: 10},
				{Code: "forest_bank_potion", Quantity: 10},
			}, nil
		},
	}
	movement := MoveOptions{}
	prepared, err := prepareTeamEquipment(d, team, movement)
	if err != nil {
		t.Fatal(err)
	}
	if bankReads != 0 {
		t.Fatalf("team preparation queried the bank %d times", bankReads)
	}
	if prepared[0].Equipment["utility1"] != "health_potion" {
		t.Fatalf("equivalent utilities were not preserved: %v", prepared[0].Equipment)
	}
	character, err = equipTeamMember(d, prepared[0], movement)
	if err != nil {
		t.Fatal(err)
	}
	character, err = inventory(d, nil, character, []string{"food"}, movement)
	if err != nil {
		t.Fatal(err)
	}
	character, err = bank(d, character, BankOptions{
		Movement: movement,
		Food:     "auto",
		Utility1: prepared[0].Equipment["utility1"],
		Utility2: prepared[0].Equipment["utility2"],
	})
	if err != nil {
		t.Fatal(err)
	}
	character, err = hp(d, character, HpOptions{MinHP: 1000, UseFood: true})
	if err != nil {
		t.Fatal(err)
	}
	character, err = move(d, character, "sonnengott", movement)
	if err != nil {
		t.Fatal(err)
	}
	if character.X != 7 || character.Y != 1 || character.Layer != "underground" {
		t.Fatalf("character moved away from the raid: %+v", character)
	}
	if character.Utility1SlotQuantity != 99 {
		t.Fatalf("utility was topped up: %d", character.Utility1SlotQuantity)
	}
}

func TestPrepareTeamUsesOwnInventoryWithoutBankTrip(t *testing.T) {
	items := []schemas.InventorySlotSchema{{Code: "mithril_sword", Quantity: 1}}
	character := schemas.CharacterSchema{
		Name:              "hero",
		Level:             40,
		Hp:                1000,
		InventoryMaxItems: 100,
		Inventory:         &items,
	}
	team := []TeamEquipment{{
		Character: character,
		Equipment: map[string]string{"weapon": "mithril_sword"},
	}}
	equips := 0
	d := deps{
		characters: func(string) (schemas.CharacterSchema, error) {
			return character, nil
		},
		myBankItems: func() ([]schemas.SimpleItemSchema, error) {
			return nil, nil
		},
		myActionEquip: func(_ string, equipment []schemas.EquipSchema) (schemas.EquipmentTransactionSchema, error) {
			equips++
			if len(equipment) != 1 || equipment[0].Code != "mithril_sword" {
				t.Fatalf("unexpected equipment: %v", equipment)
			}
			character.WeaponSlot = "mithril_sword"
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
	}
	movement := MoveOptions{NoTeleport: true}
	prepared, err := prepareTeamEquipment(d, team, movement)
	if err != nil {
		t.Fatal(err)
	}
	result, err := equipTeamMember(d, prepared[0], movement)
	if err != nil {
		t.Fatal(err)
	}
	if equips != 1 || result.WeaponSlot != "mithril_sword" {
		t.Fatalf("equipment = %q, equip calls = %d", result.WeaponSlot, equips)
	}
}

func TestPrepareTeamKeepsUnneededUnequippedItemInInventory(t *testing.T) {
	character := schemas.CharacterSchema{
		Name:              "hero",
		Level:             40,
		Hp:                1000,
		InventoryMaxItems: 100,
		WeaponSlot:        "iron_sword",
	}
	team := []TeamEquipment{{
		Character: character,
		Equipment: map[string]string{"weapon": ""},
	}}
	d := deps{
		characters: func(string) (schemas.CharacterSchema, error) {
			return character, nil
		},
		myActionUnequip: func(_ string, slots []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error) {
			if len(slots) != 1 || slots[0].Slot != "weapon" {
				t.Fatalf("unexpected slots: %v", slots)
			}
			character.WeaponSlot = ""
			character.Inventory = &[]schemas.InventorySlotSchema{{
				Code:     "iron_sword",
				Quantity: 1,
			}}
			return schemas.EquipmentTransactionSchema{Character: character}, nil
		},
	}
	prepared, err := prepareTeamEquipment(d, team, MoveOptions{NoTeleport: true})
	if err != nil {
		t.Fatal(err)
	}
	if prepared[0].Character.WeaponSlot != "" || inventoryItemQuantity(prepared[0].Character, "iron_sword") != 1 {
		t.Fatalf("character = %+v", prepared[0].Character)
	}
}

func TestPrepareTeamDepositsInventoryNeededByAnotherMember(t *testing.T) {
	donor := clearUtilitiesTestCharacter()
	donor.Name = "donor"
	donor.Inventory = &[]schemas.InventorySlotSchema{{
		Code:     "mithril_sword",
		Quantity: 1,
	}}
	receiver := clearUtilitiesTestCharacter()
	receiver.Name = "receiver"
	team := []TeamEquipment{
		{
			Character: donor,
			Equipment: map[string]string{},
		},
		{
			Character: receiver,
			Equipment: map[string]string{"weapon": "mithril_sword"},
		},
	}
	bankItems := []schemas.SimpleItemSchema{}
	deposits := 0
	d := deps{
		characters: func(name string) (schemas.CharacterSchema, error) {
			if name == "donor" {
				return donor, nil
			}
			return receiver, nil
		},
		myBankItems: func() ([]schemas.SimpleItemSchema, error) {
			return bankItems, nil
		},
		myActionBankDepositItem: func(name string, items []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error) {
			deposits++
			if name != "donor" || len(items) != 1 || items[0].Code != "mithril_sword" {
				t.Fatalf("unexpected deposit from %s: %v", name, items)
			}
			bankItems = append(bankItems, items...)
			donor.Inventory = nil
			return schemas.BankItemTransactionSchema{Character: donor}, nil
		},
	}
	prepared, err := prepareTeamEquipment(d, team, MoveOptions{NoTeleport: true})
	if err != nil {
		t.Fatal(err)
	}
	if deposits != 1 || prepared[0].Character.Inventory != nil {
		t.Fatalf("donor inventory = %v, deposits = %d", prepared[0].Character.Inventory, deposits)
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
	result, err := releaseTeamEquipment(d, member, nil, false, MoveOptions{
		NoTeleport: true,
	})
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
		result[i].Character, err = equipTeamMember(d, result[i], movement)
		if err != nil {
			t.Fatal(err)
		}
	}
	if result[0].Character.WeaponSlot != "copper_dagger" || result[1].Character.WeaponSlot != "iron_sword" {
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
