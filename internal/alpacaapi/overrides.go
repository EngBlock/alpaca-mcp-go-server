package alpacaapi

import (
	"fmt"
	"regexp"
	"strings"
)

var timeframePattern = regexp.MustCompile(`(?i)^(\d+)(min|hour|day|week|month)$`)

func marketDataDefaults(name string, input map[string]any) map[string]any {
	args := cloneMap(input)
	defaults := map[string]any{"days": 0, "hours": 0, "minutes": 0, "limit": 1000, "sort": "asc"}
	switch name {
	case "get_stock_bars":
		defaults["days"] = 5
		defaults["timeframe"] = "1Day"
		defaults["adjustment"] = "raw"
	case "get_stock_quotes", "get_stock_trades":
		defaults["minutes"] = 20
	case "get_crypto_bars":
		defaults["days"] = 1
		defaults["timeframe"] = "1Hour"
	case "get_crypto_quotes", "get_crypto_trades":
		defaults["minutes"] = 15
	}
	for key, value := range defaults {
		if _, present := args[key]; !present {
			args[key] = value
		}
	}
	return args
}

func orderBody(toolName string, input map[string]any) (map[string]any, error) {
	body := cloneMap(input)
	switch toolName {
	case "place_stock_order":
		setDefault(body, "type", "market")
		setDefault(body, "time_in_force", "day")
		if body["stop_loss_limit_price"] != nil && body["stop_loss_stop_price"] == nil {
			return nil, fmt.Errorf("stop_loss_limit_price requires stop_loss_stop_price")
		}
		if body["order_class"] == nil && (body["take_profit_limit_price"] != nil || body["stop_loss_stop_price"] != nil) {
			body["order_class"] = "bracket"
		}
		if price := body["take_profit_limit_price"]; price != nil {
			body["take_profit"] = map[string]any{"limit_price": price}
		}
		if price := body["stop_loss_stop_price"]; price != nil {
			stopLoss := map[string]any{"stop_price": price}
			if limit := body["stop_loss_limit_price"]; limit != nil {
				stopLoss["limit_price"] = limit
			}
			body["stop_loss"] = stopLoss
		}
		delete(body, "take_profit_limit_price")
		delete(body, "stop_loss_stop_price")
		delete(body, "stop_loss_limit_price")
		if extended, present := body["extended_hours"].(bool); present && !extended {
			delete(body, "extended_hours")
		}
	case "place_crypto_order":
		setDefault(body, "type", "market")
		setDefault(body, "time_in_force", "gtc")
	case "place_option_order":
		setDefault(body, "type", "market")
		setDefault(body, "time_in_force", "day")
		legs, hasLegs := body["legs"]
		hasLegs = hasLegs && legs != nil
		multiLeg := hasLegs || body["order_class"] == "mleg"
		if multiLeg && !hasLegs {
			return nil, fmt.Errorf("Multi-leg orders require the legs parameter")
		}
		if !multiLeg && (body["symbol"] == nil || body["side"] == nil) {
			return nil, fmt.Errorf("Single-leg orders require symbol and side")
		}
		if hasLegs && body["order_class"] == nil {
			body["order_class"] = "mleg"
		}
	}
	for key, value := range body {
		if value == nil {
			delete(body, key)
		}
	}
	return body, nil
}

func normalizeTimeframe(value string) string {
	match := timeframePattern.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return value
	}
	return match[1] + strings.ToUpper(match[2][:1]) + strings.ToLower(match[2][1:])
}

func intValue(value any) int {
	switch value := value.(type) {
	case int:
		return value
	case float64:
		return int(value)
	case float32:
		return int(value)
	default:
		return 0
	}
}

func setDefault(values map[string]any, key string, value any) {
	if _, present := values[key]; !present {
		values[key] = value
	}
}
