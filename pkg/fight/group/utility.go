package group

import "github.com/br-lemes/golem/pkg/catalog"

func UtilitiesInterchangeable(first, second string) bool {
	firstTriggers, firstKnown := utilityTriggers(first)
	secondTriggers, secondKnown := utilityTriggers(second)
	return firstKnown && secondKnown && firstTriggers&secondTriggers == 0
}

func utilityTriggers(code string) (uint8, bool) {
	if code == "" {
		return 0, true
	}
	item, found := catalog.Items().Get(code)
	if !found || item.Type != "utility" || item.Effects == nil {
		return 0, false
	}
	var triggers uint8
	for _, effect := range *item.Effects {
		switch effect.Code {
		case "restore":
			triggers |= 1
		case "splash_restore":
			triggers |= 2
		case "antipoison":
			triggers |= 4
		case "boost_hp", "boost_dmg_fire", "boost_dmg_earth", "boost_dmg_water", "boost_dmg_air", "boost_res_fire", "boost_res_earth", "boost_res_water", "boost_res_air":
		default:
			return 0, false
		}
	}
	return triggers, true
}
