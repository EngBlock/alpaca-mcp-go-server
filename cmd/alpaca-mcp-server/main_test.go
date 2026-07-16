package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/nathanbeddoewebdev/alpaca-mcp-go-server/internal/mcpserver"
)

func TestVersionDoesNotRequireCredentials(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	if err := run(context.Background(), []string{"--version"}, func(string) string { return "" }, &output); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(output.String()); got != mcpserver.Version {
		t.Fatalf("version = %q, want %q", got, mcpserver.Version)
	}
}

func TestHelpDoesNotRequireCredentials(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	if err := run(context.Background(), []string{"--help"}, func(string) string { return "" }, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "--transport") {
		t.Fatalf("help output = %q", output.String())
	}
}
