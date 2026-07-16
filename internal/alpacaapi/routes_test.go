package alpacaapi

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestRouteManifestMatchesToolCatalog(t *testing.T) {
	t.Parallel()

	if len(toolCatalogJSON) != 69 {
		t.Fatalf("tool catalog contains %d tools, want 69", len(toolCatalogJSON))
	}
	if len(toolOperations) != 69 {
		t.Fatalf("operation catalog contains %d tools, want 69", len(toolOperations))
	}
	if len(toolRoutes) != 69 {
		t.Fatalf("route manifest contains %d tools, want 69", len(toolRoutes))
	}

	toolNames := sortedKeys(toolCatalogJSON)
	routeNames := sortedKeys(toolRoutes)
	if !slices.Equal(routeNames, toolNames) {
		t.Fatalf("route keys differ from tool catalog\nroutes: %v\ntools:  %v", routeNames, toolNames)
	}

	operationNames := make([]string, 0, len(toolOperations))
	seen := make(map[string]bool, len(toolOperations))
	seenIDs := make(map[string]bool, len(toolOperations))
	for _, op := range toolOperations {
		if seen[op.ToolName] {
			t.Fatalf("duplicate operation for %q", op.ToolName)
		}
		seen[op.ToolName] = true
		if op.ID == "" || seenIDs[op.ID] {
			t.Fatalf("operation %q has empty or duplicate ID %q", op.ToolName, op.ID)
		}
		seenIDs[op.ID] = true
		operationNames = append(operationNames, op.ToolName)

		tool, err := decodeTool(op.ToolName)
		if err != nil {
			t.Fatalf("decode %q: %v", op.ToolName, err)
		}
		if tool.Name != op.ToolName {
			t.Errorf("schema name %q differs from operation name %q", tool.Name, op.ToolName)
		}
		outputSchema, _ := tool.OutputSchema.(map[string]any)
		wrapResult, _ := outputSchema["x-fastmcp-wrap-result"].(bool)
		if wrapResult != op.WrapResult {
			t.Errorf("operation %q WrapResult=%v, schema=%v", op.ToolName, op.WrapResult, wrapResult)
		}
	}
	slices.Sort(operationNames)
	if !slices.Equal(operationNames, toolNames) {
		t.Fatalf("operation keys differ from tool catalog\noperations: %v\ntools:      %v", operationNames, toolNames)
	}

	sdkOnlyCount, conditionalCount, httpOnlyCount := 0, 0, 0
	for name, route := range toolRoutes {
		if route.sdk == nil && route.http == nil {
			t.Errorf("route %q has no backend", name)
		}
		if route.sdk != nil && route.http != nil && route.useHTTP == nil {
			t.Errorf("conditional route %q has no HTTP predicate", name)
		}
		if route.sdk != nil && route.http != nil && len(route.triggers) == 0 {
			t.Errorf("conditional route %q has no documented triggers", name)
		}
		if route.http != nil && route.reason == "" {
			t.Errorf("HTTP route %q has no reason", name)
		}
		if route.http != nil && !knownHTTPReasons[route.reason] {
			t.Errorf("HTTP route %q has unknown reason %q", name, route.reason)
		}
		if route.http == nil && (route.reason != "" || route.useHTTP != nil) {
			t.Errorf("SDK-only route %q has HTTP metadata", name)
		}
		switch {
		case route.sdk != nil && route.http == nil:
			sdkOnlyCount++
		case route.sdk != nil && route.http != nil:
			conditionalCount++
		case route.sdk == nil && route.http != nil:
			httpOnlyCount++
		}
		op, _ := operationForTool(name)
		if route.http == nil && (op.Method != "" || op.Path != "" || op.HasJSONBody || len(op.Parameters) != 0) {
			t.Errorf("SDK-only operation %q contains raw HTTP metadata", name)
		}
	}
	if sdkOnlyCount != 9 || conditionalCount != 1 || httpOnlyCount != 59 {
		t.Fatalf("route totals = SDK %d, conditional %d, HTTP %d", sdkOnlyCount, conditionalCount, httpOnlyCount)
	}
}

func TestSDKCoverageReportContainsEveryRoute(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("../../docs/sdk-coverage.md")
	if err != nil {
		t.Fatal(err)
	}
	report := string(data)
	if !strings.Contains(report, "v3.11.0") {
		t.Fatal("SDK coverage report does not identify the SDK version")
	}
	rows := make(map[string][]string, len(toolRoutes))
	for _, line := range strings.Split(report, "\n") {
		columns := strings.Split(line, "|")
		if len(columns) != 6 || !strings.HasPrefix(strings.TrimSpace(columns[1]), "`") {
			continue
		}
		name := strings.Trim(strings.TrimSpace(columns[1]), "`")
		if _, duplicate := rows[name]; duplicate {
			t.Errorf("coverage report has duplicate row for %q", name)
		}
		rows[name] = []string{strings.TrimSpace(columns[2]), strings.Trim(strings.TrimSpace(columns[3]), "`"), strings.Trim(strings.TrimSpace(columns[4]), "`")}
	}
	if names := sortedKeys(rows); !slices.Equal(names, sortedKeys(toolRoutes)) {
		t.Errorf("coverage report keys differ from routes\nreport: %v\nroutes: %v", names, sortedKeys(toolRoutes))
	}
	sdkOnlyCount, conditionalCount, httpOnlyCount := 0, 0, 0
	for name, route := range toolRoutes {
		row, ok := rows[name]
		if !ok {
			t.Errorf("coverage report has no row for %q", name)
			continue
		}
		backend, reason, trigger := "SDK", "", ""
		switch {
		case route.sdk != nil && route.http != nil:
			backend, reason, trigger = "conditional", route.reason, strings.Join(route.triggers, "; ")
			conditionalCount++
		case route.http != nil:
			backend, reason, trigger = "HTTP", route.reason, "always"
			httpOnlyCount++
		default:
			sdkOnlyCount++
		}
		want := []string{backend, reason, trigger}
		if !slices.Equal(row, want) {
			t.Errorf("coverage row for %q = %#v, want %#v", name, row, want)
		}
	}
	totals := fmt.Sprintf("Totals: **%d SDK-only**, **%d conditional**, **%d HTTP-only**.", sdkOnlyCount, conditionalCount, httpOnlyCount)
	if strings.Count(report, totals) != 1 {
		t.Errorf("coverage report does not contain exact totals %q once", totals)
	}
}

func sortedKeys[T any](values map[string]T) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
