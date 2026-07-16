package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nathanbeddoewebdev/alpaca-mcp-go-server/internal/config"
	"github.com/nathanbeddoewebdev/alpaca-mcp-go-server/internal/mcpserver"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "alpaca-mcp-server:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer) error {
	settings, err := config.Parse(args, getenv)
	if err != nil {
		return err
	}
	if settings.Version {
		_, err := fmt.Fprintln(stdout, mcpserver.Version)
		return err
	}
	if settings.Help {
		_, err := fmt.Fprint(stdout, usage)
		return err
	}
	server, err := mcpserver.New(settings.Server)
	if err != nil {
		return err
	}
	if settings.Transport == "stdio" {
		return server.Run(ctx, &mcp.StdioTransport{})
	}

	httpServer := &http.Server{
		Addr:              net.JoinHostPort(settings.Host, strconv.Itoa(settings.Port)),
		Handler:           mcpserver.HTTPHandler(server, settings.BearerToken),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errCh := make(chan error, 1)
	go func() {
		if settings.TLSCert != "" {
			errCh <- httpServer.ListenAndServeTLS(settings.TLSCert, settings.TLSKey)
			return
		}
		errCh <- httpServer.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	}
}

const usage = `Usage: alpaca-mcp-server [serve] [options]

Options:
  --transport stdio|streamable-http  Transport protocol (default: stdio)
  --profile stock|crypto|options|all Tool profile (default: stock)
  --host HOST                       HTTP bind host (default: 127.0.0.1)
  --port PORT                       HTTP bind port (default: $PORT or 8000)
  --tls-cert PATH                   TLS certificate for remote HTTP
  --tls-key PATH                    TLS private key for remote HTTP
  --version                         Print version
  --help, -h                        Print help
`
