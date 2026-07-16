package alpacaapi

import "fmt"

func validateCatalog() error {
	if len(toolCatalogJSON) != 69 || len(toolOperations) != 69 || len(toolRoutes) != 69 {
		return fmt.Errorf("invalid Alpaca tool catalog: schemas=%d operations=%d routes=%d, want 69 each", len(toolCatalogJSON), len(toolOperations), len(toolRoutes))
	}
	seen := make(map[string]bool, len(toolOperations))
	for _, op := range toolOperations {
		if seen[op.ToolName] {
			return fmt.Errorf("invalid Alpaca tool catalog: duplicate operation %q", op.ToolName)
		}
		seen[op.ToolName] = true
		if _, ok := toolCatalogJSON[op.ToolName]; !ok {
			return fmt.Errorf("invalid Alpaca tool catalog: operation %q has no schema", op.ToolName)
		}
		if _, ok := toolRoutes[op.ToolName]; !ok {
			return fmt.Errorf("invalid Alpaca tool catalog: operation %q has no route", op.ToolName)
		}
		if !knownToolsets[op.Toolset] {
			return fmt.Errorf("invalid Alpaca tool catalog: operation %q has unknown toolset %q", op.ToolName, op.Toolset)
		}
		if op.Spec != "trading" && op.Spec != "market-data" {
			return fmt.Errorf("invalid Alpaca tool catalog: operation %q has unknown spec %q", op.ToolName, op.Spec)
		}
		if risk := toolRisks[op.ToolName]; risk != "api_structured" && risk != "external_text" {
			return fmt.Errorf("invalid Alpaca tool catalog: operation %q has invalid risk %q", op.ToolName, risk)
		}
		route := toolRoutes[op.ToolName]
		if route.http == nil && (op.Method != "" || op.Path != "" || op.HasJSONBody || len(op.Parameters) != 0) {
			return fmt.Errorf("invalid Alpaca tool catalog: SDK-only operation %q contains HTTP metadata", op.ToolName)
		}
		if route.http != nil && (op.Method == "" || op.Path == "") {
			return fmt.Errorf("invalid Alpaca tool catalog: HTTP operation %q has incomplete HTTP metadata", op.ToolName)
		}
	}
	for name, route := range toolRoutes {
		if !seen[name] {
			return fmt.Errorf("invalid Alpaca tool catalog: route %q has no operation", name)
		}
		if route.sdk == nil && route.http == nil {
			return fmt.Errorf("invalid Alpaca tool catalog: route %q has no backend", name)
		}
		if route.http != nil && route.reason == "" {
			return fmt.Errorf("invalid Alpaca tool catalog: HTTP route %q has no reason", name)
		}
		if route.http != nil && !knownHTTPReasons[route.reason] {
			return fmt.Errorf("invalid Alpaca tool catalog: HTTP route %q has unknown reason %q", name, route.reason)
		}
	}
	return nil
}
