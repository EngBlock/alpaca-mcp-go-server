package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"

	"github.com/nathanbeddoewebdev/alpaca-mcp-go-server/internal/mcpserver"
)

type Config struct {
	Transport   string
	Profile     string
	Host        string
	Port        int
	BearerToken string
	TLSCert     string
	TLSKey      string
	Version     bool
	Help        bool
	Server      mcpserver.Config
}

func Parse(args []string, getenv func(string) string) (Config, error) {
	if len(args) > 0 && args[0] == "serve" {
		args = args[1:]
	}
	port := 8000
	if raw := strings.TrimSpace(getenv("PORT")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid PORT: %w", err)
		}
		port = parsed
	}

	flags := flag.NewFlagSet("alpaca-mcp-server", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var result Config
	flags.StringVar(&result.Transport, "transport", "stdio", "stdio or streamable-http")
	profileFromEnv := strings.TrimSpace(getenv("ALPACA_PROFILE"))
	if profileFromEnv == "" {
		profileFromEnv = mcpserver.DefaultProfile
	}
	flags.StringVar(&result.Profile, "profile", profileFromEnv, "stock, crypto, options, or all")
	flags.StringVar(&result.Host, "host", "127.0.0.1", "HTTP bind host")
	flags.IntVar(&result.Port, "port", port, "HTTP bind port")
	flags.BoolVar(&result.Version, "version", false, "print version")
	flags.BoolVar(&result.Help, "help", false, "print help")
	flags.BoolVar(&result.Help, "h", false, "print help")
	flags.StringVar(&result.TLSCert, "tls-cert", "", "TLS certificate for Streamable HTTP")
	flags.StringVar(&result.TLSKey, "tls-key", "", "TLS private key for Streamable HTTP")
	if err := flags.Parse(args); err != nil {
		return Config{}, err
	}
	if flags.NArg() != 0 {
		return Config{}, fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}
	if result.Version || result.Help {
		return result, nil
	}
	if result.Transport != "stdio" && result.Transport != "streamable-http" {
		return Config{}, fmt.Errorf("unsupported transport %q", result.Transport)
	}
	if result.Port < 1 || result.Port > 65535 {
		return Config{}, fmt.Errorf("port must be between 1 and 65535")
	}

	apiKey := strings.TrimSpace(getenv("ALPACA_API_KEY"))
	secretKey := strings.TrimSpace(getenv("ALPACA_SECRET_KEY"))
	if apiKey == "" || secretKey == "" {
		return Config{}, errors.New("ALPACA_API_KEY and ALPACA_SECRET_KEY must be set")
	}
	paper, err := parsePaper(getenv("ALPACA_PAPER_TRADE"))
	if err != nil {
		return Config{}, err
	}
	dataURL := strings.TrimSpace(getenv("DATA_API_URL"))
	if dataURL != "" && !strings.Contains(dataURL, "://") {
		dataURL = "https://" + dataURL
	}

	result.BearerToken = strings.TrimSpace(getenv("MCP_BEARER_TOKEN"))
	if result.BearerToken != "" && len(result.BearerToken) < 32 {
		return Config{}, errors.New("MCP_BEARER_TOKEN must be at least 32 characters")
	}
	if (result.TLSCert == "") != (result.TLSKey == "") {
		return Config{}, errors.New("--tls-cert and --tls-key must be provided together")
	}
	if result.Transport == "streamable-http" && !isLoopbackHost(result.Host) && result.BearerToken == "" {
		return Config{}, errors.New("MCP_BEARER_TOKEN is required when Streamable HTTP binds to a non-loopback host")
	}
	if result.Transport == "streamable-http" && !isLoopbackHost(result.Host) && result.TLSCert == "" {
		return Config{}, errors.New("TLS is required when Streamable HTTP binds to a non-loopback host; provide --tls-cert and --tls-key")
	}
	toolsets := splitList(getenv("ALPACA_TOOLSETS"))
	profileExplicit := strings.TrimSpace(getenv("ALPACA_PROFILE")) != ""
	flags.Visit(func(flag *flag.Flag) {
		if flag.Name == "profile" {
			profileExplicit = true
		}
	})
	if len(toolsets) > 0 && profileExplicit {
		return Config{}, errors.New("ALPACA_PROFILE/--profile and ALPACA_TOOLSETS cannot be used together")
	}
	if len(toolsets) > 0 {
		result.Profile = ""
	} else if result.Profile != "stock" && result.Profile != "crypto" && result.Profile != "options" && result.Profile != "all" {
		return Config{}, fmt.Errorf("unknown profile %q", result.Profile)
	}
	result.Server = mcpserver.Config{
		APIKey:            apiKey,
		SecretKey:         secretKey,
		Paper:             paper,
		Profile:           result.Profile,
		Toolsets:          toolsets,
		MarketDataBaseURL: dataURL,
	}
	return result, nil
}

func parsePaper(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	default:
		return false, fmt.Errorf("invalid ALPACA_PAPER_TRADE value %q; use true or false", value)
	}
}

func splitList(value string) []string {
	var result []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
