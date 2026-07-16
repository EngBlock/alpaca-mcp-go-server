package alpacaapi

import "context"

func (api *API) Execute(ctx context.Context, toolName string, input map[string]any) executionResult {
	op, ok := operationForTool(toolName)
	if !ok {
		return failed(errorPayload("Internal routing configuration error", "tool_name", toolName, "detail", "tool has no operation"))
	}
	if !api.enabledTool(op.ToolName, op.Toolset) {
		return failed(errorPayload("Tool is not enabled", "tool_name", toolName))
	}
	route, ok := toolRoutes[toolName]
	if !ok {
		return failed(errorPayload("Internal routing configuration error", "tool_name", toolName, "detail", "tool has no route"))
	}

	args := input
	if args == nil {
		args = map[string]any{}
	}
	if route.prepare != nil {
		prepared, err := route.prepare(api, op, args)
		if err != nil {
			return failed(errorPayload(err.Error()))
		}
		args = prepared
	}

	handler := route.sdk
	if route.sdk == nil || route.http != nil && route.useHTTP != nil && route.useHTTP(args) {
		handler = route.http
	}
	if handler == nil {
		return failed(errorPayload("Internal routing configuration error", "tool_name", toolName, "detail", "selected backend has no handler"))
	}
	return handler(api, ctx, op, args, route.ambiguousTimeout)
}

func operationForTool(toolName string) (operation, bool) {
	for _, op := range toolOperations {
		if op.ToolName == toolName {
			return op, true
		}
	}
	return operation{}, false
}
