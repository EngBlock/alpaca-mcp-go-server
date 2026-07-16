# Alpaca MCP Server for Go

A Go-native MCP server for Alpaca, built on the official
[`alpaca-trade-api-go`](https://github.com/alpacahq/alpaca-trade-api-go) client and the
[official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk).

The complete server exposes 69 tools for accounts, trading, watchlists, assets, stocks,
crypto, options, corporate actions, news, fixed income, indices, and locates. The default
profile is intentionally stock-focused so clients do not spend context tokens loading
crypto and options schemas they are not using.

The server uses the official Alpaca SDK wherever it can preserve tool behavior. Explicit,
fail-closed HTTP routes preserve tools and parameters that the SDK does not yet support,
including locates, index data, screeners, option exercise instructions, and cursor-based
variants of several endpoints. See the [SDK coverage report](docs/sdk-coverage.md) for the
backend, reason, conditional triggers, and SDK cancellation limitation for every tool.

## Build

```bash
go build ./cmd/alpaca-mcp-server
```

## Configuration

Required environment variables:

```text
ALPACA_API_KEY
ALPACA_SECRET_KEY
```

Optional environment variables:

```text
ALPACA_PAPER_TRADE=true
ALPACA_PROFILE=stock
ALPACA_TOOLSETS=account,stock-data
DATA_API_URL=https://data.alpaca.markets
MCP_BEARER_TOKEN=at-least-32-characters-for-http-auth
PORT=8000
```

Paper trading is the default. Invalid `ALPACA_PAPER_TRADE` values are rejected rather than
falling through to live trading.

Copy `.env.example` when creating local configuration. The server does not load `.env`
automatically; use your shell, process manager, or MCP client configuration to provide the
variables.

## Profiles

Profiles control which schemas are advertised through MCP:

| Profile | Intended use | Included asset families |
| --- | --- | --- |
| `stock` | Default stock trading and research | Stocks |
| `crypto` | Crypto trading and market data | Crypto |
| `options` | Options workflows plus underlying stock data | Stocks and options |
| `all` | Complete 69-tool surface | Stocks, crypto, and options |

Select a profile with either `--profile` or `ALPACA_PROFILE`:

```bash
alpaca-mcp-server --profile options
ALPACA_PROFILE=all alpaca-mcp-server
```

`ALPACA_TOOLSETS` remains available for advanced custom surfaces. It is mutually exclusive
with `ALPACA_PROFILE` and `--profile`.

Available toolsets:

```text
account,trading,watchlists,assets,stock-data,crypto-data,options-data,
corporate-actions,news,fixed-income-data,index-data,locates
```

Explicit toolsets retain their literal behavior. For example, `trading` includes stock,
crypto, and option order tools; use profiles when asset-family filtering is desired.

## Run

Stdio, suitable for desktop MCP clients:

```bash
ALPACA_API_KEY=... ALPACA_SECRET_KEY=... ./alpaca-mcp-server
```

Streamable HTTP on loopback:

```bash
ALPACA_API_KEY=... ALPACA_SECRET_KEY=... \
  ./alpaca-mcp-server --transport streamable-http
```

Remote binding requires a bearer token and TLS:

```bash
ALPACA_API_KEY=... ALPACA_SECRET_KEY=... MCP_BEARER_TOKEN=... \
  ./alpaca-mcp-server --transport streamable-http --host 0.0.0.0 --port 8000 \
  --tls-cert /path/to/cert.pem --tls-key /path/to/key.pem
```

The MCP endpoint is `/mcp`; the unauthenticated health endpoint is `/healthz`.

## Test

```bash
go test ./...
go test -race ./...
go vet ./...
```
