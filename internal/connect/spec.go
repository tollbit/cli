package connect

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode"

	"github.com/getkin/kin-openapi/openapi3"
)

const reservedCommandSkill = "skill"

// ParseOpenAPI derives CLI commands from a spec. Only operations with x-tollbit.price are included.
func ParseOpenAPI(spec []byte) ([]Command, string, error) {
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromData(spec)
	if err != nil {
		return nil, "", fmt.Errorf("load openapi: %w", err)
	}
	docGuidance := extensionString(doc.Extensions, "x-guidance")

	if doc.Paths == nil {
		return nil, docGuidance, nil
	}

	seen := map[string]struct{}{}
	var out []Command

	for path, pathItem := range doc.Paths.Map() {
		if pathItem == nil {
			continue
		}
		for method, op := range pathItem.Operations() {
			if op == nil || !isHTTPMethod(method) {
				continue
			}
			if !hasTollbitPrice(op) {
				continue
			}
			opID := strings.TrimSpace(op.OperationID)
			if opID == "" {
				continue
			}
			cmdName := operationIDToKebab(opID)
			if cmdName == "" {
				continue
			}
			if cmdName == reservedCommandSkill {
				return nil, "", fmt.Errorf("operationId %q is reserved; rename the operation", opID)
			}
			dupKey := strings.ToLower(cmdName)
			if _, ok := seen[dupKey]; ok {
				return nil, "", fmt.Errorf("duplicate command name %q after kebab-casing", cmdName)
			}
			seen[dupKey] = struct{}{}

			params := collectParams(pathItem, op)
			bodyFields, bodyReq, bodyTypes, hasBody := bodyFields(op)
			out = append(out, Command{
				Name:           cmdName,
				OperationID:    opID,
				Method:         strings.ToUpper(method),
				PathTemplate:   path,
				Summary:        op.Summary,
				Description:    op.Description,
				Guidance:       extensionString(op.Extensions, "x-guidance"),
				Price:          parseTollbitPrice(op),
				Parameters:     params,
				RequestBody:    hasBody,
				BodyFields:     bodyFields,
				BodyFieldTypes: bodyTypes,
				BodyRequired:   bodyReq,
				BodyParameters: collectBodyParameters(op, bodyFields, bodyReq),
			})
		}
	}
	return out, docGuidance, nil
}

// ParseSpecInfo reads a spec's info.version and first server URL. Either is
// empty when the spec doesn't set it.
func ParseSpecInfo(spec []byte) (version, serverURL string, err error) {
	doc, err := openapi3.NewLoader().LoadFromData(spec)
	if err != nil {
		return "", "", fmt.Errorf("load openapi: %w", err)
	}
	if doc.Info != nil {
		version = strings.TrimSpace(doc.Info.Version)
	}
	if len(doc.Servers) > 0 && doc.Servers[0] != nil {
		serverURL = strings.TrimSpace(doc.Servers[0].URL)
	}
	return version, serverURL, nil
}

func hasTollbitPrice(op *openapi3.Operation) bool {
	_, ok := tollbitExtension(op)["price"]
	return ok
}

func parseTollbitPrice(op *openapi3.Operation) PricePerCall {
	raw, ok := tollbitExtension(op)["price"]
	if !ok {
		return PricePerCall{}
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return PricePerCall{}
	}
	var out PricePerCall
	switch v := m["priceMicros"].(type) {
	case float64:
		out.PriceMicros = int64(v)
	case int64:
		out.PriceMicros = v
	case int:
		out.PriceMicros = int64(v)
	}
	if c, ok := m["currency"].(string); ok {
		out.Currency = strings.TrimSpace(c)
	}
	return out
}

func tollbitExtension(op *openapi3.Operation) map[string]any {
	if op == nil || op.Extensions == nil {
		return nil
	}
	ext, ok := op.Extensions["x-tollbit"]
	if !ok {
		return nil
	}
	m, ok := ext.(map[string]any)
	if !ok {
		return nil
	}
	return m
}

func extensionString(ext map[string]any, key string) string {
	if ext == nil {
		return ""
	}
	v, ok := ext[key]
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func operationIDToKebab(id string) string {
	var b strings.Builder
	for i, r := range id {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		if r == '_' {
			b.WriteByte('-')
			continue
		}
		b.WriteRune(r)
	}
	return strings.Trim(b.String(), "-")
}

func isHTTPMethod(m string) bool {
	switch strings.ToUpper(m) {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func collectParams(pathItem *openapi3.PathItem, op *openapi3.Operation) []Parameter {
	var refs []*openapi3.ParameterRef
	refs = append(refs, pathItem.Parameters...)
	if op != nil {
		refs = append(refs, op.Parameters...)
	}
	var out []Parameter
	seen := map[string]struct{}{}
	for _, ref := range refs {
		if ref == nil || ref.Value == nil {
			continue
		}
		p := ref.Value
		if p.In != "path" && p.In != "query" {
			continue
		}
		if p.Name == "" {
			continue
		}
		key := p.In + ":" + p.Name
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		parameter := parameterFromSchema(p.Name, p.Required, p.Schema)
		parameter.In = p.In
		if strings.TrimSpace(p.Description) != "" {
			parameter.Description = p.Description
		}
		out = append(out, parameter)
	}
	return out
}

func bodyFields(op *openapi3.Operation) (fields []string, required []string, types map[string]string, hasJSON bool) {
	if op.RequestBody == nil || op.RequestBody.Value == nil {
		return nil, nil, nil, false
	}
	mt := op.RequestBody.Value.Content.Get("application/json")
	if mt == nil || mt.Schema == nil || mt.Schema.Value == nil {
		return nil, nil, nil, false
	}
	schema := mt.Schema.Value
	types = make(map[string]string)
	if schema.Required != nil {
		required = append(required, schema.Required...)
	}
	for name, ref := range schema.Properties {
		fields = append(fields, name)
		types[name] = schemaPropertyType(ref)
	}
	sort.Strings(fields)
	return fields, required, types, true
}

func schemaPropertyType(ref *openapi3.SchemaRef) string {
	if ref == nil || ref.Value == nil || ref.Value.Type == nil {
		return "string"
	}
	types := ref.Value.Type.Slice()
	if len(types) == 0 {
		return "string"
	}
	return types[0]
}

// FindCommand matches a CLI command name case-insensitively.
func FindCommand(commands []Command, name string) (*Command, bool) {
	lower := strings.ToLower(strings.TrimSpace(name))
	for i := range commands {
		if strings.ToLower(commands[i].Name) == lower {
			return &commands[i], true
		}
	}
	// Original operation IDs remain usable as aliases. Canonical names win.
	var match *Command
	for i := range commands {
		if strings.EqualFold(commands[i].OperationID, strings.TrimSpace(name)) {
			if match != nil {
				return nil, false
			}
			match = &commands[i]
		}
	}
	return match, match != nil
}

func parameterFromSchema(name string, required bool, ref *openapi3.SchemaRef) Parameter {
	p := Parameter{Name: name, Required: required}
	if ref == nil || ref.Value == nil {
		return p
	}
	schema := ref.Value
	p.Schema = schemaPropertyType(ref)
	p.Description = schema.Description
	p.Enum = schema.Enum
	p.Default = schema.Default
	return p
}

func collectBodyParameters(op *openapi3.Operation, fields, required []string) []Parameter {
	if len(fields) == 0 {
		return nil
	}
	schema := op.RequestBody.Value.Content.Get("application/json").Schema.Value
	requiredSet := make(map[string]bool, len(required))
	for _, name := range required {
		requiredSet[name] = true
	}
	out := make([]Parameter, 0, len(fields))
	for _, name := range fields {
		p := parameterFromSchema(name, requiredSet[name], schema.Properties[name])
		p.In = "body"
		out = append(out, p)
	}
	return out
}
