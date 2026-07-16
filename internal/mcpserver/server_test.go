package mcpserver_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nathanbeddoewebdev/alpaca-mcp-go-server/internal/mcpserver"
)

func TestServerListsReferenceTools(t *testing.T) {
	t.Parallel()

	server, err := mcpserver.New(mcpserver.Config{
		APIKey:    "test-key",
		SecretKey: "test-secret",
		Paper:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })

	var got []string
	for tool, err := range clientSession.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, tool.Name)
	}
	slices.Sort(got)

	want := referenceToolNames(t)
	if !slices.Equal(got, want) {
		t.Fatalf("tool names differ\ngot:  %v\nwant: %v", got, want)
	}
}

func TestToolsetsDoNotLeakHistoricalTools(t *testing.T) {
	t.Parallel()

	server, err := mcpserver.New(mcpserver.Config{
		APIKey: "test-key", SecretKey: "test-secret", Paper: true,
		Toolsets: []string{"stock-data"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for tool, err := range connectClient(t, server).Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, tool.Name)
	}
	if !slices.Contains(names, "get_stock_bars") {
		t.Fatal("stock-data did not include get_stock_bars")
	}
	if slices.Contains(names, "get_crypto_bars") {
		t.Fatal("stock-data leaked get_crypto_bars")
	}
}

func TestServerToolSchemasMatchReference(t *testing.T) {
	t.Parallel()

	server, err := mcpserver.New(mcpserver.Config{APIKey: "test-key", SecretKey: "test-secret", Paper: true})
	if err != nil {
		t.Fatal(err)
	}
	session := connectClient(t, server)

	actual := make(map[string]map[string]any)
	for tool, err := range session.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(tool)
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		actual[tool.Name] = contractFields(decoded)
	}

	data, err := os.ReadFile("../../testdata/compatibility/tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var reference []map[string]any
	if err := json.Unmarshal(data, &reference); err != nil {
		t.Fatal(err)
	}
	for _, tool := range reference {
		name := tool["name"].(string)
		if !reflect.DeepEqual(actual[name], contractFields(tool)) {
			t.Errorf("tool contract differs for %s\ngot:  %#v\nwant: %#v", name, actual[name], contractFields(tool))
		}
	}
}

func contractFields(tool map[string]any) map[string]any {
	result := make(map[string]any)
	for _, field := range []string{"name", "description", "inputSchema", "outputSchema", "annotations"} {
		if value, present := tool[field]; present {
			if field == "annotations" {
				annotations := make(map[string]any)
				for name, annotation := range value.(map[string]any) {
					if annotation != false {
						annotations[name] = annotation
					}
				}
				value = annotations
			}
			if field == "outputSchema" {
				outputSchema := value.(map[string]any)
				delete(outputSchema, "x-fastmcp-wrap-result")
				value = outputSchema
			}
			result[field] = value
		}
	}
	return result
}

func referenceToolNames(t *testing.T) []string {
	t.Helper()

	data, err := os.ReadFile("../../testdata/compatibility/tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var tools []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &tools); err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(tools))
	for i, tool := range tools {
		names[i] = tool.Name
	}
	slices.Sort(names)
	return names
}
