package connect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tollbit/cli/internal/client/foundry"
)

func readSpecFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseOpenAPI_onlyPricedOps(t *testing.T) {
	cmds, _, err := ParseOpenAPI(readSpecFixture(t, "sample-spec.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 1 {
		t.Fatalf("want 1 command, got %d", len(cmds))
	}
	if cmds[0].Name != "convert-document" {
		t.Fatalf("got command %q", cmds[0].Name)
	}
	if cmds[0].Guidance != "Use for HTML pages." {
		t.Fatalf("guidance: %q", cmds[0].Guidance)
	}
	if cmds[0].Price.PriceMicros != 100 || cmds[0].Price.Currency != "USD" {
		t.Fatalf("price: %#v", cmds[0].Price)
	}
}

func TestPrintFunctionHelpFormat(t *testing.T) {
	var buf strings.Builder
	PrintFunctionHelp(&buf, "example.com", &ResolvedFunction{
		Item: foundry.AgentFunctionItem{Name: "Better Search", FunctionSlug: "better-search"},
		Commands: []Command{{
			Name:     "search",
			Summary:  "Search articles",
			Guidance: "Should not appear in function help.",
			Price:    PricePerCall{PriceMicros: 250, Currency: "USD"},
		}},
	})
	out := buf.String()
	for _, want := range []string{
		"skill",
		"fetch SKILL.md for this function",
		"search - Search articles",
		"$0.00025 USD per call",
	} {
		if strings.Contains(out, "Operational commands:") {
			t.Fatalf("should not show operational commands header:\n%s", out)
		}
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Should not appear") {
		t.Fatalf("operational x-guidance should not be shown:\n%s", out)
	}
}

func TestFormatCommandUsageParams(t *testing.T) {
	cmds, _, err := ParseOpenAPI(readSpecFixture(t, "sample-spec.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cmds))
	}
	got := formatCommandUsageParams(&cmds[0])
	if got != "--url=<value>" {
		t.Fatalf("got %q", got)
	}
}

func TestHasTollbitPrice(t *testing.T) {
	cmds, _, err := ParseOpenAPI(readSpecFixture(t, "sample-spec.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cmds {
		if c.Name == "get-skill" {
			t.Fatal("meta operation should not be a command")
		}
	}
}

func TestParseOpenAPI_bodyFieldsIncludesOptional(t *testing.T) {
	cmds, _, err := ParseOpenAPI(readSpecFixture(t, "search-spec.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 1 {
		t.Fatalf("want 1 command, got %d", len(cmds))
	}
	cmd := cmds[0]
	if cmd.Name != "search" {
		t.Fatalf("got command %q", cmd.Name)
	}
	if len(cmd.BodyFields) != 2 || cmd.BodyFields[0] != "count" || cmd.BodyFields[1] != "query" {
		t.Fatalf("BodyFields: %#v", cmd.BodyFields)
	}
	if len(cmd.BodyRequired) != 1 || cmd.BodyRequired[0] != "query" {
		t.Fatalf("BodyRequired: %#v", cmd.BodyRequired)
	}
	if cmd.BodyFieldTypes["count"] != "integer" || cmd.BodyFieldTypes["query"] != "string" {
		t.Fatalf("BodyFieldTypes: %#v", cmd.BodyFieldTypes)
	}
	got := formatCommandUsageParams(&cmd)
	want := "--query=<value> [--count=<value>]"
	if got != want {
		t.Fatalf("usage params: got %q want %q", got, want)
	}
}
