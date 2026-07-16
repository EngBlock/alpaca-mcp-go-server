package alpacaapi

import (
	"context"
	"fmt"
	"time"
)

type routeHandler func(*API, context.Context, operation, map[string]any, bool) executionResult
type routePredicate func(map[string]any) bool
type routePrepare func(*API, operation, map[string]any) (map[string]any, error)

type toolRoute struct {
	sdk              routeHandler
	http             routeHandler
	useHTTP          routePredicate
	reason           string
	triggers         []string
	prepare          routePrepare
	ambiguousTimeout bool
}

const (
	reasonNoSDKMethod           = "no_sdk_method"
	reasonSDKDropsResponseBody  = "sdk_drops_response_body"
	reasonSDKModelIncomplete    = "sdk_model_incomplete"
	reasonUnsafeSDKRequestModel = "unsafe_sdk_request_model"
	reasonCursorContract        = "cursor_contract"
	reasonUnsupportedParameters = "unsupported_parameters"
)

var knownHTTPReasons = map[string]bool{
	reasonNoSDKMethod:           true,
	reasonSDKDropsResponseBody:  true,
	reasonSDKModelIncomplete:    true,
	reasonUnsafeSDKRequestModel: true,
	reasonCursorContract:        true,
	reasonUnsupportedParameters: true,
}

func sdkOnly(handler routeHandler) toolRoute {
	return toolRoute{sdk: handler}
}

func httpOnly(reason string) toolRoute {
	return toolRoute{http: (*API).executeRaw, reason: reason}
}

func conditional(handler routeHandler, reason string, triggers []string, predicate routePredicate) toolRoute {
	return toolRoute{sdk: handler, http: (*API).executeRaw, useHTTP: predicate, reason: reason, triggers: triggers}
}

var toolRoutes = map[string]toolRoute{
	"add_asset_to_watchlist_by_id":       httpOnly(reasonSDKModelIncomplete),
	"cancel_all_orders":                  httpOnly(reasonSDKDropsResponseBody),
	"cancel_order_by_id":                 sdkOnly(executeCancelOrder),
	"close_all_positions":                httpOnly(reasonSDKDropsResponseBody),
	"close_position":                     httpOnly(reasonSDKModelIncomplete),
	"create_locate":                      httpOnly(reasonNoSDKMethod),
	"create_watchlist":                   conditional(executeCreateWatchlist, reasonSDKModelIncomplete, []string{"symbols omitted or null", "non-empty symbols"}, createWatchlistNeedsHTTP),
	"delete_watchlist_by_id":             sdkOnly(executeDeleteWatchlist),
	"do_not_exercise_options_position":   httpOnly(reasonNoSDKMethod),
	"exercise_options_position":          httpOnly(reasonNoSDKMethod),
	"get_account_activities":             httpOnly(reasonSDKModelIncomplete),
	"get_account_activities_by_type":     httpOnly(reasonSDKModelIncomplete),
	"get_account_config":                 httpOnly(reasonSDKModelIncomplete),
	"get_account_info":                   httpOnly(reasonSDKModelIncomplete),
	"get_all_assets":                     httpOnly(reasonSDKModelIncomplete),
	"get_all_positions":                  httpOnly(reasonSDKModelIncomplete),
	"get_asset":                          httpOnly(reasonSDKModelIncomplete),
	"get_calendar":                       httpOnly(reasonSDKModelIncomplete),
	"get_clock":                          sdkOnly(executeGetClock),
	"get_corporate_action_announcement":  httpOnly(reasonSDKModelIncomplete),
	"get_corporate_action_announcements": httpOnly(reasonSDKModelIncomplete),
	"get_corporate_actions":              httpOnly(reasonCursorContract),
	"get_crypto_bars":                    historicalHTTP(),
	"get_crypto_latest_bar":              sdkOnly(executeGetCryptoLatestBar),
	"get_crypto_latest_orderbook":        httpOnly(reasonNoSDKMethod),
	"get_crypto_latest_quote":            sdkOnly(executeGetCryptoLatestQuote),
	"get_crypto_latest_trade":            sdkOnly(executeGetCryptoLatestTrade),
	"get_crypto_quotes":                  historicalHTTP(),
	"get_crypto_snapshot":                sdkOnly(executeGetCryptoSnapshot),
	"get_crypto_trades":                  historicalHTTP(),
	"get_fixed_income_latest_quotes":     httpOnly(reasonNoSDKMethod),
	"get_index_latest_values":            httpOnly(reasonNoSDKMethod),
	"get_index_values":                   httpOnly(reasonNoSDKMethod),
	"get_locate":                         httpOnly(reasonNoSDKMethod),
	"get_locate_quotes":                  httpOnly(reasonNoSDKMethod),
	"get_locates":                        httpOnly(reasonNoSDKMethod),
	"get_market_movers":                  httpOnly(reasonNoSDKMethod),
	"get_most_active_stocks":             httpOnly(reasonNoSDKMethod),
	"get_news":                           httpOnly(reasonCursorContract),
	"get_open_position":                  httpOnly(reasonSDKModelIncomplete),
	"get_option_bars":                    httpOnly(reasonCursorContract),
	"get_option_chain":                   httpOnly(reasonCursorContract),
	"get_option_contract":                httpOnly(reasonSDKModelIncomplete),
	"get_option_contracts":               httpOnly(reasonCursorContract),
	"get_option_exchange_codes":          httpOnly(reasonNoSDKMethod),
	"get_option_latest_quote":            sdkOnly(executeGetOptionLatestQuote),
	"get_option_latest_trade":            sdkOnly(executeGetOptionLatestTrade),
	"get_option_snapshot":                httpOnly(reasonCursorContract),
	"get_option_trades":                  httpOnly(reasonCursorContract),
	"get_order_by_client_id":             httpOnly(reasonSDKModelIncomplete),
	"get_order_by_id":                    httpOnly(reasonSDKModelIncomplete),
	"get_orders":                         httpOnly(reasonSDKModelIncomplete),
	"get_portfolio_history":              httpOnly(reasonUnsupportedParameters),
	"get_stock_bars":                     historicalHTTP(),
	"get_stock_latest_bar":               httpOnly(reasonSDKDropsResponseBody),
	"get_stock_latest_quote":             httpOnly(reasonSDKDropsResponseBody),
	"get_stock_latest_trade":             httpOnly(reasonSDKModelIncomplete),
	"get_stock_quotes":                   historicalHTTP(),
	"get_stock_snapshot":                 httpOnly(reasonSDKModelIncomplete),
	"get_stock_trades":                   historicalHTTP(),
	"get_watchlist_by_id":                httpOnly(reasonSDKModelIncomplete),
	"get_watchlists":                     httpOnly(reasonSDKModelIncomplete),
	"place_crypto_order":                 orderHTTP(),
	"place_option_order":                 orderHTTP(),
	"place_stock_order":                  orderHTTP(),
	"remove_asset_from_watchlist_by_id":  httpOnly(reasonSDKDropsResponseBody),
	"replace_order_by_id":                httpOnly(reasonUnsafeSDKRequestModel),
	"update_account_config":              httpOnly(reasonSDKModelIncomplete),
	"update_watchlist_by_id":             httpOnly(reasonUnsafeSDKRequestModel),
}

func historicalHTTP() toolRoute {
	route := httpOnly(reasonCursorContract)
	route.prepare = prepareHistorical
	return route
}

func orderHTTP() toolRoute {
	route := httpOnly(reasonUnsafeSDKRequestModel)
	route.prepare = prepareOrder
	route.ambiguousTimeout = true
	return route
}

func prepareHistorical(api *API, op operation, input map[string]any) (map[string]any, error) {
	args := marketDataDefaults(op.ToolName, input)
	if start, present := args["start"]; !present || start == nil || start == "" {
		days := intValue(args["days"])
		hours := intValue(args["hours"])
		minutes := intValue(args["minutes"])
		if days != 0 || hours != 0 || minutes != 0 {
			lookback := time.Duration(days)*24*time.Hour + time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
			args["start"] = api.now().UTC().Add(-lookback).Format("2006-01-02T15:04:05Z")
		}
	}
	delete(args, "days")
	delete(args, "hours")
	delete(args, "minutes")
	if op.ToolName == "get_stock_bars" || op.ToolName == "get_crypto_bars" {
		args["timeframe"] = normalizeTimeframe(fmt.Sprint(args["timeframe"]))
	}
	return args, nil
}

func prepareOrder(_ *API, op operation, input map[string]any) (map[string]any, error) {
	return orderBody(op.ToolName, input)
}

func createWatchlistNeedsHTTP(input map[string]any) bool {
	symbols, present := input["symbols"]
	if !present || symbols == nil {
		return true
	}
	switch symbols := symbols.(type) {
	case []any:
		return len(symbols) != 0
	case []string:
		return len(symbols) != 0
	default:
		return false
	}
}
