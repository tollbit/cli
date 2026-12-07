package connect

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tollbit/cli/internal/client/foundry"
)

func TestPrintConnectHelpFormat(t *testing.T) {
	var buf bytes.Buffer
	PrintConnectHelp(&buf, "example.com", foundry.AgentFunctionList{
		Functions: []foundry.AgentFunctionItem{{
			FunctionSlug: "markdowner",
			Description:  "Convert HTML to Markdown",
		}},
	})
	out := buf.String()
	for _, want := range []string{
		"example.com\n\nAvailable commands:",
		"Browse available functions (up to 50)",
		"Search functions by describing your task (up to 10)",
		"Functions available here (more may be available):",
		"markdowner - Convert HTML to Markdown",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestPrintListFnsHelpIncludesUsage(t *testing.T) {
	var buf bytes.Buffer
	PrintListFnsHelp(&buf, "example.com")
	out := buf.String()
	for _, want := range []string{
		"tollbit functions --help",
		"tollbit connect example.com functions --help",
		"--property",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestIsHelpArg(t *testing.T) {
	for _, arg := range []string{"help", "--help", "-h", `"help"`} {
		if !IsHelpArg(arg) {
			t.Fatalf("expected help arg %q", arg)
		}
	}
	if IsHelpArg("markdown") {
		t.Fatal("expected false for query")
	}
}

func TestFormatPricePerCall(t *testing.T) {
	tests := []struct {
		price PricePerCall
		want  string
	}{
		{PricePerCall{PriceMicros: 0, Currency: "USD"}, "free"},
		{PricePerCall{PriceMicros: 50_000, Currency: "USD"}, "$0.05 USD per call"},
		{PricePerCall{PriceMicros: 10, Currency: "USD"}, "$0.00001 USD per call"},
		{PricePerCall{PriceMicros: 1, Currency: "USD"}, "$0.000001 USD per call"},
		{PricePerCall{PriceMicros: 100, Currency: "USD"}, "$0.0001 USD per call"},
		{PricePerCall{PriceMicros: 500, Currency: "USD"}, "$0.0005 USD per call"},
		{PricePerCall{PriceMicros: 150_000, Currency: "USD"}, "$0.15 USD per call"},
		{PricePerCall{PriceMicros: 1_000_000, Currency: "USD"}, "$1 USD per call"},
	}
	for _, tt := range tests {
		if got := FormatPricePerCall(tt.price); got != tt.want {
			t.Fatalf("FormatPricePerCall(%#v) = %q, want %q", tt.price, got, tt.want)
		}
	}
}

func TestPrintFunctionHelpAlignsCommandDashes(t *testing.T) {
	var buf strings.Builder
	PrintFunctionHelp(&buf, "example.com", &ResolvedFunction{
		Item: foundry.AgentFunctionItem{Name: "Tool", FunctionSlug: "tool"},
		Commands: []Command{
			{Name: "go", Summary: "Short", Price: PricePerCall{PriceMicros: 0, Currency: "USD"}},
			{Name: "convert-document", Summary: "Longer op", Price: PricePerCall{PriceMicros: 10, Currency: "USD"}},
		},
	})
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	var cmdLines []string
	for _, line := range lines {
		if strings.Contains(line, " - ") {
			cmdLines = append(cmdLines, line)
		}
	}
	if len(cmdLines) < 3 {
		t.Fatalf("expected skill + 2 commands, got %v", cmdLines)
	}
	dashCol := strings.Index(cmdLines[0], " - ")
	for _, line := range cmdLines[1:] {
		if strings.Index(line, " - ") != dashCol {
			t.Fatalf("misaligned dash in %q (want column %d)", line, dashCol)
		}
	}
	if !strings.Contains(buf.String(), " — free") {
		t.Fatalf("expected free price, got:\n%s", buf.String())
	}
}

func TestPrintOperationHelpCLI(t *testing.T) {
	var buf strings.Builder
	PrintOperationHelp(&buf, &ResolvedFunction{
		Item: foundry.AgentFunctionItem{FunctionSlug: "better-search"},
	}, &Command{
		Name:     "contextualize",
		Summary:  "Find similar coverage across the web",
		Guidance: "Describe the story you are covering.",
		Price:    PricePerCall{PriceMicros: 5_000, Currency: "USD"},
		Parameters: []Parameter{{
			Name: "story_url", In: "query", Required: true,
		}},
	}, OperationHelpOptions{Property: "cnn.com"})
	out := buf.String()
	for _, want := range []string{
		"better-search contextualize - Find similar coverage across the web — $0.005 USD per call",
		"Describe the story you are covering.",
		"Usage:",
		"tollbit connect cnn.com better-search contextualize --story-url=<value>",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestPrintOperationHelpREPL(t *testing.T) {
	var buf strings.Builder
	PrintOperationHelp(&buf, &ResolvedFunction{
		Item: foundry.AgentFunctionItem{FunctionSlug: "better-search"},
	}, &Command{
		Name:       "contextualize",
		Summary:    "Find similar coverage across the web",
		Parameters: []Parameter{{Name: "story_url", In: "query", Required: true}},
	}, OperationHelpOptions{Interactive: true})
	if !strings.Contains(buf.String(), "better-search contextualize --story-url=<value>") {
		t.Fatalf("got %q", buf.String())
	}
	if strings.Contains(buf.String(), "tollbit connect") {
		t.Fatal("REPL usage should omit tollbit connect prefix")
	}
}

func TestPrintListFnsResultsMatchesHelpFunctionFormat(t *testing.T) {
	var buf bytes.Buffer
	PrintListFnsResults(&buf, foundry.AgentFunctionList{
		Functions: []foundry.AgentFunctionItem{{
			FunctionSlug: "markdowner",
			Description:  "Convert HTML to Markdown",
		}},
	}, 10)
	got := strings.TrimSpace(buf.String())
	want := "markdowner - Convert HTML to Markdown"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestOperationHelpIncludesOptionalFlagsUsingActualCLINames(t *testing.T) {
	var out bytes.Buffer
	PrintOperationHelp(&out, &ResolvedFunction{Item: foundry.AgentFunctionItem{FunctionSlug: "inventory"}}, &Command{Name: "search", Parameters: []Parameter{{Name: "zip", Required: true}, {Name: "bodyStyle"}, {Name: "maxPrice"}}}, OperationHelpOptions{Property: "example.com"})
	for _, flag := range []string{"--zip=<value>", "[--body-style=<value>]", "[--max-price=<value>]"} {
		if !strings.Contains(out.String(), flag) {
			t.Fatalf("missing %s in %s", flag, out.String())
		}
	}
}

func TestOperationHelpShowsJSONAlternativeWithBodyFields(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		var buf strings.Builder
		PrintOperationHelp(&buf, &ResolvedFunction{Item: foundry.AgentFunctionItem{FunctionSlug: "book"}}, &Command{
			Name: "read-page", RequestBody: true, BodyFields: []string{"sessionId"}, BodyRequired: []string{"sessionId"},
		}, OperationHelpOptions{Property: "example.com", Interactive: interactive})
		for _, want := range []string{"--session-id", "--name value", "--body-file=request.json", "--body-file=-", "instead of body field flags", "original schema field names"} {
			if !strings.Contains(buf.String(), want) {
				t.Errorf("missing %q in %s", want, buf.String())
			}
		}
	}
}

func TestOperationHelpPreservesOpenAPIParameterMetadata(t *testing.T) {
	commands, _, err := ParseOpenAPI(readSpecFixture(t, "parameter-help.json"))
	if err != nil {
		t.Fatal(err)
	}
	cmd, ok := FindCommand(commands, "search-vehicles")
	if !ok {
		t.Fatal("missing search command")
	}
	var out strings.Builder
	PrintOperationHelp(&out, &ResolvedFunction{Item: foundry.AgentFunctionItem{FunctionSlug: "vehicles"}}, cmd, OperationHelpOptions{Property: "example.com"})
	for _, want := range []string{
		"required; string. Market to search.",
		`optional; string; default: "suv"; choices: "sedan", "suv". Published vehicle body style.`,
		"optional; number. Maximum advertised price in USD.",
		"required; string. Short model name.",
		"optional; boolean; default: false. Include unavailable stock.",
		"optional; integer; default: 0",
		`choices: "price-asc", "distance-asc". Result ordering.`,
		"--body-style", "--max-price", "--include-sold", "--body-file=-",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "Lower priority") {
		t.Fatal("parameter description should override schema description")
	}
	flags, missing, err := ParseInvocationFlags(cmd, []string{"--market", "us", "--query", "GLC", "--max-price", "50000"})
	if err != nil || len(missing) > 0 {
		t.Fatalf("parse: %v, missing: %v", err, missing)
	}
	if _, supplied := flags.Body["includeSold"]; supplied {
		t.Fatal("help metadata must not inject optional defaults into requests")
	}
	if flags.Query["maxPrice"] != "50000" {
		t.Fatalf("schema name was not preserved: %v", flags.Query)
	}
}
