package mcpserver_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nathanbeddoewebdev/alpaca-mcp-go-server/internal/mcpserver"
)

func TestHTTPHandlerProtectsMCPRoute(t *testing.T) {
	t.Parallel()

	server, err := mcpserver.New(mcpserver.Config{APIKey: "key", SecretKey: "secret", Paper: true, Toolsets: []string{"account"}})
	if err != nil {
		t.Fatal(err)
	}
	handler := mcpserver.HTTPHandler(server, "mcp-token")

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d", health.Code)
	}

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`)))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", unauthorized.Code)
	}
	bareTokenRequest := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
	bareTokenRequest.Header.Set("Authorization", "mcp-token")
	bareToken := httptest.NewRecorder()
	handler.ServeHTTP(bareToken, bareTokenRequest)
	if bareToken.Code != http.StatusUnauthorized {
		t.Fatalf("bare token status = %d", bareToken.Code)
	}

	authorizedRequest := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
	authorizedRequest.Header.Set("Authorization", "Bearer mcp-token")
	authorized := httptest.NewRecorder()
	handler.ServeHTTP(authorized, authorizedRequest)
	if authorized.Code == http.StatusUnauthorized {
		t.Fatal("valid bearer token was rejected")
	}
}

func TestStreamableHTTPTransportListsTools(t *testing.T) {
	t.Parallel()

	server, err := mcpserver.New(mcpserver.Config{APIKey: "key", SecretKey: "secret", Paper: true, Toolsets: []string{"account"}})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(mcpserver.HTTPHandler(server, ""))
	t.Cleanup(httpServer.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "http-test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: httpServer.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	count := 0
	for _, err := range session.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 6 {
		t.Fatalf("account tool count = %d, want 6", count)
	}
}
