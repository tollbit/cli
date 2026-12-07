package foundry

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/tollbit/cli/internal/errorsx/problemjson"
	"github.com/tollbit/cli/internal/tokens/agent"
	"github.com/tollbit/cli/internal/version"
)

func TestConfigNormalize(t *testing.T) {
	cfg := Config{BaseURL: " https://custom.example/foundry "}
	cfg.Normalize()
	if cfg.BaseURL != "https://custom.example/foundry" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
}

func TestNewClientRequiresBaseURL(t *testing.T) {
	_, err := NewClient(Config{BaseURL: "  "})
	if err == nil || !strings.Contains(err.Error(), "foundry base URL is required") {
		t.Fatalf("expected foundry base URL error, got %v", err)
	}
}

func TestParsePropertyHost(t *testing.T) {
	got, err := ParsePropertyHost("Example.COM")
	if err != nil {
		t.Fatal(err)
	}
	if got != "example.com" {
		t.Fatalf("got %q", got)
	}
	_, err = ParsePropertyHost("https://example.com")
	if err == nil {
		t.Fatal("expected error for protocol")
	}
}

func TestListFunctions(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/foundry/agent-fns/v1/functions" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("property") != "example.com" {
			t.Fatalf("unexpected property: %s", r.URL.Query().Get("property"))
		}
		if r.URL.Query().Get("limit") != "50" {
			t.Fatalf("limit not forwarded: %s", r.URL.RawQuery)
		}
		if r.URL.Query().Get("intent") != "search" {
			t.Fatalf("unexpected intent: %s", r.URL.Query().Get("intent"))
		}
		_ = json.NewEncoder(w).Encode(AgentFunctionList{
			Hash: "abc",
			Functions: []AgentFunctionItem{{
				Name:         "Tool",
				Description:  "Desc",
				PartnerSlug:  "partner",
				FunctionSlug: "tool",
				Version:      "1.0.0",
				BaseURL:      "https://tool.example",
			}},
		})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.ListFunctions(context.Background(), ListFunctionsParams{
		Property: "example.com",
		Intent:   "search",
		Limit:    50,
	}, token)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Hash != "abc" || len(resp.Functions) != 1 {
		t.Fatalf("unexpected response: %#v", resp)
	}
}

func TestGetIndex(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/foundry/agent-fns/v1/index" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(AgentFunctionList{Hash: "idx", Functions: []AgentFunctionItem{}})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.GetIndex(context.Background(), "example.com", token)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Hash != "idx" {
		t.Fatalf("unexpected hash %q", resp.Hash)
	}
}

func TestMintTollbitAuthToken(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/foundry/agent-fns/v1/tollbit-auth-tokens" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body MintTollbitAuthTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Property != "example.com" || body.FunctionSlug != "better-search" || body.OperationID != "search" {
			t.Fatalf("unexpected body: %#v", body)
		}
		_ = json.NewEncoder(w).Encode(MintTollbitAuthTokenResponse{Token: "auth-token"})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.MintTollbitAuthToken(context.Background(), MintTollbitAuthTokenRequest{
		Property:     "example.com",
		FunctionSlug: "better-search",
		OperationID:  "search",
	}, token)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Token != "auth-token" {
		t.Fatalf("token: %q", resp.Token)
	}
}

func TestReleaseRequests(t *testing.T) {
	token := validAgentToken(t)
	ctx := context.Background()
	const base = "/foundry/agent-fns/v1/manage/functions/example-search"
	tests := []struct {
		name     string
		call     func(c Client) error
		request  string
		wantBody string
	}{
		{
			name: "create function",
			call: func(c Client) error {
				_, err := c.CreateManagedFunction(ctx, CreateManagedFunctionRequest{Slug: " example-search ", OpenAPISpecURL: " https://example.com/openapi.yaml "}, token)
				return err
			},
			request:  "POST /foundry/agent-fns/v1/manage/functions",
			wantBody: `{"slug":"example-search","openapiSpecUrl":"https://example.com/openapi.yaml"}`,
		},
		{
			name: "get function",
			call: func(c Client) error {
				_, err := c.GetManagedFunction(ctx, "example-search", token)
				return err
			},
			request: "GET " + base,
		},
		{
			name: "create release with none pending",
			call: func(c Client) error {
				_, err := c.CreateVersion(ctx, "example-search", CreateVersionRequest{OpenAPISpecURL: "https://example.com/v2"}, token)
				return err
			},
			request:  "POST " + base + "/versions",
			wantBody: `{"openapiSpecUrl":"https://example.com/v2"}`,
		},
		{
			name: "create release over a pending one",
			call: func(c Client) error {
				_, err := c.CreateVersion(ctx, "example-search", CreateVersionRequest{OpenAPISpecURL: "https://example.com/v3", ReplacesVersion: " 2.0.0 "}, token)
				return err
			},
			request:  "POST " + base + "/versions",
			wantBody: `{"openapiSpecUrl":"https://example.com/v3","replacesVersion":"2.0.0"}`,
		},
		{
			name: "update pending",
			call: func(c Client) error {
				_, err := c.UpdatePendingVersion(ctx, "example-search", UpdatePendingVersionRequest{OpenAPISpecURL: "https://example.com/v2"}, token)
				return err
			},
			request:  "PUT " + base + "/versions/pending",
			wantBody: `{"openapiSpecUrl":"https://example.com/v2"}`,
		},
		{
			name: "submit",
			call: func(c Client) error {
				_, err := c.SubmitPendingVersion(ctx, "example-search", VersionRequest{Version: " 2.0.0 "}, token)
				return err
			},
			request:  "POST " + base + "/versions/pending/submit",
			wantBody: `{"version":"2.0.0"}`,
		},
		{
			name: "withdraw",
			call: func(c Client) error {
				_, err := c.WithdrawPendingVersion(ctx, "example-search", VersionRequest{Version: "2.0.0"}, token)
				return err
			},
			request:  "POST " + base + "/versions/pending/withdraw",
			wantBody: `{"version":"2.0.0"}`,
		},
		{
			name: "release",
			call: func(c Client) error {
				_, err := c.ReleasePendingVersion(ctx, "example-search", VersionRequest{Version: "2.0.0"}, token)
				return err
			},
			request:  "POST " + base + "/versions/pending/release",
			wantBody: `{"version":"2.0.0"}`,
		},
		{
			name: "pending openapi",
			call: func(c Client) error {
				_, err := c.GetPendingVersionOpenAPI(ctx, "example-search", token)
				return err
			},
			request: "GET " + base + "/versions/pending/openapi",
		},
		{
			name: "pending mint",
			call: func(c Client) error {
				_, err := c.MintPendingTollbitAuthToken(ctx, "example-search", MintPendingTollbitAuthTokenRequest{Version: "2.0.0", OperationID: " searchDocs "}, token)
				return err
			},
			request:  "POST " + base + "/versions/pending/tollbit-auth-tokens",
			wantBody: `{"version":"2.0.0","operationId":"searchDocs"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var request, body, authorization string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				request, body, authorization = r.Method+" "+r.URL.Path, strings.TrimSpace(string(raw)), r.Header.Get("Authorization")
				_, _ = w.Write([]byte(`{}`))
			}))
			defer srv.Close()
			c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
			if err != nil {
				t.Fatal(err)
			}
			if err := tt.call(c); err != nil {
				t.Fatal(err)
			}
			if request != tt.request || body != tt.wantBody {
				t.Fatalf("got %s %s, want %s %s", request, body, tt.request, tt.wantBody)
			}
			if authorization != "Bearer "+token.RawToken {
				t.Fatalf("Authorization = %q", authorization)
			}
		})
	}
}

func TestGetManagedFunctionDecodesReleases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"fn_1","slug":"example-search","name":"Example Search","suspendedAt":null,"createdAt":"2026-11-01T00:00:00Z",
			"liveVersion":null,
			"pendingVersion":{"version":"1.0.0","lifecycle":"draft","openapiSpecUrl":"https://example.com/openapi.yaml","recentHistory":[],
				"validationErrors":[{"path":"$.info","code":"required","message":"missing"}],
				"createdAt":"2026-11-01T00:00:00Z","updatedAt":"2026-11-02T00:00:00Z"}}`))
	}))
	defer srv.Close()
	c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	fn, err := c.GetManagedFunction(context.Background(), "example-search", validAgentToken(t))
	if err != nil {
		t.Fatal(err)
	}
	if fn.SuspendedAt != nil || fn.LiveVersion != nil || fn.PendingVersion == nil {
		t.Fatalf("unexpected function: %#v", fn)
	}
	if p := fn.PendingVersion; p.Version != "1.0.0" || p.Lifecycle != "draft" || len(p.ValidationErrors) != 1 || p.ValidationErrors[0].Code != "required" {
		t.Fatalf("unexpected pending release: %#v", p)
	}
}

func TestReleaseCallsRequireTheirFields(t *testing.T) {
	c, err := NewClient(Config{BaseURL: "https://example.com/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, token := context.Background(), validAgentToken(t)
	_, submitErr := c.SubmitPendingVersion(ctx, "example-search", VersionRequest{Version: " "}, token)
	_, mintVersionErr := c.MintPendingTollbitAuthToken(ctx, "example-search", MintPendingTollbitAuthTokenRequest{OperationID: "op"}, token)
	_, mintOperationErr := c.MintPendingTollbitAuthToken(ctx, "example-search", MintPendingTollbitAuthTokenRequest{Version: "1.0.0"}, token)
	_, createErr := c.CreateVersion(ctx, "example-search", CreateVersionRequest{}, token)
	_, updateErr := c.UpdatePendingVersion(ctx, " ", UpdatePendingVersionRequest{OpenAPISpecURL: "https://example.com"}, token)
	for want, got := range map[string]error{
		"version is required":          submitErr,
		"operationId is required":      mintOperationErr,
		"openapi spec url is required": createErr,
		"function slug is required":    updateErr,
	} {
		if got == nil || got.Error() != want {
			t.Errorf("error = %v, want %q", got, want)
		}
	}
	if mintVersionErr == nil || mintVersionErr.Error() != "version is required" {
		t.Errorf("mint error = %v", mintVersionErr)
	}
}

func TestManagedFunctionStakes(t *testing.T) {
	token := validAgentToken(t)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer "+token.RawToken {
			t.Fatalf("unexpected authorization header: %q", r.Header.Get("Authorization"))
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/foundry/agent-fns/v1/manage/functions/example-search/stakes":
			var body StakeManagedFunctionRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Property != "example.com" {
				t.Fatalf("unexpected stake body: %#v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(AgentFnStake{
				ID:           "afnst_123",
				FunctionSlug: "example-search",
				Property:     "example.com",
				State:        "active",
				CreatedAt:    now,
				UpdatedAt:    now,
			})
		case r.Method == http.MethodPut && r.URL.Path == "/foundry/agent-fns/v1/manage/functions/example-search/stakes/example.com":
			var body UpdateManagedFunctionStakeRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if !body.Paused {
				t.Fatalf("unexpected update body: %#v", body)
			}
			_ = json.NewEncoder(w).Encode(AgentFnStake{
				ID:           "afnst_123",
				FunctionSlug: "example-search",
				Property:     "example.com",
				Paused:       true,
				State:        "paused",
				CreatedAt:    now,
				UpdatedAt:    now,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/foundry/agent-fns/v1/manage/functions/example-search/stakes":
			_ = json.NewEncoder(w).Encode(AgentFnStakeList{Stakes: []AgentFnStake{{
				ID:           "afnst_123",
				FunctionSlug: "example-search",
				Property:     "example.com",
				Paused:       true,
				State:        "paused",
				CreatedAt:    now,
				UpdatedAt:    now,
			}}})
		case r.Method == http.MethodDelete && r.URL.Path == "/foundry/agent-fns/v1/manage/functions/example-search/stakes/example.com":
			deactivatedAt := now.Add(time.Minute)
			_ = json.NewEncoder(w).Encode(AgentFnStake{ID: "afnst_123", FunctionSlug: "example-search", Property: "example.com", State: "deactivated", DeactivatedAt: &deactivatedAt, CreatedAt: now, UpdatedAt: deactivatedAt})
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	stake, err := c.StakeManagedFunction(context.Background(), "example-search", StakeManagedFunctionRequest{
		Property: " EXAMPLE.com. ",
	}, token)
	if err != nil {
		t.Fatal(err)
	}
	if stake.Property != "example.com" || stake.State != "active" {
		t.Fatalf("unexpected stake response: %#v", stake)
	}
	updated, err := c.UpdateManagedFunctionStake(context.Background(), "example-search", "EXAMPLE.com.", UpdateManagedFunctionStakeRequest{
		Paused: true,
	}, token)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.Paused || updated.State != "paused" {
		t.Fatalf("unexpected update response: %#v", updated)
	}
	stakes, err := c.ListManagedFunctionStakes(context.Background(), "example-search", token)
	if err != nil {
		t.Fatal(err)
	}
	if len(stakes.Stakes) != 1 || stakes.Stakes[0].ID != "afnst_123" || stakes.Stakes[0].State != "paused" {
		t.Fatalf("unexpected stakes response: %#v", stakes)
	}
	unstaked, err := c.UnstakeManagedFunction(context.Background(), "example-search", "EXAMPLE.com.", token)
	if err != nil {
		t.Fatal(err)
	}
	if unstaked.DeactivatedAt == nil || unstaked.State != "deactivated" {
		t.Fatalf("expected deactivated stake, got %#v", unstaked)
	}

	want := []string{
		"POST /foundry/agent-fns/v1/manage/functions/example-search/stakes",
		"PUT /foundry/agent-fns/v1/manage/functions/example-search/stakes/example.com",
		"GET /foundry/agent-fns/v1/manage/functions/example-search/stakes",
		"DELETE /foundry/agent-fns/v1/manage/functions/example-search/stakes/example.com",
	}
	if strings.Join(requests, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests = %#v, want %#v", requests, want)
	}
}

func TestManagedFunctionStakesRequireProperty(t *testing.T) {
	c, err := NewClient(Config{BaseURL: "https://foundry.example/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.StakeManagedFunction(context.Background(), "example-search", StakeManagedFunctionRequest{}, validAgentToken(t))
	if err == nil || !strings.Contains(err.Error(), "property is required") {
		t.Fatalf("expected property error, got %v", err)
	}
	_, err = c.UnstakeManagedFunction(context.Background(), "example-search", "https://example.com", validAgentToken(t))
	if err == nil || !strings.Contains(err.Error(), "property must not include a protocol") {
		t.Fatalf("expected property protocol error, got %v", err)
	}
}

func TestCreateManagedFunctionRequiresFields(t *testing.T) {
	c, err := NewClient(Config{BaseURL: "https://foundry.example/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.CreateManagedFunction(context.Background(), CreateManagedFunctionRequest{OpenAPISpecURL: "https://example.com/openapi.yaml"}, validAgentToken(t))
	if err == nil || !strings.Contains(err.Error(), "function slug is required") {
		t.Fatalf("expected function slug error, got %v", err)
	}
	_, err = c.CreateManagedFunction(context.Background(), CreateManagedFunctionRequest{Slug: "example-search"}, validAgentToken(t))
	if err == nil || !strings.Contains(err.Error(), "openapi spec url is required") {
		t.Fatalf("expected openapi spec url error, got %v", err)
	}
}

func TestMintTollbitAuthTokenRequiresOperationID(t *testing.T) {
	c, err := NewClient(Config{BaseURL: "https://foundry.example/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.MintTollbitAuthToken(context.Background(), MintTollbitAuthTokenRequest{
		Property:     "example.com",
		FunctionSlug: "tool",
	}, validAgentToken(t))
	if err == nil || !strings.Contains(err.Error(), "operationId is required") {
		t.Fatalf("expected operationId error, got %v", err)
	}
}

func TestMintTollbitAuthTokenSurfacesProblemJSON(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"title":"Forbidden","status":403,"detail":"OBO required","code":"obo_required"}`))
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.MintTollbitAuthToken(context.Background(), MintTollbitAuthTokenRequest{
		Property:     "example.com",
		FunctionSlug: "better-search",
		OperationID:  "search",
	}, token)
	if err == nil {
		t.Fatal("expected error")
	}
	var problem problemjson.Problem
	if !errors.As(err, &problem) || !problem.IsOBORequired() {
		t.Fatalf("expected obo_required problem, got %T %[1]v", err)
	}
}

func TestListFunctionsRequiresValidToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("server should not be called")
	}))
	defer srv.Close()
	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.ListFunctions(context.Background(), ListFunctionsParams{Property: "example.com"}, agent.Token{})
	if err == nil || !strings.Contains(err.Error(), "agent token is required") {
		t.Fatalf("expected token error, got %v", err)
	}
}

func TestGetPlainListIsUnauthenticated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/foundry/agent-fns/v1/plain-list" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Fatalf("expected no authorization header, got %q", got)
		}
		if r.URL.Query().Get("property") != "example.com" || r.URL.Query().Get("page") != "1" {
			t.Fatalf("unexpected query: %s", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode(AgentFunctionPlainList{
			Page:      1,
			PageSize:  20,
			Total:     1,
			Functions: []AgentFunctionCatalogItem{{Name: "Tool", PartnerSlug: "partner", FunctionSlug: "tool"}},
		})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.GetPlainList(context.Background(), PlainListParams{Property: "Example.com", Page: 0})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != 1 || len(resp.Functions) != 1 || resp.Functions[0].FunctionSlug != "tool" {
		t.Fatalf("unexpected response: %#v", resp)
	}
}

func TestGetOpenAPIAndSkillReturnRawBodies(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token.RawToken {
			t.Fatalf("unexpected authorization header: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Accept") != "application/json, text/plain, */*" {
			t.Fatalf("unexpected accept header: %q", r.Header.Get("Accept"))
		}
		switch r.URL.Path {
		case "/foundry/agent-fns/v1/partners/partner/functions/tool/openapi":
			_, _ = w.Write([]byte(`{"openapi":"3.0.3"}`))
		case "/foundry/agent-fns/v1/partners/partner/functions/tool/skill":
			_, _ = w.Write([]byte("# Tool skill\n"))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	spec, err := c.GetOpenAPI(context.Background(), "partner", "tool", token)
	if err != nil {
		t.Fatal(err)
	}
	if string(spec) != `{"openapi":"3.0.3"}` {
		t.Fatalf("unexpected spec: %q", spec)
	}
	skill, err := c.GetSkill(context.Background(), "partner", "tool", token)
	if err != nil {
		t.Fatal(err)
	}
	if string(skill) != "# Tool skill\n" {
		t.Fatalf("unexpected skill: %q", skill)
	}
}

func TestGetOpenAPISurfacesProblemJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"title":"Not Found","status":404,"detail":"function not found"}`))
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetOpenAPI(context.Background(), "partner", "missing", validAgentToken(t))
	var problem problemjson.Problem
	if !errors.As(err, &problem) || problem.Status != http.StatusNotFound {
		t.Fatalf("expected 404 problem, got %T %[1]v", err)
	}
}

func TestFoundryRequestsSendSharedCLIHeaders(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Tollbit-Client"); got != version.ClientHeader() {
			t.Errorf("X-Tollbit-Client = %q, want %q", got, version.ClientHeader())
		}
		if got := r.Header.Get("User-Agent"); got != version.HTTPUserAgent() {
			t.Errorf("User-Agent = %q, want %q", got, version.HTTPUserAgent())
		}
		if strings.HasSuffix(r.URL.Path, "/skill") {
			_, _ = w.Write([]byte("skill"))
			return
		}
		_ = json.NewEncoder(w).Encode(AgentFunctionList{})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL + "/foundry"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetIndex(context.Background(), "example.com", token); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetSkill(context.Background(), "partner", "tool", token); err != nil {
		t.Fatal(err)
	}
}

func validAgentToken(t *testing.T) agent.Token {
	t.Helper()
	claims := agent.Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			NotBefore: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		},
		TBT: "agent-token",
	}
	header := map[string]any{"alg": "none"}
	return agent.Token{RawToken: encodeJSONSegment(t, header) + "." + encodeJSONSegment(t, claims) + "." + base64.RawURLEncoding.EncodeToString([]byte("signature"))}
}

func encodeJSONSegment(t *testing.T, value any) string {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
