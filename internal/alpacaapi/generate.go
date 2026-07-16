package alpacaapi

//go:generate go run ../../cmd/openapi-mcp-gen -manifest manifest.json -contract ../../testdata/compatibility/tools.json -trading ../../modules/alpaca-mcp-server/src/alpaca_mcp_server/specs/trading-api.json -market-data ../../modules/alpaca-mcp-server/src/alpaca_mcp_server/specs/market-data-api.json -output tools_gen.go
