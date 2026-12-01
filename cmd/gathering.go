package cmd

import (
	"fmt"
	"slices"

	"github.com/br-lemes/golem/pkg/api"
	"github.com/br-lemes/golem/pkg/best"
	"github.com/br-lemes/golem/pkg/cache"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/completion"
	"github.com/br-lemes/golem/pkg/routine"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/stock"
	"github.com/br-lemes/golem/pkg/utils"
	"github.com/spf13/cobra"
)

type gatheringFlags struct {
	Quantity int      `flag:"quantity" shorthand:"q" desc:"Number of gathering actions (0 for infinite)"`
	Level    int      `flag:"level" shorthand:"l" desc:"Stop when the gathering skill reaches this level (0 for infinite)"`
	Stock    []string `flag:"stock" shorthand:"s" desc:"Stop when the selected stock objectives are reached; use without a value for all related stocks"`
}

var gatheringCmd = &cobra.Command{
	Args:  cobra.ExactArgs(2),
	Use:   "gathering <name> <code>",
	Short: "Gather resources continuously",
	Long: `Gather resources continuously

Arguments:
  name   Name of your character.
  code   The code of the resource.`,
	ValidArgsFunction: completion.CharacterName(1).Resource(1).Build(),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		code := args[1]
		flags, err := utils.ReadFlags[gatheringFlags](cmd)
		if err != nil {
			return err
		}
		movement, err := movementOptions(cmd)
		if err != nil {
			return err
		}
		resource, found := catalog.Resources.Get(code)
		if !found {
			return fmt.Errorf("resource %s not found", code)
		}
		cmd.SilenceUsage = true

		character, err := api.Characters(name)
		if err != nil {
			return err
		}
		name = character.Name

		skillLevel, _ := utils.GetCharacterGatheringSkillLevel(character, resource.Skill)
		if skillLevel < resource.Level {
			return fmt.Errorf("character %s level too low. Required: %d, Current %d", name, resource.Level, skillLevel)
		}
		if flags.Quantity < 0 {
			return fmt.Errorf("quantity must not be negative")
		}
		if flags.Level < 0 {
			return fmt.Errorf("level must not be negative")
		}
		if flags.Level > 0 {
			if flags.Level <= skillLevel {
				return fmt.Errorf("level must be greater than current level %d", skillLevel)
			}
			maxResourceLevel := min(resource.Level+11, 50)
			if flags.Level > maxResourceLevel {
				return fmt.Errorf("level %d cannot be reached while gathering %s; this resource grants XP up to level %d", flags.Level, code, maxResourceLevel)
			}
		}
		stockCodes, err := gatheringStockCodes(resource, flags.Stock)
		if err != nil {
			return err
		}
		equipments, err := best.FindEquipmentSchemas(character, best.EquipmentOptions{
			UniqueAdeptRing: true,
			Priorities:      best.GatheringPriorities(character, resource),
		})
		if err != nil {
			return err
		}
		routine.Cooldown(character)
		character, err = routine.Equip(name, equipments, routine.EquipOptions{
			Movement:       movement,
			ClearUtilities: true,
		})
		if err != nil {
			return err
		}

		for actions := 0; flags.Quantity == 0 || actions < flags.Quantity; actions++ {
			if flags.Level > 0 {
				skillLevel, _ = utils.GetCharacterGatheringSkillLevel(character, resource.Skill)
				if skillLevel >= flags.Level {
					break
				}
			}
			if len(stockCodes) > 0 {
				complete, err := gatheringStockComplete(stockCodes)
				if err != nil {
					return err
				}
				if complete {
					break
				}
			}
			character, err = routine.Inventory(character, []string{}, movement)
			if err != nil {
				return err
			}

			_, err = routine.Move(character, code, movement)
			if err != nil {
				return err
			}

			skill, err := api.MyActionGathering(name)
			if err != nil {
				return err
			}

			character = skill.Character
		}
		return nil
	},
}

func gatheringStockCodes(resource *schemas.ResourceSchema, requested []string) ([]string, error) {
	drops := make([]string, 0, len(resource.Drops))
	for _, drop := range resource.Drops {
		drops = append(drops, drop.Code)
	}
	configured := cache.ListStocks()
	all := len(requested) == 1 && requested[0] == "all"
	if all {
		requested = nil
		for _, item := range configured {
			if item.Enabled && item.Mode != "" && slices.Contains(drops, item.Code) {
				requested = append(requested, item.Code)
			}
		}
		if len(requested) == 0 {
			return nil, fmt.Errorf("no stock is configured for resource %s", resource.Code)
		}
	}
	result := make([]string, 0, len(requested))
	for _, code := range requested {
		if code == "all" || !slices.Contains(drops, code) {
			return nil, fmt.Errorf("item %s is not a drop from resource %s", code, resource.Code)
		}
		found := false
		for _, item := range configured {
			if item.Code == code && item.Enabled && item.Mode != "" {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("stock is not configured for %s", code)
		}
		result = append(result, code)
	}
	return result, nil
}

func gatheringStockComplete(codes []string) (bool, error) {
	overview, err := stock.Overview(cache.ListStocks(), codes, false)
	if err != nil {
		return false, err
	}
	for _, code := range codes {
		if overview[code].Needed > 0 {
			return false, nil
		}
	}
	return true, nil
}

func gatheringStockCompletion(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return completion.UniqueList(func() []string {
		return gatheringDropCodes(args)
	})(cmd, args, toComplete)
}

func gatheringDropCodes(args []string) []string {
	codes := map[string]bool{}
	if len(args) > 1 {
		resource, found := catalog.Resources.Get(args[1])
		if found {
			for _, drop := range resource.Drops {
				codes[drop.Code] = true
			}
		}
	}
	if len(codes) == 0 {
		for _, resource := range catalog.Resources.All() {
			for _, drop := range resource.Drops {
				codes[drop.Code] = true
			}
		}
	}
	result := make([]string, 0, len(codes))
	for code := range codes {
		result = append(result, code)
	}
	slices.Sort(result)
	return result
}

func init() {
	rootCmd.AddCommand(gatheringCmd)
	err := utils.RegisterFlags[gatheringFlags](gatheringCmd)
	if err != nil {
		panic(err)
	}
	gatheringCmd.Flags().Lookup("stock").NoOptDefVal = "all"
	err = gatheringCmd.RegisterFlagCompletionFunc("stock", gatheringStockCompletion)
	if err != nil {
		panic(err)
	}
}
