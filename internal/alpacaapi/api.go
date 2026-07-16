package alpacaapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
	"github.com/alpacahq/alpaca-trade-api-go/v3/marketdata"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	paperTradingURL = "https://paper-api.alpaca.markets"
	liveTradingURL  = "https://api.alpaca.markets"
	marketDataURL   = "https://data.alpaca.markets"
	maxResponseSize = 32 << 20
)

type Config struct {
	APIKey            string
	SecretKey         string
	Paper             bool
	Profile           string
	Toolsets          []string
	TradingBaseURL    string
	MarketDataBaseURL string
	HTTPClient        *http.Client
	Now               func() time.Time
}

type API struct {
	apiKey            string
	secretKey         string
	tradingBaseURL    string
	marketDataBaseURL string
	httpClient        *http.Client
	tradingClient     *alpaca.Client
	marketDataClient  *marketdata.Client
	now               func() time.Time
	toolsets          map[string]bool
	assetFamilies     map[string]bool
	explicitToolsets  bool
	profile           string
}

type executionResult struct {
	Payload any
	IsError bool
}

func New(config Config) (*API, error) {
	if config.APIKey == "" || config.SecretKey == "" {
		return nil, errors.New("ALPACA_API_KEY and ALPACA_SECRET_KEY must be set")
	}
	if err := validateCatalog(); err != nil {
		return nil, err
	}
	tradingBaseURL := config.TradingBaseURL
	if tradingBaseURL == "" {
		tradingBaseURL = paperTradingURL
		if !config.Paper {
			tradingBaseURL = liveTradingURL
		}
	}
	dataBaseURL := config.MarketDataBaseURL
	if dataBaseURL == "" {
		dataBaseURL = marketDataURL
	}
	for name, raw := range map[string]string{"trading": tradingBaseURL, "market data": dataBaseURL} {
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && !isLoopbackHTTP(parsed)) {
			return nil, fmt.Errorf("%s base URL must use HTTPS or loopback HTTP: %q", name, raw)
		}
	}

	active, families, explicitToolsets, err := resolveToolSelection(config.Profile, config.Toolsets)
	if err != nil {
		return nil, err
	}
	baseClient := config.HTTPClient
	if baseClient == nil {
		baseClient = &http.Client{Timeout: 30 * time.Second}
	}
	client := *baseClient
	if client.Timeout == 0 || client.Timeout > 30*time.Second {
		client.Timeout = 30 * time.Second
	}
	previousRedirectPolicy := client.CheckRedirect
	client.CheckRedirect = sameOriginRedirects(previousRedirectPolicy)
	now := config.Now
	if now == nil {
		now = time.Now
	}
	profile := config.Profile
	if profile == "" && !explicitToolsets {
		profile = DefaultProfile
	}
	return &API{
		apiKey:            config.APIKey,
		secretKey:         config.SecretKey,
		tradingBaseURL:    strings.TrimRight(tradingBaseURL, "/"),
		marketDataBaseURL: strings.TrimRight(dataBaseURL, "/"),
		httpClient:        &client,
		tradingClient: alpaca.NewClient(alpaca.ClientOpts{
			APIKey: config.APIKey, APISecret: config.SecretKey,
			BaseURL: strings.TrimRight(tradingBaseURL, "/"), HTTPClient: &client, RetryLimit: 1,
		}),
		marketDataClient: marketdata.NewClient(marketdata.ClientOpts{
			APIKey: config.APIKey, APISecret: config.SecretKey,
			BaseURL: strings.TrimRight(dataBaseURL, "/"), HTTPClient: &client, RetryLimit: 1,
		}),
		now:              now,
		toolsets:         active,
		assetFamilies:    families,
		explicitToolsets: explicitToolsets,
		profile:          profile,
	}, nil
}

func (api *API) Register(server *mcp.Server) error {
	for _, operation := range toolOperations {
		if !api.enabledTool(operation.ToolName, operation.Toolset) {
			continue
		}
		tool, err := api.decodeTool(operation.ToolName)
		if err != nil {
			return err
		}
		op := operation
		mcp.AddTool(server, tool, func(ctx context.Context, _ *mcp.CallToolRequest, input map[string]any) (*mcp.CallToolResult, any, error) {
			result := api.Execute(ctx, op.ToolName, input)
			return &mcp.CallToolResult{IsError: result.IsError}, envelope(op.ToolName, toolRisks[op.ToolName], result.Payload), nil
		})
	}
	return nil
}

func (api *API) enabled(toolset string) bool {
	return api.toolsets[toolset]
}

func (api *API) enabledTool(name, toolset string) bool {
	profileExtra := !api.explicitToolsets && api.profile == "crypto" && name == "get_market_movers"
	if !api.enabled(toolset) && !profileExtra {
		return false
	}
	if api.explicitToolsets {
		return true
	}
	family := toolFamily(name, toolset)
	return family == "" || api.assetFamilies[family]
}

func decodeTool(name string) (*mcp.Tool, error) {
	raw, ok := toolCatalogJSON[name]
	if !ok {
		return nil, fmt.Errorf("missing generated tool %q", name)
	}
	var tool mcp.Tool
	if err := json.Unmarshal([]byte(raw), &tool); err != nil {
		return nil, fmt.Errorf("decode tool %q: %w", name, err)
	}
	return &tool, nil
}

func (api *API) decodeTool(name string) (*mcp.Tool, error) {
	tool, err := decodeTool(name)
	if err != nil || api.explicitToolsets || name != "get_market_movers" {
		return tool, err
	}
	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("tool %q has an invalid input schema", name)
	}
	properties, _ := schema["properties"].(map[string]any)
	marketType, _ := properties["market_type"].(map[string]any)
	switch api.profile {
	case "stock", "options":
		marketType["enum"] = []any{"stocks"}
	case "crypto":
		marketType["enum"] = []any{"crypto"}
	}
	return tool, nil
}

func (api *API) executeRaw(ctx context.Context, operation operation, input map[string]any, ambiguousTimeout bool) executionResult {
	args := cloneMap(input)
	path := operation.Path
	query := make(url.Values)
	headers := make(http.Header)
	for _, parameter := range operation.Parameters {
		value, present := args[parameter.Name]
		if !present {
			continue
		}
		delete(args, parameter.Name)
		if value == nil {
			continue
		}
		switch parameter.Location {
		case "path":
			path = strings.ReplaceAll(path, "{"+parameter.Name+"}", url.PathEscape(scalarString(value)))
		case "query":
			addQuery(query, parameter.Name, value, parameter.Explode)
		case "header":
			headers.Set(parameter.Name, scalarString(value))
		}
	}

	var body io.Reader
	if operation.HasJSONBody {
		encoded, err := json.Marshal(args)
		if err != nil {
			return failed(errorPayload("Could not encode request body", "detail", err.Error()))
		}
		body = bytes.NewReader(encoded)
	} else if len(args) != 0 {
		return failed(errorPayload("Tool arguments could not be mapped to the Alpaca API", "arguments", args))
	}

	baseURL := api.tradingBaseURL
	if operation.Spec == "market-data" {
		baseURL = api.marketDataBaseURL
	}
	requestURL := baseURL + path
	if encoded := query.Encode(); encoded != "" {
		requestURL += "?" + encoded
	}
	request, err := http.NewRequestWithContext(ctx, operation.Method, requestURL, body)
	if err != nil {
		return failed(errorPayload("Could not build Alpaca API request", "detail", err.Error()))
	}
	request.Header = headers
	request.Header.Set("Accept", "application/json")
	request.Header.Set("APCA-API-KEY-ID", api.apiKey)
	request.Header.Set("APCA-API-SECRET-KEY", api.secretKey)
	request.Header.Set("User-Agent", "ALPACA-MCP-SERVER")
	if operation.HasJSONBody {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := api.httpClient.Do(request)
	if err != nil {
		if ambiguousTimeout && (errors.Is(err, context.DeadlineExceeded) || isTimeout(err)) {
			return failed(errorPayload(
				"Request was sent but timed out waiting for a response. The order MAY have been placed. Check open orders before retrying. If you set client_order_id, you can safely retry with the same value - the API will reject the duplicate.",
				"timeout", true,
			))
		}
		if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
			return failed(errorPayload("Request timed out. Try narrowing the time range or reducing the limit.", "timeout", true))
		}
		return failed(errorPayload("HTTP transport error", "detail", err.Error()))
	}
	defer response.Body.Close()

	payload, decodeErr := decodeResponse(response.Body)
	if decodeErr != nil && ambiguousTimeout && (errors.Is(decodeErr, context.DeadlineExceeded) || isTimeout(decodeErr)) {
		return failed(errorPayload(
			"Request was sent but timed out waiting for a response. The order MAY have been placed. Check open orders before retrying. If you set client_order_id, you can safely retry with the same value - the API will reject the duplicate.",
			"timeout", true,
		))
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if decodeErr != nil {
			payload = map[string]any{"raw": decodeErr.Error()}
		}
		return failed(errorPayload("Alpaca API error", "http_status", response.StatusCode, "detail", payload))
	}
	if decodeErr != nil {
		return failed(errorPayload("Could not read Alpaca API response", "detail", decodeErr.Error()))
	}
	if operation.WrapResult {
		if _, object := payload.(map[string]any); !object {
			return executionResult{Payload: map[string]any{"result": payload}}
		}
	}
	return executionResult{Payload: payload}
}

func decodeResponse(reader io.Reader) (any, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxResponseSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponseSize {
		return nil, errors.New("response exceeded 32 MiB limit")
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return map[string]any{}, nil
	}
	var payload any
	if err := json.Unmarshal(data, &payload); err != nil {
		return map[string]any{"raw_response": string(data)}, nil
	}
	return payload, nil
}

func failed(payload any) executionResult {
	return executionResult{Payload: payload, IsError: true}
}

func cloneMap(input map[string]any) map[string]any {
	result := make(map[string]any, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

func addQuery(query url.Values, name string, value any, explode bool) {
	var values []string
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			values = append(values, scalarString(item))
		}
	case []string:
		values = append(values, typed...)
	default:
		query.Add(name, scalarString(value))
		return
	}
	if len(values) == 0 {
		return
	}
	if explode {
		for _, item := range values {
			query.Add(name, item)
		}
		return
	}
	query.Add(name, strings.Join(values, ","))
}

func scalarString(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case json.Number:
		return value.String()
	default:
		return fmt.Sprint(value)
	}
}

func errorPayload(message string, fields ...any) map[string]any {
	detail := map[string]any{"message": message}
	for i := 0; i+1 < len(fields); i += 2 {
		detail[fmt.Sprint(fields[i])] = fields[i+1]
	}
	return map[string]any{"error": detail}
}

func isTimeout(err error) bool {
	type timeout interface{ Timeout() bool }
	var target timeout
	return errors.As(err, &target) && target.Timeout()
}

func isLoopbackHTTP(parsed *url.URL) bool {
	if parsed.Scheme != "http" {
		return false
	}
	host := parsed.Hostname()
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func sameOriginRedirects(previous func(*http.Request, []*http.Request) error) func(*http.Request, []*http.Request) error {
	return func(request *http.Request, via []*http.Request) error {
		if len(via) > 0 {
			origin := via[0].URL
			if !strings.EqualFold(request.URL.Scheme, origin.Scheme) || !strings.EqualFold(request.URL.Host, origin.Host) {
				return http.ErrUseLastResponse
			}
		}
		if previous != nil {
			return previous(request, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
}

var knownToolsets = map[string]bool{
	"account": true, "trading": true, "watchlists": true, "assets": true,
	"stock-data": true, "crypto-data": true, "options-data": true,
	"corporate-actions": true, "news": true, "fixed-income-data": true,
	"index-data": true, "locates": true,
}
