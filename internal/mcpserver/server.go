package mcpserver

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nathanbeddoewebdev/alpaca-mcp-go-server/internal/alpacaapi"
)

const Version = "0.2.0"

const DefaultProfile = alpacaapi.DefaultProfile

type Config = alpacaapi.Config

func New(config Config) (*mcp.Server, error) {
	api, err := alpacaapi.New(config)
	if err != nil {
		return nil, err
	}
	server := mcp.NewServer(
		&mcp.Implementation{Name: "Alpaca MCP Server", Version: Version},
		nil,
	)
	if err := api.Register(server); err != nil {
		return nil, err
	}
	return server, nil
}
