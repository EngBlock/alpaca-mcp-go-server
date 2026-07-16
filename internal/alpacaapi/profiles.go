package alpacaapi

import "fmt"

const DefaultProfile = "stock"

var profileToolsets = map[string][]string{
	"stock": {
		"account", "trading", "watchlists", "assets", "stock-data",
		"corporate-actions", "news", "index-data", "locates",
	},
	"crypto": {
		"account", "trading", "watchlists", "assets", "crypto-data", "news",
	},
	"options": {
		"account", "trading", "watchlists", "assets", "stock-data",
		"options-data", "corporate-actions", "news", "index-data",
	},
	"all": {
		"account", "trading", "watchlists", "assets", "stock-data",
		"crypto-data", "options-data", "corporate-actions", "news",
		"fixed-income-data", "index-data", "locates",
	},
}

var profileFamilies = map[string][]string{
	"stock":   {"stock", "market-movers"},
	"crypto":  {"crypto", "market-movers"},
	"options": {"stock", "options", "market-movers"},
	"all":     {"stock", "crypto", "options", "market-movers"},
}

func resolveToolSelection(profile string, toolsets []string) (map[string]bool, map[string]bool, bool, error) {
	if len(toolsets) > 0 {
		active := make(map[string]bool, len(toolsets))
		for _, toolset := range toolsets {
			if !knownToolsets[toolset] {
				return nil, nil, false, fmt.Errorf("unknown toolset %q", toolset)
			}
			active[toolset] = true
		}
		return active, nil, true, nil
	}
	if profile == "" {
		profile = DefaultProfile
	}
	toolsetsForProfile, ok := profileToolsets[profile]
	if !ok {
		return nil, nil, false, fmt.Errorf("unknown profile %q", profile)
	}
	active := make(map[string]bool, len(toolsetsForProfile))
	for _, toolset := range toolsetsForProfile {
		active[toolset] = true
	}
	families := make(map[string]bool, len(profileFamilies[profile]))
	for _, family := range profileFamilies[profile] {
		families[family] = true
	}
	return active, families, false, nil
}

func toolFamily(name, toolset string) string {
	switch name {
	case "get_market_movers":
		return "market-movers"
	case "place_stock_order":
		return "stock"
	case "place_crypto_order":
		return "crypto"
	case "get_option_contract", "get_option_contracts", "place_option_order",
		"exercise_options_position", "do_not_exercise_options_position":
		return "options"
	}
	switch toolset {
	case "stock-data":
		return "stock"
	case "crypto-data":
		return "crypto"
	case "options-data":
		return "options"
	default:
		return ""
	}
}
