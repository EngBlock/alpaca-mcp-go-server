# Alpaca MCP Server for Go

Go port of [Alpaca's MCP server](https://github.com/alpacahq/alpaca-mcp-server), built on the [official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk). The Python implementation is retained as a submodule under `modules/alpaca-mcp-server` as the compatibility reference.

The server exposes the same 69 MCP tools for account management, trading, watchlists, assets, and market data. Tool schemas are generated from the reference contract and Alpaca's bundled OpenAPI specifications. Historical market-data and order-placement tools remain hand-written because they add behavior beyond the raw API operations.

## Build

```bash
git submodule update --init
go build ./cmd/alpaca-mcp-server
```

The only direct non-standard-library dependency is `github.com/modelcontextprotocol/go-sdk`.

## Configuration

Required environment variables:

```text
ALPACA_API_KEY
ALPACA_SECRET_KEY
```

Optional environment variables:

```text
ALPACA_PAPER_TRADE=true
ALPACA_TOOLSETS=account,stock-data
DATA_API_URL=https://data.alpaca.markets
MCP_BEARER_TOKEN=at-least-32-characters-for-http-auth
PORT=8000
```

Paper trading is the default. Invalid `ALPACA_PAPER_TRADE` values are rejected rather than falling through to live trading.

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

The MCP endpoint is `/mcp`; the unauthenticated health endpoint is `/healthz`. Legacy SSE is intentionally omitted from this port's initial transport surface.

## Regenerate Tools

The generator reads the compatibility fixture, manifest, and OpenAPI specifications from the Python reference submodule:

```bash
go generate ./internal/alpacaapi
```

To refresh the reference contract after updating the submodule:

```bash
uv run --frozen --project modules/alpaca-mcp-server \
  python scripts/export_python_contract.py \
  testdata/compatibility/tools.json \
  --manifest internal/alpacaapi/manifest.json
go generate ./internal/alpacaapi
```

## Test

```bash
go test ./...
go test -race ./...
go vet ./...
```
