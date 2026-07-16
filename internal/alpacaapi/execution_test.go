package alpacaapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync"
	"testing"
)

func TestExecuteFailsClosedForUnknownTool(t *testing.T) {
	t.Parallel()

	requests := 0
	api := testAPI(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	result := api.Execute(context.Background(), "not_a_tool", nil)
	if !result.IsError {
		t.Fatalf("unknown tool returned success: %#v", result.Payload)
	}
	if requests != 0 {
		t.Fatalf("unknown tool made %d upstream requests", requests)
	}
}

func TestExecuteRejectsDisabledToolBeforeBackendSelection(t *testing.T) {
	t.Parallel()

	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	t.Cleanup(server.Close)
	api, err := New(Config{
		APIKey: "key", SecretKey: "secret", Paper: true, Profile: "stock",
		TradingBaseURL: server.URL, MarketDataBaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	result := api.Execute(context.Background(), "get_crypto_latest_bar", map[string]any{"loc": "us", "symbols": "BTC/USD"})
	if !result.IsError {
		t.Fatalf("disabled tool returned success: %#v", result.Payload)
	}
	if requests != 0 {
		t.Fatalf("disabled tool made %d upstream requests", requests)
	}
}

func TestExecuteSelectsDeclaredBackendBeforeCallingUpstream(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var requests []*http.Request
	api := testAPI(t, http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		mu.Lock()
		requests = append(requests, request.Clone(context.Background()))
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{})
	}))

	tests := []struct {
		name      string
		tool      string
		input     map[string]any
		wantRawUA bool
	}{
		{name: "SDK only", tool: "get_clock"},
		{name: "HTTP only", tool: "get_account_config", wantRawUA: true},
		{name: "conditional baseline", tool: "create_watchlist", input: map[string]any{"name": "Tech", "symbols": []any{}}},
		{name: "conditional trigger", tool: "create_watchlist", input: map[string]any{"name": "Tech", "symbols": []any{"AAPL"}}, wantRawUA: true},
	}
	for _, test := range tests {
		result := api.Execute(context.Background(), test.tool, test.input)
		if result.IsError {
			t.Fatalf("%s failed: %#v", test.name, result.Payload)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != len(tests) {
		t.Fatalf("received %d requests, want %d", len(requests), len(tests))
	}
	for i, test := range tests {
		isRaw := requests[i].Header.Get("User-Agent") == "ALPACA-MCP-SERVER"
		if isRaw != test.wantRawUA {
			t.Errorf("%s used User-Agent %q", test.name, requests[i].Header.Get("User-Agent"))
		}
	}
}

func TestExecuteDoesNotRetrySDKFailureThroughHTTP(t *testing.T) {
	t.Parallel()

	requests := 0
	api := testAPI(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	result := api.Execute(context.Background(), "get_clock", nil)
	if !result.IsError {
		t.Fatalf("SDK failure returned success: %#v", result.Payload)
	}
	if requests != 1 {
		t.Fatalf("SDK failure made %d requests, want 1", requests)
	}
}

func TestConditionalRoutesChooseHTTPOnlyForDeclaredTriggers(t *testing.T) {
	tests := []struct {
		name     string
		tool     string
		baseline map[string]any
		trigger  map[string]any
	}{
		{name: "create watchlist omitted symbols", tool: "create_watchlist", baseline: map[string]any{"name": "Tech", "symbols": []any{}}, trigger: map[string]any{"name": "Tech"}},
		{name: "create watchlist null symbols", tool: "create_watchlist", baseline: map[string]any{"name": "Tech", "symbols": []any{}}, trigger: map[string]any{"name": "Tech", "symbols": nil}},
		{name: "create watchlist non-empty symbols", tool: "create_watchlist", baseline: map[string]any{"name": "Tech", "symbols": []any{}}, trigger: map[string]any{"name": "Tech", "symbols": []any{"AAPL"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var userAgents []string
			api := testAPI(t, http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				userAgents = append(userAgents, request.Header.Get("User-Agent"))
				writeSDKFixture(w, test.tool)
			}))
			for _, input := range []map[string]any{test.baseline, test.trigger} {
				if result := api.Execute(context.Background(), test.tool, input); result.IsError {
					t.Fatalf("call with %#v failed: %#v", input, result.Payload)
				}
			}
			if len(userAgents) != 2 {
				t.Fatalf("received %d requests, want 2", len(userAgents))
			}
			if userAgents[0] == "ALPACA-MCP-SERVER" {
				t.Errorf("baseline unexpectedly selected HTTP")
			}
			if userAgents[1] != "ALPACA-MCP-SERVER" {
				t.Errorf("trigger selected SDK with User-Agent %q", userAgents[1])
			}
		})
	}
}

func TestSDKAdaptersPreserveResponseEnvelopes(t *testing.T) {
	tests := []struct {
		tool    string
		input   map[string]any
		fixture any
		key     string
	}{
		{tool: "get_crypto_latest_bar", input: map[string]any{"loc": "us", "symbols": "BTC/USD"}, fixture: map[string]any{"bars": map[string]any{"BTC/USD": map[string]any{}}}, key: "bars"},
		{tool: "get_crypto_latest_quote", input: map[string]any{"loc": "us", "symbols": "BTC/USD"}, fixture: map[string]any{"quotes": map[string]any{"BTC/USD": map[string]any{}}}, key: "quotes"},
		{tool: "get_crypto_latest_trade", input: map[string]any{"loc": "us", "symbols": "BTC/USD"}, fixture: map[string]any{"trades": map[string]any{"BTC/USD": map[string]any{}}}, key: "trades"},
		{tool: "get_crypto_snapshot", input: map[string]any{"loc": "us", "symbols": "BTC/USD"}, fixture: map[string]any{"snapshots": map[string]any{"BTC/USD": map[string]any{}}}, key: "snapshots"},
		{tool: "get_option_latest_quote", input: map[string]any{"symbols": "AAPL260717C00200000"}, fixture: map[string]any{"quotes": map[string]any{"AAPL260717C00200000": map[string]any{}}}, key: "quotes"},
		{tool: "get_option_latest_trade", input: map[string]any{"symbols": "AAPL260717C00200000"}, fixture: map[string]any{"trades": map[string]any{"AAPL260717C00200000": map[string]any{}}}, key: "trades"},
	}
	for _, test := range tests {
		t.Run(test.tool, func(t *testing.T) {
			api := testAPI(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(test.fixture)
			}))
			result := api.Execute(context.Background(), test.tool, test.input)
			if result.IsError {
				t.Fatalf("call failed: %#v", result.Payload)
			}
			payload, ok := result.Payload.(map[string]any)
			if !ok {
				t.Fatalf("payload is %T, want map", result.Payload)
			}
			if _, ok := payload[test.key]; !ok {
				t.Fatalf("payload %#v does not contain %q", payload, test.key)
			}
		})
	}
}

func TestCursorRoutePerformsOnePageRequestAndPreservesToken(t *testing.T) {
	t.Parallel()

	requests := 0
	api := testAPI(t, http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requests++
		if request.URL.Query().Get("page_token") != "page-1" {
			t.Errorf("page_token = %q", request.URL.Query().Get("page_token"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"snapshots": map[string]any{}, "next_page_token": "page-2"})
	}))
	result := api.Execute(context.Background(), "get_option_snapshot", map[string]any{
		"symbols": "AAPL260717C00200000", "page_token": "page-1",
	})
	if result.IsError {
		t.Fatalf("call failed: %#v", result.Payload)
	}
	if requests != 1 {
		t.Fatalf("made %d page requests, want 1", requests)
	}
	if token := result.Payload.(map[string]any)["next_page_token"]; token != "page-2" {
		t.Fatalf("next_page_token = %#v", token)
	}
}

func TestEmptyConditionalValuesStayOnSDK(t *testing.T) {
	t.Parallel()

	var userAgents []string
	api := testAPI(t, http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		userAgents = append(userAgents, request.Header.Get("User-Agent"))
		_ = json.NewEncoder(w).Encode(map[string]any{})
	}))
	for _, input := range []map[string]any{
		{"name": "Tech", "symbols": []any{}},
		{"name": "Tech", "symbols": []string{}, "unused": false},
		{"name": "Tech", "symbols": false},
		{"name": "Tech", "symbols": ""},
	} {
		if result := api.Execute(context.Background(), "create_watchlist", input); result.IsError {
			t.Fatalf("call failed: %#v", result.Payload)
		}
	}
	if slices.Contains(userAgents, "ALPACA-MCP-SERVER") {
		t.Fatalf("empty conditional values selected HTTP: %#v", userAgents)
	}
}

func TestIncompleteSDKResponseModelsUseHTTPWithoutLosingFields(t *testing.T) {
	tests := []struct {
		tool    string
		input   map[string]any
		fixture any
	}{
		{tool: "get_account_activities", fixture: []any{map[string]any{"activity_sub_type": "fee", "currency": "USD"}}},
		{tool: "get_all_assets", fixture: []any{map[string]any{"borrow_status": "easy_to_borrow", "price_increment": "0.01"}}},
		{tool: "get_all_positions", fixture: []any{map[string]any{"swap_rate": "1.2", "usd": map[string]any{"market_value": "10"}}}},
		{tool: "get_calendar", fixture: []any{map[string]any{"session_open": "0700", "settlement_date": "2026-07-17"}}},
		{tool: "get_corporate_action_announcement", input: map[string]any{"id": "announcement"}, fixture: map[string]any{"ex_date": "2026-07-17"}},
		{tool: "get_watchlist_by_id", input: map[string]any{"watchlist_id": "watchlist"}, fixture: map[string]any{"assets": []any{map[string]any{"cusip": "037833100"}}}},
		{tool: "get_option_contract", input: map[string]any{"symbol_or_id": "AAPL260717C00200000"}, fixture: map[string]any{"deliverables": []any{map[string]any{"amount": nil}}}},
		{tool: "get_stock_latest_bar", input: map[string]any{"symbols": "AAPL"}, fixture: map[string]any{"bars": map[string]any{}, "currency": "USD"}},
		{tool: "close_position", input: map[string]any{"symbol_or_asset_id": "AAPL", "qty": "1.000"}, fixture: map[string]any{"expires_at": "2026-07-17T20:00:00Z"}},
	}
	for _, test := range tests {
		t.Run(test.tool, func(t *testing.T) {
			var userAgent string
			api := testAPI(t, http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				userAgent = request.Header.Get("User-Agent")
				_ = json.NewEncoder(w).Encode(test.fixture)
			}))
			result := api.Execute(context.Background(), test.tool, test.input)
			if result.IsError {
				t.Fatalf("call failed: %#v", result.Payload)
			}
			want := test.fixture
			if _, array := want.([]any); array {
				want = map[string]any{"result": want}
			}
			if !reflect.DeepEqual(result.Payload, want) {
				t.Fatalf("payload = %#v, want %#v", result.Payload, want)
			}
			if userAgent != "ALPACA-MCP-SERVER" {
				t.Fatalf("route used SDK User-Agent %q", userAgent)
			}
		})
	}
}

func writeSDKFixture(w http.ResponseWriter, _ string) {
	_ = json.NewEncoder(w).Encode(map[string]any{})
}

func testAPI(t *testing.T, handler http.Handler) *API {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	api, err := New(Config{
		APIKey: "key", SecretKey: "secret", Paper: true, Profile: "all",
		TradingBaseURL: server.URL, MarketDataBaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	return api
}
