package routine

import (
	"fmt"

	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/schemas"
)

const utilityMaxStack = 100
const utilityMinThreshold = 10

type utilitySlot struct {
	slot    string
	code    string
	curCode string
	curQty  int
	limit   int
	minimum int
	strict  bool
}

type pendingUtility struct {
	slot      string
	remaining int
}

func clearUtilities(d deps, character schemas.CharacterSchema, slots []string, movement MoveOptions) (schemas.CharacterSchema, error) {
	pending := make([]pendingUtility, 0, len(slots))
	for _, slot := range slots {
		code := character.Utility1Slot
		quantity := character.Utility1SlotQuantity
		if slot == "utility2" {
			code = character.Utility2Slot
			quantity = character.Utility2SlotQuantity
		}
		if code == "" || quantity <= 0 {
			continue
		}
		pending = append(pending, pendingUtility{
			slot:      slot,
			remaining: quantity,
		})
	}
	for {
		total := 0
		for _, item := range pending {
			total += item.remaining
		}
		if total == 0 {
			return character, nil
		}
		space := InventorySpace(character)
		if space == 0 {
			var err error
			character, err = deposit(d, character, DepositOptions{
				Movement: movement,
			})
			if err != nil {
				return character, err
			}
			space = InventorySpace(character)
			if space == 0 {
				return character, fmt.Errorf("inventory has no space to clear utilities")
			}
		}
		unequips := make([]schemas.UnequipSchema, 0, len(pending))
		used := 0
		for index := range pending {
			if used == space {
				break
			}
			if pending[index].remaining == 0 {
				continue
			}
			quantity := min(pending[index].remaining, space-used)
			unequips = append(unequips, schemas.UnequipSchema{
				Slot:     pending[index].slot,
				Quantity: &quantity,
			})
			used += quantity
		}
		result, err := d.myActionUnequip(character.Name, unequips)
		if err != nil {
			return character, err
		}
		character = result.Character
		for _, unequip := range unequips {
			for index := range pending {
				if pending[index].slot == unequip.Slot {
					pending[index].remaining -= *unequip.Quantity
				}
			}
		}
		character, err = deposit(d, character, DepositOptions{
			Movement: movement,
		})
		if err != nil {
			return character, err
		}
	}
}

func utilitySlots(character schemas.CharacterSchema, opts BankOptions) []*utilitySlot {
	slots := []*utilitySlot{
		{
			slot:    "utility1",
			code:    opts.Utility1,
			curCode: character.Utility1Slot,
			curQty:  character.Utility1SlotQuantity,
			limit:   utilityMaxStack,
			minimum: utilityMinThreshold,
		},
		{
			slot:    "utility2",
			code:    opts.Utility2,
			curCode: character.Utility2Slot,
			curQty:  character.Utility2SlotQuantity,
			limit:   utilityMaxStack,
			minimum: utilityMinThreshold,
		},
	}
	for i, policy := range [2]struct{ limit, minimum int }{
		{opts.Utility1Limit, opts.Utility1Minimum},
		{opts.Utility2Limit, opts.Utility2Minimum},
	} {
		if policy.limit > 0 {
			slots[i].limit = policy.limit
		}
		if policy.minimum > 0 {
			slots[i].minimum = policy.minimum
			slots[i].strict = true
		}
	}
	return slots
}

func utilityCheck(character schemas.CharacterSchema, opts BankOptions, bankQty map[string]int) (bool, error) {
	slots := utilitySlots(character, opts)
	var needsAttention []*utilitySlot
	for _, s := range slots {
		if s.code == "" {
			continue
		}
		if s.curCode == s.code && s.curQty > s.limit {
			return true, nil
		}
		if s.curCode != s.code || s.curQty < s.minimum {
			needsAttention = append(needsAttention, s)
		}
	}
	if len(needsAttention) == 0 {
		return false, nil
	}
	predicted := func(s *utilitySlot) int {
		current := 0
		if s.curCode == s.code {
			current = s.curQty
		} else {
			current = inventoryItemQuantity(character, s.code)
		}
		return current + bankQty[s.code]
	}
	err := checkDepleted(opts.Utility1, opts.Utility2, slots, predicted)
	if err != nil {
		return false, err
	}
	for _, s := range needsAttention {
		if s.strict && predicted(s) < s.minimum {
			return false, fmt.Errorf("utility %s in %s needs at least %d for one fight", s.code, s.slot, s.minimum)
		}
	}
	for _, s := range needsAttention {
		if bankQty[s.code] > 0 || (s.curCode != s.code && inventoryItemQuantity(character, s.code) > 0) {
			return true, nil
		}
		console.Printf("  No %s available in bank to fill %s\n", s.code, s.slot)
	}
	return false, nil
}

func checkDepleted(utility1, utility2 string, slots []*utilitySlot, qty func(*utilitySlot) int) error {
	if utility1 != "" && utility2 != "" && utility1 == utility2 {
		if qty(slots[0])+qty(slots[1]) == 0 {
			return fmt.Errorf("utility %s depleted", utility1)
		}
		return nil
	}
	for _, s := range slots {
		if s.code == "" {
			continue
		}
		if qty(s) == 0 {
			return fmt.Errorf("utility %s depleted in %s", s.code, s.slot)
		}
	}
	return nil
}

func utilityRestock(d deps, character schemas.CharacterSchema, opts BankOptions, bankQty map[string]int, reserve1, reserve2 int) (schemas.CharacterSchema, error) {
	slots := utilitySlots(character, opts)
	reserveQuantities := []int{reserve1, reserve2}
	for _, s := range slots {
		if s.code == "" || bankQty[s.code] <= 0 {
			continue
		}
		if s.curCode == s.code && s.curQty >= s.limit {
			continue
		}
		if s.curCode != "" && s.curCode != s.code {
			qty := s.curQty
			unequipData, err := d.myActionUnequip(character.Name, []schemas.UnequipSchema{
				{Slot: s.slot, Quantity: &qty},
			})
			if err != nil {
				return character, err
			}
			character = unequipData.Character
			s.curCode = ""
			s.curQty = 0
		}
		remaining := s.limit - s.curQty
		filled := 0
		for remaining > 0 && bankQty[s.code] > 0 {
			freeSpace := character.InventoryMaxItems - totalItems(character)
			if freeSpace <= 0 {
				console.Printf("No inventory space to withdraw more %s for %s\n", s.code, s.slot)
				break
			}
			chunk := min(freeSpace, min(bankQty[s.code], remaining))
			withdrawData, err := d.myActionBankWithdrawItem(character.Name, []schemas.SimpleItemSchema{
				{Code: s.code, Quantity: chunk},
			})
			if err != nil {
				return character, err
			}
			character = withdrawData.Character
			bankQty[s.code] -= chunk
			equipData, err := d.myActionEquip(character.Name, []schemas.EquipSchema{
				{Code: s.code, Quantity: &chunk, Slot: s.slot},
			})
			if err != nil {
				return character, err
			}
			character = equipData.Character
			remaining -= chunk
			filled += chunk
		}
		if remaining > 0 {
			console.Printf("  Only %d/%d %s filled for %s\n", filled, s.limit-s.curQty, s.code, s.slot)
		}
	}
	for index, s := range slots {
		if s.code == "" || reserveQuantities[index] <= 0 || bankQty[s.code] <= 0 {
			continue
		}
		freeSpace := character.InventoryMaxItems - totalItems(character)
		quantity := min(reserveQuantities[index], min(bankQty[s.code], freeSpace))
		if quantity <= 0 {
			continue
		}
		withdrawData, err := d.myActionBankWithdrawItem(character.Name, []schemas.SimpleItemSchema{
			{Code: s.code, Quantity: quantity},
		})
		if err != nil {
			return character, err
		}
		character = withdrawData.Character
		bankQty[s.code] -= quantity
	}
	return character, nil
}

func utilityInventoryRestock(d deps, character schemas.CharacterSchema, opts BankOptions) (schemas.CharacterSchema, error) {
	for _, s := range utilitySlots(character, opts) {
		if s.code == "" || (s.curCode != "" && s.curCode != s.code) {
			continue
		}
		if !characterAtBank(character) && s.curCode == s.code && s.curQty >= s.minimum {
			continue
		}
		quantity := min(s.limit-s.curQty, inventoryItemQuantity(character, s.code))
		if quantity <= 0 {
			continue
		}
		result, err := d.myActionEquip(character.Name, []schemas.EquipSchema{{
			Code:     s.code,
			Quantity: &quantity,
			Slot:     s.slot,
		}})
		if err != nil {
			return character, err
		}
		character = result.Character
	}
	return character, nil
}

func trimUtilityLimits(d deps, character schemas.CharacterSchema, opts BankOptions, bankQty map[string]int) (schemas.CharacterSchema, error) {
	for _, slot := range utilitySlots(character, opts) {
		if slot.code == "" || slot.curCode != slot.code {
			continue
		}
		for excess := slot.curQty - slot.limit; excess > 0; {
			quantity := min(excess, InventorySpace(character))
			if quantity <= 0 {
				return character, fmt.Errorf("not enough inventory space to limit %s", slot.code)
			}
			result, err := d.myActionUnequip(character.Name, []schemas.UnequipSchema{{
				Slot:     slot.slot,
				Quantity: &quantity,
			}})
			if err != nil {
				return character, err
			}
			character = result.Character
			deposit, err := d.myActionBankDepositItem(character.Name, []schemas.SimpleItemSchema{{
				Code:     slot.code,
				Quantity: quantity,
			}})
			if err != nil {
				return character, err
			}
			character = deposit.Character
			bankQty[slot.code] += quantity
			excess -= quantity
		}
	}
	return character, nil
}

func validateUtilityMinimums(character schemas.CharacterSchema, opts BankOptions) error {
	for _, slot := range utilitySlots(character, opts) {
		if slot.code != "" && slot.strict && (slot.curCode != slot.code || slot.curQty < slot.minimum) {
			return fmt.Errorf("utility %s in %s needs at least %d for one fight", slot.code, slot.slot, slot.minimum)
		}
	}
	return nil
}
