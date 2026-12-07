package connect

import "github.com/tollbit/cli/internal/client/foundry"

// Parameter is one OpenAPI parameter exposed as a CLI flag.
type Parameter struct {
	Name        string
	In          string // path, query, body
	Required    bool
	Schema      string // OpenAPI type hint
	Description string
	Enum        []any
	Default     any
}

// PricePerCall is x-tollbit.price from an operation extension.
type PricePerCall struct {
	PriceMicros int64
	Currency    string
}

// Command is one capability operation derived from operationId.
type Command struct {
	Name           string // kebab-case CLI name
	OperationID    string
	Method         string
	PathTemplate   string
	Summary        string
	Description    string
	Guidance       string
	Price          PricePerCall
	Parameters     []Parameter
	RequestBody    bool
	BodyFields     []string          // all top-level JSON body properties
	BodyFieldTypes map[string]string // OpenAPI type per body property name
	BodyRequired   []string
	BodyParameters []Parameter // schema metadata for top-level body-field flags
}

// ResolvedFunction holds parsed spec and catalog metadata.
type ResolvedFunction struct {
	Item        foundry.AgentFunctionItem
	Property    string
	Version     string
	ServerURL   string
	Commands    []Command
	DocGuidance string
}
