package stock

import (
	"fmt"
	"slices"

	"github.com/br-lemes/golem/pkg/cache"
	"github.com/br-lemes/golem/pkg/schemas"
)

func Objectives(drops []schemas.DropRateSchema, requested []string) ([]string, error) {
	if len(requested) == 0 {
		return nil, nil
	}
	dropsCodes := dropCodes(drops)
	overview, err := Overview(cache.ListStocks(), dropsCodes, false)
	if err != nil {
		return nil, err
	}
	if len(requested) == 1 && requested[0] == "all" {
		requested = nil
		for _, code := range dropsCodes {
			if overview[code].Needed > 0 {
				requested = append(requested, code)
			}
		}
	}
	for _, code := range requested {
		if code == "all" || !slices.Contains(dropsCodes, code) {
			return nil, fmt.Errorf("item %s is not a drop", code)
		}
	}
	return requested, nil
}

func Complete(codes []string) (bool, error) {
	overview, err := Overview(cache.ListStocks(), codes, false)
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

func dropCodes(drops []schemas.DropRateSchema) []string {
	codes := make([]string, 0, len(drops))
	for _, drop := range drops {
		codes = append(codes, drop.Code)
	}
	return codes
}
