package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tollbit/cli/internal/client/auth"
	"github.com/tollbit/cli/internal/client/foundry"
)

func TestConnectListFnsHelpShowsListFnsUsage(t *testing.T) {
	token := testAgentJWT(t)
	authSrv, foundrySrv := mockAgentFnServers(t, token, foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{}}, true)
	defer authSrv.Close()
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")

	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"connect", "example.com", "functions", "help"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected 0, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "tollbit connect example.com functions") {
		t.Fatalf("expected functions help, got %q", stdout.String())
	}
}

func TestListFnsAliasRunsFunctions(t *testing.T) {
	token := testAgentJWT(t)
	authSrv, foundrySrv := mockAgentFnServers(t, token, foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{}}, true)
	defer authSrv.Close()
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")
	for _, args := range [][]string{{"list-fns", "help"}, {"connect", "example.com", "list-fns", "help"}} {
		var stdout, stderr bytes.Buffer
		if code := executeTestCommandWithConfig(config, args, nil, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "tollbit functions") {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", args, code, stdout.String(), stderr.String())
		}
	}
}

func TestConnectUsesConfiguredEndpoints(t *testing.T) {
	token := testAgentJWT(t)
	authSrv, foundrySrv := mockAgentFnServers(t, token, foundry.AgentFunctionList{
		Functions: []foundry.AgentFunctionItem{{
			Name:         "Markdowner",
			Description:  "Convert HTML to Markdown",
			PartnerSlug:  "partner",
			FunctionSlug: "markdowner",
			Version:      "1.0.0",
			BaseURL:      "https://markdowner.example",
		}},
	}, true)
	defer authSrv.Close()
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{
		"connect", "example.com", "help",
	}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected 0, got %d stderr=%q", code, stderr.String())
	}
	if want := "markdowner - Convert HTML to Markdown"; !strings.Contains(stdout.String(), want) {
		t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
	}
}

func TestConnectRequiresProperty(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"connect"}, nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if !strings.Contains(stderr.String(), "property is required") {
		t.Fatalf("expected property required error, got stderr=%q", stderr.String())
	}
}

func TestConnectAliasC(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"c"}, nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
	if !strings.Contains(stderr.String(), "property is required") {
		t.Fatalf("expected property required error, got stderr=%q", stderr.String())
	}
}

func TestConnectHelpPrintsLaunch(t *testing.T) {
	token := testAgentJWT(t)
	authSrv, foundrySrv := mockAgentFnServers(t, token, foundry.AgentFunctionList{
		Hash: "idx",
		Functions: []foundry.AgentFunctionItem{{
			Name:         "Tool",
			Description:  "Does things",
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
	code := executeTestCommandWithConfig(config, []string{"connect", "example.com", "help"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected 0, got %d stderr=%q", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"example.com\n\nAvailable commands:",
		`functions "<intent>"`,
		"Functions available here (more may be available):",
		"tool - Does things",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in launch stdout: %q", want, out)
		}
	}
}

func TestConnectFunctionHelpShowsCommands(t *testing.T) {
	token := testAgentJWT(t)
	openapiSpec := readTestdata(t, "connect-function-help.json")
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/foundry/agent-fns/v1/index":
			_ = json.NewEncoder(w).Encode(foundry.AgentFunctionList{
				Functions: []foundry.AgentFunctionItem{{
					Name:         "Better Search",
					FunctionSlug: "better-search",
					PartnerSlug:  "partner",
					BaseURL:      "https://search.example",
				}},
			})
		case "/foundry/agent-fns/v1/partners/partner/functions/better-search/openapi":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(openapiSpec)
		default:
			t.Fatalf("unexpected foundry path: %s", r.URL.Path)
		}
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")

	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"connect", "example.com", "better-search", "--help"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected 0, got %d stderr=%q", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"Function: Better Search (better-search)",
		"fetch SKILL.md for this function",
		"search-articles - Search articles",
		"$0.0005 USD per call",
	} {
		if strings.Contains(out, "Operational commands:") {
			t.Fatalf("should not show operational commands header: %q", out)
		}
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in stdout: %q", want, out)
		}
	}
	if strings.Contains(out, "Guidance: Describe") {
		t.Fatalf("operational x-guidance should not appear in function help: %q", out)
	}
}

func TestConnectOperationHelpShowsCommandDetails(t *testing.T) {
	token := testAgentJWT(t)
	openapiSpec := readTestdata(t, "connect-operation-help.json")
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/foundry/agent-fns/v1/index":
			_ = json.NewEncoder(w).Encode(foundry.AgentFunctionList{
				Functions: []foundry.AgentFunctionItem{{
					Name:         "Better Search",
					FunctionSlug: "better-search",
					PartnerSlug:  "partner",
					BaseURL:      "https://search.example",
				}},
			})
		case "/foundry/agent-fns/v1/partners/partner/functions/better-search/openapi":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(openapiSpec)
		default:
			t.Fatalf("unexpected foundry path: %s", r.URL.Path)
		}
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")

	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"connect", "cnn.com", "better-search", "contextualize", "--help"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected 0, got %d stderr=%q", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"better-search contextualize - Find similar coverage across the web — $0.005 USD per call",
		"Describe the story you are covering.",
		"tollbit connect cnn.com better-search contextualize --story-url=<value>",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in stdout: %q", want, out)
		}
	}
}

func TestConnectUserAgentOverridesSavedProfileForTokenMint(t *testing.T) {
	token := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req auth.AgentTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.AgentIdentifier != "stored-agent" || req.UA == nil || *req.UA != "flag-agent/0.1" {
			t.Fatalf("unexpected token request: %#v", req)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{}})
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"auth", "set", "--name", "stored-agent", "--user-agent", "stored-agent/0.1"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth set failed: code=%d stderr=%q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()

	code = executeTestCommandWithConfig(config, []string{"connect", "--user-agent", "flag-agent/0.1", "example.com", "help"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
}

func TestConnectAcceptsGlobalConfigFlagBeforeProperty(t *testing.T) {
	token := testAgentJWT(t)
	authSrv, foundrySrv := mockAgentFnServers(t, token, foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{}}, true)
	defer authSrv.Close()
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")
	for _, args := range [][]string{
		{"connect", "--end-user-proximity", "remote", "example.com", "help"},
		{"connect", "--end-user-proximity=remote", "example.com", "help"},
	} {
		var stdout, stderr bytes.Buffer
		code := executeTestCommandWithConfig(config, args, nil, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("%v: expected exit code 0, got %d stderr=%q", args, code, stderr.String())
		}
	}
}

func TestConnectRejectsConfigFlagWithoutValue(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"connect", "--end-user-proximity"}, nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit code 2, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "connect: --end-user-proximity requires a value") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestConnectHelpListsUserAgentFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"connect", "--help"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "--user-agent") {
		t.Fatalf("expected --user-agent in connect help, got %q", stdout.String())
	}
}

func mockAgentFnServers(t *testing.T, token string, indexResp foundry.AgentFunctionList, indexOnly bool) (*httptest.Server, *httptest.Server) {
	t.Helper()
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/foundry/agent-fns/v1/index":
			_ = json.NewEncoder(w).Encode(indexResp)
		case !indexOnly && r.URL.Path == "/foundry/agent-fns/v1/functions":
			_ = json.NewEncoder(w).Encode(indexResp)
		default:
			t.Fatalf("unexpected foundry path: %s", r.URL.Path)
		}
	}))
	return authSrv, foundrySrv
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
