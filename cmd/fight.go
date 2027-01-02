package cmd

import (
	"fmt"
	"maps"
	"slices"

	"github.com/br-lemes/golem/pkg/api"
	"github.com/br-lemes/golem/pkg/best/combat"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/completion"
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/routine"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/stock"
	"github.com/br-lemes/golem/pkg/utils"
	"github.com/spf13/cobra"
)

type fightFlags struct {
	Quantity        int      `flag:"quantity" shorthand:"q" desc:"Number of fights (0 for infinite)"`
	Level           int      `flag:"level" shorthand:"l" desc:"Stop when the combat level reaches this level (0 for infinite)"`
	Stock           []string `flag:"stock" shorthand:"s" desc:"Stop when the selected stock objectives are reached; use without a value for all related drops"`
	Food            string   `flag:"food" desc:"auto-stock food from bank"`
	FoodOnly        string   `flag:"food-only" desc:"use only this food code"`
	FoodReserve     int      `flag:"food-reserve" default:"70" desc:"percentage of the planned inventory space for food"`
	NoFood          bool     `flag:"no-food" desc:"do not use food"`
	AllowUnsafe     bool     `flag:"allow-unsafe" desc:"allow fights with simulated winrate below 100%"`
	UseUtilities    bool     `flag:"use-utilities" desc:"use utilities selected by the simulator"`
	NoEquip         bool     `flag:"no-equip" desc:"use current equipment without running the optimizer"`
	Without         []string `flag:"without" desc:"forbid items from the fight, even if owned"`
	Use             []string `flag:"use" desc:"force using an owned item in the fight"`
	Preview         bool     `flag:"preview" desc:"show the planned inventory without taking actions"`
	Utility1        []string `flag:"utility1" desc:"item code(s) to auto-refill in utility1 slot; repeat per character"`
	Utility1Reserve int      `flag:"utility1-reserve" desc:"percentage of planned inventory space reserved for utility1"`
	Utility1Limit   int      `flag:"utility1-limit" default:"100" desc:"maximum equipped quantity for utility1"`
	Utility2        []string `flag:"utility2" desc:"item code(s) to auto-refill in utility2 slot; repeat per character"`
	Utility2Reserve int      `flag:"utility2-reserve" desc:"percentage of planned inventory space reserved for utility2"`
	Utility2Limit   int      `flag:"utility2-limit" default:"100" desc:"maximum equipped quantity for utility2"`
}

var fightCmd = &cobra.Command{
	Args:  cobra.ExactArgs(2),
	Use:   "fight <name> <code>",
	Short: "Fight continuously",
	Long: `Fight continuously

Arguments:
  name   Name of your character.
  code   The code of the monster.`,
	ValidArgsFunction: completion.CharacterName(1).Monster(1).Build(),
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
		movement, err := movementOptions(cmd)
		if err != nil {
			return err
		}
		err = fightValidate(code, flags, false)
		if err != nil {
			return err
		}
		options, err := flags.options(0, 1)
		if err != nil {
			return err
		}
		err = fightOptionsValidate(options)
		if err != nil {
			return err
		}
		cmd.SilenceUsage = true
		character, err := api.Characters(name)
		if err != nil {
			return err
		}
		name = character.Name
		err = fightValidateOwnedEquipment(flags, character)
		if err != nil {
			return err
		}
		err = fightFoodValidate(character, options)
		if err != nil {
			return err
		}
		if !flags.Preview && taskCompleted(character, code) {
			return nil
		}

		monster, _ := catalog.Monsters.Get(code)
		stockCodes, err := stock.Objectives(monster.Drops, flags.Stock)
		if err != nil {
			return fmt.Errorf("%w from monster %s", err, monster.Code)
		}
		if len(flags.Stock) > 0 {
			if len(stockCodes) == 0 {
				return nil
			}
			complete, err := stock.Complete(stockCodes)
			if err != nil {
				return err
			}
			if complete {
				return nil
			}
		}
		if flags.Quantity < 0 {
			return fmt.Errorf("quantity must not be negative")
		}
		if flags.Level < 0 {
			return fmt.Errorf("level must not be negative")
		}
		if flags.Level > 0 {
			if flags.Level <= character.Level {
				return fmt.Errorf("level must be greater than current level %d", character.Level)
			}
			maxMonsterLevel := min(monster.Level+11, 50)
			if flags.Level > maxMonsterLevel {
				return fmt.Errorf("level %d cannot be reached while fighting %s; this monster grants XP up to level %d", flags.Level, code, maxMonsterLevel)
			}
		}
		var winrate float32
		var equipment map[string]string
		if !flags.NoEquip {
			fightOptions := combat.FightOptions{
				Without: flags.Without,
				Use:     flags.Use,
			}
			winrate, equipment, err = findFightCombat(character, *monster, fightOptions)
			if err != nil {
				return err
			}
			err = fightApplyCombatResult(winrate, equipment, &options, flags, monster.Code)
			if err != nil {
				return err
			}
		}
		if flags.NoEquip {
			equipment = fightCurrentEquipment(character)
		}
		analyzed := []fightOptions{options}
		err = fightAnalyzeUtilities([]schemas.CharacterSchema{character}, []map[string]string{equipment}, analyzed, *monster)
		if err != nil {
			return err
		}
		options = analyzed[0]
		if flags.Preview {
			plan, err := routine.PlanInventory(character, movement.NoTeleport, options.foodReserve(), options.Utility1Reserve, options.Utility2Reserve)
			if err != nil {
				return err
			}
			return console.Auto(fightPreview{
				Monster:    monster.Code,
				Winrate:    float64(winrate),
				Characters: []fightCharacterPreview{fightPreviewCharacter(name, options, plan)},
			})
		}
		if !flags.NoEquip {
			planned, err := routine.PrepareTeamEquipment([]routine.TeamEquipment{{
				Character: character,
				Equipment: equipment,
			}}, movement)
			if err != nil {
				return err
			}
			if flags.UseUtilities {
				plannedOptions := []fightOptions{options}
				bossApplyPlannedUtilities(plannedOptions, planned)
				options = plannedOptions[0]
			}
			character, err = routine.EquipTeamMember(planned[0], movement)
			if err != nil {
				return err
			}
		}
		for fights := 0; flags.Quantity == 0 || fights < flags.Quantity; fights++ {
			if flags.Level > 0 && character.Level >= flags.Level {
				break
			}
			if len(stockCodes) > 0 {
				complete, err := stock.Complete(stockCodes)
				if err != nil {
					return err
				}
				if complete {
					break
				}
			}
			err = prepare(character, *monster, options, movement)
			if err != nil {
				return err
			}

			fightResult, err := api.MyActionFight(name, []string{})
			if err != nil {
				return err
			}
			character = fightResult.Characters[0]

			if taskCompleted(character, code) {
				return nil
			}
		}
		return nil
	},
}

func findFightCombat(character schemas.CharacterSchema, monster schemas.MonsterSchema, options combat.FightOptions) (float32, map[string]string, error) {
	if monster.Type != "boss" && monster.Type != "raid_boss" {
		result, err := combat.FindFightForCharacter(character, monster, options)
		return result.Winrate, result.Equipment, err
	}
	result, err := combat.FindTeam([]schemas.CharacterSchema{character}, monster, options)
	if err != nil {
		return 0, nil, err
	}
	return result.Winrate, result.Characters[0].Equipment, nil
}

func fightApplyCombatResult(winrate float32, equipment map[string]string, options *fightOptions, flags fightFlags, monster string) error {
	if winrate < 100 && !flags.AllowUnsafe {
		return fmt.Errorf("cannot safely fight %s: simulated winrate is %.2f%%", monster, winrate)
	}
	utility1 := equipment["utility1"]
	utility2 := equipment["utility2"]
	utilitiesRequired := utility1 != "" || utility2 != ""
	if utilitiesRequired && !flags.UseUtilities {
		return fmt.Errorf("simulator requires utilities; use --use-utilities to allow them")
	}
	if !utilitiesRequired && flags.UseUtilities {
		return fmt.Errorf("simulator does not require utilities; remove --use-utilities")
	}
	if utilitiesRequired && (options.Utility1 != "" || options.Utility2 != "") {
		return fmt.Errorf("--utility1 and --utility2 cannot override utilities selected by the simulator")
	}
	if utilitiesRequired {
		options.Utility1 = utility1
		options.Utility2 = utility2
	}
	return nil
}

type fightPreview struct {
	Monster    string                  `json:"monster"`
	Winrate    float64                 `json:"winrate,omitempty"`
	Characters []fightCharacterPreview `json:"characters"`
}

type fightCharacterPreview struct {
	Character       string                `json:"character"`
	Food            string                `json:"food"`
	Utility1        string                `json:"utility1,omitempty"`
	Utility2        string                `json:"utility2,omitempty"`
	Utility1Limit   int                   `json:"utility1_limit,omitempty"`
	Utility2Limit   int                   `json:"utility2_limit,omitempty"`
	Utility1Minimum int                   `json:"utility1_minimum,omitempty"`
	Utility2Minimum int                   `json:"utility2_minimum,omitempty"`
	Inventory       routine.InventoryPlan `json:"inventory"`
}

func fightPreviewCharacter(name string, options fightOptions, inventory routine.InventoryPlan) fightCharacterPreview {
	preview := fightCharacterPreview{
		Character: name,
		Food:      options.Food,
		Utility1:  options.Utility1,
		Utility2:  options.Utility2,
		Inventory: inventory,
	}
	if options.Utility1 != "" {
		preview.Utility1Limit = options.Utility1Limit
		preview.Utility1Minimum = options.Utility1Minimum
	}
	if options.Utility2 != "" {
		preview.Utility2Limit = options.Utility2Limit
		preview.Utility2Minimum = options.Utility2Minimum
	}
	return preview
}

type fightOptions struct {
	Food            string
	FoodOnly        string
	NoFood          bool
	AllowUnsafe     bool
	UseUtilities    bool
	Utility1        string
	Utility2        string
	FoodReserve     int
	Utility1Reserve int
	Utility2Reserve int
	Utility1Limit   int
	Utility2Limit   int
	Utility1Minimum int
	Utility2Minimum int
}

func (flags fightFlags) options(index, characterCount int) (fightOptions, error) {
	utility1, err := utilityForCharacter(flags.Utility1, index, characterCount)
	if err != nil {
		return fightOptions{}, fmt.Errorf("--utility1: %w", err)
	}
	utility2, err := utilityForCharacter(flags.Utility2, index, characterCount)
	if err != nil {
		return fightOptions{}, fmt.Errorf("--utility2: %w", err)
	}
	return fightOptions{
		Food:            flags.Food,
		FoodOnly:        flags.FoodOnly,
		NoFood:          flags.NoFood,
		AllowUnsafe:     flags.AllowUnsafe,
		UseUtilities:    flags.UseUtilities,
		Utility1:        utility1,
		Utility2:        utility2,
		FoodReserve:     flags.FoodReserve,
		Utility1Reserve: flags.Utility1Reserve,
		Utility2Reserve: flags.Utility2Reserve,
		Utility1Limit:   flags.Utility1Limit,
		Utility2Limit:   flags.Utility2Limit,
	}, nil
}

func fightUtilityLimitsValidate(flags fightFlags) error {
	if flags.Utility1Limit < 1 || flags.Utility1Limit > 100 {
		return fmt.Errorf("--utility1-limit must be between 1 and 100")
	}
	if flags.Utility2Limit < 1 || flags.Utility2Limit > 100 {
		return fmt.Errorf("--utility2-limit must be between 1 and 100")
	}
	return nil
}

func fightCurrentEquipment(character schemas.CharacterSchema) map[string]string {
	return map[string]string{
		"weapon":     character.WeaponSlot,
		"shield":     character.ShieldSlot,
		"helmet":     character.HelmetSlot,
		"body_armor": character.BodyArmorSlot,
		"leg_armor":  character.LegArmorSlot,
		"boots":      character.BootsSlot,
		"amulet":     character.AmuletSlot,
		"rune":       character.RuneSlot,
		"ring1":      character.Ring1Slot,
		"ring2":      character.Ring2Slot,
		"artifact1":  character.Artifact1Slot,
		"artifact2":  character.Artifact2Slot,
		"artifact3":  character.Artifact3Slot,
		"utility1":   character.Utility1Slot,
		"utility2":   character.Utility2Slot,
	}
}

func fightAnalyzeUtilities(characters []schemas.CharacterSchema, equipment []map[string]string, options []fightOptions, monster schemas.MonsterSchema) error {
	loadouts := make([]map[string]string, len(characters))
	limits := make([][2]int, len(characters))
	managed := false
	for i, option := range options {
		loadouts[i] = maps.Clone(equipment[i])
		if loadouts[i] == nil {
			loadouts[i] = make(map[string]string)
		}
		limits[i] = [2]int{100, 100}
		if option.Utility1 != "" {
			loadouts[i]["utility1"] = option.Utility1
			limits[i][0] = option.Utility1Limit
			managed = true
		}
		if option.Utility2 != "" {
			loadouts[i]["utility2"] = option.Utility2
			limits[i][1] = option.Utility2Limit
			managed = true
		}
	}
	if !managed {
		return nil
	}
	result, err := combat.AnalyzeUtilityRequirements(characters, loadouts, monster, limits)
	if err != nil {
		return err
	}
	for i := range options {
		if options[i].Utility1 != "" {
			options[i].Utility1Minimum = max(1, result.Maximum[i][0])
		}
		if options[i].Utility2 != "" {
			options[i].Utility2Minimum = max(1, result.Maximum[i][1])
		}
	}
	return nil
}

func (flags fightOptions) foodReserve() int {
	if flags.NoFood || flags.Food == "" {
		return 0
	}
	return flags.FoodReserve
}

func utilityForCharacter(values []string, index, characterCount int) (string, error) {
	switch len(values) {
	case 0:
		return "", nil
	case 1:
		return normalizeUtility(values[0]), nil
	case characterCount:
		return normalizeUtility(values[index]), nil
	default:
		return "", fmt.Errorf("requires either 1 value or exactly %d values", characterCount)
	}
}

func normalizeUtility(value string) string {
	if value == "none" {
		return ""
	}
	return value
}

func fightValidate(monster string, flags fightFlags, boss bool) error {
	if flags.NoEquip && len(flags.Without) > 0 {
		return fmt.Errorf("--without cannot be combined with --no-equip")
	}
	if flags.NoEquip && len(flags.Use) > 0 {
		return fmt.Errorf("--use cannot be combined with --no-equip")
	}
	var found bool
	if boss {
		_, found = catalog.Bosses.Get(monster)
	} else {
		_, found = catalog.Monsters.Get(monster)
	}
	if !found {
		return fmt.Errorf("monster %s not found", monster)
	}
	if flags.NoFood && (flags.Food != "" || flags.FoodOnly != "") {
		return fmt.Errorf("--no-food cannot be combined with --food or --food-only")
	}
	if flags.Food != "" && flags.FoodOnly != "" {
		return fmt.Errorf("--food and --food-only cannot be combined")
	}
	for _, utility := range append(flags.Utility1, flags.Utility2...) {
		if utility == "" || utility == "none" {
			continue
		}
		_, found := catalog.Items().Potions().Get(utility)
		if !found {
			return fmt.Errorf("potion %s not found", utility)
		}
	}
	if flags.NoFood {
		return nil
	}
	food := flags.Food
	if flags.FoodOnly != "" {
		food = flags.FoodOnly
	}
	if food == "" || food == "auto" {
		return nil
	}
	item, found := catalog.Items().Foods().Get(food)
	if !found {
		return fmt.Errorf("food %s not found", food)
	}
	_ = item
	return nil
}

func fightValidateOwnedEquipment(flags fightFlags, character schemas.CharacterSchema) error {
	if len(flags.Use) == 0 {
		return fightValidateEquipment(flags, nil)
	}
	bankItems, err := api.MyBankItems()
	if err != nil {
		return err
	}
	owned := stock.ItemQuantities(bankItems, []schemas.CharacterSchema{
		character,
	})
	return fightValidateEquipment(flags, owned)
}

func fightValidateEquipment(flags fightFlags, bank map[string]int) error {
	without := make(map[string]bool)
	for _, code := range flags.Without {
		_, found := catalog.Items().Get(code)
		if !found {
			return fmt.Errorf("item %s not found", code)
		}
		without[code] = true
	}
	uses := make(map[string]int)
	for _, code := range flags.Use {
		_, found := catalog.Items().Get(code)
		if !found {
			return fmt.Errorf("item %s not found", code)
		}
		if without[code] {
			return fmt.Errorf("item %s cannot be forbidden and forced", code)
		}
		uses[code]++
	}
	for code, count := range uses {
		if bank[code] < count {
			return fmt.Errorf("item %s is not available", code)
		}
	}
	return nil
}

func fightOptionsValidate(flags fightOptions) error {
	if flags.Utility1 != "" && flags.Utility1 == flags.Utility2 {
		return fmt.Errorf("--utility1 and --utility2 cannot use the same item")
	}
	err := routine.ValidateInventoryReserve(flags.foodReserve(), flags.Utility1Reserve, flags.Utility2Reserve)
	if err != nil {
		return err
	}
	return nil
}

func fightFoodValidate(character schemas.CharacterSchema, flags fightOptions) error {
	if flags.NoFood {
		return nil
	}
	food := flags.Food
	if flags.FoodOnly != "" {
		food = flags.FoodOnly
	}
	if food == "" || food == "auto" {
		return nil
	}
	item, _ := catalog.Items().Foods().Get(food)
	if !utils.MeetsItemConditions(character, *item) {
		return fmt.Errorf("food %s conditions not met for character %s", food, character.Name)
	}
	return nil
}

func prepare(character schemas.CharacterSchema, monster schemas.MonsterSchema, flags fightOptions, movement routine.MoveOptions) error {
	routine.Cooldown(character)
	character, err := routine.Inventory(character, []string{"food"}, movement)
	if err != nil {
		return err
	}
	food := flags.Food
	if flags.FoodOnly != "" {
		food = flags.FoodOnly
	}
	character, err = routine.Bank(character, routine.BankOptions{
		Movement:        movement,
		Food:            food,
		FoodOnly:        flags.FoodOnly != "",
		NoFood:          flags.NoFood,
		Utility1:        flags.Utility1,
		Utility2:        flags.Utility2,
		FoodReserve:     flags.FoodReserve,
		Utility1Reserve: flags.Utility1Reserve,
		Utility2Reserve: flags.Utility2Reserve,
		Utility1Limit:   flags.Utility1Limit,
		Utility2Limit:   flags.Utility2Limit,
		Utility1Minimum: flags.Utility1Minimum,
		Utility2Minimum: flags.Utility2Minimum,
	})
	if err != nil {
		return err
	}
	minHp := min(monster.Hp+(monster.Hp*20/100), character.MaxHp)
	if healingPotion(flags.Utility1) || healingPotion(flags.Utility2) {
		minHp = character.MaxHp
	}
	character, err = routine.Hp(character, routine.HpOptions{
		MinHP:    minHp,
		UseFood:  !flags.NoFood,
		FoodOnly: flags.FoodOnly,
	})
	if err != nil {
		return err
	}
	_, err = routine.Move(character, monster.Code, movement)
	if err != nil {
		return err
	}
	return nil
}

func healingPotion(code string) bool {
	if code == "" {
		return false
	}
	potion, found := catalog.Items().Potions().Get(code)
	if !found || potion.Effects == nil {
		return false
	}
	for _, effect := range *potion.Effects {
		if effect.Code == "restore" {
			return true
		}
	}
	return false
}

func taskCompleted(character schemas.CharacterSchema, code string) bool {
	if character.TaskType == "monsters" && character.Task == code && character.TaskProgress == character.TaskTotal {
		console.Printf("  Task completed\n")
		return true
	}
	return false
}

func fightStockCompletion(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return completion.UniqueList(func() []string {
		return fightDropCodes(args)
	})(cmd, args, toComplete)
}

func fightDropCodes(args []string) []string {
	codes := map[string]bool{}
	if len(args) > 1 {
		monster, found := catalog.Monsters.Get(args[1])
		if found {
			for _, drop := range monster.Drops {
				codes[drop.Code] = true
			}
		}
	}
	if len(codes) == 0 {
		for _, monster := range catalog.Monsters.All() {
			for _, drop := range monster.Drops {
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

func registerFightFlags(cmd *cobra.Command) {
	err := utils.RegisterFlags[fightFlags](cmd)
	if err != nil {
		panic(err)
	}
	cmd.Flags().Lookup("food").NoOptDefVal = "auto"
	cmd.Flags().Lookup("stock").NoOptDefVal = "all"
	err = cmd.RegisterFlagCompletionFunc("stock", fightStockCompletion)
	if err != nil {
		panic(err)
	}
	err = cmd.RegisterFlagCompletionFunc("without", completion.UniqueList(catalog.Items().Equipments().Keys))
	if err != nil {
		panic(err)
	}

	simpleCompletions := []struct {
		flag   string
		values func() []string
	}{
		{
			flag: "food",
			values: func() []string {
				return append([]string{"auto"}, catalog.Items().Foods().Keys()...)
			},
		},
		{
			flag: "food-only",
			values: func() []string {
				return catalog.Items().Foods().Keys()
			},
		},
	}
	for _, flagCompletion := range simpleCompletions {
		err := cmd.RegisterFlagCompletionFunc(flagCompletion.flag, func(
			cmd *cobra.Command,
			args []string,
			toComplete string,
		) ([]string, cobra.ShellCompDirective) {
			return flagCompletion.values(), cobra.ShellCompDirectiveNoFileComp
		})
		if err != nil {
			panic(err)
		}
	}

	sliceCompletions := []struct {
		flag   string
		values func() []string
	}{
		{
			flag: "utility1",
			values: func() []string {
				return append([]string{"none"}, catalog.Items().Potions().Keys()...)
			},
		},
		{
			flag: "utility2",
			values: func() []string {
				return append([]string{"none"}, catalog.Items().Potions().Keys()...)
			},
		},
	}
	for _, flagCompletion := range sliceCompletions {
		err := cmd.RegisterFlagCompletionFunc(flagCompletion.flag, completion.RepeatableList(flagCompletion.values))
		if err != nil {
			panic(err)
		}
	}
}

func init() {
	rootCmd.AddCommand(fightCmd)
	registerFightFlags(fightCmd)
	err := fightCmd.RegisterFlagCompletionFunc("use", completion.UniqueList(catalog.Items().Equipments().Keys))
	if err != nil {
		panic(err)
	}
}
