package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"sort"
	"strings"
)

type manifest struct {
	Operations []manifestOperation `json:"operations"`
}

type manifestOperation struct {
	Name        string `json:"name"`
	OperationID string `json:"operationId"`
	OutputRisk  string `json:"outputRisk"`
	Override    bool   `json:"override"`
	Spec        string `json:"spec"`
	Toolset     string `json:"toolset"`
}

type contractTool struct {
	Name string `json:"name"`
	Raw  json.RawMessage
}

type binding struct {
	ID          string
	ToolName    string
	Toolset     string
	Spec        string
	Method      string
	Path        string
	Parameters  []bindingParameter
	HasJSONBody bool
	WrapResult  bool
}

type bindingParameter struct {
	Name     string
	Location string
	Explode  bool
}

func main() {
	var manifestPath, contractPath, tradingPath, marketDataPath, outputPath string
	flag.StringVar(&manifestPath, "manifest", "", "tool manifest JSON")
	flag.StringVar(&contractPath, "contract", "", "reference tools/list JSON")
	flag.StringVar(&tradingPath, "trading", "", "trading OpenAPI JSON")
	flag.StringVar(&marketDataPath, "market-data", "", "market data OpenAPI JSON")
	flag.StringVar(&outputPath, "output", "", "generated Go output")
	flag.Parse()

	if err := generate(manifestPath, contractPath, map[string]string{
		"trading":     tradingPath,
		"market-data": marketDataPath,
	}, outputPath); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(manifestPath, contractPath string, specPaths map[string]string, outputPath string) error {
	if manifestPath == "" || contractPath == "" || outputPath == "" {
		return errors.New("manifest, contract, and output paths are required")
	}

	var m manifest
	if err := readJSON(manifestPath, &m); err != nil {
		return err
	}

	contractData, err := os.ReadFile(contractPath)
	if err != nil {
		return err
	}
	var rawTools []json.RawMessage
	if err := json.Unmarshal(contractData, &rawTools); err != nil {
		return err
	}
	tools := make(map[string]string, len(rawTools))
	for _, raw := range rawTools {
		var tool contractTool
		if err := json.Unmarshal(raw, &tool); err != nil {
			return err
		}
		if _, exists := tools[tool.Name]; exists {
			return fmt.Errorf("duplicate contract tool %q", tool.Name)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			return err
		}
		tools[tool.Name] = compact.String()
	}
	specs := make(map[string]map[string]any, len(specPaths))
	for name, path := range specPaths {
		var spec map[string]any
		if err := readJSON(path, &spec); err != nil {
			return fmt.Errorf("read %s spec: %w", name, err)
		}
		specs[name] = spec
	}

	var bindings []binding
	seenOperations := make(map[string]bool)
	for _, operation := range m.Operations {
		if seenOperations[operation.OperationID] {
			return fmt.Errorf("duplicate manifest operation %q", operation.OperationID)
		}
		seenOperations[operation.OperationID] = true
		if _, ok := tools[operation.Name]; !ok {
			return fmt.Errorf("tool %q is missing from compatibility contract", operation.Name)
		}
		if operation.Override {
			continue
		}
		b, err := findBinding(specs[operation.Spec], operation, contractWrapResult(tools, operation.Name))
		if err != nil {
			return err
		}
		bindings = append(bindings, b)
	}

	for _, name := range []string{"place_stock_order", "place_crypto_order", "place_option_order"} {
		if _, ok := tools[name]; !ok {
			return fmt.Errorf("override tool %q is missing from compatibility contract", name)
		}
	}

	sort.Slice(bindings, func(i, j int) bool { return bindings[i].ToolName < bindings[j].ToolName })
	risks := make(map[string]string, len(m.Operations)+3)
	for _, operation := range m.Operations {
		risks[operation.Name] = operation.OutputRisk
	}
	for _, name := range []string{"place_stock_order", "place_crypto_order", "place_option_order"} {
		risks[name] = "api_structured"
	}
	source, err := render(bindings, tools, risks)
	if err != nil {
		return err
	}
	return os.WriteFile(outputPath, source, 0o644)
}

func findBinding(spec map[string]any, manifestOp manifestOperation, wrapResult bool) (binding, error) {
	paths, ok := spec["paths"].(map[string]any)
	if !ok {
		return binding{}, errors.New("OpenAPI spec has no paths object")
	}
	for path, rawPathItem := range paths {
		pathItem, ok := rawPathItem.(map[string]any)
		if !ok {
			continue
		}
		for method, rawOperation := range pathItem {
			if !isHTTPMethod(method) {
				continue
			}
			operation, ok := rawOperation.(map[string]any)
			if !ok || operation["operationId"] != manifestOp.OperationID {
				continue
			}
			params, err := collectParameters(spec, pathItem["parameters"], operation["parameters"])
			if err != nil {
				return binding{}, fmt.Errorf("%s: %w", manifestOp.OperationID, err)
			}
			hasBody, err := hasJSONBody(spec, operation["requestBody"])
			if err != nil {
				return binding{}, fmt.Errorf("%s request body: %w", manifestOp.OperationID, err)
			}
			return binding{
				ID:          manifestOp.OperationID,
				ToolName:    manifestOp.Name,
				Toolset:     manifestOp.Toolset,
				Spec:        manifestOp.Spec,
				Method:      strings.ToUpper(method),
				Path:        path,
				Parameters:  params,
				HasJSONBody: hasBody,
				WrapResult:  wrapResult,
			}, nil
		}
	}
	return binding{}, fmt.Errorf("operation %q not found in %s spec", manifestOp.OperationID, manifestOp.Spec)
}

func collectParameters(spec map[string]any, groups ...any) ([]bindingParameter, error) {
	byKey := make(map[string]bindingParameter)
	for _, group := range groups {
		if group == nil {
			continue
		}
		items, ok := group.([]any)
		if !ok {
			return nil, errors.New("parameters is not an array")
		}
		for _, item := range items {
			param, err := resolveObject(spec, item)
			if err != nil {
				return nil, err
			}
			name, _ := param["name"].(string)
			location, _ := param["in"].(string)
			if name == "" || location == "" {
				return nil, errors.New("parameter is missing name or in")
			}
			explode, present := param["explode"].(bool)
			if !present {
				explode = location == "query"
			}
			byKey[location+"\x00"+name] = bindingParameter{Name: name, Location: location, Explode: explode}
		}
	}
	params := make([]bindingParameter, 0, len(byKey))
	for _, param := range byKey {
		params = append(params, param)
	}
	sort.Slice(params, func(i, j int) bool {
		if params[i].Location == params[j].Location {
			return params[i].Name < params[j].Name
		}
		return params[i].Location < params[j].Location
	})
	return params, nil
}

func hasJSONBody(spec map[string]any, raw any) (bool, error) {
	if raw == nil {
		return false, nil
	}
	body, err := resolveObject(spec, raw)
	if err != nil {
		return false, err
	}
	content, ok := body["content"].(map[string]any)
	if !ok {
		return false, errors.New("content is not an object")
	}
	_, hasJSON := content["application/json"]
	return hasJSON, nil
}

func resolveObject(spec map[string]any, raw any) (map[string]any, error) {
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("OpenAPI value is not an object")
	}
	ref, _ := object["$ref"].(string)
	if ref == "" {
		return object, nil
	}
	if !strings.HasPrefix(ref, "#/") {
		return nil, fmt.Errorf("external reference %q is not supported", ref)
	}
	var current any = spec
	for _, token := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		object, ok := current.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("reference %q does not resolve to an object", ref)
		}
		current, ok = object[token]
		if !ok {
			return nil, fmt.Errorf("reference %q not found", ref)
		}
	}
	resolved, ok := current.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("reference %q does not resolve to an object", ref)
	}
	return resolved, nil
}

func contractWrapResult(tools map[string]string, name string) bool {
	var tool struct {
		OutputSchema map[string]any `json:"outputSchema"`
	}
	if err := json.Unmarshal([]byte(tools[name]), &tool); err != nil {
		return false
	}
	wrapped, _ := tool.OutputSchema["x-fastmcp-wrap-result"].(bool)
	return wrapped
}

func render(bindings []binding, tools, risks map[string]string) ([]byte, error) {
	var out bytes.Buffer
	out.WriteString("// Code generated by openapi-mcp-gen; DO NOT EDIT.\n\npackage alpacaapi\n\n")
	out.WriteString("var generatedToolJSON = map[string]string{\n")
	names := make([]string, 0, len(tools))
	for name := range tools {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(&out, "\t%q: %q,\n", name, tools[name])
	}
	out.WriteString("}\n\nvar generatedOperations = []operation{\n")
	for _, b := range bindings {
		fmt.Fprintf(&out, "\t{ID: %q, ToolName: %q, Toolset: %q, Spec: %q, Method: %q, Path: %q, HasJSONBody: %t, WrapResult: %t, Parameters: []parameter{\n", b.ID, b.ToolName, b.Toolset, b.Spec, b.Method, b.Path, b.HasJSONBody, b.WrapResult)
		for _, p := range b.Parameters {
			fmt.Fprintf(&out, "\t\t{Name: %q, Location: %q, Explode: %t},\n", p.Name, p.Location, p.Explode)
		}
		out.WriteString("\t}},\n")
	}
	out.WriteString("}\n")
	out.WriteString("\nvar generatedToolRisks = map[string]string{\n")
	for _, name := range names {
		fmt.Fprintf(&out, "\t%q: %q,\n", name, risks[name])
	}
	out.WriteString("}\n")
	return format.Source(out.Bytes())
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func isHTTPMethod(method string) bool {
	switch strings.ToLower(method) {
	case "get", "put", "post", "delete", "patch", "head", "options", "trace":
		return true
	default:
		return false
	}
}
