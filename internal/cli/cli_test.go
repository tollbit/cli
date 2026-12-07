package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/tabwriter"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/tollbit/cli/internal/agentauth"
	"github.com/tollbit/cli/internal/app"
	"github.com/tollbit/cli/internal/client/auth"
	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/client/tollbit"
	"github.com/tollbit/cli/internal/configuration"
	"github.com/tollbit/cli/internal/connect"
	"github.com/tollbit/cli/internal/tokens/agent"
	"github.com/tollbit/cli/internal/version"
)

const testGatewayBaseURLEnvVar = "TOLLBIT_GATEWAY_BASE_URL"
const testFoundryBaseURLEnvVar = "TOLLBIT_FOUNDRY_BASE_URL"
const testAuthBaseURLEnvVar = "TOLLBIT_AUTH_BASE_URL"
const testCredentialsStorageDirEnvVar = "TOLLBIT_CREDENTIALS_STORAGE_DIR"
const testAgentDefaultNameEnvVar = "TOLLBIT_AGENT_DEFAULT_NAME"
const testAgentDefaultUserAgentEnvVar = "TOLLBIT_AGENT_DEFAULT_USER_AGENT"

func executeTestCommand(args []string, stdin io.Reader, stdout, stderr *bytes.Buffer) int {
	cmd := NewCommandTree(app.NewFactory(testConfig()))
	cmd.SetArgs(args)
	cmd.SetIn(stdin)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	err := cmd.Execute()
	if err != nil {
		fmt.Fprintln(stderr, err)
	}
	return ExitCode(err)
}

func statusLineValue(output, label string) string {
	for line := range strings.SplitSeq(output, "\n") {
		if strings.HasPrefix(line, label) {
			return strings.TrimSpace(strings.TrimPrefix(line, label))
		}
	}
	return ""
}

func assertStatusValueAlignment(t *testing.T, output string, values []string) {
	t.Helper()
	wantColumn := -1
	for _, value := range values {
		column := -1
		for line := range strings.SplitSeq(output, "\n") {
			if index := strings.Index(line, value); index >= 0 {
				column = index
				break
			}
		}
		if column < 0 {
			t.Fatalf("expected status output to contain %q, got %q", value, output)
		}
		if wantColumn < 0 {
			wantColumn = column
			continue
		}
		if column != wantColumn {
			t.Fatalf("expected %q at column %d, got column %d in %q", value, wantColumn, column, output)
		}
	}
}

func testConfigWithServers(t *testing.T, authBaseURL string, foundryBaseURL string) configuration.Config {
	t.Helper()
	config := testConfig()
	storageDir := t.TempDir()
	config.Runtime.StateDir = storageDir
	config.Credentials.StorageDir = storageDir
	if authBaseURL != "" {
		config.Auth.BaseURL = authBaseURL
	}
	if foundryBaseURL != "" {
		config.Foundry.BaseURL = foundryBaseURL
	}
	return config
}

func testConfig() configuration.Config {
	gatewayBaseURL := os.Getenv(testGatewayBaseURLEnvVar)
	if gatewayBaseURL == "" {
		gatewayBaseURL = "https://gateway.tollbit.com"
	}
	foundryBaseURL := os.Getenv(testFoundryBaseURLEnvVar)
	if foundryBaseURL == "" {
		foundryBaseURL = "https://gateway.tollbit.com/foundry"
	}
	authBaseURL := os.Getenv(testAuthBaseURLEnvVar)
	if authBaseURL == "" {
		authBaseURL = "https://oauth.tollbit.com"
	}
	storageDir := os.Getenv(testCredentialsStorageDirEnvVar)
	if storageDir == "" {
		storageDir = filepath.Join(os.TempDir(), "tollbit-cli-test-credentials")
	}
	agentDefaultName := os.Getenv(testAgentDefaultNameEnvVar)
	if agentDefaultName == "" {
		agentDefaultName = "anonymous"
	}
	agentDefaultUserAgent := os.Getenv(testAgentDefaultUserAgentEnvVar)
	return configuration.Config{
		App: configuration.AppConfig{
			Name: "tollbit",
		},
		Analytics: configuration.AnalyticsConfig{BaseURL: "https://gateway.tollbit.com"},
		Runtime:   configuration.RuntimeConfig{EndUserProximity: configuration.RuntimeEndUserProximityLocal, StateDir: storageDir},
		Auth: configuration.AuthConfig{
			BaseURL:          authBaseURL,
			UseRefreshTokens: true,
			Consent: configuration.ConsentConfig{
				Strategy: configuration.ConsentStrategyConfig{
					Local:  configuration.ConsentStrategyRedirect,
					Remote: configuration.ConsentStrategyBrowserSelectIcon,
				},
			},
			BrowserConsent: configuration.BrowserConsentConfig{
				CallbackAddress: "127.0.0.1:54321",
				Timeout:         3 * time.Minute,
				AutoOpenBrowser: false,
			},
		},
		Agent: configuration.AgentConfig{
			DefaultName:          agentDefaultName,
			DefaultUserAgent:     agentDefaultUserAgent,
			RegisterUserAgentURL: "https://hack.tollbit.com/my-agents",
		},
		Credentials: configuration.CredentialsConfig{StorageDir: storageDir},
		Foundry:     configuration.FoundryConfig{BaseURL: foundryBaseURL},
		Gateway:     configuration.GatewayConfig{BaseURL: gatewayBaseURL},
		Update:      configuration.UpdateConfig{ReleaseBaseURLs: []string{"https://github.com/tollbit/cli/releases/download"}},
	}
}

func TestRunSearchRendersResults(t *testing.T) {
	token := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.RequestURI() != "/agent/v1/tokens/identity" {
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.RequestURI())
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()

	gatewaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/agents/v1/search" {
			t.Fatalf("unexpected gateway request: %s %s", r.Method, r.URL.String())
		}
		if r.URL.Query().Get("q") != "climate policy" {
			t.Fatalf("unexpected q: %q", r.URL.Query().Get("q"))
		}
		if r.URL.Query().Get("includeFunctions") != "true" {
			t.Fatalf("unexpected includeFunctions: %q", r.URL.Query().Get("includeFunctions"))
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("unexpected authorization header: %q", r.Header.Get("Authorization"))
		}
		_ = json.NewEncoder(w).Encode(tollbit.PagedSearchResultResponse{
			NextToken: "page-2",
			Items: []tollbit.SearchResult{{
				Title:         "Climate Policy Overview",
				URL:           "https://example.com/climate",
				PublishedDate: "2024-06-01",
				Publisher:     tollbit.Publisher{Domain: "example.com", Name: "Example News"},
				Availability:  tollbit.Availability{Discoverable: true, ReadyToLicense: true},
			}},
		})
	}))
	defer gatewaySrv.Close()

	t.Setenv(testAuthBaseURLEnvVar, authSrv.URL)
	t.Setenv(testGatewayBaseURLEnvVar, gatewaySrv.URL)
	t.Setenv(testCredentialsStorageDirEnvVar, t.TempDir())
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"search", "climate policy", "--size", "5"}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	if want := "Climate Policy Overview"; !strings.Contains(stdout.String(), want) {
		t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
	}
	if want := "In TollBit network"; !strings.Contains(stdout.String(), want) {
		t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
	}
	if want := "Programmatic"; !strings.Contains(stdout.String(), want) {
		t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
	}
	if want := "page-2"; !strings.Contains(stdout.String(), want) {
		t.Fatalf("expected stdout to contain next-token hint, got %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "To get pricing:") {
		t.Fatalf("expected pricing leading command on stderr, not stdout; got %q", stdout.String())
	}
	if want := "To get pricing: tollbit content pricing <url>[,<url>...]"; !strings.Contains(stderr.String(), want) {
		t.Fatalf("expected stderr to contain pricing leading command, got %q", stderr.String())
	}
}

func TestRunSearchJSON(t *testing.T) {
	token := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()

	gatewaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(tollbit.PagedSearchResultResponse{
			Items: []tollbit.SearchResult{{
				Title: "Result",
				URL:   "https://example.com/a",
			}},
		})
	}))
	defer gatewaySrv.Close()

	t.Setenv(testAuthBaseURLEnvVar, authSrv.URL)
	t.Setenv(testGatewayBaseURLEnvVar, gatewaySrv.URL)
	t.Setenv(testCredentialsStorageDirEnvVar, t.TempDir())
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"search", "test", "--json"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "To get pricing:") {
		t.Fatalf("expected no leading command in --json output, got %q", stdout.String())
	}
	if strings.Contains(stderr.String(), "To get pricing:") {
		t.Fatalf("expected no leading command on stderr for --json, got %q", stderr.String())
	}
	if strings.Contains(stdout.String(), `"functions"`) {
		t.Fatalf("expected absent functions key in --json output, got %q", stdout.String())
	}
	var resp tollbit.PagedSearchResultResponse
	if err := json.NewDecoder(&stdout).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Items) != 1 || resp.Items[0].Title != "Result" {
		t.Fatalf("unexpected json response: %#v", resp)
	}
	if resp.Functions != nil {
		t.Fatalf("expected nil functions, got %#v", resp.Functions)
	}
}

func runSearchWithResponse(t *testing.T, resp tollbit.PagedSearchResultResponse, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	token := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	t.Cleanup(authSrv.Close)

	gatewaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("includeFunctions") != "true" {
			t.Errorf("unexpected includeFunctions: %q", r.URL.Query().Get("includeFunctions"))
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(gatewaySrv.Close)

	t.Setenv(testAuthBaseURLEnvVar, authSrv.URL)
	t.Setenv(testGatewayBaseURLEnvVar, gatewaySrv.URL)
	t.Setenv(testCredentialsStorageDirEnvVar, t.TempDir())
	var outBuf, errBuf bytes.Buffer
	code = executeTestCommand(args, nil, &outBuf, &errBuf)
	return outBuf.String(), errBuf.String(), code
}

func TestRunSearchRendersFunctions(t *testing.T) {
	fns := []foundry.AgentFunctionItem{{
		Name:         "Convert HTML",
		Description:  "Converts HTML to plain text",
		FunctionSlug: "convert",
		Property:     "example.com",
	}, {
		Name:         "Summarize",
		Description:  "   ",
		FunctionSlug: "summarize",
		Property:     "news.example",
	}}
	stdout, stderr, code := runSearchWithResponse(t, tollbit.PagedSearchResultResponse{
		NextToken: "page-2",
		Items: []tollbit.SearchResult{{
			Title:         "Climate Policy Overview",
			URL:           "https://example.com/climate",
			PublishedDate: "2024-06-01",
			Publisher:     tollbit.Publisher{Domain: "example.com", Name: "Example News"},
			Availability:  tollbit.Availability{Discoverable: true, ReadyToLicense: true},
		}},
		Functions: &fns,
	}, "search", "climate policy")
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr)
	}
	for _, want := range []string{
		"Climate Policy Overview",
		"Related agent functions:",
		"1. Convert HTML [convert] @ example.com",
		"Converts HTML to plain text",
		"tollbit connect example.com convert --help",
		"2. Summarize [summarize] @ news.example",
		"tollbit connect news.example summarize --help",
		`More results available. Pass --next-token "page-2" to continue.`,
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected stdout to contain %q, got %q", want, stdout)
		}
	}
	if strings.Contains(stdout, "No agent functions found.") {
		t.Fatalf("did not expect empty-functions message, got %q", stdout)
	}
	if strings.Count(stdout, "Converts HTML to plain text") != 1 {
		t.Fatalf("expected description once, got %q", stdout)
	}
	if idxFns, idxNext := strings.Index(stdout, "Related agent functions:"), strings.Index(stdout, "More results available."); idxFns < 0 || idxNext < 0 || idxFns > idxNext {
		t.Fatalf("expected functions section before next-token line, got %q", stdout)
	}
	if strings.Contains(stdout, "To get pricing:") {
		t.Fatalf("expected pricing on stderr, not stdout; got %q", stdout)
	}
	if !strings.Contains(stderr, "To get pricing:") {
		t.Fatalf("expected pricing on stderr, got %q", stderr)
	}
}

func TestRunSearchEmptyFunctions(t *testing.T) {
	empty := []foundry.AgentFunctionItem{}
	stdout, stderr, code := runSearchWithResponse(t, tollbit.PagedSearchResultResponse{
		Items: []tollbit.SearchResult{{
			Title: "Result",
			URL:   "https://example.com/a",
		}},
		Functions: &empty,
	}, "search", "test", "--next-token", "page-2")
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "No agent functions found.") {
		t.Fatalf("expected empty-functions message, got %q", stdout)
	}
	if strings.Contains(stdout, "Related agent functions:") {
		t.Fatalf("did not expect functions heading, got %q", stdout)
	}
}

func TestRunSearchAbsentFunctions(t *testing.T) {
	stdout, stderr, code := runSearchWithResponse(t, tollbit.PagedSearchResultResponse{
		Items: []tollbit.SearchResult{{
			Title: "Result",
			URL:   "https://example.com/a",
		}},
	}, "search", "test")
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr)
	}
	if strings.Contains(stdout, "Related agent functions:") || strings.Contains(stdout, "No agent functions found.") {
		t.Fatalf("expected no functions text, got %q", stdout)
	}
}

func TestRunSearchEmptyContentResults(t *testing.T) {
	empty := []foundry.AgentFunctionItem{}
	stdout, stderr, code := runSearchWithResponse(t, tollbit.PagedSearchResultResponse{
		Items:     []tollbit.SearchResult{},
		Functions: &empty,
	}, "search", "test")
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "No content results.") {
		t.Fatalf("expected No content results., got %q", stdout)
	}
	if strings.Contains(stdout, "No results.") {
		t.Fatalf("did not expect old No results. text, got %q", stdout)
	}
	if !strings.Contains(stdout, "No agent functions found.") {
		t.Fatalf("expected empty-functions message, got %q", stdout)
	}
	if strings.Contains(stderr, "To get pricing:") {
		t.Fatalf("expected no pricing hint without content items, got %q", stderr)
	}
}

func TestRunSearchDropsFunctionsWithoutProperty(t *testing.T) {
	fns := []foundry.AgentFunctionItem{{
		Name:         "Convert HTML",
		FunctionSlug: "convert",
		Property:     "",
	}, {
		Name:         "Summarize",
		FunctionSlug: "summarize",
		Property:     "news.example",
	}}
	stdout, stderr, code := runSearchWithResponse(t, tollbit.PagedSearchResultResponse{
		Items:     []tollbit.SearchResult{},
		Functions: &fns,
	}, "search", "test")
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr)
	}
	if strings.Contains(stdout, "Convert HTML") {
		t.Fatalf("expected empty-property function dropped, got %q", stdout)
	}
	if !strings.Contains(stdout, "1. Summarize [summarize] @ news.example") {
		t.Fatalf("expected remaining function renumbered, got %q", stdout)
	}
	if !strings.Contains(stdout, "tollbit connect news.example summarize --help") {
		t.Fatalf("expected connect hint for remaining function, got %q", stdout)
	}
}

func TestRunSearchJSONFunctionsPopulated(t *testing.T) {
	fns := []foundry.AgentFunctionItem{{
		Name:            "Convert HTML",
		Description:     "Converts HTML to plain text",
		Version:         "1.0.0",
		PartnerSlug:     "acme",
		FunctionSlug:    "convert",
		Property:        "example.com",
		BaseURL:         "https://api.example.com",
		OpenapiSpecPath: "/openapi.yaml",
		SkillPath:       "/skill",
	}}
	stdout, stderr, code := runSearchWithResponse(t, tollbit.PagedSearchResultResponse{
		Items:     []tollbit.SearchResult{},
		Functions: &fns,
	}, "search", "test", "--json")
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr)
	}
	var resp tollbit.PagedSearchResultResponse
	if err := json.NewDecoder(strings.NewReader(stdout)).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Functions == nil || len(*resp.Functions) != 1 {
		t.Fatalf("unexpected functions: %#v", resp.Functions)
	}
	fn := (*resp.Functions)[0]
	if fn.Property != "example.com" || fn.FunctionSlug != "convert" || fn.Name != "Convert HTML" {
		t.Fatalf("unexpected function: %#v", fn)
	}
}

func TestRunSearchJSONFunctionsEmptyArray(t *testing.T) {
	empty := []foundry.AgentFunctionItem{}
	stdout, stderr, code := runSearchWithResponse(t, tollbit.PagedSearchResultResponse{
		Items:     []tollbit.SearchResult{},
		Functions: &empty,
	}, "search", "test", "--json")
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, `"functions": []`) && !strings.Contains(stdout, `"functions":[]`) {
		t.Fatalf("expected empty functions array preserved, got %q", stdout)
	}
	var resp tollbit.PagedSearchResultResponse
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Functions == nil || len(*resp.Functions) != 0 {
		t.Fatalf("expected empty non-nil functions, got %#v", resp.Functions)
	}
}

func TestRunSearchSeedsCatalogCache(t *testing.T) {
	token := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()

	fns := []foundry.AgentFunctionItem{{
		Name:         "Convert HTML",
		PartnerSlug:  "acme",
		FunctionSlug: "convert",
		Property:     "Example.COM",
		BaseURL:      "https://api.example.com",
	}}
	gatewaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(tollbit.PagedSearchResultResponse{
			Items:     []tollbit.SearchResult{},
			Functions: &fns,
		})
	}))
	defer gatewaySrv.Close()

	storageDir := t.TempDir()
	t.Setenv(testAuthBaseURLEnvVar, authSrv.URL)
	t.Setenv(testGatewayBaseURLEnvVar, gatewaySrv.URL)
	t.Setenv(testCredentialsStorageDirEnvVar, storageDir)

	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"search", "test", "--json"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}

	cache, err := connect.NewPropertyCatalogCache(storageDir)
	if err != nil {
		t.Fatal(err)
	}
	loaded, ok := cache.Load("example.com")
	if !ok {
		t.Fatal("expected seeded catalog cache")
	}
	if len(loaded.Catalog.Functions) != 1 || loaded.Catalog.Functions[0].FunctionSlug != "convert" {
		t.Fatalf("unexpected catalog: %#v", loaded.Catalog.Functions)
	}
	if !loaded.IndexedAt.IsZero() {
		t.Fatalf("expected IndexedAt unset after seed, got %v", loaded.IndexedAt)
	}
}

func TestRunSearchContinuesWhenCatalogSeedFails(t *testing.T) {
	token := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
	}))
	defer authSrv.Close()

	fns := []foundry.AgentFunctionItem{{
		Name:         "Convert HTML",
		PartnerSlug:  "acme",
		FunctionSlug: "convert",
		Property:     "example.com",
		BaseURL:      "https://api.example.com",
	}}
	gatewaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(tollbit.PagedSearchResultResponse{
			Items:     []tollbit.SearchResult{},
			Functions: &fns,
		})
	}))
	defer gatewaySrv.Close()

	storageDir := t.TempDir()
	// Block catalog writes: connect-catalog must be a directory for Save's MkdirAll.
	if err := os.WriteFile(filepath.Join(storageDir, "connect-catalog"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(testAuthBaseURLEnvVar, authSrv.URL)
	t.Setenv(testGatewayBaseURLEnvVar, gatewaySrv.URL)
	t.Setenv(testCredentialsStorageDirEnvVar, storageDir)

	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"search", "test"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 despite seed failure, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Related agent functions:") {
		t.Fatalf("expected search output unchanged, got %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "tollbit connect example.com convert --help") {
		t.Fatalf("expected connect hint, got %q", stdout.String())
	}
}

func TestRunAuthSetStatusAndLogoutAll(t *testing.T) {
	t.Setenv(testCredentialsStorageDirEnvVar, t.TempDir())
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"auth", "set", "--name", "agent-test", "--user-agent", "agent-test/0.1"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth set failed: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "updated agent profile agent-test") {
		t.Fatalf("unexpected set stdout: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "status"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth status failed: code=%d stderr=%q", code, stderr.String())
	}
	if statusLineValue(stdout.String(), "Agent:") != "agent-test" || statusLineValue(stdout.String(), "User agent:") != "agent-test/0.1" {
		t.Fatalf("unexpected status stdout: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "logout", "--all"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth logout --all failed: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Cleared agent profile and token.") {
		t.Fatalf("unexpected logout stdout: %q", stdout.String())
	}
}

func TestRunAuthStatusDefaultsToAnonymous(t *testing.T) {
	t.Setenv(testCredentialsStorageDirEnvVar, t.TempDir())
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"auth", "status"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth status failed: code=%d stderr=%q", code, stderr.String())
	}
	if statusLineValue(stdout.String(), "Agent:") != "anonymous" {
		t.Fatalf("unexpected status stdout: %q", stdout.String())
	}
}

func TestRunAuthLoginStatusAndLogout(t *testing.T) {
	storageDir := t.TempDir()
	baseToken := testAgentJWT(t)
	oboToken := testAgentJWTWithOBO(t)
	var sawStart bool
	var sawRedeem bool
	var whoAmICalls int

	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RequestURI() {
		case "/agent/v1/tokens/identity":
			if r.Method != http.MethodPost {
				t.Fatalf("expected POST token grant, got %s", r.Method)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			switch body["grant_type"] {
			case "self_attested":
				_ = json.NewEncoder(w).Encode(map[string]string{"token": baseToken})
			case "consent:redirect":
				if body["agent_identifier"] != "agent-test" || body["code"] != "auth-code" || body["code_verifier"] == "" || body["redirect_uri"] == "" {
					t.Fatalf("unexpected redeem body: %#v", body)
				}
				sawRedeem = true
				refreshToken := "agrt_cli"
				refreshExpiresAt := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
				_ = json.NewEncoder(w).Encode(auth.AgentTokenResponse{Token: oboToken, RefreshToken: &refreshToken, RefreshTokenExpiresAt: &refreshExpiresAt})
			default:
				t.Fatalf("unexpected token grant body: %#v", body)
			}
		case "/agent/v1/consent/redirect/start":
			if r.Method != http.MethodPost {
				t.Fatalf("expected POST start, got %s", r.Method)
			}
			if r.Header.Get("Authorization") != "Bearer "+baseToken {
				t.Fatalf("unexpected start authorization: %q", r.Header.Get("Authorization"))
			}
			var body auth.ConsentRedirectStartRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.RedirectURI == "" || body.State == "" || body.CodeChallenge == "" || body.CodeChallengeMethod != "S256" {
				t.Fatalf("unexpected start body: %#v", body)
			}
			sawStart = true
			go func() {
				time.Sleep(50 * time.Millisecond)
				_, _ = http.Get(body.RedirectURI + "?code=auth-code&state=" + body.State)
			}()
			_ = json.NewEncoder(w).Encode(auth.ConsentRedirectStartResponse{
				ChallengeID: "ach_test",
				ConsentURL:  "https://hack.tollbit.test/oauth/consent-new?consent_challenge=ach_test",
				ExpiresAt:   time.Now().Add(time.Minute).Format(time.RFC3339),
			})
		case "/agent/v1/tokens/refresh/revoke":
			if r.Method != http.MethodPost {
				t.Fatalf("expected POST revoke, got %s", r.Method)
			}
			_ = json.NewEncoder(w).Encode(auth.RevokeRefreshTokenResponse{Revoked: true})
		case "/agent/v1/whoami":
			if r.Method != http.MethodGet {
				t.Fatalf("expected GET whoami, got %s", r.Method)
			}
			if r.Header.Get("Authorization") != "Bearer "+oboToken {
				t.Fatalf("unexpected whoami authorization: %q", r.Header.Get("Authorization"))
			}
			whoAmICalls++
			_ = json.NewEncoder(w).Encode(map[string]string{
				"agent_identifier":  "agent-test",
				"organization_name": "Example Org",
				"primary_email":     "user@example.com",
			})
		default:
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.RequestURI())
		}
	}))
	defer authSrv.Close()

	t.Setenv(testAuthBaseURLEnvVar, authSrv.URL)
	t.Setenv(testCredentialsStorageDirEnvVar, storageDir)
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"auth", "login", "--name", "agent-test"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth login failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !sawStart || !sawRedeem {
		t.Fatalf("expected start and redeem requests, sawStart=%v sawRedeem=%v", sawStart, sawRedeem)
	}
	for _, want := range []string{"Authorize agent: agent-test", "Open this URL in your browser", "authorized as agent-test (on behalf of user@example.com / Example Org)"} {
		combined := stdout.String() + stderr.String()
		if !strings.Contains(combined, want) {
			t.Fatalf("expected login output to contain %q, got stdout=%q stderr=%q", want, stdout.String(), stderr.String())
		}
	}
	if strings.Contains(stderr.String(), "usr_123") || strings.Contains(stderr.String(), "org_456") {
		t.Fatalf("expected post-login message to contain names only, got stderr=%q", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "status"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth status failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{
		"Agent:          agent-test",
		"Token:          valid",
		"On behalf:",
		"  User:         user@example.com\n",
		"  Organization: Example Org\n",
		"  Source:       consent\n",
		"  User ID:      usr_123\n",
		"  Org ID:       org_456\n",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected status stdout to contain %q, got %q", want, stdout.String())
		}
	}
	assertStatusValueAlignment(t, stdout.String(), []string{"agent-test", "valid (expires", "user@example.com", "Example Org", "consent", "usr_123", "org_456", "enabled", "present (expires"})

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "status", "--json"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth json status failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	var status map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
		t.Fatalf("failed to decode status json: %v\n%s", err, stdout.String())
	}
	identity := status["identity"].(map[string]any)
	if identity["name"] != "agent-test" {
		t.Fatalf("expected persisted identity agent-test, got %#v", identity)
	}
	tokenStatus := status["token"].(map[string]any)
	oboStatus := tokenStatus["obo"].(map[string]any)
	if oboStatus["source"] != "consent" || oboStatus["user"] != "usr_123" || oboStatus["org"] != "org_456" {
		t.Fatalf("unexpected obo status: %#v", oboStatus)
	}
	if oboStatus["primary_email"] != "user@example.com" || oboStatus["organization_name"] != "Example Org" {
		t.Fatalf("expected resolved identity in OBO status: %#v", oboStatus)
	}
	if whoAmICalls != 3 {
		t.Fatalf("expected whoami on login and both status commands, got %d calls", whoAmICalls)
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "logout"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth logout failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Cleared agent token.") {
		t.Fatalf("unexpected logout stdout: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "status"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth status after logout failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if statusLineValue(stdout.String(), "Token:") != "none" {
		t.Fatalf("expected token to be cleared, got %q", stdout.String())
	}
}

func TestAuthorizedMessageOBOCases(t *testing.T) {
	orgOnlyClaims := agent.Claims{OBO: &agent.OBOClaims{Source: "consent", Org: "org_456"}}
	got := authorizedMessage("agent-test", orgOnlyClaims, &resolvedOBOIdentity{organizationName: "Example Org"})
	if got != "authorized as agent-test (on behalf of Example Org)" {
		t.Fatalf("unexpected organization-only message: %q", got)
	}

	noOBOClaims := agent.Claims{}
	got = authorizedMessage("agent-test", noOBOClaims, nil)
	if got != "authorized as agent-test" {
		t.Fatalf("unexpected no-OBO message: %q", got)
	}
	resolved, err := resolveOBOIdentity(context.Background(), nil, agent.Token{}, noOBOClaims)
	if err != nil || resolved != nil {
		t.Fatalf("expected no identity lookup without OBO claims, got identity=%#v err=%v", resolved, err)
	}
}

func TestPrintAuthTokenStatusOrganizationOnly(t *testing.T) {
	token := testAgentJWTWithOBOClaims(t, "", "org_456")
	var output bytes.Buffer
	table := tabwriter.NewWriter(&output, 0, 4, 1, ' ', 0)
	printAuthTokenStatus(table, agent.Token{RawToken: token}, true, nil, &resolvedOBOIdentity{organizationName: "Example Org"})
	if err := table.Flush(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "On behalf:") {
		t.Fatalf("expected organization-only status, got %q", output.String())
	}
	if !strings.Contains(output.String(), "  Organization: Example Org\n") {
		t.Fatalf("expected organization name, got %q", output.String())
	}
	if !strings.Contains(output.String(), "  Source:       consent\n") {
		t.Fatalf("expected OBO source, got %q", output.String())
	}
	if !strings.Contains(output.String(), "  Org ID:       org_456\n") {
		t.Fatalf("expected organization ID, got %q", output.String())
	}
	if strings.Contains(output.String(), "User:") || strings.Contains(output.String(), "User ID:") {
		t.Fatalf("unexpected user fields in organization-only status: %q", output.String())
	}
}

func TestRunAuthLoginWhoAmIFailureFallsBack(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout bool
	}{
		{name: "bad gateway"},
		{name: "timeout", timeout: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			storageDir := t.TempDir()
			baseToken := testAgentJWT(t)
			oboToken := testAgentJWTWithOBO(t)
			var whoAmICalls int

			authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/agent/v1/tokens/identity":
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					if body["grant_type"] == "self_attested" {
						_ = json.NewEncoder(w).Encode(map[string]string{"token": baseToken})
						return
					}
					_ = json.NewEncoder(w).Encode(auth.AgentTokenResponse{Token: oboToken})
				case "/agent/v1/consent/redirect/start":
					var body auth.ConsentRedirectStartRequest
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					go func() {
						_, _ = http.Get(body.RedirectURI + "?code=auth-code&state=" + body.State)
					}()
					_ = json.NewEncoder(w).Encode(auth.ConsentRedirectStartResponse{
						ChallengeID: "ach_test",
						ConsentURL:  "https://auth.example/consent",
						ExpiresAt:   time.Now().Add(time.Minute).Format(time.RFC3339),
					})
				case "/agent/v1/whoami":
					whoAmICalls++
					if tc.timeout {
						<-r.Context().Done()
						return
					}
					w.Header().Set("Content-Type", "application/problem+json")
					w.WriteHeader(http.StatusBadGateway)
					_ = json.NewEncoder(w).Encode(map[string]any{
						"type":   "about:blank",
						"title":  "Bad Gateway",
						"status": http.StatusBadGateway,
					})
				default:
					t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.RequestURI())
				}
			}))
			defer authSrv.Close()

			config := testConfig()
			config.Auth.BaseURL = authSrv.URL
			config.Credentials.StorageDir = storageDir
			config.Runtime.StateDir = storageDir
			cmd := NewCommandTree(app.NewFactory(config))
			cmd.SetArgs([]string{"auth", "login", "--name", "agent-test"})
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			if tc.timeout {
				ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
				defer cancel()
				cmd.SetContext(ctx)
			}
			err := cmd.Execute()
			if code := ExitCode(err); code != 0 {
				t.Fatalf("expected successful login, got code=%d err=%v stdout=%q stderr=%q", code, err, stdout.String(), stderr.String())
			}
			if whoAmICalls != 1 {
				t.Fatalf("expected one whoami request, got %d", whoAmICalls)
			}
			for _, want := range []string{"authorized as agent-test (on behalf of user usr_123 / org org_456)", identityResolutionWarning} {
				if !strings.Contains(stderr.String(), want) {
					t.Fatalf("expected stderr to contain %q, got %q", want, stderr.String())
				}
			}
			if strings.Contains(stderr.String(), "user@example.com") {
				t.Fatalf("unexpected resolved email in fallback output: %q", stderr.String())
			}
		})
	}
}

func TestRunAuthLogoutFailClosedAndForce(t *testing.T) {
	storageDir := t.TempDir()
	tokenPath := filepath.Join(storageDir, "agent-token.jwt")
	refreshPath := filepath.Join(storageDir, "refresh-token.json")
	if err := os.WriteFile(tokenPath, []byte(testAgentJWT(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	refreshRaw, err := json.Marshal(map[string]string{"refresh_token": "agrt_cli"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(refreshPath, refreshRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RequestURI() != "/agent/v1/tokens/refresh/revoke" {
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.RequestURI())
		}
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{"detail": "revoke failed"})
	}))
	defer authSrv.Close()

	t.Setenv(testAuthBaseURLEnvVar, authSrv.URL)
	t.Setenv(testCredentialsStorageDirEnvVar, storageDir)

	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"auth", "logout"}, nil, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit on revoke failure, got 0 stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "still logged in") {
		t.Fatalf("expected fail-closed message, got stderr=%q", stderr.String())
	}
	if _, err := os.Stat(tokenPath); err != nil {
		t.Fatalf("expected agent token to remain, got err=%v", err)
	}
	if _, err := os.Stat(refreshPath); err != nil {
		t.Fatalf("expected refresh token to remain, got err=%v", err)
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "logout", "--force"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth logout --force failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Cleared agent token.") {
		t.Fatalf("unexpected force logout stdout: %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "warning: could not revoke the token on the server") {
		t.Fatalf("expected force warning on stderr, got %q", stderr.String())
	}
	if _, err := os.Stat(tokenPath); !os.IsNotExist(err) {
		t.Fatalf("expected agent token removed under force, got err=%v", err)
	}
	if _, err := os.Stat(refreshPath); !os.IsNotExist(err) {
		t.Fatalf("expected refresh token removed under force, got err=%v", err)
	}
}

func testAgentJWT(t *testing.T) string {
	t.Helper()
	claims := struct {
		jwt.RegisteredClaims
		TBT string `json:"tbt"`
	}{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "agent-test",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		TBT: "agent-token",
	}
	header := map[string]any{"alg": "none"}
	return encodeJSONSegment(t, header) + "." + encodeJSONSegment(t, claims) + "." + base64.RawURLEncoding.EncodeToString([]byte("signature"))
}

func testAgentJWTWithOBO(t *testing.T) string {
	return testAgentJWTWithOBOClaims(t, "usr_123", "org_456")
}

func testAgentJWTWithOBOClaims(t *testing.T, user, org string) string {
	t.Helper()
	claims := struct {
		jwt.RegisteredClaims
		TBT string         `json:"tbt"`
		OBO map[string]any `json:"obo"`
	}{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "agent-test",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		TBT: "agent-token",
		OBO: map[string]any{
			"ver": 1,
			"src": "consent",
			"usr": user,
			"org": org,
		},
	}
	header := map[string]any{"alg": "none"}
	return encodeJSONSegment(t, header) + "." + encodeJSONSegment(t, claims) + "." + base64.RawURLEncoding.EncodeToString([]byte("signature"))
}

func encodeJSONSegment(t *testing.T, value any) string {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func TestRunAuthStatusCheckExitCodes(t *testing.T) {
	storageDir := t.TempDir()
	t.Setenv(testCredentialsStorageDirEnvVar, storageDir)

	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"auth", "status", "--check"}, nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit code 2 for missing token, got %d stderr=%q", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout with --check, got %q", stdout.String())
	}

	expiredToken := testAgentJWTExpired(t)
	if err := os.WriteFile(filepath.Join(storageDir, "agent-token.jwt"), []byte(expiredToken), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "status", "--check"}, nil, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit code 1 for invalid token, got %d stderr=%q", code, stderr.String())
	}

	validToken := testAgentJWT(t)
	if err := os.WriteFile(filepath.Join(storageDir, "agent-token.jwt"), []byte(validToken), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "status", "--check"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 for valid token, got %d stderr=%q", code, stderr.String())
	}
}

func TestRunAuthStatusWhoAmIFailureFallsBack(t *testing.T) {
	storageDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(storageDir, "agent-token.jwt"), []byte(testAgentJWTWithOBO(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/agent/v1/whoami" {
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.RequestURI())
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":   "about:blank",
			"title":  "Bad Gateway",
			"status": http.StatusBadGateway,
		})
	}))
	defer authSrv.Close()

	config := testConfig()
	config.Auth.BaseURL = authSrv.URL
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"auth", "status"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected successful status, got code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"On behalf:", "  Source:     consent\n", "  User ID:    usr_123\n", "  Org ID:     org_456\n"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected raw OBO fallback field %q, got %q", want, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "  User:") || strings.Contains(stdout.String(), "  Organization:") {
		t.Fatalf("expected raw OBO fallback, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), identityResolutionWarning) {
		t.Fatalf("expected resolution warning, got %q", stderr.String())
	}
}

func TestRunAuthSetNameChangeClearsToken(t *testing.T) {
	storageDir := t.TempDir()
	t.Setenv(testCredentialsStorageDirEnvVar, storageDir)

	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"auth", "set", "--name", "agent-test", "--user-agent", "agent-test/0.1"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth set failed: code=%d stderr=%q", code, stderr.String())
	}
	if err := os.WriteFile(filepath.Join(storageDir, "agent-token.jwt"), []byte(testAgentJWT(t)), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "set", "--name", "other-agent"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth set rename failed: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "cleared token — profile updated") {
		t.Fatalf("expected token cleared notice, got stderr=%q", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "status"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth status failed: code=%d stderr=%q", code, stderr.String())
	}
	if statusLineValue(stdout.String(), "Token:") != "none" {
		t.Fatalf("expected missing token after rename, got %q", stdout.String())
	}
	if statusLineValue(stdout.String(), "User agent:") != "agent-test/0.1" {
		t.Fatalf("expected user agent preserved, got %q", stdout.String())
	}
}

func TestRunAuthSetWithoutTokenDoesNotClaimClear(t *testing.T) {
	t.Setenv(testCredentialsStorageDirEnvVar, t.TempDir())

	for _, name := range []string{"agent-test", "other-agent"} {
		var stdout, stderr bytes.Buffer
		code := executeTestCommand([]string{"auth", "set", "--name", name}, nil, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("auth set failed: code=%d stderr=%q", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "updated agent profile "+name) {
			t.Fatalf("expected profile update, got stdout=%q", stdout.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("expected no notice without a token, got stderr=%q", stderr.String())
		}
	}
}

func TestRunAuthSetWithPendingAuthorizationSaysItWasCanceled(t *testing.T) {
	storageDir := t.TempDir()
	t.Setenv(testCredentialsStorageDirEnvVar, storageDir)
	writeCodeAuthorizationPendingForTest(t, storageDir)

	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"auth", "set", "--name", "agent-test"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth set failed: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "updated agent profile agent-test") {
		t.Fatalf("expected profile update, got stdout=%q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "canceled pending authorization") {
		t.Fatalf("expected pending notice, got stderr=%q", stderr.String())
	}
	if strings.Contains(stderr.String(), "cleared token") {
		t.Fatalf("expected no token notice, got stderr=%q", stderr.String())
	}
}

func testAgentJWTExpired(t *testing.T) string {
	t.Helper()
	claims := struct {
		jwt.RegisteredClaims
		TBT string `json:"tbt"`
	}{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "agent-test",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		},
		TBT: "agent-token",
	}
	header := map[string]any{"alg": "none"}
	return encodeJSONSegment(t, header) + "." + encodeJSONSegment(t, claims) + "." + base64.RawURLEncoding.EncodeToString([]byte("signature"))
}

func TestRunGuideInstallWritesSkillUnderSkillName(t *testing.T) {
	parentSkillsDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"guide", "--install", parentSkillsDir}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr=%q)", code, stderr.String())
	}
	wantPath := filepath.Join(parentSkillsDir, "tollbit-cli", "SKILL.md")
	absWant, err := filepath.Abs(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "installed SKILL.md at "+absWant) && !strings.Contains(stdout.String(), absWant) {
		t.Fatalf("stdout should include resolved path %q, got %q", absWant, stdout.String())
	}
	got, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("read installed skill at %s: %v", wantPath, err)
	}
	for _, want := range []string{"Configured remote flow: detached browser relay", "relay the printed URL and verification icon", "Auth instructions rendered for local=redirect, remote=browser_select_icon"} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("expected installed skill to contain %q, got %q", want, string(got))
		}
	}
	if strings.Contains(string(got), "{{") {
		t.Fatalf("installed skill contains unrendered template syntax: %q", string(got))
	}
}

func TestRunGuideInstallDoesNotDoubleNestSkillDir(t *testing.T) {
	parent := t.TempDir()
	skillDir := filepath.Join(parent, "tollbit-cli")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"guide", "--install", skillDir}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	target := filepath.Join(skillDir, "SKILL.md")
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("expected SKILL.md at %s: %v", target, err)
	}
	nested := filepath.Join(skillDir, "tollbit-cli")
	if fi, err := os.Stat(nested); err == nil && fi.IsDir() {
		t.Fatalf("unexpected nested directory %s (double-nest)", nested)
	}
}

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"version"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != version.Version {
		t.Fatalf("stdout=%q want %q", stdout.String(), version.Version)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got %q", stderr.String())
	}
}

func TestRunHelpIncludesVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"help"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if !strings.Contains(stdout.String(), "version: "+version.Version) {
		t.Fatalf("help should include CLI version, got %q", stdout.String())
	}
}

func TestRunGuideRendersCLIVersionIntoSkills(t *testing.T) {
	for _, skill := range []string{"cli", "analytics", "function-dev"} {
		var stdout, stderr bytes.Buffer
		code := executeTestCommand([]string{"guide", "--skill", skill}, nil, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("%s: expected exit code 0, got %d (stderr %q)", skill, code, stderr.String())
		}
		if want := "\nversion: " + version.Version + "\n"; !strings.Contains(stdout.String(), want) {
			t.Fatalf("%s: expected rendered frontmatter %q", skill, strings.TrimSpace(want))
		}
		if strings.Contains(stdout.String(), "{{") {
			t.Fatalf("%s: guide output contains unrendered template syntax", skill)
		}
	}
}

func TestRunGuideAnalyticsInstallsUnderSkillName(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"guide", "--skill", "analytics", "--install", dir}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr %q)", code, stderr.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, "tollbit-analytics", "SKILL.md"))
	if err != nil {
		t.Fatalf("read installed skill: %v", err)
	}
	if !strings.Contains(string(got), "tollbit analytics schema") {
		t.Fatalf("installed skill is not the analytics skill: %q", got)
	}
}

func TestRunGuideRejectsUnknownSkill(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"guide", "--skill", "nope"}, nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected usage exit code 2, got %d", code)
	}
	if !strings.Contains(stderr.String(), "expected cli, analytics or function-dev") {
		t.Fatalf("expected the valid skill names in stderr, got %q", stderr.String())
	}
}

func TestRunGuideOutputsEmbeddedSkill(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"guide"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got %q", stderr.String())
	}

	for _, want := range []string{"Configured remote flow: detached browser relay", "relay the printed URL and verification icon", "`auth complete` takes: pending auth", "Auth instructions rendered for local=redirect, remote=browser_select_icon"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected guide output to contain %q, got %q", want, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "{{") {
		t.Fatalf("guide output contains unrendered template syntax: %q", stdout.String())
	}
}

func TestRunGuideRendersAgentConfirmsIconsCompleteInputs(t *testing.T) {
	config := testConfig()
	config.Auth.Consent.Strategy.Remote = configuration.ConsentStrategyAgentConfirmsIcons
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"guide"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{"Configured remote flow: detached icon confirmation", "relay only the printed consent URL", "`auth complete` takes: pending auth plus three icon names"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected guide output to contain %q, got %q", want, stdout.String())
		}
	}
}

func TestRunGuideRendersCodeAuthorizationCompleteInputs(t *testing.T) {
	config := testConfig()
	config.Auth.Consent.Strategy.Remote = configuration.ConsentStrategyCodeAuthorization
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"guide"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{"Configured remote flow: detached code authorization", "relay only the printed consent URL", "`auth complete` takes: pending auth plus the confirmation code", "`malformed confirmation code`"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected guide output to contain %q, got %q", want, stdout.String())
		}
	}
}

func TestRunAuthLoginRemoteCodeAuthorizationPendingUsesRetryExitCode(t *testing.T) {
	storageDir := t.TempDir()
	baseToken := testAgentJWT(t)
	var sawStart bool

	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/agent/v1/tokens/identity":
			_ = json.NewEncoder(w).Encode(map[string]string{"token": baseToken})
		case "/agent/v1/consent/code-authorization/start":
			if r.Header.Get("Authorization") != "Bearer "+baseToken {
				t.Fatalf("unexpected start authorization: %q", r.Header.Get("Authorization"))
			}
			sawStart = true
			_ = json.NewEncoder(w).Encode(auth.ConsentCodeAuthorizationStartResponse{
				ChallengeID: "ach_pending",
				ConsentURL:  "https://tollbit.example.test/build/oauth/consent/code-authorization?consent_challenge=ach_pending",
				ExpiresAt:   time.Now().Add(time.Minute).UTC().Format(time.RFC3339),
			})
		default:
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.RequestURI())
		}
	}))
	defer authSrv.Close()

	config := testCodeAuthorizationConfig(authSrv.URL, storageDir)
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"--end-user-proximity", "remote", "auth", "login", "--name", "agent-test"}, nil, &stdout, &stderr)
	if code != ExitCodeAuthorizationPending {
		t.Fatalf("expected pending exit code %d, got %d stdout=%q stderr=%q", ExitCodeAuthorizationPending, code, stdout.String(), stderr.String())
	}
	if !sawStart {
		t.Fatal("expected code-authorization start request")
	}
	for _, want := range []string{"Authorization flow: detached code authorization", "Relay ONLY this URL", "consent_challenge=ach_pending", "tollbit auth complete <code>"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected login stdout to contain %q, got %q", want, stdout.String())
		}
	}
	if _, err := os.Stat(filepath.Join(storageDir, "pending-auth.json")); err != nil {
		t.Fatalf("expected pending auth saved: %v", err)
	}
}

func TestRunAuthCompleteCodeAuthorizationSucceeds(t *testing.T) {
	storageDir := t.TempDir()
	successToken := testAgentJWTWithOBO(t)
	var sawRedeem bool
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/agent/v1/whoami" {
			_ = json.NewEncoder(w).Encode(map[string]string{
				"agent_identifier":  "agent-test",
				"organization_name": "Example Org",
				"primary_email":     "user@example.com",
			})
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/agent/v1/tokens/identity" {
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["grant_type"] != "consent:code_authorization" || body["challenge_id"] != "ach_pending" || body["code_verifier"] != "verifier-1" || body["code"] != "K7QF-2MXP" {
			t.Fatalf("unexpected redeem body: %#v", body)
		}
		sawRedeem = true
		_ = json.NewEncoder(w).Encode(map[string]string{"token": successToken, "refresh_token": "refresh-1"})
	}))
	defer authSrv.Close()

	config := testCodeAuthorizationConfig(authSrv.URL, storageDir)
	writeCodeAuthorizationPendingForTest(t, storageDir)
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"--end-user-proximity", "remote", "auth", "complete", "k7qf 2mxp"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected success, got code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !sawRedeem {
		t.Fatal("expected redeem request")
	}
	if !strings.Contains(stderr.String(), "authorized as pending-agent (on behalf of user@example.com / Example Org)") {
		t.Fatalf("expected authorized message, got stderr=%q", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(storageDir, "pending-auth.json")); !os.IsNotExist(err) {
		t.Fatalf("expected pending auth cleared, stat err=%v", err)
	}
}

func TestRunAuthCompleteCodeAuthorizationRejectsBadInputLocally(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantExit int
		want     string
	}{
		{name: "no code", args: nil, wantExit: 2, want: "requires one confirmation code"},
		{name: "unquoted code with a space", args: []string{"SECRET", "CODE"}, wantExit: 2, want: "quote the code"},
		{name: "letters outside the alphabet", args: []string{"SECRET0L"}, wantExit: 1, want: "malformed confirmation code"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storageDir := t.TempDir()
			authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.Path)
			}))
			defer authSrv.Close()

			config := testCodeAuthorizationConfig(authSrv.URL, storageDir)
			writeCodeAuthorizationPendingForTest(t, storageDir)
			var stdout, stderr bytes.Buffer
			args := append([]string{"--end-user-proximity", "remote", "auth", "complete"}, tt.args...)
			code := executeTestCommandWithConfig(config, args, nil, &stdout, &stderr)
			if code != tt.wantExit {
				t.Fatalf("expected exit code %d, got %d stdout=%q stderr=%q", tt.wantExit, code, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tt.want, stderr.String())
			}
			if strings.Contains(stdout.String()+stderr.String(), "SECRET") {
				t.Fatalf("expected output to omit the submitted code, got stdout=%q stderr=%q", stdout.String(), stderr.String())
			}
			if _, err := os.Stat(filepath.Join(storageDir, "pending-auth.json")); err != nil {
				t.Fatalf("expected pending authorization to be preserved: %v", err)
			}
		})
	}
}

func TestRunAuthCompleteCodeAuthorizationServerRejections(t *testing.T) {
	tests := []struct {
		name        string
		problemCode string
		detail      string
		wantExit    int
		want        string
		wantPending bool
	}{
		{name: "malformed code keeps the attempt", problemCode: "malformed_code", detail: "Code must be the 8 characters shown on the consent page, formatted XXXX-XXXX.", wantExit: 1, want: "The attempt was not used up", wantPending: true},
		{name: "wrong code kills the challenge", problemCode: "access_denied", detail: "Consent authorization was denied.", wantExit: 1, want: "this authorization is dead"},
		{name: "expired challenge", problemCode: "expired_token", detail: "Consent authorization expired.", wantExit: 1, want: "This authorization expired"},
		{name: "invalid grant", problemCode: "invalid_grant", detail: "Invalid consent grant.", wantExit: 1, want: "can no longer be completed"},
		{name: "not yet authorized", problemCode: "authorization_pending", detail: "Authorization is pending.", wantExit: ExitCodeAuthorizationPending, want: "authorization still pending", wantPending: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storageDir := t.TempDir()
			authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"title":  "Bad Request",
					"status": http.StatusBadRequest,
					"detail": tt.detail,
					"code":   tt.problemCode,
				})
			}))
			defer authSrv.Close()

			config := testCodeAuthorizationConfig(authSrv.URL, storageDir)
			writeCodeAuthorizationPendingForTest(t, storageDir)
			var stdout, stderr bytes.Buffer
			code := executeTestCommandWithConfig(config, []string{"--end-user-proximity", "remote", "auth", "complete", "K7QF-2MXP"}, nil, &stdout, &stderr)
			if code != tt.wantExit {
				t.Fatalf("expected exit code %d, got %d stdout=%q stderr=%q", tt.wantExit, code, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tt.want, stderr.String())
			}
			if strings.Contains(stdout.String()+stderr.String(), "K7QF") {
				t.Fatalf("expected output to omit the code, got stdout=%q stderr=%q", stdout.String(), stderr.String())
			}
			_, err := os.Stat(filepath.Join(storageDir, "pending-auth.json"))
			if tt.wantPending && err != nil {
				t.Fatalf("expected pending authorization to be preserved: %v", err)
			}
			if !tt.wantPending && !os.IsNotExist(err) {
				t.Fatalf("expected pending authorization to be cleared, stat err=%v", err)
			}
		})
	}
}

func testCodeAuthorizationConfig(authBaseURL, storageDir string) configuration.Config {
	config := testConfig()
	config.Auth.BaseURL = authBaseURL
	config.Runtime.StateDir = storageDir
	config.Credentials.StorageDir = storageDir
	config.Auth.Consent.Strategy.Remote = configuration.ConsentStrategyCodeAuthorization
	return config
}

func writeCodeAuthorizationPendingForTest(t *testing.T, storageDir string) {
	t.Helper()
	writePendingConsentForTest(t, storageDir, agentauth.PendingConsent{
		Method:        agentauth.ConsentMethodCodeAuthorization,
		ChallengeID:   "ach_pending",
		AgentIdentity: auth.AgentIdentity{Name: "pending-agent"},
		BaseToken:     testAgentJWT(t),
		CodeVerifier:  "verifier-1",
		CreatedAt:     time.Now().UTC(),
		ExpiresAt:     time.Now().Add(time.Minute).UTC().Format(time.RFC3339),
	})
}

func executeTestCommandWithConfig(config configuration.Config, args []string, stdin io.Reader, stdout, stderr *bytes.Buffer) int {
	cmd := NewCommandTree(app.NewFactory(config))
	cmd.SetArgs(args)
	cmd.SetIn(stdin)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	err := cmd.Execute()
	if err != nil {
		fmt.Fprintln(stderr, err)
	}
	return ExitCode(err)
}

func TestRuntimeSetAndStatus(t *testing.T) {
	storageDir := t.TempDir()
	runtimeDir := t.TempDir()
	config := testConfig()
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = runtimeDir

	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"runtime", "set", "--end-user-proximity", "remote"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runtime set failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "saved runtime end-user proximity remote") {
		t.Fatalf("unexpected runtime set stdout: %q", stdout.String())
	}
	info, err := os.Stat(filepath.Join(runtimeDir, "runtime.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("expected runtime state mode 0600, got %#o", got)
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommandWithConfig(config, []string{"runtime", "status"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runtime status failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{
		"Runtime state dir: " + runtimeDir,
		"Runtime state saved: true",
		"Credentials dir: " + storageDir,
		"End-user proximity: local (source: configured)",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected runtime status to contain %q, got %q", want, stdout.String())
		}
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommandWithConfig(config, []string{"--end-user-proximity", "auto-detect", "runtime", "status", "--json"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runtime json status failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	var status map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
		t.Fatalf("failed to decode status json: %v\n%s", err, stdout.String())
	}
	if status["configured_end_user_proximity"] != "auto-detect" || status["saved_end_user_proximity"] != "remote" || status["end_user_proximity"] != "remote" || status["end_user_proximity_source"] != "saved_runtime_state" || status["state_dir"] != runtimeDir || status["state_exists"] != true || status["credentials_dir"] != storageDir {
		t.Fatalf("unexpected runtime status: %#v", status)
	}
}

func TestRuntimeSetRejectsAutoDetect(t *testing.T) {
	t.Setenv(testCredentialsStorageDirEnvVar, t.TempDir())
	var stdout, stderr bytes.Buffer

	code := executeTestCommand([]string{"runtime", "set", "--end-user-proximity", "auto-detect"}, nil, &stdout, &stderr)

	if code != 2 {
		t.Fatalf("expected usage error, got code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "runtime set --end-user-proximity must be local or remote") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRunAuthStatusShowsPendingAuthorization(t *testing.T) {
	storageDir := t.TempDir()
	t.Setenv(testCredentialsStorageDirEnvVar, storageDir)
	pending := agentauth.PendingConsent{
		Method:      agentauth.ConsentMethodBrowserSelectIcon,
		ChallengeID: "ach_test",
		AgentIdentity: auth.AgentIdentity{
			Name:      "pending-agent",
			UserAgent: "pending-agent/0.1",
		},
		BaseToken:    testAgentJWT(t),
		CodeVerifier: "verifier-1",
		CreatedAt:    time.Now().UTC(),
		ExpiresAt:    time.Now().Add(time.Minute).UTC().Format(time.RFC3339),
	}
	pendingJSON, err := json.Marshal(pending)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storageDir, "pending-auth.json"), pendingJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"auth", "status"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth status failed: code=%d stderr=%q", code, stderr.String())
	}
	for label, want := range map[string]string{
		"Agent:":              "anonymous",
		"Token:":              "none",
		"Auto-refresh:":       "enabled",
		"Refresh:":            "absent",
		"Pending:":            "authorization pending (complete in browser, then run 'tollbit auth complete')",
		"Pending agent:":      "pending-agent",
		"Pending user agent:": "pending-agent/0.1",
	} {
		if got := statusLineValue(stdout.String(), label); got != want {
			t.Fatalf("expected %s value %q, got %q in %q", label, want, got, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "browser_select_icon") {
		t.Fatalf("expected status stdout not to expose consent method, got %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "status", "--json"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("auth json status failed: code=%d stderr=%q", code, stderr.String())
	}
	var status map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
		t.Fatalf("failed to decode status json: %v\n%s", err, stdout.String())
	}
	identity := status["identity"].(map[string]any)
	if identity["name"] != "anonymous" {
		t.Fatalf("expected active identity to remain anonymous, got %#v", identity)
	}
	pendingStatus := status["pending_authorization"].(map[string]any)
	if pendingStatus["pending"] != true || pendingStatus["challenge_id"] != "ach_test" {
		t.Fatalf("unexpected pending authorization status: %#v", pendingStatus)
	}
	if _, ok := pendingStatus["method"]; ok {
		t.Fatalf("expected pending authorization json not to expose method: %#v", pendingStatus)
	}
	pendingIdentity := pendingStatus["identity"].(map[string]any)
	if pendingIdentity["name"] != "pending-agent" || pendingIdentity["user_agent"] != "pending-agent/0.1" {
		t.Fatalf("unexpected pending identity status: %#v", pendingIdentity)
	}
	if status["auto_refresh"] != true {
		t.Fatalf("expected auto_refresh true, got %#v", status)
	}
	refreshStatus := status["refresh_token"].(map[string]any)
	if refreshStatus["present"] != false {
		t.Fatalf("unexpected refresh token status: %#v", refreshStatus)
	}

	stdout.Reset()
	stderr.Reset()
	code = executeTestCommand([]string{"auth", "status", "--check"}, nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected check to fail until token exists, got code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunAuthLoginRemotePendingUsesRetryExitCode(t *testing.T) {
	storageDir := t.TempDir()
	baseToken := testAgentJWT(t)
	var sawStart bool

	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/agent/v1/tokens/identity":
			if r.Method != http.MethodPost {
				t.Fatalf("expected POST token, got %s", r.Method)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["grant_type"] != "self_attested" {
				t.Fatalf("unexpected token grant body: %#v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"token": baseToken})
		case "/agent/v1/consent/browser-select-icon/start":
			if r.Method != http.MethodPost {
				t.Fatalf("expected POST start, got %s", r.Method)
			}
			if r.Header.Get("Authorization") != "Bearer "+baseToken {
				t.Fatalf("unexpected start authorization: %q", r.Header.Get("Authorization"))
			}
			var body auth.ConsentBrowserSelectIconStartRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.CodeChallenge == "" || body.CodeChallengeMethod != "S256" {
				t.Fatalf("unexpected start body: %#v", body)
			}
			sawStart = true
			_ = json.NewEncoder(w).Encode(auth.ConsentBrowserSelectIconStartResponse{
				ChallengeID: "ach_pending",
				ConsentURL:  "https://auth.example.test/oauth/consent/browser-select-icon?consent_challenge=ach_pending",
				ExpiresAt:   time.Now().Add(time.Minute).UTC().Format(time.RFC3339),
				CorrectIcon: auth.AgentConsentIcon{Name: "SNAIL", Art: "@_"},
			})
		default:
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.RequestURI())
		}
	}))
	defer authSrv.Close()

	config := testConfig()
	config.Auth.BaseURL = authSrv.URL
	config.Runtime.StateDir = storageDir
	config.Credentials.StorageDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"--end-user-proximity", "remote", "auth", "login", "--name", "agent-test"}, nil, &stdout, &stderr)
	if code != ExitCodeAuthorizationPending {
		t.Fatalf("expected pending exit code %d, got %d stdout=%q stderr=%q", ExitCodeAuthorizationPending, code, stdout.String(), stderr.String())
	}
	if !sawStart {
		t.Fatal("expected browser-select-icon start request")
	}
	for _, want := range []string{"Runtime end-user proximity: remote (configured)", "Authorization flow: detached browser relay", "Open this URL in the end user's browser", "BEGIN VERIFICATION ICON", "Authorization pending."} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected login stdout to contain %q, got %q", want, stdout.String())
		}
	}
	if _, err := os.Stat(filepath.Join(storageDir, "pending-auth.json")); err != nil {
		t.Fatalf("expected pending auth saved: %v", err)
	}
}

func TestRunAuthCompleteRejectedWithoutPendingAuth(t *testing.T) {
	t.Setenv(testCredentialsStorageDirEnvVar, t.TempDir())
	var stdout, stderr bytes.Buffer

	code := executeTestCommand([]string{"auth", "complete"}, nil, &stdout, &stderr)

	if code != 1 {
		t.Fatalf("expected exit code 1, got %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "no pending authorization found") {
		t.Fatalf("expected no pending authorization error, got stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func TestRunAuthCompletePendingUsesRetryExitCode(t *testing.T) {
	storageDir := t.TempDir()
	baseToken := testAgentJWT(t)
	var sawRedeem bool
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/agent/v1/tokens/identity" {
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+baseToken {
			t.Fatalf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["grant_type"] == "consent" {
			t.Fatal("bare consent grant_type is not accepted")
		}
		if body["grant_type"] != "consent:browser_select_icon" || body["challenge_id"] != "ach_pending" || body["code_verifier"] != "verifier-1" {
			t.Fatalf("unexpected redeem body: %#v", body)
		}
		sawRedeem = true
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":   "https://errors.tollbit.com/authorization-pending",
			"title":  "Authorization pending",
			"status": http.StatusBadRequest,
			"code":   "authorization_pending",
		})
	}))
	defer authSrv.Close()
	config := testConfig()
	config.Auth.BaseURL = authSrv.URL
	config.Runtime.StateDir = storageDir
	config.Credentials.StorageDir = storageDir
	pending := agentauth.PendingConsent{
		Method:      agentauth.ConsentMethodBrowserSelectIcon,
		ChallengeID: "ach_pending",
		AgentIdentity: auth.AgentIdentity{
			Name: "pending-agent",
		},
		BaseToken:    baseToken,
		CodeVerifier: "verifier-1",
		CreatedAt:    time.Now().UTC(),
		ExpiresAt:    time.Now().Add(time.Minute).UTC().Format(time.RFC3339),
	}
	pendingJSON, err := json.Marshal(pending)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storageDir, "pending-auth.json"), pendingJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	code := executeTestCommandWithConfig(config, []string{"--end-user-proximity", "remote", "auth", "complete"}, nil, &stdout, &stderr)

	if code != ExitCodeAuthorizationPending {
		t.Fatalf("expected pending exit code %d, got %d stdout=%q stderr=%q", ExitCodeAuthorizationPending, code, stdout.String(), stderr.String())
	}
	if !sawRedeem {
		t.Fatal("expected auth complete to check pending authorization")
	}
	if !strings.Contains(stderr.String(), "authorization still pending") {
		t.Fatalf("expected pending message, got stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if _, err := os.Stat(filepath.Join(storageDir, "pending-auth.json")); err != nil {
		t.Fatalf("expected pending authorization to be preserved: %v", err)
	}
}

func writePendingConsentForTest(t *testing.T, storageDir string, pending agentauth.PendingConsent) {
	t.Helper()
	pendingJSON, err := json.Marshal(pending)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storageDir, "pending-auth.json"), pendingJSON, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRunAuthLoginRemoteAgentConfirmsIconsPendingUsesRetryExitCode(t *testing.T) {
	storageDir := t.TempDir()
	baseToken := testAgentJWT(t)
	var sawStart bool

	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/agent/v1/tokens/identity":
			_ = json.NewEncoder(w).Encode(map[string]string{"token": baseToken})
		case "/agent/v1/consent/agent-confirms-icons/start":
			if r.Header.Get("Authorization") != "Bearer "+baseToken {
				t.Fatalf("unexpected start authorization: %q", r.Header.Get("Authorization"))
			}
			var body auth.ConsentAgentConfirmsIconsStartRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.CodeChallenge == "" || body.CodeChallengeMethod != "S256" || body.Scope != "offline_access" {
				t.Fatalf("unexpected start body: %#v", body)
			}
			sawStart = true
			_ = json.NewEncoder(w).Encode(auth.ConsentAgentConfirmsIconsStartResponse{
				ChallengeID: "ach_pending",
				ConsentURL:  "https://auth.example.test/oauth/consent/agent-confirms-icons?consent_challenge=ach_pending",
				ExpiresAt:   time.Now().Add(time.Minute).UTC().Format(time.RFC3339),
				IconNames:   []string{"ANCHOR", "FOX", "STAR"},
			})
		default:
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.RequestURI())
		}
	}))
	defer authSrv.Close()

	config := testConfig()
	config.Auth.BaseURL = authSrv.URL
	config.Runtime.StateDir = storageDir
	config.Credentials.StorageDir = storageDir
	config.Auth.Consent.Strategy.Remote = configuration.ConsentStrategyAgentConfirmsIcons
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"--end-user-proximity", "remote", "auth", "login", "--name", "agent-test"}, nil, &stdout, &stderr)
	if code != ExitCodeAuthorizationPending {
		t.Fatalf("expected pending exit code %d, got %d stdout=%q stderr=%q", ExitCodeAuthorizationPending, code, stdout.String(), stderr.String())
	}
	if !sawStart {
		t.Fatal("expected agent-confirms-icons start request")
	}
	for _, want := range []string{"Authorization flow: detached icon confirmation", "Relay ONLY this URL", "VALID ICON NAMES", "ANCHOR FOX STAR", "tollbit auth complete <first> <second> <third>"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected login stdout to contain %q, got %q", want, stdout.String())
		}
	}
	pendingRaw, err := os.ReadFile(filepath.Join(storageDir, "pending-auth.json"))
	if err != nil {
		t.Fatalf("expected pending auth saved: %v", err)
	}
	var pending agentauth.PendingConsent
	if err := json.Unmarshal(pendingRaw, &pending); err != nil {
		t.Fatal(err)
	}
	if len(pending.IconNames) != 3 || pending.IconNames[0] != "ANCHOR" || pending.IconNames[1] != "FOX" || pending.IconNames[2] != "STAR" {
		t.Fatalf("expected pending auth to contain icon names, got %#v", pending.IconNames)
	}
}

func TestRunAuthCompleteAgentConfirmsIconsSucceedsWithIconNames(t *testing.T) {
	storageDir := t.TempDir()
	baseToken := testAgentJWT(t)
	successToken := testAgentJWTWithOBO(t)
	var sawRedeem bool
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/agent/v1/whoami" {
			_ = json.NewEncoder(w).Encode(map[string]string{
				"agent_identifier":  "agent-test",
				"organization_name": "Example Org",
				"primary_email":     "user@example.com",
			})
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/agent/v1/tokens/identity" {
			t.Fatalf("unexpected auth request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		icons, ok := body["icon_names"].([]any)
		if !ok || len(icons) != 3 || icons[0] != "FOX" || icons[1] != "ANCHOR" || icons[2] != "STAR" {
			t.Fatalf("unexpected icon_names: %#v", body["icon_names"])
		}
		if body["grant_type"] != "consent:agent_confirms_icons" || body["challenge_id"] != "ach_pending" || body["code_verifier"] != "verifier-1" {
			t.Fatalf("unexpected redeem body: %#v", body)
		}
		sawRedeem = true
		_ = json.NewEncoder(w).Encode(map[string]string{"token": successToken})
	}))
	defer authSrv.Close()

	config := testConfig()
	config.Auth.BaseURL = authSrv.URL
	config.Runtime.StateDir = storageDir
	config.Credentials.StorageDir = storageDir
	config.Auth.Consent.Strategy.Remote = configuration.ConsentStrategyAgentConfirmsIcons
	writePendingConsentForTest(t, storageDir, agentauth.PendingConsent{
		Method:        agentauth.ConsentMethodAgentConfirmsIcons,
		ChallengeID:   "ach_pending",
		AgentIdentity: auth.AgentIdentity{Name: "pending-agent"},
		BaseToken:     baseToken,
		CodeVerifier:  "verifier-1",
		CreatedAt:     time.Now().UTC(),
		ExpiresAt:     time.Now().Add(time.Minute).UTC().Format(time.RFC3339),
		IconNames:     []string{"ANCHOR", "FOX", "STAR"},
	})
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"--end-user-proximity", "remote", "auth", "complete", "fox,", "Anchor", " STAR "}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected success, got code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !sawRedeem {
		t.Fatal("expected redeem request")
	}
	if !strings.Contains(stderr.String(), "authorized as pending-agent (on behalf of user@example.com / Example Org)") {
		t.Fatalf("expected authorized message, got stderr=%q", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(storageDir, "pending-auth.json")); !os.IsNotExist(err) {
		t.Fatalf("expected pending auth cleared, stat err=%v", err)
	}
}

func TestRunAuthCompleteAgentConfirmsIconsUnrecognizedIconKeepsPending(t *testing.T) {
	storageDir := t.TempDir()
	baseToken := testAgentJWT(t)
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":   "https://errors.tollbit.com/unrecognized-icon",
			"title":  "Unrecognized icon",
			"status": http.StatusBadRequest,
			"detail": "unrecognized icon: FXX",
			"code":   "unrecognized_icon",
		})
	}))
	defer authSrv.Close()

	config := testConfig()
	config.Auth.BaseURL = authSrv.URL
	config.Runtime.StateDir = storageDir
	config.Credentials.StorageDir = storageDir
	config.Auth.Consent.Strategy.Remote = configuration.ConsentStrategyAgentConfirmsIcons
	writePendingConsentForTest(t, storageDir, agentauth.PendingConsent{
		Method:        agentauth.ConsentMethodAgentConfirmsIcons,
		ChallengeID:   "ach_pending",
		AgentIdentity: auth.AgentIdentity{Name: "pending-agent"},
		BaseToken:     baseToken,
		CodeVerifier:  "verifier-1",
		CreatedAt:     time.Now().UTC(),
		ExpiresAt:     time.Now().Add(time.Minute).UTC().Format(time.RFC3339),
		IconNames:     []string{"ANCHOR", "FOX", "STAR"},
	})
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"--end-user-proximity", "remote", "auth", "complete", "fxx", "anchor", "star"}, nil, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit code 1, got %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "unrecognized icon: FXX") || !strings.Contains(stderr.String(), "Valid icon names: ANCHOR FOX STAR") {
		t.Fatalf("expected unrecognized icon guidance, got stderr=%q", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(storageDir, "pending-auth.json")); err != nil {
		t.Fatalf("expected pending authorization to be preserved: %v", err)
	}
}

func TestRunAuthCompleteHelpRendersBothConfiguredFlows(t *testing.T) {
	tests := []struct {
		name           string
		remoteStrategy string
		want           []string
	}{
		{
			name:           "browser select icon",
			remoteStrategy: configuration.ConsentStrategyBrowserSelectIcon,
			want: []string{
				"Configured local completion flow (local browser):",
				"No detached completion command is used for the local browser flow",
				"Configured remote completion flow (detached browser relay):",
				"run `tollbit auth complete` with no arguments",
			},
		},
		{
			name:           "agent confirms icons",
			remoteStrategy: configuration.ConsentStrategyAgentConfirmsIcons,
			want: []string{
				"Configured local completion flow (local browser):",
				"No detached completion command is used for the local browser flow",
				"Configured remote completion flow (detached icon confirmation):",
				"tollbit auth complete <first> <second> <third>",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := testConfig()
			config.Auth.Consent.Strategy.Remote = tt.remoteStrategy
			var stdout, stderr bytes.Buffer
			code := executeTestCommandWithConfig(config, []string{"auth", "complete", "--help"}, nil, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
			}
			for _, want := range tt.want {
				if !strings.Contains(stdout.String(), want) {
					t.Fatalf("expected help to contain %q, got %q", want, stdout.String())
				}
			}
		})
	}
}

func TestRunAuthHelpFallsBackOnBrokenConfig(t *testing.T) {
	config := testConfig()
	config.Auth.Consent.Strategy.Remote = "unknown"
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"auth", "complete", "--help"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Run `tollbit guide` for flow instructions.") {
		t.Fatalf("expected fallback guide pointer, got %q", stdout.String())
	}
}
