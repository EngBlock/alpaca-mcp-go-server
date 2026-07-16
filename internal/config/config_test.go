package config_test

import (
	"testing"

	"github.com/nathanbeddoewebdev/alpaca-mcp-go-server/internal/config"
)

func TestParseUsesSafeDefaults(t *testing.T) {
	t.Parallel()

	got, err := config.Parse(nil, env(map[string]string{
		"ALPACA_API_KEY":    "key",
		"ALPACA_SECRET_KEY": "secret",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Transport != "stdio" || got.Profile != "stock" || got.Server.Profile != "stock" || !got.Server.Paper || got.Host != "127.0.0.1" || got.Port != 8000 {
		t.Fatalf("unexpected defaults: %#v", got)
	}
}

func TestParseRejectsAmbiguousLiveTradingValue(t *testing.T) {
	t.Parallel()

	_, err := config.Parse(nil, env(map[string]string{
		"ALPACA_API_KEY":     "key",
		"ALPACA_SECRET_KEY":  "secret",
		"ALPACA_PAPER_TRADE": "ture",
	}))
	if err == nil {
		t.Fatal("expected invalid paper trading value to fail")
	}
}

func TestParseRequiresAuthenticationForRemoteHTTP(t *testing.T) {
	t.Parallel()

	_, err := config.Parse([]string{"--transport", "streamable-http", "--host", "0.0.0.0"}, env(map[string]string{
		"ALPACA_API_KEY":    "key",
		"ALPACA_SECRET_KEY": "secret",
	}))
	if err == nil {
		t.Fatal("expected remote HTTP without MCP_BEARER_TOKEN to fail")
	}
}

func TestParseRequiresTLSForRemoteHTTP(t *testing.T) {
	t.Parallel()

	_, err := config.Parse([]string{"--transport", "streamable-http", "--host", "0.0.0.0"}, env(map[string]string{
		"ALPACA_API_KEY":    "key",
		"ALPACA_SECRET_KEY": "secret",
		"MCP_BEARER_TOKEN":  "0123456789abcdef0123456789abcdef",
	}))
	if err == nil {
		t.Fatal("expected remote HTTP without TLS to fail")
	}
}

func TestParseRejectsWeakBearerToken(t *testing.T) {
	t.Parallel()

	_, err := config.Parse([]string{"--transport", "streamable-http", "--host", "0.0.0.0", "--tls-cert", "cert.pem", "--tls-key", "key.pem"}, env(map[string]string{
		"ALPACA_API_KEY":    "key",
		"ALPACA_SECRET_KEY": "secret",
		"MCP_BEARER_TOKEN":  "   ",
	}))
	if err == nil {
		t.Fatal("expected whitespace bearer token to fail")
	}
}

func TestParseToolsets(t *testing.T) {
	t.Parallel()

	got, err := config.Parse(nil, env(map[string]string{
		"ALPACA_API_KEY":    "key",
		"ALPACA_SECRET_KEY": "secret",
		"ALPACA_TOOLSETS":   " account, stock-data ",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Server.Toolsets) != 2 || got.Server.Toolsets[0] != "account" || got.Server.Toolsets[1] != "stock-data" {
		t.Fatalf("toolsets = %#v", got.Server.Toolsets)
	}
}

func TestParseRejectsProfileWithExplicitToolsets(t *testing.T) {
	t.Parallel()

	_, err := config.Parse(nil, env(map[string]string{
		"ALPACA_API_KEY": "key", "ALPACA_SECRET_KEY": "secret",
		"ALPACA_PROFILE": "all", "ALPACA_TOOLSETS": "stock-data",
	}))
	if err == nil {
		t.Fatal("expected profile and toolsets conflict")
	}
}

func TestParseRejectsUnknownProfile(t *testing.T) {
	t.Parallel()

	_, err := config.Parse(nil, env(map[string]string{
		"ALPACA_API_KEY": "key", "ALPACA_SECRET_KEY": "secret", "ALPACA_PROFILE": "stocks-only-ish",
	}))
	if err == nil {
		t.Fatal("expected unknown profile to fail")
	}
}

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}
