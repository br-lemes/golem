package cmd

import (
	"fmt"

	"github.com/br-lemes/golem/pkg/api"
	"github.com/br-lemes/golem/pkg/best/combat"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/completion"
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/parser"
	"github.com/br-lemes/golem/pkg/routine"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/stock"
	"github.com/br-lemes/golem/pkg/utils"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"
)

type bossTargetFlags struct {
	Use1 []string `flag:"use1" desc:"require item[=stock] for the first group member"`
	Use2 []string `flag:"use2" desc:"require item[=stock] for the second group member"`
	Use3 []string `flag:"use3" desc:"require item[=stock] for the third group member"`
}

var bossCmd = &cobra.Command{
	Args:  cobra.RangeArgs(3, 4),
	Use:   "boss <name> <code> <participants>...",
	Short: "Boss fight continuously",
	Long: `Boss fight continuously

Arguments:
  name           Name of your character.
  code           The code of the boss.
  participants   Names of other characters in your account to fight alongside.`,
	ValidArgsFunction: completion.CharacterName(1).Boss(1).CharacterName(2).Build(),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		code := args[1]

		flags, err := utils.ReadFlags[fightFlags](cmd)
		if err != nil {
			return err
		}
		err = fightUtilityLimitsValidate(flags)
		if err != nil {
			return err
		}
		targetFlags, err := utils.ReadFlags[bossTargetFlags](cmd)
		if err != nil {
			return err
		}
		movement, err := movementOptions(cmd)
		if err != nil {
			return err
		}
		err = fightValidate(code, flags, true)
		if err != nil {
			return err
		}
		items, err := bossValidateUses(flags, targetFlags, len(args)-1)
		if err != nil {
			return err
		}
		cmd.SilenceUsage = true
		character, err := api.Characters(name)
		if err != nil {
			return err
		}
		name = character.Name
		participants := args[2:]
		switch len(participants) {
		case 1:
			if participants[0] == name {
				return fmt.Errorf("participants cannot include the main character")
			}
		case 2:
			if participants[0] == participants[1] {
				return fmt.Errorf("participants cannot include the same character twice")
			}
			if participants[0] == name || participants[1] == name {
				return fmt.Errorf("participants cannot include the main character")
			}
		}
		characters, err := api.AccountsCharacters("")
		if err != nil {
			return err
		}
		totalCharacters := len(participants) + 1
		names := append([]string{name}, participants...)
		charMap := make(map[string]schemas.CharacterSchema, totalCharacters)
		for _, character := range characters {
			charMap[character.Name] = character
		}
		_, found := charMap[name]
		if !found {
			return fmt.Errorf("character %s not found", name)
		}
		for _, participant := range participants {
			_, found := charMap[participant]
			if !found {
				return fmt.Errorf("character %s not found", participant)
			}
		}
		team := make([]schemas.CharacterSchema, 0, totalCharacters)
		for _, characterName := range names {
			team = append(team, charMap[characterName])
		}
		if len(items) > 0 {
			bank, err := api.MyBankItems()
			if err != nil {
				return err
			}
			err = bossValidateOwnedItems(items, stock.ItemQuantities(bank, team))
			if err != nil {
				return err
			}
		}
		options := make([]fightOptions, totalCharacters)
		for i, characterName := range names {
			options[i], err = flags.options(i, totalCharacters)
			if err != nil {
				return err
			}
			err = fightOptionsValidate(options[i])
			if err != nil {
				return err
			}
			err = fightFoodValidate(charMap[characterName], options[i])
			if err != nil {
				return err
			}
		}
		boss, _ := catalog.Bosses.Get(code)
		var result combat.TeamResult
		if !flags.NoEquip {
			result, err = combat.FindTeam(team, *boss, combat.FightOptions{
				Without: flags.Without,
				Use:     flags.Use,
				UseByCharacter: [3][]string{
					targetFlags.Use1,
					targetFlags.Use2,
					targetFlags.Use3,
				},
			})
			if err != nil {
				return err
			}
			err = bossApplyCombatResult(result, options, flags)
			if err != nil {
				return err
			}
		}
		equipmentForAnalysis := make([]map[string]string, len(team))
		for i, character := range team {
			if flags.NoEquip {
				equipmentForAnalysis[i] = fightCurrentEquipment(character)
			} else {
				equipmentForAnalysis[i] = result.Characters[i].Equipment
			}
		}
		err = fightAnalyzeUtilities(team, equipmentForAnalysis, options, *boss)
		if err != nil {
			return err
		}
		if flags.Preview {
			preview := fightPreview{
				Monster:    code,
				Characters: make([]fightCharacterPreview, 0, totalCharacters),
			}
			if !flags.NoEquip {
				preview.Winrate = float64(result.Winrate)
			}
			for i, characterName := range names {
				option := options[i]
				plan, err := routine.PlanInventory(charMap[characterName], movement.NoTeleport, option.foodReserve(), option.Utility1Reserve, option.Utility2Reserve)
				if err != nil {
					return err
				}
				preview.Characters = append(preview.Characters, fightPreviewCharacter(characterName, option, plan))
			}
			return console.Auto(preview)
		}

		var equipment []routine.TeamEquipment
		if !flags.NoEquip {
			equipment = make([]routine.TeamEquipment, len(names))
			for i, characterName := range names {
				equipment[i] = routine.TeamEquipment{
					Character: charMap[characterName],
					Equipment: result.Characters[i].Equipment,
				}
			}
			equipment, err = routine.PrepareTeamEquipment(equipment, movement)
			if err != nil {
				return err
			}
			for _, member := range equipment {
				charMap[member.Character.Name] = member.Character
			}
			if flags.UseUtilities {
				bossApplyPlannedUtilities(options, equipment)
			}
		}
		equipTeam := !flags.NoEquip
		for {
			members := make([]schemas.CharacterSchema, len(names))
			for i, characterName := range names {
				members[i] = charMap[characterName]
			}
			var equip func(int) (schemas.CharacterSchema, error)
			if equipTeam {
				equip = func(i int) (schemas.CharacterSchema, error) {
					return routine.EquipTeamMember(equipment[i], movement)
				}
			}
			err := bossPrepareMembers(members, equip, func(i int, character schemas.CharacterSchema) error {
				return prepare(character, *boss, options[i], movement)
			})
			if err != nil {
				return err
			}
			equipTeam = false

			fightResult, err := api.MyActionFight(name, participants)
			if err != nil {
				return fmt.Errorf("error during fight: %w", err)
			}
			for _, character := range fightResult.Characters {
				charMap[character.Name] = character
			}
		}
	},
}

func bossApplyPlannedUtilities(options []fightOptions, equipment []routine.TeamEquipment) {
	for i, member := range equipment {
		first, second := member.Equipment["utility1"], member.Equipment["utility2"]
		if options[i].Utility1 == second && options[i].Utility2 == first && first != second {
			options[i].Utility1Reserve, options[i].Utility2Reserve = options[i].Utility2Reserve, options[i].Utility1Reserve
			options[i].Utility1Limit, options[i].Utility2Limit = options[i].Utility2Limit, options[i].Utility1Limit
			options[i].Utility1Minimum, options[i].Utility2Minimum = options[i].Utility2Minimum, options[i].Utility1Minimum
		}
		options[i].Utility1, options[i].Utility2 = first, second
	}
}

func bossPrepareMembers(members []schemas.CharacterSchema, equip func(int) (schemas.CharacterSchema, error), prepareMember func(int, schemas.CharacterSchema) error) error {
	var group errgroup.Group
	for i, member := range members {
		group.Go(func() error {
			if equip != nil {
				var err error
				member, err = equip(i)
				if err != nil {
					return err
				}
			}
			return prepareMember(i, member)
		})
	}
	return group.Wait()
}

func bossValidateUses(flags fightFlags, targets bossTargetFlags, count int) (parser.ItemList, error) {
	targeted := [][]string{targets.Use1, targets.Use2, targets.Use3}
	use := append([]string{}, flags.Use...)
	for i, values := range targeted {
		if len(values) > 0 && i >= count {
			return nil, fmt.Errorf("--use%d requires a group with that position", i+1)
		}
		use = append(use, values...)
	}
	if flags.NoEquip && len(use) > 0 {
		return nil, fmt.Errorf("--use and --use1/2/3 cannot be combined with --no-equip")
	}
	items, err := parser.Items(use)
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(items))
	for _, item := range items {
		if item.Slot != nil {
			return nil, fmt.Errorf("slot cannot be specified for required item: %s", item.Code)
		}
		codes = append(codes, item.Code)
	}
	err = bestFightValidateItems(bestFightFlags{
		Without: flags.Without,
		Use:     codes,
	})
	return items, err
}

func bossValidateOwnedItems(items parser.ItemList, owned map[string]int) error {
	for _, item := range items {
		if owned[item.Code] < 1 {
			return fmt.Errorf("item %s is not available", item.Code)
		}
		if item.Quantity != nil && *item.Quantity > owned[item.Code] {
			return fmt.Errorf("item %s stock exceeds available quantity %d", item.Code, owned[item.Code])
		}
	}
	return nil
}

func bossApplyCombatResult(result combat.TeamResult, options []fightOptions, flags fightFlags) error {
	if result.Winrate < 100 && !flags.AllowUnsafe {
		return fmt.Errorf("cannot safely fight boss: simulated winrate is %.2f%%", result.Winrate)
	}
	if len(result.Characters) != len(options) {
		return fmt.Errorf("combat optimizer returned an invalid number of characters")
	}
	required := false
	for _, member := range result.Characters {
		required = required || member.Equipment["utility1"] != "" || member.Equipment["utility2"] != ""
	}
	if required && !flags.UseUtilities {
		return fmt.Errorf("simulator requires utilities; use --use-utilities to allow them")
	}
	if !required && flags.UseUtilities {
		return fmt.Errorf("simulator does not require utilities; remove --use-utilities")
	}
	if required && (len(flags.Utility1) > 0 || len(flags.Utility2) > 0) {
		return fmt.Errorf("--utility1 and --utility2 cannot override utilities selected by the simulator")
	}
	if required {
		for i, member := range result.Characters {
			options[i].Utility1 = member.Equipment["utility1"]
			options[i].Utility2 = member.Equipment["utility2"]
		}
	}
	return nil
}

func init() {
	rootCmd.AddCommand(bossCmd)
	registerFightFlags(bossCmd)
	err := utils.RegisterFlags[bossTargetFlags](bossCmd)
	if err != nil {
		panic(err)
	}
	bossCmd.Flags().Lookup("use").Usage = "require item[=stock] for each eligible character"
	for _, name := range []string{"use", "use1", "use2", "use3"} {
		err = bossCmd.RegisterFlagCompletionFunc(name, completion.RepeatableList(catalog.Items().Equipments().Keys))
		if err != nil {
			panic(err)
		}
	}
}
