package routine

import (
	"fmt"

	"github.com/br-lemes/golem/pkg/schemas"
)

type BankOptions struct {
	Movement        MoveOptions
	Utility1        string
	Utility2        string
	FoodReserve     int
	Utility1Reserve int
	Utility2Reserve int
	Utility1Limit   int
	Utility2Limit   int
	Utility1Minimum int
	Utility2Minimum int
	Food            string // "" = disabled; "auto" = best available; otherwise, code
	FoodOnly        bool
	NoFood          bool
}

func Bank(character schemas.CharacterSchema, opts BankOptions) (schemas.CharacterSchema, error) {
	//+gocover:ignore:block production wrapper over tested implementation
	return bank(defaultDeps, character, opts)
}

func bank(d deps, character schemas.CharacterSchema, opts BankOptions) (schemas.CharacterSchema, error) {
	if opts.Utility1Limit < 0 || opts.Utility2Limit < 0 || opts.Utility1Minimum < 0 || opts.Utility2Minimum < 0 {
		return character, fmt.Errorf("utility limits and minimums must not be negative")
	}
	for _, slot := range utilitySlots(character, opts) {
		if slot.limit < 1 || slot.limit > utilityMaxStack || (slot.code != "" && slot.minimum > slot.limit) {
			return character, fmt.Errorf("invalid utility policy for %s", slot.slot)
		}
	}
	var err error
	character, err = utilityInventoryRestock(d, character, opts)
	if err != nil {
		return character, err
	}
	foodReserve := opts.FoodReserve
	if opts.Food == "" || opts.NoFood {
		foodReserve = 0
	} else if foodReserve == 0 {
		foodReserve = DefaultFoodReserve
	}
	plan, err := PlanInventory(character, opts.Movement.NoTeleport, foodReserve, opts.Utility1Reserve, opts.Utility2Reserve)
	if err != nil {
		return character, err
	}
	bankItems, err := d.myBankItems()
	if err != nil {
		return character, err
	}
	bankQty := map[string]int{}
	for _, item := range bankItems {
		bankQty[item.Code] += item.Quantity
	}
	needsUtility, err := utilityCheck(character, opts, bankQty)
	if err != nil {
		return character, err
	}
	needsFood := !opts.NoFood && foodCheck(character, opts.Food, opts.FoodOnly, bankQty)
	needsSpace := totalItems(character)+5 >= character.InventoryMaxItems
	needsReserve := needsUtilityReserve(character, opts, plan)
	atBank := characterAtBank(character)
	needsTravel := atBank && !opts.Movement.NoTeleport && needsTravelPotions(character, bankQty)
	if atBank {
		needsUtility = needsUtility || needsUtilityTopUp(character, opts, bankQty)
		needsFood = needsFood || needsFoodTopUp(character, opts, plan, bankQty)
	}
	if !needsSpace && !needsUtility && !needsFood && !needsReserve && !needsTravel {
		return character, nil
	}
	character, err = move(d, character, "bank", opts.Movement)
	if err != nil {
		return character, err
	}
	items := GetInventoryItems(character, InventoryItemsOptions{
		KeepTravelPotions: true,
	})
	if len(items) > 0 {
		depositData, err := d.myActionBankDepositItem(character.Name, items)
		if err != nil {
			return character, err
		}
		character = depositData.Character
		for _, item := range items {
			bankQty[item.Code] += item.Quantity
		}
	}
	character, err = trimUtilityLimits(d, character, opts, bankQty)
	if err != nil {
		return character, err
	}
	foodTarget := plan.FoodQuantity
	reserve1 := plan.Utility1ReserveQuantity
	reserve2 := plan.Utility2ReserveQuantity
	character, err = utilityRestock(d, character, opts, bankQty, reserve1, reserve2)
	if err != nil {
		return character, err
	}
	err = validateUtilityMinimums(character, opts)
	if err != nil {
		return character, err
	}
	if !opts.NoFood {
		character, err = foodRestock(d, character, opts.Food, bankQty, opts.FoodOnly, foodTarget)
		if err != nil {
			return character, err
		}
	}
	return restockTravelPotion(d, character, opts.Movement)
}

func needsUtilityTopUp(character schemas.CharacterSchema, opts BankOptions, bankQty map[string]int) bool {
	for _, slot := range utilitySlots(character, opts) {
		if slot.code != "" && bankQty[slot.code] > 0 && (slot.curCode != slot.code || slot.curQty < slot.limit) {
			return true
		}
	}
	return false
}

func needsFoodTopUp(character schemas.CharacterSchema, opts BankOptions, plan InventoryPlan, bankQty map[string]int) bool {
	if opts.NoFood || opts.Food == "" || foodCurrentQty(character) >= plan.FoodQuantity {
		return false
	}
	candidates := foodCandidates(character, opts.Food, bankQty)
	return len(candidates) > 0 && (!opts.FoodOnly || candidates[0] == opts.Food)
}

func needsTravelPotions(character schemas.CharacterSchema, bankQty map[string]int) bool {
	for _, code := range reservedTravelPotionCodes {
		if inventoryItemQuantity(character, code) < 1 && bankQty[code] > 0 {
			return true
		}
	}
	return false
}

func needsUtilityReserve(character schemas.CharacterSchema, opts BankOptions, plan InventoryPlan) bool {
	if !characterAtBank(character) {
		return false
	}
	utility1Missing := opts.Utility1 != "" && inventoryItemQuantity(character, opts.Utility1) < plan.Utility1ReserveQuantity
	utility2Missing := opts.Utility2 != "" && inventoryItemQuantity(character, opts.Utility2) < plan.Utility2ReserveQuantity
	return utility1Missing || utility2Missing
}
