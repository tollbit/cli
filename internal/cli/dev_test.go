package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tollbit/cli/internal/client/foundry"
)

func TestRunDevFunctionsStake(t *testing.T) {
	token := testAgentJWTWithOBO(t)
	storageDir := writeCachedAgentToken(t, token)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/foundry/agent-fns/v1/manage/functions/example-search/stakes" {
			t.Fatalf("unexpected foundry request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("unexpected authorization header: %q", r.Header.Get("Authorization"))
		}
		var body foundry.StakeManagedFunctionRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Property != "example.com" {
			t.Fatalf("unexpected body: %#v", body)
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(foundry.AgentFnStake{
			ID:           "afnst_123",
			FunctionSlug: "example-search",
			Property:     "example.com",
			State:        "active",
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, "", foundrySrv.URL+"/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{
		"dev", "functions", "stake", "example-search",
		"--property", "example.com",
	}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{
		"Function: example-search",
		"Property: example.com",
		"Status: active",
		"Paused: false",
		"Created: 2026-08-06T12:00:00Z",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
		}
	}
}

func TestRunDevFunctionsUpdateStake(t *testing.T) {
	token := testAgentJWTWithOBO(t)
	storageDir := writeCachedAgentToken(t, token)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/foundry/agent-fns/v1/manage/functions/example-search/stakes/example.com" {
			t.Fatalf("unexpected foundry request: %s %s", r.Method, r.URL.Path)
		}
		var body foundry.UpdateManagedFunctionStakeRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if !body.Paused {
			t.Fatalf("unexpected body: %#v", body)
		}
		_ = json.NewEncoder(w).Encode(foundry.AgentFnStake{
			ID:           "afnst_123",
			FunctionSlug: "example-search",
			Property:     "example.com",
			Paused:       true,
			State:        "paused",
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, "", foundrySrv.URL+"/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{
		"dev", "functions", "update-stake", "example-search",
		"--property", "example.com",
		"--paused",
	}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{"Status: paused", "Paused: true"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
		}
	}
}

func TestRunDevFunctionsUnstake(t *testing.T) {
	token := testAgentJWTWithOBO(t)
	storageDir := writeCachedAgentToken(t, token)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	deactivatedAt := now.Add(time.Minute)
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/foundry/agent-fns/v1/manage/functions/example-search/stakes/example.com" {
			t.Fatalf("unexpected foundry request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(foundry.AgentFnStake{ID: "afnst_123", FunctionSlug: "example-search", Property: "example.com", State: "deactivated", DeactivatedAt: &deactivatedAt, CreatedAt: now, UpdatedAt: deactivatedAt})
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, "", foundrySrv.URL+"/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"dev", "functions", "unstake", "example-search", "--property", "EXAMPLE.com."}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{"Function: example-search", "Property: example.com", "Status: deactivated", "Deactivated: 2026-08-06T12:01:00Z", "Stake removed permanently"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
		}
	}
}

func TestRunDevFunctionsListStakes(t *testing.T) {
	token := testAgentJWTWithOBO(t)
	storageDir := writeCachedAgentToken(t, token)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	foundrySrv := serveFunctionStakes(t, "active", []foundry.AgentFnStake{{
		ID:           "afnst_123",
		FunctionSlug: "example-search",
		Property:     "example.com",
		State:        "active",
		CreatedAt:    now,
		UpdatedAt:    now,
	}})
	defer foundrySrv.Close()

	config := testConfigWithServers(t, "", foundrySrv.URL+"/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"dev", "functions", "list-stakes", "example-search"}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{"PROPERTY", "FUNCTION SLUG", "STATUS", "example.com", "example-search", "active"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
		}
	}
}

func TestRunDevFunctionsListStakesShowsServerStates(t *testing.T) {
	token := testAgentJWTWithOBO(t)
	storageDir := writeCachedAgentToken(t, token)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	foundrySrv := serveFunctionStakes(t, "active", []foundry.AgentFnStake{
		{ID: "afnst_1", FunctionSlug: "example-search", Property: "a.example.com", State: "active", CreatedAt: now, UpdatedAt: now},
		{ID: "afnst_2", FunctionSlug: "example-search", Property: "b.example.com", Paused: true, State: "paused", CreatedAt: now, UpdatedAt: now},
		{ID: "afnst_3", FunctionSlug: "example-search", Property: "c.example.com", State: "state_added_later", CreatedAt: now, UpdatedAt: now},
	})
	defer foundrySrv.Close()

	config := testConfigWithServers(t, "", foundrySrv.URL+"/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"dev", "functions", "list-stakes", "example-search"}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	out := stdout.String()
	for _, pair := range []struct {
		property string
		state    string
	}{
		{"a.example.com", "active"},
		{"b.example.com", "paused"},
		{"c.example.com", "state_added_later"},
	} {
		found := false
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(line, pair.property) && strings.Contains(line, pair.state) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected a row pairing %q with %q, got %q", pair.property, pair.state, out)
		}
	}
}

func TestRunDevFunctionsListStakesShowsSuspendedForActiveStakes(t *testing.T) {
	token := testAgentJWTWithOBO(t)
	storageDir := writeCachedAgentToken(t, token)
	foundrySrv := serveFunctionStakes(t, "suspended", []foundry.AgentFnStake{
		{ID: "afnst_1", FunctionSlug: "example-search", Property: "a.example.com", State: "active"},
		{ID: "afnst_2", FunctionSlug: "example-search", Property: "b.example.com", State: "paused"},
	})
	defer foundrySrv.Close()

	config := testConfigWithServers(t, "", foundrySrv.URL+"/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"dev", "functions", "list-stakes", "example-search"}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	var statuses []string
	for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n")[1:] {
		statuses = append(statuses, strings.Fields(line)[2])
	}
	if want := []string{"suspended", "paused"}; !slices.Equal(statuses, want) {
		t.Fatalf("statuses = %q, want %q; stdout=%q", statuses, want, stdout.String())
	}
}

func serveFunctionStakes(t *testing.T, availability string, stakes []foundry.AgentFnStake) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /foundry/agent-fns/v1/manage/functions/example-search":
			_ = json.NewEncoder(w).Encode(foundry.AgentFn{Slug: "example-search", Availability: availability})
		case "GET /foundry/agent-fns/v1/manage/functions/example-search/stakes":
			_ = json.NewEncoder(w).Encode(foundry.AgentFnStakeList{Stakes: stakes})
		default:
			t.Errorf("unexpected foundry request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
}

func TestRunDevFunctionsListStakesEmpty(t *testing.T) {
	token := testAgentJWTWithOBO(t)
	storageDir := writeCachedAgentToken(t, token)
	foundrySrv := serveFunctionStakes(t, "active", nil)
	defer foundrySrv.Close()

	config := testConfigWithServers(t, "", foundrySrv.URL+"/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"dev", "functions", "list-stakes", "example-search"}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "No stakes found." {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestRunDevFunctionsStakeRequiresProperty(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"dev", "functions", "stake", "example-search"}, nil, &stdout, &stderr)

	if code == 0 {
		t.Fatal("expected non-zero exit code")
	}
	if !strings.Contains(stderr.String(), "dev functions stake requires --property <hostname>") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRunDevFunctionsUnstakeRejectsInvalidProperty(t *testing.T) {
	token := testAgentJWTWithOBO(t)
	storageDir := writeCachedAgentToken(t, token)
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("server should not be called")
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, "", foundrySrv.URL+"/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"dev", "functions", "unstake", "example-search", "--property", "https://example.com"}, nil, &stdout, &stderr)

	if code == 0 {
		t.Fatal("expected non-zero exit code")
	}
	if !strings.Contains(stderr.String(), "property must not include a protocol") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRunDevFunctionsUpdateStakeRequiresOnePauseFlag(t *testing.T) {
	for name, flags := range map[string][]string{
		"both":    {"--paused", "--unpause"},
		"neither": {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(testCredentialsStorageDirEnvVar, t.TempDir())
			var stdout, stderr bytes.Buffer
			args := append([]string{
				"dev", "functions", "update-stake", "example-search",
				"--property", "example.com",
			}, flags...)
			code := executeTestCommand(args, nil, &stdout, &stderr)
			if code != 2 {
				t.Fatalf("expected exit code 2, got %d stderr=%q", code, stderr.String())
			}
			if !strings.Contains(stderr.String(), "dev functions update-stake requires exactly one of --paused or --unpause") {
				t.Fatalf("unexpected stderr: %q", stderr.String())
			}
		})
	}
}

func TestRunDevFunctionsUpdateStakeUnpauseSendsUnpaused(t *testing.T) {
	token := testAgentJWTWithOBO(t)
	storageDir := writeCachedAgentToken(t, token)
	foundrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body foundry.UpdateManagedFunctionStakeRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Paused {
			t.Fatalf("expected --unpause to send paused=false, got %#v", body)
		}
		_ = json.NewEncoder(w).Encode(foundry.AgentFnStake{FunctionSlug: "example-search", Property: "example.com", State: "active"})
	}))
	defer foundrySrv.Close()

	config := testConfigWithServers(t, "", foundrySrv.URL+"/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{
		"dev", "functions", "update-stake", "example-search",
		"--property", "example.com",
		"--unpause",
	}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Status: active") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestRunDevFunctionsScaffoldInfoPrintsOperationRIDs(t *testing.T) {
	storageDir := writeCachedAgentToken(t, testAgentJWTWithOBO(t))
	config := testConfigWithServers(t, "", "https://gateway.example/foundry/")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	specPath := openAPISpecFixture(t, "scaffold-info.yaml")

	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"dev", "functions", "scaffold-info", "example-search", "--openapi-spec", specPath}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{
		"Function: example-search",
		"Org: org_456",
		"Version: 1.2.3",
		"TollBit auth token redeem URL: https://gateway.example/foundry/agent-fns/v1/tollbit-auth-tokens/redeem",
		"OPERATION ID",
		"searchDocuments",
		"org_456/example-search/1.2.3/searchDocuments",
		"summarizeFree",
		"org_456/example-search/1.2.3/summarizeFree",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "getHealth") {
		t.Fatalf("metadata operation should not produce RID, got %q", stdout.String())
	}
}

func TestRunDevFunctionsScaffoldInfoFiltersOperationRID(t *testing.T) {
	storageDir := writeCachedAgentToken(t, testAgentJWTWithOBO(t))
	specPath := openAPISpecFixture(t, "scaffold-info.yaml")
	config := testConfigWithServers(t, "", "")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir

	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"dev", "functions", "scaffold-info", "example-search", "--openapi-spec", specPath, "--operation-id", "searchDocuments"}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "org_456/example-search/1.2.3/searchDocuments") {
		t.Fatalf("expected filtered RID, got %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "summarizeFree") {
		t.Fatalf("unexpected unfiltered operation, got %q", stdout.String())
	}
}

func TestRunDevFunctionsScaffoldInfoPrintsEnv(t *testing.T) {
	storageDir := writeCachedAgentToken(t, testAgentJWTWithOBO(t))
	config := testConfigWithServers(t, "", "https://gateway.example/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	specPath := openAPISpecFixture(t, "scaffold-info.yaml")

	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"dev", "functions", "scaffold-info", "example-search", "--openapi-spec", specPath, "--env"}, nil, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{
		"TOLLBIT_AGENT_FUNCTION_ORG_ID='org_456'",
		"TOLLBIT_AUTH_TOKEN_REDEEM_URL='https://gateway.example/foundry/agent-fns/v1/tollbit-auth-tokens/redeem'",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected stdout to contain %q, got %q", want, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "\nAUTH_TOKEN_REDEEM_URL=") || strings.HasPrefix(stdout.String(), "AUTH_TOKEN_REDEEM_URL=") {
		t.Fatalf("env output should only include TOLLBIT_AUTH_TOKEN_REDEEM_URL, got %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "searchDocuments") || strings.Contains(stdout.String(), "OPERATION ID") {
		t.Fatalf("env output should not include operation RIDs, got %q", stdout.String())
	}
}

func TestRunDevFunctionsScaffoldInfoRequiresOpenAPISpec(t *testing.T) {
	t.Setenv(testCredentialsStorageDirEnvVar, t.TempDir())
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"dev", "functions", "scaffold-info", "example-search"}, nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit code 2, got %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "dev functions scaffold-info requires --openapi-spec <path>") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRunDevFunctionsScaffoldInfoRequiresSpecVersion(t *testing.T) {
	storageDir := writeCachedAgentToken(t, testAgentJWTWithOBO(t))
	specPath := openAPISpecFixture(t, "scaffold-info-missing-version.yaml")
	config := testConfigWithServers(t, "", "")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir

	var stdout, stderr bytes.Buffer
	code := executeTestCommandWithConfig(config, []string{"dev", "functions", "scaffold-info", "example-search", "--openapi-spec", specPath}, nil, &stdout, &stderr)
	if code == 0 {
		t.Fatal("expected non-zero exit code")
	}
	if !strings.Contains(stderr.String(), "OpenAPI spec missing info.version") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRunDevFunctionsScaffoldInfoRejectsUnknownOperationID(t *testing.T) {
	storageDir := writeCachedAgentToken(t, testAgentJWTWithOBO(t))
	specPath := openAPISpecFixture(t, "scaffold-info.yaml")

	t.Setenv(testCredentialsStorageDirEnvVar, storageDir)
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"dev", "functions", "scaffold-info", "example-search", "--openapi-spec", specPath, "--operation-id", "missing"}, nil, &stdout, &stderr)
	if code == 0 {
		t.Fatal("expected non-zero exit code")
	}
	if !strings.Contains(stderr.String(), `operationId "missing" not found among x-tollbit.price operations`) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRunDevFunctionsScaffoldInfoRequiresOBOOrg(t *testing.T) {
	storageDir := writeCachedAgentToken(t, testAgentJWTWithOBOClaims(t, "usr_123", ""))
	specPath := openAPISpecFixture(t, "scaffold-info.yaml")

	t.Setenv(testCredentialsStorageDirEnvVar, storageDir)
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"dev", "functions", "scaffold-info", "example-search", "--openapi-spec", specPath}, nil, &stdout, &stderr)
	if code == 0 {
		t.Fatal("expected non-zero exit code")
	}
	if !strings.Contains(stderr.String(), "linked organization context missing from agent token") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func writeCachedAgentToken(t *testing.T, token string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agent-token.jwt"), []byte(token), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func openAPISpecFixture(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join("testdata", name)
}
