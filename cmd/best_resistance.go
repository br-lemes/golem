package cmd

import (
	"github.com/br-lemes/golem/pkg/account"
	"github.com/br-lemes/golem/pkg/best/group"
	"github.com/br-lemes/golem/pkg/best/resistance"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/completion"
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/utils"
	"github.com/spf13/cobra"
)

type bestResistanceFlags struct {
	All     bool     `flag:"all" desc:"Include all items from the catalog, even if not owned"`
	Without []string `flag:"without" desc:"Exclude items from the selection"`
}

var bestResistanceCmd = &cobra.Command{
	Args:  cobra.RangeArgs(2, 4),
	Use:   "resistance <monster> <name> [name...]",
	Short: "Find the best resistance gear against a monster",
	Long: `Find the best resistance gear against a monster

Arguments:
  monster   The code of the monster.
  name      Name of your character.`,
	ValidArgsFunction: completion.Monster(1).CharacterName(3).Build(),
	RunE: func(cmd *cobra.Command, args []string) error {
		flags, err := utils.ReadFlags[bestResistanceFlags](cmd)
		if err != nil {
			return err
		}
		err = bestDamageValidateWithout(flags.Without)
		if err != nil {
			return err
		}
		monster := args[0]
		names := args[1:]
		characters, err := bestDamageValidate(monster, names)
		if err != nil {
			return err
		}
		cmd.SilenceUsage = true
		return bestResistanceRun(monster, characters, flags)
	},
}

type bestResistanceCharacter struct {
	Name           string            `json:"name"`
	Level          int               `json:"level"`
	BaseDamage     int               `json:"base_damage"`
	IncomingDamage int               `json:"incoming_damage"`
	Resistances    resistance.Totals `json:"resistances"`
	Items          map[string]string `json:"items"`
}

type bestResistanceResult struct {
	Monster    string                    `json:"monster"`
	Characters []bestResistanceCharacter `json:"characters"`
}

func bestResistanceRun(monster string, characters []schemas.CharacterSchema, flags bestResistanceFlags) error {
	options, err := bestResistanceOptions(characters, flags)
	if err != nil {
		return err
	}
	monsterData, _ := catalog.Monsters.Get(monster)
	result := make([]bestResistanceCharacter, 0, len(characters))
	for _, character := range characters {
		res := resistance.Find(*monsterData, character, options)
		result = append(result, bestResistanceCharacter{
			Name:           character.Name,
			Level:          character.Level,
			BaseDamage:     res.BaseDamage,
			IncomingDamage: res.IncomingDamage,
			Resistances:    res.Resistances,
			Items:          res.Items,
		})
	}
	return console.Auto(bestResistanceResult{
		Monster:    monster,
		Characters: result,
	})
}

func bestResistanceOptions(characters []schemas.CharacterSchema, flags bestResistanceFlags) (resistance.Options, error) {
	options := resistance.Options{Without: bestDamageWithout(flags.Without)}
	if flags.All {
		return options, nil
	}
	bank, err := account.BankItems()
	if err != nil {
		return resistance.Options{}, err
	}
	options.Available = group.AvailableItems(bank, characters)
	return options, nil
}

func init() {
	err := utils.RegisterFlags[bestResistanceFlags](bestResistanceCmd)
	if err != nil {
		panic(err)
	}
	err = bestResistanceCmd.RegisterFlagCompletionFunc("without", completion.UniqueList(catalog.Items().Equipments().Keys))
	if err != nil {
		panic(err)
	}
	bestCmd.AddCommand(bestResistanceCmd)
}
