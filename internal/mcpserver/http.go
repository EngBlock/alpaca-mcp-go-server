package mcpserver

import (
	"crypto/subtle"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func HTTPHandler(server *mcp.Server, bearerToken string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	var mcpHandler http.Handler = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{SessionTimeout: 30 * time.Minute})
	mcpHandler = http.MaxBytesHandler(mcpHandler, 4<<20)
	mcpHandler = http.NewCrossOriginProtection().Handler(mcpHandler)
	if bearerToken != "" {
		mcpHandler = requireBearer(mcpHandler, bearerToken)
	}
	mux.Handle("/mcp", mcpHandler)
	return mux
}

func requireBearer(next http.Handler, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authorization := r.Header.Get("Authorization")
		const prefix = "Bearer "
		valid := len(authorization) == len(prefix)+len(token) &&
			subtle.ConstantTimeCompare([]byte(authorization), []byte(prefix+token)) == 1
		if !valid {
			w.Header().Set("WWW-Authenticate", `Bearer realm="alpaca-mcp-server"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	}
}
