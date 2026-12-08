package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tollbit/cli/internal/client/auth"
	"github.com/tollbit/cli/internal/client/foundry"
)

func TestRunListFnsRendersResults(t *testing.T) {
	token := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.RequestURI() != "/agent/v1/tokens/identity" {
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.RequestURI())
		}
		var req auth.AgentTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.AgentIdentifier != "agent-test" {
			t.Fatalf("expected agent identifier agent-test, got %q", req.AgentIdentifier)
		}
		if req.GrantType != "self_attested" {
			t.Fatalf("expected grant_type self_attested, got %q", req.GrantType)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()

	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/foundry/agent-fns/v1/functions" {
			t.Fatalf("unexpected foundry request: %s %s", r.Method, r.URL.String())
		}
		if r.URL.Query().Get("property") != "example.com" {
			t.Fatalf("unexpected property: %q", r.URL.Query().Get("property"))
		}
		if r.URL.Query().Get("intent") != "markdown" {
			t.Fatalf("unexpected intent: %q", r.URL.Query().Get("intent"))
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("unexpected authorization header: %q", r.Header.Get("Authorization"))
		}
		_ = json.NewEncoder(w).Encode(foundry.AgentFunctionList{
			Hash: "hash-123",
			Functions: []foundry.AgentFunctionItem{{
				Name:         "Markdowner",
				Description:  "Convert HTML to Markdown",
				PartnerSlug:  "partner",
				FunctionSlug: "markdowner",
				Version:      "1.0.0",
				BaseURL:      "https://markdowner.example",
			}},
		})
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")
	config.Agent.DefaultName = "agent-test"
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"functions", "markdown", "--property", "example.com"}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	if want := "markdowner - Convert HTML to Markdown"; !strings.Contains(stdout.String(), want) {
		t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got %q", stderr.String())
	}
}

func TestListFnsNoArgsShowsHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"functions"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "tollbit functions --help") {
		t.Fatalf("expected functions help on stdout, got %q", stdout.String())
	}
}

func TestRunListFnsValidatesInputs(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		envName    string
		envDir     string
		wantCode   int
		wantStderr string
		wantStdout string
	}{
		{
			name:       "missing property",
			args:       []string{"functions", "search"},
			envDir:     t.TempDir(),
			wantCode:   2,
			wantStderr: "requires --property",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envName != "" {
				t.Setenv(testAgentDefaultNameEnvVar, tt.envName)
			}
			if tt.envDir != "" {
				t.Setenv(testCredentialsStorageDirEnvVar, tt.envDir)
			}
			var stdout, stderr bytes.Buffer
			code := executeTestCommand(tt.args, nil, &stdout, &stderr)
			if code != tt.wantCode {
				t.Fatalf("expected exit code %d, got %d", tt.wantCode, code)
			}
			if tt.wantStderr != "" && !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Fatalf("expected stderr to contain %q, got %q", tt.wantStderr, stderr.String())
			}
			if tt.wantStdout != "" && !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Fatalf("expected stdout to contain %q, got %q", tt.wantStdout, stdout.String())
			}
		})
	}
}

func TestRunListFnsUsesDefaultAnonymousProfile(t *testing.T) {
	token := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req auth.AgentTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.AgentIdentifier != "anonymous" {
			t.Fatalf("expected default profile anonymous, got %q", req.AgentIdentifier)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(foundry.AgentFunctionList{Hash: "hash-123", Functions: []foundry.AgentFunctionItem{}})
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"functions", "intent", "--property", "example.com"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
}

func TestRunListFnsUsesConfiguredDefaultProfile(t *testing.T) {
	token := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req auth.AgentTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.AgentIdentifier != "configured-agent" || req.UA == nil || *req.UA != "configured-agent/0.1" {
			t.Fatalf("unexpected token request: %#v", req)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(foundry.AgentFunctionList{Hash: "hash-123", Functions: []foundry.AgentFunctionItem{}})
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")
	config.Agent.DefaultName = "configured-agent"
	config.Agent.DefaultUserAgent = "configured-agent/0.1"
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"functions", "intent", "--property", "example.com"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
}

func TestRunListFnsUsesPersistedProfile(t *testing.T) {
	token := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req auth.AgentTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.AgentIdentifier != "agent-test" || req.UA == nil || *req.UA != "agent-test/0.1" {
			t.Fatalf("unexpected token request: %#v", req)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(foundry.AgentFunctionList{Hash: "hash-123", Functions: []foundry.AgentFunctionItem{}})
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"auth", "set", "--name", "agent-test", "--user-agent", "agent-test/0.1"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth set failed: code=%d stderr=%q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()

	code = executeTestCommandWithConfig(config, []string{"functions", "query", "--property", "example.com"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
}

func TestRunListFnsUserAgentOverridesPersistedProfile(t *testing.T) {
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
		_ = json.NewEncoder(w).Encode(foundry.AgentFunctionList{Hash: "hash-123", Functions: []foundry.AgentFunctionItem{}})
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

	code = executeTestCommandWithConfig(config, []string{"functions", "query", "--property", "example.com", "--user-agent", "flag-agent/0.1"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
}

func TestRunListFnsHonorsLimit(t *testing.T) {
	token := testAgentJWT(t)
	functions := make([]foundry.AgentFunctionItem, 0, 3)
	for _, slug := range []string{"first-fn", "second-fn", "third-fn"} {
		functions = append(functions, foundry.AgentFunctionItem{FunctionSlug: slug, Description: "does " + slug})
	}
	authSrv, foundrySrv := mockAgentFnServers(t, token, foundry.AgentFunctionList{Functions: functions}, false)
	defer authSrv.Close()
	defer foundrySrv.Close()

	config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"functions", "query", "--property", "example.com", "--limit", "2"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "second-fn") || strings.Contains(stdout.String(), "third-fn") {
		t.Fatalf("expected two results, got %q", stdout.String())
	}
}

func TestRunListFnsReportsEmptyResults(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantStdout string
	}{
		{
			name:       "browse",
			args:       []string{"functions", "--property", "example.com"},
			wantStdout: "No functions are currently available at example.com.\n",
		},
		{
			name:       "intent",
			args:       []string{"functions", "sunrise", "--property", "example.com"},
			wantStdout: "No functions matched. Browse this property's functions with: tollbit functions --property example.com\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authSrv, foundrySrv := mockAgentFnServers(t, testAgentJWT(t), foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{}}, false)
			defer authSrv.Close()
			defer foundrySrv.Close()

			config := testConfigWithServers(t, authSrv.URL, foundrySrv.URL+"/foundry")
			var stdout, stderr bytes.Buffer
			code := executeTestCommandWithConfig(config, tt.args, nil, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
			}
			if stdout.String() != tt.wantStdout {
				t.Fatalf("expected stdout %q, got %q", tt.wantStdout, stdout.String())
			}
		})
	}
}
