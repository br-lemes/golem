package cmd

import (
	"fmt"
	"maps"
	"strconv"

	"github.com/br-lemes/golem/pkg/account"
	"github.com/br-lemes/golem/pkg/best"
	"github.com/br-lemes/golem/pkg/best/combat"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/completion"
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/parser"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/utils"
	"github.com/spf13/cobra"
)

type bestCombatFlags struct {
	All                     bool     `flag:"all" desc:"Include all equippable equipment, even if not owned"`
	AllowDuplicateAdeptRing bool     `flag:"allow-duplicate-adept-ring" desc:"Allow using ring_of_the_adept twice"`
	AllowUnsafe             bool     `flag:"allow-unsafe" desc:"Allow saving loadouts with simulated winrate below 100%"`
	Full                    bool     `flag:"full" desc:"Show the complete final equipment"`
	Level                   []string `flag:"level" desc:"Fake character level (1-50); repeat for each character"`
	LevelPruning            bool     `flag:"level-pruning" desc:"Exclude older equipment using an optional level threshold"`
	Loadout                 bool     `flag:"loadout" desc:"Output the selected loadout in simulation file format"`
	Use                     []string `flag:"use" desc:"Require item[@slot][=stock] for eligible characters"`
	Use1                    []string `flag:"use1" desc:"Require item[@slot][=stock] for the first group member"`
	Use2                    []string `flag:"use2" desc:"Require item[@slot][=stock] for the second group member"`
	Use3                    []string `flag:"use3" desc:"Require item[@slot][=stock] for the third group member"`
	With                    []string `flag:"with" desc:"Include items in the selection, even if not owned"`
	Without                 []string `flag:"without" desc:"Forbid items from the selection, even if owned"`
}

var bestCombatCmd = &cobra.Command{
	Args: func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("level") {
			return cobra.ExactArgs(1)(cmd, args)
		}
		return cobra.RangeArgs(2, 4)(cmd, args)
	},
	Use:   "combat <monster> <name> [name...]",
	Short: "Find the best combat gear for a monster",
	Long: `Find the best combat gear for a monster

Arguments:
  monster   The code of the monster.
  name      Name of your character.`,
	ValidArgsFunction: completion.Monster(1).CharacterName(3).Build(),
	RunE: func(cmd *cobra.Command, args []string) error {
		monster := args[0]
		flags, err := utils.ReadFlags[bestCombatFlags](cmd)
		if err != nil {
			return err
		}
		levels, err := bestCombatLevels(flags.Level)
		if err != nil {
			return err
		}
		characters, err := bestCombatValidate(monster, args[1:], levels)
		if err != nil {
			return err
		}
		targeted := [][]string{flags.Use1, flags.Use2, flags.Use3}
		err = bestCombatValidateTargeted(monster, len(characters), targeted)
		if err != nil {
			return err
		}
		use := append([]string{}, flags.Use...)
		for _, values := range targeted {
			use = append(use, values...)
		}
		items, err := parser.Items(use)
		if err != nil {
			return err
		}
		codes := make([]string, 0, len(items))
		for _, item := range items {
			codes = append(codes, item.Code)
		}
		err = bestFightValidateItems(bestFightFlags{
			Without: flags.Without,
			With:    flags.With,
			Use:     codes,
		})
		if err != nil {
			return err
		}
		cmd.SilenceUsage = true
		return bestCombatRun(monster, characters, len(levels) > 0, flags)
	},
}

func bestCombatValidateTargeted(monster string, characters int, targeted [][]string) error {
	_, boss := catalog.Bosses.Get(monster)
	for i, values := range targeted {
		if len(values) > 0 && (!boss || i >= characters) {
			return fmt.Errorf("--use%d requires a boss group with that position", i+1)
		}
	}
	return nil
}

func bestCombatLevels(values []string) ([]int, error) {
	levels := make([]int, 0, len(values))
	for _, value := range values {
		level, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("invalid level: %s", value)
		}
		err = validateGameLevel(level)
		if err != nil {
			return nil, err
		}
		levels = append(levels, level)
	}
	return levels, nil
}

func bestCombatValidate(monster string, names []string, levels []int) ([]schemas.CharacterSchema, error) {
	_, found := catalog.Monsters.Get(monster)
	if !found {
		return nil, fmt.Errorf("invalid monster: %s", monster)
	}
	_, isBoss := catalog.Bosses.Get(monster)
	count := len(names) + len(levels)
	if isBoss && count < 2 {
		return nil, fmt.Errorf("monster %s requires at least 2 characters", monster)
	}
	if !isBoss && count > 1 {
		return nil, fmt.Errorf("monster %s allows only 1 character", monster)
	}
	if count > 3 {
		return nil, fmt.Errorf("monster %s allows at most 3 characters", monster)
	}
	if count == 0 {
		return nil, fmt.Errorf("monster %s requires a character", monster)
	}
	if len(levels) > 0 {
		characters := make([]schemas.CharacterSchema, 0, len(levels))
		for _, level := range levels {
			characters = append(characters, schemas.CharacterSchema{
				Name:  fmt.Sprintf("level_%d", level),
				Level: level,
			})
		}
		return characters, nil
	}
	characters, err := account.Characters()
	if err != nil {
		return nil, err
	}
	available := make(map[string]schemas.CharacterSchema, len(characters))
	for _, character := range characters {
		available[character.Name] = character
	}
	selected := make([]schemas.CharacterSchema, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if seen[name] {
			return nil, fmt.Errorf("duplicate character: %s", name)
		}
		seen[name] = true
		character, found := available[name]
		if !found {
			return nil, fmt.Errorf("character %q not found in account", name)
		}
		selected = append(selected, character)
	}
	return selected, nil
}

func bestCombatRun(monster string, characters []schemas.CharacterSchema, simulated bool, flags bestCombatFlags) error {
	_, boss := catalog.Bosses.Get(monster)
	monsterData, _ := catalog.Monsters.Get(monster)
	options := combat.FightOptions{
		All:            flags.All,
		AdeptRing:      flags.AllowDuplicateAdeptRing,
		LevelPruning:   flags.LevelPruning,
		Without:        flags.Without,
		With:           flags.With,
		Use:            flags.Use,
		UseByCharacter: [3][]string{flags.Use1, flags.Use2, flags.Use3},
	}
	if boss {
		result, err := combat.FindTeam(characters, *monsterData, options)
		if err != nil {
			return err
		}
		if flags.Loadout {
			if result.Winrate < 100 && !flags.AllowUnsafe {
				return fmt.Errorf("cannot save loadout with simulated winrate %.2f%%; use --allow-unsafe to save it anyway", result.Winrate)
			}
			return console.Auto(bestCombatTeamLoadout(characters, result))
		}
		return console.Auto(result)
	}
	var result combat.Result
	var err error
	if simulated {
		result, err = combat.FindFightAtLevel(characters[0].Level, *monsterData, options)
	} else {
		result, err = combat.FindFightForCharacter(characters[0], *monsterData, options)
	}
	if err != nil {
		return err
	}
	if flags.Loadout {
		if result.Winrate < 100 && !flags.AllowUnsafe {
			return fmt.Errorf("cannot save loadout with simulated winrate %.2f%%; use --allow-unsafe to save it anyway", result.Winrate)
		}
		return console.Auto(bestFightLoadout(best.Result{
			Level:          result.Level,
			FinalEquipment: result.FinalEquipment,
		}))
	}
	if flags.Full {
		result.Equipment = make(map[string]string)
		result.Utilities = make(map[string]string)
		for slot, code := range result.FinalEquipment {
			switch slot {
			case "utility1", "utility2":
				result.Utilities[slot] = code
			default:
				result.Equipment[slot] = code
			}
		}
	}
	return console.Auto(result)
}

func bestCombatTeamLoadout(characters []schemas.CharacterSchema, result combat.TeamResult) []schemas.FakeCharacterSchema {
	loadout := make([]schemas.FakeCharacterSchema, 0, len(characters))
	for i, member := range result.Characters {
		slots := make(map[string]string, len(member.Equipment)+len(member.Utilities))
		maps.Copy(slots, member.Equipment)
		maps.Copy(slots, member.Utilities)
		character := bestFightLoadout(best.Result{
			Level:          characters[i].Level,
			FinalEquipment: slots,
		})
		loadout = append(loadout, character[0])
	}
	return loadout
}

func init() {
	bestCmd.AddCommand(bestCombatCmd)
	err := utils.RegisterFlags[bestCombatFlags](bestCombatCmd)
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"without", "with"} {
		err = bestCombatCmd.RegisterFlagCompletionFunc(name, completion.UniqueList(catalog.Items().Equipments().Keys))
		if err != nil {
			panic(err)
		}
	}
	for _, name := range []string{"use", "use1", "use2", "use3"} {
		err = bestCombatCmd.RegisterFlagCompletionFunc(name, completion.EquipmentList)
		if err != nil {
			panic(err)
		}
	}
}
