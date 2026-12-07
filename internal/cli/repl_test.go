package cli

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/tollbit/cli/internal/client/foundry"
)

func TestSplitReplArgs(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{`help`, []string{"help"}},
		{`functions "markdown"`, []string{"functions", "markdown"}},
		{`markdowner skill`, []string{"markdowner", "skill"}},
		{`"a b"`, []string{"a b"}},
	}
	for _, tt := range tests {
		got, err := splitReplArgs(tt.in)
		if err != nil {
			t.Fatalf("splitReplArgs(%q): %v", tt.in, err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Fatalf("splitReplArgs(%q): got %#v want %#v", tt.in, got, tt.want)
		}
	}
}

func TestSplitReplArgsEscapedQuoteInsideQuotes(t *testing.T) {
	got, err := splitReplArgs(`functions "\"quoted\""`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"functions", `"quoted"`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestSplitReplArgsUnterminatedQuote(t *testing.T) {
	_, err := splitReplArgs(`functions "foo`)
	if err == nil {
		t.Fatal("expected error for unterminated quote")
	}
}

func TestConnectREPLShowsPropertyPrompt(t *testing.T) {
	token := testAgentJWT(t)
	authSrv, foundrySrv := mockAgentFnServers(t, token, foundry.AgentFunctionList{
		Hash: "idx",
		Functions: []foundry.AgentFunctionItem{{
			Name:         "Tool",
			Description:  "Desc",
			PartnerSlug:  "p",
			FunctionSlug: "tool",
			Version:      "1",
			BaseURL:      "https://tool.example",
		}},
	}, true)
	defer authSrv.Close()
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")

	var stdout, stderr bytes.Buffer
	in := strings.NewReader("exit\n")
	code := executeTestCommandWithConfig(config, []string{"connect", "example.com"}, in, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected 0, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "tollbit (example.com) >") {
		t.Fatalf("expected property prompt on stderr, got %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "tool - Desc") {
		t.Fatalf("expected launch listing on stderr, got %q", stderr.String())
	}
}

func TestConnectNestedConnectMessage(t *testing.T) {
	token := testAgentJWT(t)
	authSrv, foundrySrv := mockAgentFnServers(t, token, foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{}}, true)
	defer authSrv.Close()
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")

	var stdout, stderr bytes.Buffer
	in := strings.NewReader("connect\nexit\n")
	code := executeTestCommandWithConfig(config, []string{"connect", "example.com"}, in, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected 0, got %d", code)
	}
	if !strings.Contains(stderr.String(), "already in interactive session") {
		t.Fatalf("expected nested connect warning, stderr=%q", stderr.String())
	}
}

func TestConnectREPLFailingLineKeepsSession(t *testing.T) {
	token := testAgentJWT(t)
	authSrv, foundrySrv := mockAgentFnServers(t, token, foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{}}, false)
	defer authSrv.Close()
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")

	var stdout, stderr bytes.Buffer
	in := strings.NewReader("missing-fn\nquit\n")
	code := executeTestCommandWithConfig(config, []string{"connect", "example.com"}, in, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected 0, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), `unknown function "missing-fn" at property example.com`) {
		t.Fatalf("expected the failing line's error on stderr, got %q", stderr.String())
	}
	if strings.Count(stderr.String(), "tollbit (example.com) >") != 2 {
		t.Fatalf("expected the session to prompt again after the error, got %q", stderr.String())
	}
}
