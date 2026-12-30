// Command genoperations generates the CLI operation catalog from bundled OpenAPI JSON.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"regexp"
	"sort"
	"strings"
)

// operation is the catalog representation emitted into Go source.
type operation struct {
	Auth        string
	ID          string
	Method      string
	Path        string
	Summary     string
	Tags        []string
	Deprecated  bool
	Destructive bool
}

type openAPIOperation struct {
	Auth        string   `json:"x-cli-auth"`
	OperationID string   `json:"operationId"`
	Summary     string   `json:"summary"`
	Tags        []string `json:"tags"`
	Deprecated  bool     `json:"deprecated"`
	Destructive bool     `json:"x-cli-destructive"`
	// BifrostDestructive is the marker of the public document.
	BifrostDestructive bool `json:"x-bifrost-destructive"`
}

// openAPIDocument contains the subset of OpenAPI needed for catalog generation.
type openAPIDocument struct {
	Paths map[string]map[string]openAPIOperation `json:"paths"`
}

// allowedMethods are the path item keys that name an operation.
var allowedMethods = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "options": true}

// UnmarshalJSON reads the operations of each path item and ignores its other
// keys, such as "parameters" and "summary".
func (d *openAPIDocument) UnmarshalJSON(body []byte) error {
	var source struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(body, &source); err != nil {
		return err
	}
	d.Paths = make(map[string]map[string]openAPIOperation, len(source.Paths))
	for path, item := range source.Paths {
		d.Paths[path] = map[string]openAPIOperation{}
		for method, raw := range item {
			if !allowedMethods[strings.ToLower(method)] {
				continue
			}
			var operation openAPIOperation
			if err := json.Unmarshal(raw, &operation); err != nil {
				return fmt.Errorf("%s %s: %w", method, path, err)
			}
			d.Paths[path][method] = operation
		}
	}
	return nil
}

// exposedSDKBridgeMounts is an explicit product allowlist. Nested SDK bridge
// mounts are omitted from the CLI operation catalog unless the CLI deliberately
// exposes them; raw `bifrost request` remains available for every gateway path.
var exposedSDKBridgeMounts = map[string]struct{}{
	"langchain":  {},
	"pydanticai": {},
}

// destructiveOperationIDs lists state-changing non-DELETE operations that
// should require explicit confirmation in the CLI. DELETE operations are
// classified automatically. Keeping the exceptional operation IDs here makes
// the policy reviewable instead of relying on names or HTTP verbs at runtime.
var destructiveOperationIDs = map[string]struct{}{
	"anthropicCancelBatch":           {},
	"bedrockCancelBatchJob":          {},
	"bulkRotateVirtualKeys":          {},
	"cancelBatch":                    {},
	"cancelRecalculateCost":          {},
	"cancelResponse":                 {},
	"cancelSidekiqJob":               {},
	"cancelWarpLogEmbeddingBackfill": {},
	"geminiCancelBatch":              {},
	"openaiCancelBatch":              {},
	"openaiCancelResponse":           {},
	"redeliverWebhook":               {},
	"rotateVirtualKey":               {},
	"rotateWebhookEndpointSecret":    {},
}

// main parses the source document and writes deterministic generated Go code.
func main() {
	specPath := flag.String("spec", "", "bundled OpenAPI JSON path")
	managementPath := flag.String("management", "", "supplemental management operations JSON path")
	outputPath := flag.String("out", "catalog.gen.go", "generated Go output path")
	flag.Parse()
	if strings.TrimSpace(*specPath) == "" {
		fatalf("-spec is required")
	}
	body, err := os.ReadFile(*specPath)
	if err != nil {
		fatalf("read OpenAPI document: %v", err)
	}
	var document openAPIDocument
	if err := json.Unmarshal(body, &document); err != nil {
		fatalf("parse OpenAPI document: %v", err)
	}
	if *managementPath != "" {
		body, err := os.ReadFile(*managementPath)
		if err != nil {
			fatalf("read management operations: %v", err)
		}
		var supplement openAPIDocument
		if err := json.Unmarshal(body, &supplement); err != nil {
			fatalf("parse management operations: %v", err)
		}
		if err := mergeDocuments(&document, supplement); err != nil {
			fatalf("merge management operations: %v", err)
		}
	}
	operations, err := collectOperations(document)
	if err != nil {
		fatalf("collect operations: %v", err)
	}
	generated, err := render(operations)
	if err != nil {
		fatalf("render catalog: %v", err)
	}
	if err := os.WriteFile(*outputPath, generated, 0o644); err != nil { //nolint:gosec // G306: generated source, not a secret
		fatalf("write catalog: %v", err)
	}
}

// mergeDocuments rejects duplicate routes rather than silently overriding docs.
func mergeDocuments(document *openAPIDocument, supplement openAPIDocument) error {
	if document.Paths == nil {
		document.Paths = map[string]map[string]openAPIOperation{}
	}
	for path, item := range supplement.Paths {
		if document.Paths[path] == nil {
			document.Paths[path] = map[string]openAPIOperation{}
		}
		for method, operation := range item {
			if _, exists := document.Paths[path][method]; exists {
				return fmt.Errorf("duplicate route %s %s", method, path)
			}
			document.Paths[path][method] = operation
		}
	}
	return nil
}

// collectOperations validates operation IDs and returns a stable sorted list.
func collectOperations(document openAPIDocument) ([]operation, error) {
	seen := map[string]struct{}{}
	seenRoutes := map[string]struct{}{}
	parameters := regexp.MustCompile(`\{[^}]+\}`)
	operations := make([]operation, 0)
	for path, pathItem := range document.Paths {
		for method, source := range pathItem {
			method = strings.ToLower(method)
			if !allowedMethods[method] {
				continue
			}
			if !includeInCatalog(path, source) {
				continue
			}
			route := method + " " + parameters.ReplaceAllString(path, "{}")
			if _, duplicate := seenRoutes[route]; duplicate {
				return nil, fmt.Errorf("duplicate normalized route %s", route)
			}
			seenRoutes[route] = struct{}{}
			switch source.Auth {
			case "", "auto", "none", "management", "inference", "agent":
			default:
				return nil, fmt.Errorf("invalid auth mode %q for %s", source.Auth, source.OperationID)
			}
			if strings.TrimSpace(source.OperationID) == "" {
				return nil, fmt.Errorf("%s %s has no operationId", strings.ToUpper(method), path)
			}
			if _, ok := seen[source.OperationID]; ok {
				return nil, fmt.Errorf("duplicate operationId %q", source.OperationID)
			}
			seen[source.OperationID] = struct{}{}
			_, explicitlyDestructive := destructiveOperationIDs[source.OperationID]
			operations = append(operations, operation{
				Auth: source.Auth, ID: source.OperationID, Method: strings.ToUpper(method), Path: path,
				Summary: source.Summary, Tags: source.Tags, Deprecated: source.Deprecated,
				Destructive: method == "delete" || explicitlyDestructive || source.Destructive || source.BifrostDestructive,
			})
		}
	}
	sort.Slice(operations, func(i, j int) bool { return operations[i].ID < operations[j].ID })
	return operations, nil
}

// includeInCatalog keeps canonical operations and explicitly exposed SDK
// bridge mounts. A nested bridge identifies itself with an integration tag and
// a summary such as "(Bridge - Provider format)".
func includeInCatalog(path string, source openAPIOperation) bool {
	mount := strings.Split(strings.TrimPrefix(path, "/"), "/")[0]
	for _, tag := range source.Tags {
		integration, ok := strings.CutSuffix(tag, " Integration")
		if !ok || !strings.Contains(source.Summary, "("+integration+" - ") {
			continue
		}
		_, exposed := exposedSDKBridgeMounts[strings.ToLower(mount)]
		return exposed
	}
	return true
}

// render emits gofmt-formatted source for the operation catalog.
func render(operations []operation) ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteString("// Code generated by go generate; DO NOT EDIT.\n\n")
	buffer.WriteString("package operations\n\n")
	buffer.WriteString("// Catalog contains public OpenAPI and supplemental management operations.\n")
	buffer.WriteString("var Catalog = []Operation{\n")
	for _, operation := range operations {
		fmt.Fprintf(&buffer, "{ID: %q, Method: %q, Path: %q, Summary: %q, Tags: %#v, Deprecated: %t",
			operation.ID, operation.Method, operation.Path, operation.Summary, operation.Tags, operation.Deprecated)
		if operation.Auth != "" {
			fmt.Fprintf(&buffer, ", Auth: %q", operation.Auth)
		}
		if operation.Destructive {
			buffer.WriteString(", Destructive: true")
		}
		buffer.WriteString("},\n")
	}
	buffer.WriteString("}\n")
	return format.Source(buffer.Bytes())
}

// fatalf prints a generation failure and terminates with a non-zero exit code.
func fatalf(format string, arguments ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", arguments...)
	os.Exit(1)
}
