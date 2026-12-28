package routine

import (
	"fmt"

	"github.com/br-lemes/golem/pkg/schemas"
	"golang.org/x/sync/errgroup"
)

type TeamEquipment struct {
	Character schemas.CharacterSchema
	Equipment map[string]string
}

func PrepareTeamEquipment(team []TeamEquipment, movement MoveOptions) ([]schemas.CharacterSchema, error) {
	// +gocover:ignore:block production wrapper over tested implementation
	return prepareTeamEquipment(defaultDeps, team, movement)
}

func prepareTeamEquipment(d deps, team []TeamEquipment, movement MoveOptions) ([]schemas.CharacterSchema, error) {
	characters := make([]schemas.CharacterSchema, len(team))
	var group errgroup.Group
	for i, member := range team {
		group.Go(func() error {
			character, err := releaseTeamEquipment(d, member, movement)
			if err != nil {
				return err
			}
			characters[i] = character
			return nil
		})
	}
	err := group.Wait()
	if err != nil {
		return nil, err
	}
	return characters, nil
}

func releaseTeamEquipment(d deps, member TeamEquipment, movement MoveOptions) (schemas.CharacterSchema, error) {
	character, err := d.characters(member.Character.Name)
	if err != nil {
		return character, fmt.Errorf("refresh %s: %w", member.Character.Name, err)
	}
	character, err = deposit(d, character, DepositOptions{Movement: movement})
	if err != nil {
		return character, fmt.Errorf("prepare equipment for %s: %w", member.Character.Name, err)
	}
	slots := teamUnequips(character, member.Equipment)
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
			return character, fmt.Errorf("not enough inventory space to unequip %s", character.Name)
		}
		transaction, err := d.myActionUnequip(character.Name, slots)
		if err != nil {
			return character, fmt.Errorf("unequip %s: %w", character.Name, err)
		}
		character = transaction.Character
		character, err = deposit(d, character, DepositOptions{
			Movement: movement,
		})
		if err != nil {
			return character, fmt.Errorf("deposit equipment for %s: %w", character.Name, err)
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

func teamUnequips(character schemas.CharacterSchema, desired map[string]string) []schemas.UnequipSchema {
	current := map[string]string{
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
	slots := make([]schemas.UnequipSchema, 0)
	for slot, code := range current {
		if code != "" && code != desired[slot] {
			slots = append(slots, schemas.UnequipSchema{Slot: slot})
		}
	}
	return slots
}
