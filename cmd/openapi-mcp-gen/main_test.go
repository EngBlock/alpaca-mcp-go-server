package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestGeneratedToolsAreCurrent(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")
	output := filepath.Join(t.TempDir(), "tools_gen.go")
	err := generate(
		filepath.Join(root, "internal", "alpacaapi", "manifest.json"),
		filepath.Join(root, "testdata", "compatibility", "tools.json"),
		map[string]string{
			"trading":     filepath.Join(root, "modules", "alpaca-mcp-server", "src", "alpaca_mcp_server", "specs", "trading-api.json"),
			"market-data": filepath.Join(root, "modules", "alpaca-mcp-server", "src", "alpaca_mcp_server", "specs", "market-data-api.json"),
		},
		output,
	)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(root, "internal", "alpacaapi", "tools_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("generated tools are stale; run go generate ./internal/alpacaapi")
	}
}

func TestRequestBodyReferenceErrorsAreNotIgnored(t *testing.T) {
	t.Parallel()

	_, err := hasJSONBody(map[string]any{}, map[string]any{"$ref": "#/components/requestBodies/Missing"})
	if err == nil {
		t.Fatal("expected unresolved request body reference to fail")
	}
}
