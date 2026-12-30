package routine

import (
	"fmt"
	"maps"
	"slices"

	"github.com/br-lemes/golem/pkg/fight/group"
	"github.com/br-lemes/golem/pkg/schemas"
	"golang.org/x/sync/errgroup"
)

type TeamEquipment struct {
	Character schemas.CharacterSchema
	Equipment map[string]string
}

func PrepareTeamEquipment(team []TeamEquipment, movement MoveOptions) ([]TeamEquipment, error) {
	// +gocover:ignore:block production wrapper over tested implementation
	return prepareTeamEquipment(defaultDeps, team, movement)
}

func prepareTeamEquipment(d deps, team []TeamEquipment, movement MoveOptions) ([]TeamEquipment, error) {
	prepared := make([]TeamEquipment, len(team))
	var group errgroup.Group
	for i, member := range team {
		group.Go(func() error {
			character, err := d.characters(member.Character.Name)
			if err != nil {
				return fmt.Errorf("refresh %s: %w", member.Character.Name, err)
			}
			prepared[i] = TeamEquipment{
				Character: character,
				Equipment: planTeamSlots(character, member.Equipment),
			}
			return nil
		})
	}
	err := group.Wait()
	if err != nil {
		return nil, err
	}
	if !teamNeedsPreparation(prepared) {
		return prepared, nil
	}
	var bank []schemas.SimpleItemSchema
	if teamNeedsEquipment(prepared) {
		bank, err = d.myBankItems()
		if err != nil {
			return nil, err
		}
	}
	var plans [][]schemas.UnequipSchema
	deposited := make([]bool, len(prepared))
	for {
		plans, err = planTeamEquipment(prepared, bank)
		if err == nil {
			break
		}
		shortage, ok := err.(*teamStockError)
		if !ok {
			return nil, err
		}
		index := teamInventorySupplier(prepared, deposited, shortage.code)
		if index < 0 {
			return nil, err
		}
		character, depositErr := deposit(d, prepared[index].Character, DepositOptions{
			Movement: movement,
		})
		if depositErr != nil {
			return nil, fmt.Errorf("deposit equipment for %s: %w", prepared[index].Character.Name, depositErr)
		}
		prepared[index].Character = character
		deposited[index] = true
		bank, err = d.myBankItems()
		if err != nil {
			return nil, err
		}
	}
	depositReleases := teamReleaseDeposits(prepared, plans, bank)
	var releaseGroup errgroup.Group
	for i := range prepared {
		releaseGroup.Go(func() error {
			character, err := releaseTeamEquipment(d, prepared[i], plans[i], depositReleases[i], movement)
			if err != nil {
				return err
			}
			prepared[i].Character = character
			return nil
		})
	}
	err = releaseGroup.Wait()
	if err != nil {
		return nil, err
	}
	return prepared, nil
}

func releaseTeamEquipment(d deps, member TeamEquipment, slots []schemas.UnequipSchema, depositItems bool, movement MoveOptions) (schemas.CharacterSchema, error) {
	character := member.Character
	var err error
	if len(slots) > 0 {
		needed := make([]schemas.EquipSchema, 0, len(slots))
		for _, slot := range slots {
			needed = append(needed, schemas.EquipSchema{Slot: slot.Slot})
		}
		loss := equipmentHPLoss(character, needed)
		if loss > 0 && loss >= character.Hp {
			character, err = hp(d, character, HpOptions{
				MinHP:   loss + 1,
				UseFood: true,
			})
			if err != nil {
				return character, fmt.Errorf("prepare equipment for %s: %w", character.Name, err)
			}
		}
		if InventorySpace(character) < len(slots) {
			character, err = deposit(d, character, DepositOptions{
				Movement: movement,
			})
			if err != nil {
				return character, fmt.Errorf("prepare equipment for %s: %w", character.Name, err)
			}
			if InventorySpace(character) < len(slots) {
				return character, fmt.Errorf("not enough inventory space to unequip %s", character.Name)
			}
		}
		transaction, err := d.myActionUnequip(character.Name, slots)
		if err != nil {
			return character, fmt.Errorf("unequip %s: %w", character.Name, err)
		}
		character = transaction.Character
		if depositItems {
			character, err = deposit(d, character, DepositOptions{
				Movement: movement,
			})
			if err != nil {
				return character, fmt.Errorf("deposit equipment for %s: %w", character.Name, err)
			}
		}
	}
	utilitySlots := changedUtilitySlots(character, teamUtilities(member.Equipment))
	if len(utilitySlots) > 0 {
		character, err = clearUtilities(d, character, utilitySlots, movement)
		if err != nil {
			return character, fmt.Errorf("clear utilities for %s: %w", character.Name, err)
		}
	}
	return character, nil
}

func EquipTeamMember(member TeamEquipment, movement MoveOptions) (schemas.CharacterSchema, error) {
	// +gocover:ignore:block production wrapper over tested implementation
	return equipTeamMember(defaultDeps, member, movement)
}

func equipTeamMember(d deps, member TeamEquipment, movement MoveOptions) (schemas.CharacterSchema, error) {
	equipments := make([]schemas.EquipSchema, 0, len(member.Equipment))
	for slot, code := range member.Equipment {
		if code != "" && slot != "utility1" && slot != "utility2" {
			equipments = append(equipments, schemas.EquipSchema{
				Code: code,
				Slot: slot,
			})
		}
	}
	character, err := equip(d, member.Character.Name, equipments, EquipOptions{
		Movement:  movement,
		Utilities: teamUtilities(member.Equipment),
	})
	if err != nil {
		return character, fmt.Errorf("equip %s: %w", member.Character.Name, err)
	}
	return character, nil
}

func teamUtilities(equipment map[string]string) map[string]string {
	utilities := make(map[string]string, 2)
	for _, slot := range []string{"utility1", "utility2"} {
		code, ok := equipment[slot]
		if ok {
			utilities[slot] = code
		}
	}
	return utilities
}

func teamCurrentEquipment(character schemas.CharacterSchema) map[string]string {
	return map[string]string{
		"weapon":     character.WeaponSlot,
		"shield":     character.ShieldSlot,
		"helmet":     character.HelmetSlot,
		"body_armor": character.BodyArmorSlot,
		"leg_armor":  character.LegArmorSlot,
		"boots":      character.BootsSlot,
		"ring1":      character.Ring1Slot,
		"ring2":      character.Ring2Slot,
		"amulet":     character.AmuletSlot,
		"artifact1":  character.Artifact1Slot,
		"artifact2":  character.Artifact2Slot,
		"artifact3":  character.Artifact3Slot,
		"rune":       character.RuneSlot,
	}
}

func teamNeedsEquipment(team []TeamEquipment) bool {
	for _, member := range team {
		current := teamCurrentEquipment(member.Character)
		for slot, code := range current {
			desired := member.Equipment[slot]
			if desired != "" && desired != code {
				return true
			}
		}
	}
	return false
}

func teamNeedsPreparation(team []TeamEquipment) bool {
	for _, member := range team {
		current := teamCurrentEquipment(member.Character)
		for slot, code := range current {
			if code != member.Equipment[slot] {
				return true
			}
		}
		if len(changedUtilitySlots(member.Character, teamUtilities(member.Equipment))) > 0 {
			return true
		}
	}
	return false
}

func teamMemberRequirements(member TeamEquipment) map[string]int {
	required := make(map[string]int)
	for slot, code := range teamCurrentEquipment(member.Character) {
		desired := member.Equipment[slot]
		if desired != "" && desired != code {
			required[desired]++
		}
	}
	return required
}

func teamEquipmentRequirements(team []TeamEquipment) map[string]int {
	required := make(map[string]int)
	for _, member := range team {
		for code, count := range teamMemberRequirements(member) {
			required[code] += max(0, count-inventoryItemQuantity(member.Character, code))
		}
	}
	return required
}

type teamStockError struct {
	code      string
	required  int
	available int
}

func (err *teamStockError) Error() string {
	return fmt.Sprintf("insufficient team equipment: %s requires %d, but only %d are available", err.code, err.required, err.available)
}

func teamInventorySupplier(team []TeamEquipment, deposited []bool, code string) int {
	for i, member := range team {
		if deposited[i] {
			continue
		}
		own := teamMemberRequirements(member)[code]
		if inventoryItemQuantity(member.Character, code) > own {
			return i
		}
	}
	return -1
}

func teamReleaseDeposits(team []TeamEquipment, plans [][]schemas.UnequipSchema, bank []schemas.SimpleItemSchema) []bool {
	available := make(map[string]int)
	for _, item := range bank {
		available[item.Code] += item.Quantity
	}
	required := teamEquipmentRequirements(team)
	deposits := make([]bool, len(team))
	for i, slots := range plans {
		current := teamCurrentEquipment(team[i].Character)
		for _, slot := range slots {
			code := current[slot.Slot]
			if available[code] < required[code] {
				deposits[i] = true
				available[code]++
			}
		}
	}
	return deposits
}

func planTeamEquipment(team []TeamEquipment, bank []schemas.SimpleItemSchema) ([][]schemas.UnequipSchema, error) {
	available := make(map[string]int)
	for _, item := range bank {
		available[item.Code] += item.Quantity
	}
	required := teamEquipmentRequirements(team)
	plans := make([][]schemas.UnequipSchema, len(team))
	type candidate struct {
		member int
		slot   string
		code   string
	}
	var candidates []candidate
	for i, member := range team {
		current := teamCurrentEquipment(member.Character)
		for _, slot := range slices.Sorted(maps.Keys(current)) {
			code, desired := current[slot], member.Equipment[slot]
			if code == desired {
				continue
			}
			if code == "" {
				continue
			}
			if desired == "" {
				plans[i] = append(plans[i], schemas.UnequipSchema{Slot: slot})
				available[code]++
			} else {
				candidates = append(candidates, candidate{
					member: i,
					slot:   slot,
					code:   code,
				})
			}
		}
	}
	for _, item := range candidates {
		if available[item.code] < required[item.code] {
			plans[item.member] = append(plans[item.member], schemas.UnequipSchema{
				Slot: item.slot,
			})
			available[item.code]++
		}
	}
	for _, code := range slices.Sorted(maps.Keys(required)) {
		if available[code] < required[code] {
			return nil, &teamStockError{
				code:      code,
				required:  required[code],
				available: available[code],
			}
		}
	}
	return plans, nil
}

func planTeamSlots(character schemas.CharacterSchema, desired map[string]string) map[string]string {
	result := maps.Clone(desired)
	if result == nil {
		result = make(map[string]string)
	}
	groups := [][]string{
		{"ring1", "ring2"},
		{"artifact1", "artifact2", "artifact3"},
	}
	current := map[string]string{
		"ring1":     character.Ring1Slot,
		"ring2":     character.Ring2Slot,
		"artifact1": character.Artifact1Slot,
		"artifact2": character.Artifact2Slot,
		"artifact3": character.Artifact3Slot,
		"utility1":  character.Utility1Slot,
		"utility2":  character.Utility2Slot,
	}
	_, hasUtility1 := desired["utility1"]
	_, hasUtility2 := desired["utility2"]
	if hasUtility1 && hasUtility2 && group.UtilitiesInterchangeable(desired["utility1"], desired["utility2"]) {
		groups = append(groups, []string{"utility1", "utility2"})
	}
	for _, group := range groups {
		items := make([]string, 0, len(group))
		for _, slot := range group {
			if desired[slot] != "" {
				items = append(items, desired[slot])
			}
			result[slot] = ""
		}
		for _, slot := range group {
			for i, code := range items {
				if code == current[slot] {
					result[slot] = code
					items = append(items[:i], items[i+1:]...)
					break
				}
			}
		}
		for _, slot := range group {
			if result[slot] == "" && len(items) > 0 {
				result[slot] = items[0]
				items = items[1:]
			}
		}
	}
	return result
}
