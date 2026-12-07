package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/errorsx/problemjson"
)

const manageFunctionsPath = "/foundry/agent-fns/v1/manage/functions"

func TestRunDevFunctionsReleaseWrites(t *testing.T) {
	const fnPath = manageFunctionsPath + "/example-search"
	tests := []struct {
		args    []string
		request string
		body    string
	}{
		{
			args:    []string{"create", "example-search", "--openapi-spec-url", "https://example.com/v1"},
			request: "POST " + manageFunctionsPath,
			body:    `{"slug":"example-search","openapiSpecUrl":"https://example.com/v1"}`,
		},
		{
			args:    []string{"draft-version", "example-search", "--openapi-spec-url", "https://example.com/v2"},
			request: "POST " + fnPath + "/versions",
			body:    `{"openapiSpecUrl":"https://example.com/v2"}`,
		},
		{
			args:    []string{"draft-release", "example-search", "--openapi-spec-url", "https://example.com/v3", "--replace", "2.0.0"},
			request: "POST " + fnPath + "/versions",
			body:    `{"openapiSpecUrl":"https://example.com/v3","replacesVersion":"2.0.0"}`,
		},
		{
			args:    []string{"update-draft", "example-search", "--openapi-spec-url", "https://example.com/v2"},
			request: "PUT " + fnPath + "/versions/pending",
			body:    `{"openapiSpecUrl":"https://example.com/v2"}`,
		},
		{
			args:    []string{"submit", "example-search", "2.0.0", "--user-agent", "ExampleAgent/1.0"},
			request: "POST " + fnPath + "/versions/pending/submit",
			body:    `{"version":"2.0.0"}`,
		},
		{
			args:    []string{"withdraw", "example-search", "2.0.0"},
			request: "POST " + fnPath + "/versions/pending/withdraw",
			body:    `{"version":"2.0.0"}`,
		},
		{
			args:    []string{"release", "example-search", "2.0.0"},
			request: "POST " + fnPath + "/versions/pending/release",
			body:    `{"version":"2.0.0"}`,
		},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			var requests []string
			code, stdout, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				requests = append(requests, r.Method+" "+r.URL.Path+" "+strings.TrimSpace(string(raw)))
				_ = json.NewEncoder(w).Encode(foundry.AgentFn{Slug: "example-search", PendingVersion: &foundry.AgentFnVersion{Version: "2.0.0", Lifecycle: "draft"}})
			}, tt.args...)
			if code != 0 {
				t.Fatalf("exit code %d stderr=%q", code, stderr)
			}
			if want := tt.request + " " + tt.body; len(requests) != 1 || requests[0] != want {
				t.Fatalf("requests = %q, want %q", requests, want)
			}
			if !strings.Contains(stdout, "Pending version: 2.0.0\n  Lifecycle: draft") {
				t.Fatalf("stdout = %q", stdout)
			}
		})
	}
}

func TestRunDevFunctionsReleaseUsageErrors(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"create", "--openapi-spec-url", "https://example.com"}, "dev functions create requires <slug>"},
		{[]string{"create", "example-search"}, "tollbit dev functions create requires --openapi-spec-url <url>"},
		{[]string{"draft-version", "example-search"}, "tollbit dev functions draft-version requires --openapi-spec-url <url>"},
		{[]string{"update-draft", "example-search"}, "tollbit dev functions update-draft requires --openapi-spec-url <url>"},
		{[]string{"submit", "example-search"}, "dev functions submit requires <slug> <version>"},
		{[]string{"withdraw", "example-search"}, "dev functions withdraw requires <slug> <version>"},
		{[]string{"release", "example-search"}, "dev functions release requires <slug> <version>"},
		{[]string{"call-pending", "example.com", "example-search", "2.0.0"}, "dev functions call-pending requires <property> <slug> <version> <operation>"},
		{[]string{"call-pending", "https://example.com", "example-search", "2.0.0", "get-status"}, "property must not include a protocol"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			code, _, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			}, tt.args...)
			if code != 2 || !strings.Contains(stderr, tt.want) {
				t.Fatalf("exit code %d stderr=%q, want 2 and %q", code, stderr, tt.want)
			}
		})
	}
}

func TestRunDevFunctionsConflictIsNotRetried(t *testing.T) {
	requests := 0
	code, _, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"title":"Conflict","status":409,"detail":"another release is pending","pendingVersion":"2.1.0","pendingLifecycle":"draft"}`))
	}, "submit", "example-search", "2.0.0")
	if code != 1 || requests != 1 {
		t.Fatalf("exit code %d after %d requests", code, requests)
	}
	if !strings.Contains(stderr, "submit version: 409 Conflict: another release is pending") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestRenderErrorNamesPendingVersion(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "pending release",
			body: `{"title":"Conflict","status":409,"detail":"mismatch","pendingVersion":"2.1.0","pendingLifecycle":"draft"}`,
			want: "submit version: 409 Conflict: mismatch\nPending version: 2.1.0 (draft)",
		},
		{
			name: "no pending version",
			body: `{"title":"Conflict","status":409,"detail":"mismatch"}`,
			want: "submit version: 409 Conflict: mismatch",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			problem, err := problemjson.Parse([]byte(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			if got := RenderError(RuntimeError(fmt.Errorf("submit version: %w", problem))); got != tt.want {
				t.Fatalf("RenderError = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunDevFunctionsGet(t *testing.T) {
	suspendedAt := time.Date(2026, 11, 20, 15, 4, 5, 0, time.UTC)
	tests := []struct {
		name string
		fn   foundry.AgentFn
		want string
	}{
		{
			name: "live and pending",
			fn: foundry.AgentFn{
				Slug:          "example-search",
				Name:          "Example Search",
				StatusSummary: "not_staked",
				LiveVersion:   &foundry.AgentFnVersion{Version: "1.0.0", Lifecycle: "released", OpenAPISpecURL: "https://example.com/v1"},
				PendingVersion: &foundry.AgentFnVersion{
					Version: "2.0.0", Lifecycle: "draft", OpenAPISpecURL: "https://example.com/v2",
					ValidationErrors: []foundry.AgentFnSpecProblem{{Path: "$.info", Code: "required", Message: "title is missing"}},
				},
			},
			want: `Function: example-search
Name: Example Search
Status: not_staked
Live version: 1.0.0
  Lifecycle: released
  OpenAPI spec URL: https://example.com/v1
Pending version: 2.0.0
  Lifecycle: draft
  OpenAPI spec URL: https://example.com/v2
  Validation errors:
    $.info required: title is missing
`,
		},
		{
			name: "archived and suspended",
			fn:   foundry.AgentFn{Slug: "example-search", Name: "example-search", StatusSummary: "archived", ArchivedAt: &suspendedAt, SuspendedAt: &suspendedAt},
			want: `Function: example-search
Name: example-search
Status: archived
Archived: 2026-11-20T15:04:05Z
Suspended: 2026-11-20T15:04:05Z
Live version: none
Pending version: none
`,
		},
		{
			name: "suspended with no versions",
			fn:   foundry.AgentFn{Slug: "example-search", Name: "example-search", StatusSummary: "suspended", SuspendedAt: &suspendedAt},
			want: `Function: example-search
Name: example-search
Status: suspended
Suspended: 2026-11-20T15:04:05Z
Live version: none
Pending version: none
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(tt.fn)
			}, "get", "example-search")
			if code != 0 || stdout != tt.want {
				t.Fatalf("exit code %d stderr=%q stdout=%q, want %q", code, stderr, stdout, tt.want)
			}
		})
	}
}

func TestRunDevFunctionsList(t *testing.T) {
	suspendedAt := time.Date(2026, 11, 20, 15, 4, 5, 0, time.UTC)
	code, stdout, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(foundry.AgentFnList{Functions: []foundry.AgentFn{
			{
				Slug: "example-search", Name: "Example Search", StatusSummary: "live",
				LiveVersion:    &foundry.AgentFnVersion{Version: "1.0.0", Lifecycle: "released"},
				PendingVersion: &foundry.AgentFnVersion{Version: "2.0.0", Lifecycle: "draft"},
			},
			{Slug: "old", Name: "Old", StatusSummary: "suspended", SuspendedAt: &suspendedAt},
			{Slug: "gone", Name: "Gone", StatusSummary: "archived", LiveVersion: &foundry.AgentFnVersion{Version: "1.0.0", Lifecycle: "released"}, ArchivedAt: &suspendedAt},
		}})
	}, "list")
	if code != 0 {
		t.Fatalf("exit code %d stderr=%q", code, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	var got []string
	for _, line := range lines {
		got = append(got, strings.Join(strings.Fields(line), " "))
	}
	want := []string{
		"FUNCTION SLUG NAME STATUS LIVE PENDING SUSPENDED ARCHIVED",
		"example-search Example Search live 1.0.0 2.0.0 (draft)",
		"old Old suspended none none 2026-11-20T15:04:05Z",
		"gone Gone archived 1.0.0 none 2026-11-20T15:04:05Z",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows = %q, want %q", got, want)
	}
	suspendedCol, archivedCol := strings.Index(lines[0], "SUSPENDED"), strings.Index(lines[0], "ARCHIVED")
	if !strings.HasPrefix(lines[2][suspendedCol:], "2026-11-20T15:04:05Z") {
		t.Fatalf("suspended time not under SUSPENDED: %q", lines[2])
	}
	if !strings.HasPrefix(lines[3][archivedCol:], "2026-11-20T15:04:05Z") {
		t.Fatalf("archived time not under ARCHIVED: %q", lines[3])
	}
}

func TestRunDevFunctionsListEmpty(t *testing.T) {
	code, stdout, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(foundry.AgentFnList{})
	}, "list")
	if code != 0 || strings.TrimSpace(stdout) != "No functions found." {
		t.Fatalf("exit code %d stderr=%q stdout=%q", code, stderr, stdout)
	}
}

func TestRunDevFunctionsPending(t *testing.T) {
	spec := pendingSpec(t, "https://functions.example/example-search/v2.0.0")
	code, stdout, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET " + manageFunctionsPath + "/example-search":
			_ = json.NewEncoder(w).Encode(foundry.AgentFn{Slug: "example-search", PendingVersion: &foundry.AgentFnVersion{Version: "2.0.0", Lifecycle: "draft", OpenAPISpecURL: "https://example.com/v2"}})
		case "GET " + manageFunctionsPath + "/example-search/versions/pending/openapi":
			_, _ = w.Write(spec)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}, "pending", "example-search")
	want := `Pending version: 2.0.0
  Lifecycle: draft
  OpenAPI spec URL: https://example.com/v2
Server: https://functions.example/example-search/v2.0.0

OPERATION    PRICE               SUMMARY
get-status   free                Check a job
search-docs  $0.1 USD per call   Search documents

Once validated, call one: tollbit dev functions call-pending <property> example-search 2.0.0 <operation> --help
`
	if code != 0 || strings.Join(strings.Fields(stdout), " ") != strings.Join(strings.Fields(want), " ") {
		t.Fatalf("exit code %d stderr=%q stdout=%q, want %q", code, stderr, stdout, want)
	}
}

func TestRunDevFunctionsPendingWithoutOne(t *testing.T) {
	code, _, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(foundry.AgentFn{Slug: "example-search"})
	}, "pending", "example-search")
	if code != 1 || !strings.Contains(stderr, "example-search has no pending version") {
		t.Fatalf("exit code %d stderr=%q", code, stderr)
	}
}

func TestRunDevFunctionsCallPending(t *testing.T) {
	var got *http.Request
	functionSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer functionSrv.Close()
	spec := pendingSpec(t, functionSrv.URL+"/example-search/v2.0.0")

	var minted string
	code, stdout, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET " + manageFunctionsPath + "/example-search/versions/pending/openapi":
			_, _ = w.Write(spec)
		case "POST " + manageFunctionsPath + "/example-search/versions/pending/tollbit-auth-tokens":
			raw, _ := io.ReadAll(r.Body)
			minted = strings.TrimSpace(string(raw))
			_, _ = w.Write([]byte(`{"token":"pending-token","settlement":"waived"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}, "call-pending", "--user-agent", "ExampleAgent/1.0", "Example.com", "example-search", "2.0.0", "search-docs", "--query=pricing", "--user-agent=passed-through")

	if code != 0 || stdout != `{"results":[]}` {
		t.Fatalf("exit code %d stderr=%q stdout=%q", code, stderr, stdout)
	}
	if minted != `{"version":"2.0.0","operationId":"searchDocs"}` {
		t.Fatalf("mint body = %s", minted)
	}
	if got.URL.Path != "/example-search/v2.0.0/search" || got.URL.Query().Get("query") != "pricing" || got.URL.Query().Get("user-agent") != "passed-through" {
		t.Fatalf("called %s", got.URL)
	}
	if got.Header.Get("X-TollBit-Auth-Token") != "pending-token" || got.Header.Get("x-tollbit-property") != "example.com" {
		t.Fatalf("headers = %v", got.Header)
	}
}

func TestRunDevFunctionsCallPendingBeforeMint(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{name: "unknown operation", args: []string{"serch"}, code: 1, stderr: `unknown operation "serch"; pending version 2.0.0 has: get-status, search-docs`},
		{name: "missing flag", args: []string{"search-docs"}, code: 1, stderr: "missing required flag(s): --query"},
		{name: "unknown flag", args: []string{"search-docs", "--query=a", "--nope=b"}, code: 1, stderr: "unknown flag --nope"},
		{name: "help", args: []string{"search-docs", "--help"}, stdout: "tollbit dev functions call-pending example.com example-search 2.0.0 search-docs --query=<value>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := pendingSpec(t, "https://functions.example")
			code, stdout, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				_, _ = w.Write(spec)
			}, append([]string{"call-pending", "example.com", "example-search", "2.0.0"}, tt.args...)...)
			if code != tt.code || !strings.Contains(stdout, tt.stdout) || !strings.Contains(stderr, tt.stderr) {
				t.Fatalf("exit code %d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}

func TestRunDevFunctionsCallPendingMintConflictSkipsTheCall(t *testing.T) {
	functionSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("function was called: %s", r.URL)
	}))
	defer functionSrv.Close()
	spec := pendingSpec(t, functionSrv.URL)
	code, _, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write(spec)
			return
		}
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"title":"Conflict","status":409,"detail":"another release is pending"}`))
	}, "call-pending", "example.com", "example-search", "1.0.0", "get-status")
	if code != 1 || !strings.Contains(stderr, "mint token for pending version: 409 Conflict: another release is pending") {
		t.Fatalf("exit code %d stderr=%q", code, stderr)
	}
}

func TestRunDevFunctionsCallPendingNeedsServerURL(t *testing.T) {
	spec := bytes.Replace(pendingSpec(t, ""), []byte("servers:\n  - url: \n"), nil, 1)
	code, _, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(spec)
	}, "call-pending", "example.com", "example-search", "2.0.0", "get-status")
	if code != 1 || !strings.Contains(stderr, "OpenAPI document has no server URL") {
		t.Fatalf("exit code %d stderr=%q", code, stderr)
	}
}

func runDevFunctions(t *testing.T, handler http.HandlerFunc, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	storageDir := writeCachedAgentToken(t, testAgentJWTWithOBO(t))
	srv := httptest.NewServer(handler)
	defer srv.Close()
	config := testConfigWithServers(t, "", srv.URL+"/foundry")
	config.Credentials.StorageDir = storageDir
	config.Runtime.StateDir = storageDir
	var out, errOut bytes.Buffer
	code = executeTestCommandWithConfig(config, append([]string{"dev", "functions"}, args...), nil, &out, &errOut)
	return code, out.String(), errOut.String()
}

func pendingSpec(t *testing.T, serverURL string) []byte {
	t.Helper()
	spec, err := os.ReadFile(openAPISpecFixture(t, "pending-release.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Replace(spec, []byte("SERVER_URL"), []byte(serverURL), 1)
}
