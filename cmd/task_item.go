package cmd

import (
	"fmt"
	"slices"

	"github.com/br-lemes/golem/pkg/api"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/completion"
	"github.com/br-lemes/golem/pkg/routine"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/utils"
	"github.com/spf13/cobra"
)

const tasksCoin = "tasks_coin"

var forbiddenTaskItem = []string{
	"magic_wood",
	"magical_plank",
	"strange_ore",
	"strangold_bar",
}

type taskItemFlags struct {
	CoinBuffer           int  `flag:"coin-buffer" shorthand:"b" default:"3" desc:"Buffer of coins to keep in inventory"`
	MaxCancel            int  `flag:"max-cancel" shorthand:"c" default:"3" desc:"Maximum consecutive task cancellations"`
	CancelMissing        bool `flag:"cancel-missing" desc:"Cancel task if required items are missing in bank"`
	CancelMissingLevel50 bool `flag:"cancel-missing-level-50" desc:"Cancel missing items tasks at level 50"`
	StopMissing          bool `flag:"stop-missing" desc:"Stop instead of gathering missing task items"`
}

var taskItemCmd = &cobra.Command{
	Args:  cobra.ExactArgs(1),
	Use:   "item <name>",
	Short: "Complete item-based tasks continuously",
	Long: `Complete item-based tasks continuously

Arguments:
  name   Name of your character.`,
	ValidArgsFunction: completion.CharacterName(1).Build(),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]

		flags, err := utils.ReadFlags[taskItemFlags](cmd)
		if err != nil {
			return err
		}
		movement, err := movementOptions(cmd)
		if err != nil {
			return err
		}
		cmd.SilenceUsage = true

		character, err := api.Characters(name)
		if err != nil {
			return err
		}
		name = character.Name
		if character.TaskType != "" && character.TaskType != "items" {
			return fmt.Errorf("has another task type: %s %s", character.TaskType, character.Task)
		}
		routine.Cooldown(character)

		cancelsInARow := 0
		for {
			if character.Task == "" {
				character, err = routine.Move(character, "items", movement)
				if err != nil {
					return err
				}
				newTask, err := api.MyActionTaskNew(name)
				if err != nil {
					return err
				}
				character = newTask.Character
			}
			if character.TaskType != "items" {
				return fmt.Errorf("has another task type: %s %s", character.TaskType, character.Task)
			}
			bankItems, err := api.MyBankItems()
			if err != nil {
				return err
			}
			isForbidden := slices.Contains(forbiddenTaskItem, character.Task)
			bankQty := taskItemBankQty(bankItems, character.Task)
			needed := character.TaskTotal - character.TaskProgress
			available := bankQty + taskItemInvQty(character, character.Task)
			if !isForbidden && available < needed {
				character, err = routine.RecoverSellOrders(character, character.Task, needed-available, movement)
				if err != nil {
					return err
				}
				bankItems, err = api.MyBankItems()
				if err != nil {
					return err
				}
				available = taskItemBankQty(bankItems, character.Task) + taskItemInvQty(character, character.Task)
			}
			if !isForbidden && available < needed {
				item, found := catalog.Items().Get(character.Task)
				if found {
					quantity := taskItemCraftQuantity(character, *item, bankItems, needed-available)
					if quantity > 0 {
						err = StartCraftingBot(name, character.Task, quantity, movement)
						if err != nil {
							return err
						}
						character, err = api.Characters(name)
						if err != nil {
							return err
						}
						bankItems, err = api.MyBankItems()
						if err != nil {
							return err
						}
						available = taskItemBankQty(bankItems, character.Task) + taskItemInvQty(character, character.Task)
					}
				}
			}
			task, taskExists := catalog.Tasks().Get(character.Task)
			canCancelMissing := flags.CancelMissing || (flags.CancelMissingLevel50 && taskExists && task.Level == 50)
			if !canCancelMissing && !flags.StopMissing && !isForbidden && available < needed {
				var gathered bool
				character, gathered, err = routine.GatherItem(character, character.Task, needed-available, movement)
				if err != nil {
					return err
				}
				if gathered {
					bankItems, err = api.MyBankItems()
					if err != nil {
						return err
					}
					available = taskItemBankQty(bankItems, character.Task) + taskItemInvQty(character, character.Task)
				}
			}
			if !canCancelMissing && !isForbidden && available < needed {
				return fmt.Errorf("missing item: %s (have %d, need %d)", character.Task, available, needed)
			}
			if !isForbidden && available >= needed {
				cancelsInARow = 0
				for character.TaskProgress < character.TaskTotal {
					remaining := character.TaskTotal - character.TaskProgress
					taskQuantity := taskItemInvQty(character, character.Task)
					toTrade := min(remaining, taskQuantity)
					if taskQuantity == 0 {
						space := routine.SpaceAfterDeposit(character) - flags.CoinBuffer
						toTrade = min(remaining, max(0, space))
						character, err = routine.Move(character, "bank", movement)
						if err != nil {
							return err
						}
						if character.Inventory != nil && len(*character.Inventory) > 0 {
							items := make([]schemas.SimpleItemSchema, 0, len(*character.Inventory))
							for _, item := range *character.Inventory {
								if item.Code == "" || item.Quantity <= 0 {
									continue
								}
								items = append(items, schemas.SimpleItemSchema{
									Code:     item.Code,
									Quantity: item.Quantity,
								})
							}
							items = routine.KeepTravelReserve(character, items)
							if len(items) > 0 {
								bankData, err := api.MyActionBankDepositItem(name, items)
								if err != nil {
									return err
								}
								character = bankData.Character
							}
							character, err = routine.RestockTravelPotion(character, movement)
							if err != nil {
								return err
							}
						}
						bankItems, err = api.MyBankItems()
						if err != nil {
							return err
						}
						withdraw := []schemas.SimpleItemSchema{
							{Code: character.Task, Quantity: toTrade},
						}
						coinsInBank := taskItemBankQty(bankItems, tasksCoin)
						if flags.CoinBuffer > 0 && coinsInBank > 0 {
							withdraw = append(withdraw, schemas.SimpleItemSchema{
								Code:     tasksCoin,
								Quantity: min(flags.CoinBuffer, coinsInBank),
							})
						}
						bankData, err := api.MyActionBankWithdrawItem(name, withdraw)
						if err != nil {
							return err
						}
						character = bankData.Character
					}
					character, err = routine.Move(character, "items", movement)
					if err != nil {
						return err
					}
					trade, err := api.MyActionTaskTrade(name, schemas.SimpleItemSchema{
						Code:     character.Task,
						Quantity: toTrade,
					})
					if err != nil {
						return err
					}
					character = trade.Character
				}
				character, err = routine.Move(character, "items", movement)
				if err != nil {
					return err
				}
				reward, err := api.MyActionTaskComplete(name)
				if err != nil {
					return err
				}
				character = reward.Character
				continue
			}
			if cancelsInARow >= flags.MaxCancel {
				return fmt.Errorf("reached %d consecutive task cancellations", flags.MaxCancel)
			}
			if taskItemInvQty(character, tasksCoin) < 1 {
				character, err = routine.Move(character, "bank", movement)
				if err != nil {
					return err
				}
				bankData, err := api.MyActionBankWithdrawItem(name, []schemas.SimpleItemSchema{
					{Code: tasksCoin, Quantity: flags.CoinBuffer},
				})
				if err != nil {
					return err
				}
				character = bankData.Character
			}
			character, err = routine.Move(character, "items", movement)
			if err != nil {
				return err
			}
			cancel, err := api.MyActionTaskCancel(name)
			if err != nil {
				return err
			}
			character = cancel.Character
			cancelsInARow++
		}
	},
}

func taskItemCraftQuantity(character schemas.CharacterSchema, item schemas.ItemSchema, bankItems []schemas.SimpleItemSchema, missing int) int {
	if missing <= 0 || !isCraftable(item) {
		return 0
	}
	level, ok := utils.GetCharacterCraftingSkillLevel(character, *item.Craft.Skill)
	if !ok || level < *item.Craft.Level {
		return 0
	}
	inventory := make(map[string]int)
	for _, bankItem := range bankItems {
		inventory[bankItem.Code] += bankItem.Quantity
	}
	if character.Inventory != nil {
		for _, slot := range *character.Inventory {
			inventory[slot.Code] += slot.Quantity
		}
	}
	output := *item.Craft.Quantity
	quantity := ((missing + output - 1) / output) * output
	if craftingCapacity(item, inventory) < quantity {
		return 0
	}
	return quantity
}

func taskItemBankQty(items []schemas.SimpleItemSchema, code string) int {
	for _, item := range items {
		if item.Code == code {
			return item.Quantity
		}
	}
	return 0
}

func taskItemInvQty(character schemas.CharacterSchema, code string) int {
	if character.Inventory == nil {
		return 0
	}
	total := 0
	for _, slot := range *character.Inventory {
		if slot.Code == code {
			total += slot.Quantity
		}
	}
	return total
}

func init() {
	taskCmd.AddCommand(taskItemCmd)
	err := utils.RegisterFlags[taskItemFlags](taskItemCmd)
	if err != nil {
		panic(err)
	}
}
