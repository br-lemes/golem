package cmd

import (
	"fmt"

	"github.com/br-lemes/golem/pkg/api"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/completion"
	"github.com/br-lemes/golem/pkg/routine"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/utils"
	"github.com/spf13/cobra"
)

var npcSellData struct {
	character     schemas.CharacterSchema
	bankItem      schemas.SimpleItemSchema
	inventoryItem schemas.SimpleItemSchema
	item          *schemas.NPCItemSchema
	movement      routine.MoveOptions
}

type npcSellFlags struct {
	Quantity int `flag:"quantity" shorthand:"q" desc:"Item quantity"`
}

var npcSellOptions npcSellFlags

var npcSellCmd = &cobra.Command{
	Args:  cobra.ExactArgs(2),
	Use:   "sell <name> <code>",
	Short: "sell",
	Long: `sell

Arguments:
  name   Name of your character.
  code   The code of the item.`,
	ValidArgsFunction: completion.CharacterName(1).NPCSell(1).Build(),
	PreRunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		code := args[1]

		flags, err := utils.ReadFlags[npcSellFlags](cmd)
		if err != nil {
			return err
		}
		npcSellOptions = flags
		npcSellData.movement, err = movementOptions(cmd)
		if err != nil {
			return err
		}

		var exists bool
		npcSellData.item, exists = catalog.Npcs().Items().Get(code)
		if npcSellData.item == nil || !exists {
			return fmt.Errorf("invalid item %q: allowed values are %v", args[1], completion.GetNPCSellItems())
		}
		if npcSellData.item.SellPrice == nil || *npcSellData.item.SellPrice <= 0 {
			return fmt.Errorf("item %q does not have a sell price", code)
		}
		if npcSellOptions.Quantity <= 0 {
			return fmt.Errorf("quantity must be greater than 0")
		}
		npcSellData.character, err = api.Characters(name)
		if err != nil {
			return err
		}
		items, err := api.MyBankItems()
		if err != nil {
			return err
		}
		for _, item := range items {
			if item.Code == npcSellData.item.Code {
				npcSellData.bankItem = item
				break
			}
		}
		npcSellData.inventoryItem = schemas.SimpleItemSchema{}
		for _, item := range npcSellInventoryItems() {
			if item.Code == npcSellData.item.Code {
				npcSellData.inventoryItem = schemas.SimpleItemSchema{
					Code:     item.Code,
					Quantity: item.Quantity,
				}
				break
			}
		}
		totalAvailable := npcSellData.bankItem.Quantity + npcSellData.inventoryItem.Quantity
		if totalAvailable < npcSellOptions.Quantity {
			return fmt.Errorf("not enough items: required %d, available %d", npcSellOptions.Quantity, totalAvailable)
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		totalSold := 0
		routine.Cooldown(npcSellData.character)
		for totalSold < npcSellOptions.Quantity {
			remaining := npcSellOptions.Quantity - totalSold
			quantity := min(remaining, routine.SpaceAfterDeposit(npcSellData.character))
			needBank := false
			for _, invItem := range npcSellInventoryItems() {
				if invItem.Code != "" && invItem.Code != npcSellData.item.Code {
					needBank = true
					break
				}
			}
			if needBank || npcSellData.inventoryItem.Quantity < quantity {
				err := npcSellMoveBank()
				if err != nil {
					return err
				}
				err = npcSellDepositAll()
				if err != nil {
					return err
				}
				err = npcSellWithdrawItem(quantity)
				if err != nil {
					return err
				}
			}
			err := npcSellMoveNpc()
			if err != nil {
				return err
			}
			err = npcSellSellItem(quantity)
			if err != nil {
				return err
			}
			totalSold += quantity
		}
		return nil
	},
}

func npcSellInventoryItems() []schemas.InventorySlotSchema {
	if npcSellData.character.Inventory == nil {
		return nil
	}
	return *npcSellData.character.Inventory
}

func npcSellMoveBank() error {
	var err error
	npcSellData.character, err = routine.Move(npcSellData.character, "bank", npcSellData.movement)
	return err
}

func npcSellMoveNpc() error {
	var err error
	npcSellData.character, err = routine.Move(npcSellData.character, npcSellData.item.Npc, npcSellData.movement)
	return err
}

func npcSellDepositAll() error {
	name := npcSellData.character.Name
	items := routine.GetInventoryItems(npcSellData.character, routine.InventoryItemsOptions{
		KeepTravelPotions: true,
	})
	if len(items) > 0 {
		depositData, err := api.MyActionBankDepositItem(name, items)
		if err != nil {
			return err
		}
		npcSellData.character = depositData.Character
	}
	var err error
	npcSellData.character, err = routine.RestockTravelPotion(npcSellData.character, npcSellData.movement)
	return err
}

func npcSellWithdrawItem(quantity int) error {
	name := npcSellData.character.Name
	items := []schemas.SimpleItemSchema{
		{Code: npcSellData.item.Code, Quantity: quantity},
	}
	withdrawData, err := api.MyActionBankWithdrawItem(name, items)
	if err != nil {
		return err
	}
	npcSellData.character = withdrawData.Character
	npcSellData.inventoryItem.Quantity = quantity
	return nil
}

func npcSellSellItem(quantity int) error {
	name := npcSellData.character.Name
	code := npcSellData.item.Code
	sellItem := schemas.SimpleItemSchema{Code: code, Quantity: quantity}
	sellData, err := api.MyActionNPCSell(name, sellItem)
	if err != nil {
		return err
	}
	npcSellData.character = sellData.Character
	npcSellData.inventoryItem.Quantity -= quantity
	return nil
}

func init() {
	npcCmd.AddCommand(npcSellCmd)
	err := utils.RegisterFlags[npcSellFlags](npcSellCmd)
	if err != nil {
		panic(err)
	}
}
