package alpacaapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
	"github.com/alpacahq/alpaca-trade-api-go/v3/marketdata"
)

func executeGetClock(api *API, ctx context.Context, op operation, _ map[string]any, ambiguousTimeout bool) executionResult {
	return api.callSDK(ctx, op, ambiguousTimeout, func() (any, error) { return api.tradingClient.GetClock() })
}

func executeCancelOrder(api *API, ctx context.Context, op operation, input map[string]any, ambiguousTimeout bool) executionResult {
	return api.callSDK(ctx, op, ambiguousTimeout, func() (any, error) {
		return map[string]any{}, api.tradingClient.CancelOrder(stringValue(input["order_id"]))
	})
}

func executeDeleteWatchlist(api *API, ctx context.Context, op operation, input map[string]any, ambiguousTimeout bool) executionResult {
	return api.callSDK(ctx, op, ambiguousTimeout, func() (any, error) {
		return map[string]any{}, api.tradingClient.DeleteWatchlist(stringValue(input["watchlist_id"]))
	})
}

func executeCreateWatchlist(api *API, ctx context.Context, op operation, input map[string]any, ambiguousTimeout bool) executionResult {
	req := alpaca.CreateWatchlistRequest{Name: stringValue(input["name"]), Symbols: stringSlice(input["symbols"])}
	return api.callSDK(ctx, op, ambiguousTimeout, func() (any, error) { return api.tradingClient.CreateWatchlist(req) })
}

func executeGetCryptoLatestBar(api *API, ctx context.Context, op operation, input map[string]any, ambiguousTimeout bool) executionResult {
	req := marketdata.GetLatestCryptoBarRequest{CryptoFeed: stringValue(input["loc"])}
	return api.callSDK(ctx, op, ambiguousTimeout, func() (any, error) { return api.marketDataClient.GetLatestCryptoBars(symbols(input), req) })
}

func executeGetCryptoLatestQuote(api *API, ctx context.Context, op operation, input map[string]any, ambiguousTimeout bool) executionResult {
	req := marketdata.GetLatestCryptoQuoteRequest{CryptoFeed: stringValue(input["loc"])}
	return api.callSDK(ctx, op, ambiguousTimeout, func() (any, error) { return api.marketDataClient.GetLatestCryptoQuotes(symbols(input), req) })
}

func executeGetCryptoLatestTrade(api *API, ctx context.Context, op operation, input map[string]any, ambiguousTimeout bool) executionResult {
	req := marketdata.GetLatestCryptoTradeRequest{CryptoFeed: stringValue(input["loc"])}
	return api.callSDK(ctx, op, ambiguousTimeout, func() (any, error) { return api.marketDataClient.GetLatestCryptoTrades(symbols(input), req) })
}

func executeGetCryptoSnapshot(api *API, ctx context.Context, op operation, input map[string]any, ambiguousTimeout bool) executionResult {
	req := marketdata.GetCryptoSnapshotRequest{CryptoFeed: stringValue(input["loc"])}
	return api.callSDK(ctx, op, ambiguousTimeout, func() (any, error) { return api.marketDataClient.GetCryptoSnapshots(symbols(input), req) })
}

func executeGetOptionLatestQuote(api *API, ctx context.Context, op operation, input map[string]any, ambiguousTimeout bool) executionResult {
	req := marketdata.GetLatestOptionQuoteRequest{Feed: stringValue(input["feed"])}
	return api.callSDK(ctx, op, ambiguousTimeout, func() (any, error) { return api.marketDataClient.GetLatestOptionQuotes(symbols(input), req) })
}

func executeGetOptionLatestTrade(api *API, ctx context.Context, op operation, input map[string]any, ambiguousTimeout bool) executionResult {
	req := marketdata.GetLatestOptionTradeRequest{Feed: stringValue(input["feed"])}
	return api.callSDK(ctx, op, ambiguousTimeout, func() (any, error) { return api.marketDataClient.GetLatestOptionTrades(symbols(input), req) })
}

func (api *API) callSDK(ctx context.Context, op operation, ambiguousTimeout bool, call func() (any, error)) executionResult {
	type response struct {
		payload any
		err     error
	}
	done := make(chan response, 1)
	go func() {
		payload, err := call()
		done <- response{payload: payload, err: err}
	}()

	select {
	case <-ctx.Done():
		return sdkFailure(ctx.Err(), ambiguousTimeout)
	case result := <-done:
		if result.err != nil {
			return sdkFailure(result.err, ambiguousTimeout)
		}
		payload, err := sdkPayload(result.payload, op)
		if err != nil {
			return failed(errorPayload("Could not encode Alpaca SDK response", "detail", err.Error()))
		}
		return executionResult{Payload: payload}
	}
}

func sdkFailure(err error, ambiguousTimeout bool) executionResult {
	if ambiguousTimeout && (errors.Is(err, context.DeadlineExceeded) || isTimeout(err)) {
		return failed(errorPayload(
			"Request was sent but timed out waiting for a response. The order MAY have been placed. Check open orders before retrying. If you set client_order_id, you can safely retry with the same value - the API will reject the duplicate.",
			"timeout", true,
		))
	}
	if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
		return failed(errorPayload("Request timed out. Try narrowing the time range or reducing the limit.", "timeout", true))
	}
	return failed(errorPayload("Alpaca SDK error", "detail", err.Error()))
}

func sdkPayload(value any, op operation) (any, error) {
	if value == nil {
		return map[string]any{}, nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxResponseSize {
		return nil, errors.New("response exceeded 32 MiB limit")
	}
	var payload any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		return nil, err
	}
	wrappers := map[string]string{
		"get_crypto_latest_bar": "bars", "get_crypto_latest_quote": "quotes",
		"get_crypto_latest_trade": "trades", "get_crypto_snapshot": "snapshots",
		"get_option_latest_quote": "quotes", "get_option_latest_trade": "trades",
	}
	if key := wrappers[op.ToolName]; key != "" {
		return map[string]any{key: payload}, nil
	}
	if op.WrapResult {
		if _, object := payload.(map[string]any); !object {
			return map[string]any{"result": payload}, nil
		}
	}
	return payload, nil
}

func symbols(input map[string]any) []string {
	return commaList(stringValue(input["symbols"]))
}

func commaList(value string) []string {
	var result []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func stringSlice(value any) []string {
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			result = append(result, stringValue(item))
		}
		return result
	default:
		return nil
	}
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

func boolValue(value any) bool {
	result, _ := value.(bool)
	return result
}
