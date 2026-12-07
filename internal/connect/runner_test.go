package connect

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
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tollbit/cli/internal/agentauth"
	apppkg "github.com/tollbit/cli/internal/app"
	"github.com/tollbit/cli/internal/client/auth"
	"github.com/tollbit/cli/internal/client/foundry"
	foundrymock "github.com/tollbit/cli/internal/client/foundry/mock"
	"github.com/tollbit/cli/internal/configuration"
	"github.com/tollbit/cli/internal/credentials/agenttoken"
	"github.com/tollbit/cli/internal/errorsx/problemjson"
	"github.com/tollbit/cli/internal/tokens/agent"
)

func TestRunnerRunFunctionInvokesProvider(t *testing.T) {
	token := testAgentToken(t)
	credentials := newTestCredentialManager(t, token, nil)

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/convert", r.URL.Path)
		require.Equal(t, "https://example.com/article", r.URL.Query().Get("url"))
		require.Equal(t, "auth-token-123", r.Header.Get("x-tollbit-auth-token"))
		require.Equal(t, "auth-token-123", r.Header.Get("x-tollbit-agent-usage-token"))
		require.Equal(t, "auth-token-123", r.Header.Get("x-tollbit-agent-payment-token"))
		require.Equal(t, "example.com", r.Header.Get("x-tollbit-property"))
		require.Equal(t, "cli", r.Header.Get("X-Tollbit-Access-Method"))
		_, _ = w.Write([]byte("converted"))
	}))
	defer provider.Close()

	foundryClient := new(foundrymock.Client)
	foundryClient.On("GetOpenAPI", mock.Anything, "partner", "markdowner", token).
		Return(sampleSpec(t, provider.URL), nil).
		Once()
	foundryClient.On("MintTollbitAuthToken", mock.Anything, foundry.MintTollbitAuthTokenRequest{
		Property:     "example.com",
		FunctionSlug: "markdowner",
		OperationID:  "convertDocument",
		Version:      "1.0.0",
	}, token).
		Return(foundry.MintTollbitAuthTokenResponse{Token: "auth-token-123"}, nil).
		Once()

	runner := &Runner{
		App:        newTestApp(t, foundryClient, credentials, true),
		Identity:   testAgentIdentity(),
		Invocation: testInvocation{},
		Property:   "example.com",
		Cache:      NewSpecCache(),
		Catalog: foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
			Name:         "Markdowner",
			PartnerSlug:  "partner",
			FunctionSlug: "markdowner",
			BaseURL:      "https://stale.invalid",
		}}},
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	err := runner.runFunction(context.Background(), []string{
		"markdowner",
		"convert-document",
		"--url=https://example.com/article",
	}, &stdout, &stderr)

	require.NoError(t, err)
	require.Equal(t, "converted", stdout.String())
	require.Empty(t, stderr.String())
	foundryClient.AssertExpectations(t)
}

func TestRunnerRunFunctionRetriesMintWithOBO(t *testing.T) {
	tests := []struct {
		name             string
		mintError        error
		wantErr          string
		retryOnOBO       bool
		wantOBOCall      bool
		wantProviderCall bool
		wantCacheInvalid bool
	}{
		{
			name: "paid function returns OBO required error",
			mintError: problemjson.Problem{
				Title:  "Forbidden",
				Status: http.StatusForbidden,
				Detail: ptr("on-behalf-of org claim is required to mint payment token for paid function markdowner/convertDocument"),
				Code:   ptr(problemjson.ErrorCodeOboRequired),
			},
			retryOnOBO:       true,
			wantOBOCall:      true,
			wantProviderCall: true,
			wantCacheInvalid: false,
		},
		{
			name: "retry disabled returns OBO required error",
			mintError: problemjson.Problem{
				Title:  "Forbidden",
				Status: http.StatusForbidden,
				Detail: ptr("on-behalf-of org claim is required to mint payment token for paid function markdowner/convertDocument"),
				Code:   ptr(problemjson.ErrorCodeOboRequired),
			},
			retryOnOBO:       false,
			wantErr:          "on-behalf-of org claim is required",
			wantOBOCall:      false,
			wantProviderCall: false,
			wantCacheInvalid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			baseToken := testAgentToken(t)
			oboToken := testAgentToken(t, func(claims agent.Claims) agent.Claims {
				claims.OBO = &agent.OBOClaims{Ver: 1, Source: "consent", Org: "org-123"}
				return claims
			})
			authorizer := &fakeOBOAuthorizer{token: oboToken}
			credentials := newTestCredentialManager(t, baseToken, authorizer)
			providerCalled := false
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				providerCalled = true
				if !tt.wantProviderCall {
					t.Fatalf("provider should not be called")
				}
				require.Equal(t, "auth-token-obo", r.Header.Get("x-tollbit-auth-token"))
				require.Equal(t, "auth-token-obo", r.Header.Get("x-tollbit-agent-usage-token"))
				require.Equal(t, "auth-token-obo", r.Header.Get("x-tollbit-agent-payment-token"))
				_, _ = w.Write([]byte("converted"))
			}))
			defer provider.Close()

			foundryClient := new(foundrymock.Client)
			foundryClient.On("GetOpenAPI", mock.Anything, "partner", "markdowner", baseToken).
				Return(sampleSpec(t, provider.URL), nil).
				Once()
			foundryClient.On("MintTollbitAuthToken", mock.Anything, foundry.MintTollbitAuthTokenRequest{
				Property:     "example.com",
				FunctionSlug: "markdowner",
				OperationID:  "convertDocument",
				Version:      "1.0.0",
			}, baseToken).
				Return(foundry.MintTollbitAuthTokenResponse{}, tt.mintError).
				Once()
			if tt.wantOBOCall {
				foundryClient.On("MintTollbitAuthToken", mock.Anything, foundry.MintTollbitAuthTokenRequest{
					Property:     "example.com",
					FunctionSlug: "markdowner",
					OperationID:  "convertDocument",
					Version:      "1.0.0",
				}, oboToken).
					Return(foundry.MintTollbitAuthTokenResponse{Token: "auth-token-obo"}, nil).
					Once()
			}

			runner := &Runner{
				App:        newTestApp(t, foundryClient, credentials, tt.retryOnOBO),
				Identity:   testAgentIdentity(),
				Invocation: testInvocation{},
				Property:   "example.com",
				Cache:      NewSpecCache(),
				Catalog: foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
					Name:         "Markdowner",
					PartnerSlug:  "partner",
					FunctionSlug: "markdowner",
					BaseURL:      "https://stale.invalid",
				}}},
			}

			var stdout bytes.Buffer
			var stderr bytes.Buffer
			err := runner.runFunction(context.Background(), []string{
				"markdowner",
				"convert-document",
				"--url=https://example.com/article",
			}, &stdout, &stderr)

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				require.Empty(t, stdout.String())
			} else {
				require.NoError(t, err)
				require.Equal(t, "converted", stdout.String())
			}
			require.Empty(t, stderr.String())
			require.Equal(t, tt.wantProviderCall, providerCalled)
			require.Equal(t, boolToInt(tt.wantOBOCall), authorizer.callCount)
			_, cacheOK := runner.Cache.get("partner", "markdowner")
			require.Equal(t, !tt.wantCacheInvalid, cacheOK)
			foundryClient.AssertExpectations(t)
		})
	}
}

func TestRunnerRunFunctionCallsANewReleaseOnce(t *testing.T) {
	staleMint := problemjson.Problem{
		Title:                "Conflict",
		Status:               http.StatusConflict,
		AdditionalProperties: map[string]json.RawMessage{"liveVersion": json.RawMessage(`"2.0.0"`)},
	}
	tests := []struct {
		name       string
		change     *strings.Replacer
		newMint    error
		wantMint   bool
		wantStderr string
		wantErr    string
	}{
		{
			name:       "same price is called",
			change:     strings.NewReplacer(),
			wantMint:   true,
			wantStderr: "markdowner is now version 2.0.0 (was 1.0.0).\n",
		},
		{
			name:    "changed price stops",
			change:  strings.NewReplacer(`"priceMicros": 100`, `"priceMicros": 200`),
			wantErr: "costs $0.0002 USD per call (was $0.0001 USD per call)",
		},
		{
			name:    "removed command stops",
			change:  strings.NewReplacer("convertDocument", "translateDocument"),
			wantErr: `version 2.0.0, which has no command "convert-document"`,
		},
		{
			name:       "new required flag stops",
			change:     strings.NewReplacer(`"name": "url"`, `"name": "link"`),
			wantStderr: "markdowner is now version 2.0.0 (was 1.0.0).\n",
			wantErr:    "url",
		},
		{
			name:       "second conflict is returned",
			change:     strings.NewReplacer(),
			newMint:    staleMint,
			wantMint:   true,
			wantStderr: "markdowner is now version 2.0.0 (was 1.0.0).\n",
			wantErr:    "409 Conflict",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := testAgentToken(t)
			oldProvider := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Error("the old release's server was called")
			}))
			defer oldProvider.Close()
			newCalls := 0
			newProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				newCalls++
				_, _ = w.Write([]byte("converted"))
			}))
			defer newProvider.Close()

			request := foundry.MintTollbitAuthTokenRequest{
				Property:     "example.com",
				FunctionSlug: "markdowner",
				OperationID:  "convertDocument",
				Version:      "1.0.0",
			}
			newSpec := strings.Replace(tt.change.Replace(string(sampleSpec(t, newProvider.URL))), `"version": "1.0.0"`, `"version": "2.0.0"`, 1)
			client := new(foundrymock.Client)
			client.On("GetOpenAPI", mock.Anything, "partner", "markdowner", token).Return(sampleSpec(t, oldProvider.URL), nil).Once()
			client.On("GetOpenAPI", mock.Anything, "partner", "markdowner", token).Return([]byte(newSpec), nil).Once()
			client.On("MintTollbitAuthToken", mock.Anything, request, token).Return(foundry.MintTollbitAuthTokenResponse{}, staleMint).Once()
			if tt.wantMint {
				request.Version = "2.0.0"
				client.On("MintTollbitAuthToken", mock.Anything, request, token).Return(foundry.MintTollbitAuthTokenResponse{Token: "auth-token"}, tt.newMint).Once()
			}

			runner := &Runner{
				App:        newTestApp(t, client, newTestCredentialManager(t, token, nil), false),
				Identity:   testAgentIdentity(),
				Invocation: testInvocation{},
				Property:   "example.com",
				Cache:      NewSpecCache(),
				Catalog: foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
					PartnerSlug:  "partner",
					FunctionSlug: "markdowner",
					BaseURL:      oldProvider.URL,
				}}},
			}
			var stdout, stderr bytes.Buffer
			err := runner.runFunction(context.Background(), []string{"markdowner", "convert-document", "--url=https://example.com/article"}, &stdout, &stderr)

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				require.Zero(t, newCalls)
			} else {
				require.NoError(t, err)
				require.Equal(t, "converted", stdout.String())
				require.Equal(t, 1, newCalls)
			}
			require.Equal(t, tt.wantStderr, stderr.String())
			client.AssertExpectations(t)
		})
	}
}

func sampleSpec(t *testing.T, serverURL string) []byte {
	t.Helper()
	return bytes.ReplaceAll(readSpecFixture(t, "sample-spec.json"), []byte("{{SERVER_URL}}"), []byte(serverURL))
}

func newTestApp(t *testing.T, foundryClient foundry.Client, credentials *agenttoken.CredentialManager, retryOnOBORequired bool) *apppkg.App {
	t.Helper()
	application, err := apppkg.New(configuration.Config{
		Auth:        configuration.AuthConfig{RetryOnOBORequired: retryOnOBORequired},
		Credentials: configuration.CredentialsConfig{StorageDir: t.TempDir()},
	}, apppkg.OverrideDependencies(apppkg.Dependencies{
		Foundry:     foundryClient,
		Credentials: credentials,
	}))
	require.NoError(t, err)
	return application
}

func newTestCredentialManager(t *testing.T, token agent.Token, authorizer agentauth.OBOAuthorizer) *agenttoken.CredentialManager {
	t.Helper()
	if authorizer == nil {
		authorizer = &fakeOBOAuthorizer{}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/agent/v1/tokens/identity", r.URL.Path)
		_ = json.NewEncoder(w).Encode(map[string]string{"token": token.RawToken})
	}))
	t.Cleanup(srv.Close)
	authClient, err := auth.New(auth.ClientConfig{BaseURL: srv.URL})
	require.NoError(t, err)
	mgr, err := agenttoken.New(agenttoken.CredentialManagerConfig{
		Path:            t.TempDir(),
		DefaultIdentity: auth.AgentIdentity{Name: "anonymous"},
		AuthClient:      authClient,
		OBOAuthorizer:   authorizer,
	})
	require.NoError(t, err)
	return mgr
}

type testInvocation struct {
	ctx    context.Context
	stdout bytes.Buffer
	stderr bytes.Buffer
}

func (i testInvocation) Context() context.Context {
	if i.ctx != nil {
		return i.ctx
	}
	return context.Background()
}

func (i testInvocation) OutOrStdout() io.Writer {
	return &i.stdout
}

func (i testInvocation) ErrOrStderr() io.Writer {
	return &i.stderr
}

type fakeOBOAuthorizer struct {
	token     agent.Token
	baseToken agent.Token
	callCount int
}

func (a *fakeOBOAuthorizer) SupportsOBORetry() bool {
	return true
}

func (a *fakeOBOAuthorizer) AuthorizeOBO(inv agentauth.Invocation, identity auth.AgentIdentity, baseToken agent.Token) (auth.AgentTokenResponse, error) {
	a.callCount++
	a.baseToken = baseToken
	return auth.AgentTokenResponse{Token: a.token.RawToken}, nil
}

func (a *fakeOBOAuthorizer) CompleteDetached(inv agentauth.Invocation, pending agentauth.PendingConsent, input agentauth.CompleteDetachedInput) (auth.AgentTokenResponse, error) {
	return auth.AgentTokenResponse{}, nil
}

func testAgentIdentity() auth.AgentIdentity {
	return auth.AgentIdentity{Name: "agent-test", UserAgent: "agent-test/0.1"}
}

func testAgentToken(t *testing.T, mutators ...func(agent.Claims) agent.Claims) agent.Token {
	t.Helper()
	claims := agent.Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			NotBefore: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		},
		TBT: "agent-token",
	}
	for _, mutate := range mutators {
		claims = mutate(claims)
	}
	return agent.Token{RawToken: testJWT(t, claims)}
}

func testJWT(t *testing.T, claims agent.Claims) string {
	t.Helper()
	header := map[string]any{"alg": "none"}
	return encodeJSONSegment(t, header) + "." + encodeJSONSegment(t, claims) + "." + base64.RawURLEncoding.EncodeToString([]byte("signature"))
}

func encodeJSONSegment(t *testing.T, value any) string {
	t.Helper()
	b, err := json.Marshal(value)
	require.NoError(t, err)
	return base64.RawURLEncoding.EncodeToString(b)
}

func ptr[T any](value T) *T {
	return &value
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func TestBrowseWithoutIntentDiscoversAndPersistsFunctions(t *testing.T) {
	token := testAgentToken(t)
	client := new(foundrymock.Client)
	catalog := foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{FunctionSlug: "outside-preview", PartnerSlug: "partner"}}}
	client.On("ListFunctions", mock.Anything, foundry.ListFunctionsParams{Property: "example.com", Limit: 50}, token).Return(catalog, nil).Once()
	store, err := NewPropertyCatalogCache(t.TempDir())
	require.NoError(t, err)
	runner := &Runner{App: newTestApp(t, client, newTestCredentialManager(t, token, nil), false), Identity: testAgentIdentity(), Invocation: testInvocation{}, Property: "example.com", CatalogStore: store}
	var out, stderr bytes.Buffer
	require.NoError(t, runner.Dispatch(context.Background(), []string{"functions"}, &out, &stderr))
	require.Contains(t, out.String(), "outside-preview")
	cached, ok := store.Load("example.com")
	require.True(t, ok)
	require.Equal(t, catalog.Functions, cached.Catalog.Functions)
	require.True(t, cached.IndexedAt.IsZero())
	client.AssertExpectations(t)
}

func TestUncachedFunctionIsDiscoveredByExactNameBeforeFailing(t *testing.T) {
	for _, found := range []bool{true, false} {
		t.Run(fmt.Sprint(found), func(t *testing.T) {
			token := testAgentToken(t)
			client := new(foundrymock.Client)
			results := foundry.AgentFunctionList{}
			if found {
				results.Functions = []foundry.AgentFunctionItem{{FunctionSlug: "markdowner", PartnerSlug: "partner"}}
			}
			client.On("ListFunctions", mock.Anything, foundry.ListFunctionsParams{Property: "example.com", Intent: "markdowner", Limit: 10}, token).Return(results, nil).Once()
			if found {
				client.On("GetOpenAPI", mock.Anything, "partner", "markdowner", token).Return(readSpecFixture(t, "sample-spec.json"), nil).Once()
			}
			runner := &Runner{App: newTestApp(t, client, newTestCredentialManager(t, token, nil), false), Identity: testAgentIdentity(), Invocation: testInvocation{}, Property: "example.com", Cache: NewSpecCache(), Catalog: foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{FunctionSlug: "preview"}}}}
			var out, stderr bytes.Buffer
			err := runner.Dispatch(context.Background(), []string{"markdowner", "--help"}, &out, &stderr)
			if found {
				require.NoError(t, err)
				require.Contains(t, out.String(), "markdowner")
			} else {
				require.ErrorContains(t, err, "tollbit connect example.com functions")
			}
			client.AssertExpectations(t)
		})
	}
}

func TestEmptyIntentSearchExplainsBrowseRecovery(t *testing.T) {
	token := testAgentToken(t)
	client := new(foundrymock.Client)
	client.On("ListFunctions", mock.Anything, foundry.ListFunctionsParams{Property: "example.com", Intent: "unrelated", Limit: 10}, token).Return(foundry.AgentFunctionList{}, nil).Once()
	runner := &Runner{App: newTestApp(t, client, newTestCredentialManager(t, token, nil), false), Identity: testAgentIdentity(), Invocation: testInvocation{}, Property: "example.com"}
	var out bytes.Buffer
	require.NoError(t, runner.runListFns(context.Background(), []string{"unrelated"}, &out))
	require.Contains(t, out.String(), "No functions matched")
	require.Contains(t, out.String(), "tollbit connect example.com functions")
	client.AssertExpectations(t)
}

func TestLoadLaunchCatalogMergesIndexWithSeededCache(t *testing.T) {
	token := testAgentToken(t)
	client := new(foundrymock.Client)
	index := foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
		FunctionSlug: "indexed",
		PartnerSlug:  "partner",
	}}}
	client.On("GetIndex", mock.Anything, "example.com", token).Return(index, nil).Once()

	store, err := NewPropertyCatalogCache(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, store.Save(context.Background(), "example.com", foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
		FunctionSlug: "seeded",
		PartnerSlug:  "partner",
	}}}, time.Time{}))

	runner := &Runner{
		App:          newTestApp(t, client, newTestCredentialManager(t, token, nil), false),
		Identity:     testAgentIdentity(),
		Invocation:   testInvocation{},
		Property:     "example.com",
		CatalogStore: store,
	}
	list, err := runner.LoadLaunchCatalog(context.Background())
	require.NoError(t, err)
	require.Len(t, list.Functions, 2)
	require.Equal(t, "indexed", list.Functions[0].FunctionSlug)
	require.Equal(t, "seeded", list.Functions[1].FunctionSlug)

	cached, ok := store.Load("example.com")
	require.True(t, ok)
	require.True(t, cached.IndexFresh)
	client.AssertExpectations(t)
}

func TestLoadLaunchCatalogDropsStaleEntriesWhenIndexAndFileExpired(t *testing.T) {
	token := testAgentToken(t)
	client := new(foundrymock.Client)
	client.On("GetIndex", mock.Anything, "example.com", token).Return(foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
		FunctionSlug: "a",
		PartnerSlug:  "partner",
	}}}, nil).Once()

	store, err := NewPropertyCatalogCache(t.TempDir())
	require.NoError(t, err)
	path := store.path("example.com")
	raw, err := json.Marshal(catalogCacheFile{
		Property:  "example.com",
		UpdatedAt: time.Now().Add(-2 * catalogCacheTTL),
		IndexedAt: time.Now().Add(-2 * catalogCacheTTL),
		Catalog: foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{
			{FunctionSlug: "a", PartnerSlug: "partner"},
			{FunctionSlug: "b", PartnerSlug: "partner"},
		}},
	})
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, raw, 0o600))

	runner := &Runner{
		App:          newTestApp(t, client, newTestCredentialManager(t, token, nil), false),
		Identity:     testAgentIdentity(),
		Invocation:   testInvocation{},
		Property:     "example.com",
		CatalogStore: store,
	}
	list, err := runner.LoadLaunchCatalog(context.Background())
	require.NoError(t, err)
	require.Len(t, list.Functions, 1)
	require.Equal(t, "a", list.Functions[0].FunctionSlug)

	cached, ok := store.Load("example.com")
	require.True(t, ok)
	require.True(t, cached.IndexFresh)
	require.Len(t, cached.Catalog.Functions, 1)
	require.Equal(t, "a", cached.Catalog.Functions[0].FunctionSlug)
	client.AssertExpectations(t)
}

func TestLoadLaunchCatalogMergesIndexWithListFnsCache(t *testing.T) {
	token := testAgentToken(t)
	client := new(foundrymock.Client)
	discovered := foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
		FunctionSlug: "discovered",
		PartnerSlug:  "partner",
	}}}
	client.On("ListFunctions", mock.Anything, foundry.ListFunctionsParams{Property: "example.com", Limit: 50}, token).Return(discovered, nil).Once()
	client.On("GetIndex", mock.Anything, "example.com", token).Return(foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
		FunctionSlug: "indexed",
		PartnerSlug:  "partner",
	}}}, nil).Once()

	store, err := NewPropertyCatalogCache(t.TempDir())
	require.NoError(t, err)
	runner := &Runner{
		App:          newTestApp(t, client, newTestCredentialManager(t, token, nil), false),
		Identity:     testAgentIdentity(),
		Invocation:   testInvocation{},
		Property:     "example.com",
		CatalogStore: store,
	}
	var out, stderr bytes.Buffer
	require.NoError(t, runner.Dispatch(context.Background(), []string{"functions"}, &out, &stderr))
	runner.Catalog = foundry.AgentFunctionList{}

	list, err := runner.LoadLaunchCatalog(context.Background())
	require.NoError(t, err)
	require.Len(t, list.Functions, 2)
	require.Equal(t, "indexed", list.Functions[0].FunctionSlug)
	require.Equal(t, "discovered", list.Functions[1].FunctionSlug)
	client.AssertExpectations(t)
}

func TestLoadLaunchCatalogSkipsGetIndexWhenIndexFresh(t *testing.T) {
	token := testAgentToken(t)
	client := new(foundrymock.Client)
	store, err := NewPropertyCatalogCache(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, store.Save(context.Background(), "example.com", foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
		FunctionSlug: "cached",
		PartnerSlug:  "partner",
	}}}, time.Now()))

	runner := &Runner{
		App:          newTestApp(t, client, newTestCredentialManager(t, token, nil), false),
		Identity:     testAgentIdentity(),
		Invocation:   testInvocation{},
		Property:     "example.com",
		CatalogStore: store,
	}
	list, err := runner.LoadLaunchCatalog(context.Background())
	require.NoError(t, err)
	require.Len(t, list.Functions, 1)
	require.Equal(t, "cached", list.Functions[0].FunctionSlug)
	client.AssertNotCalled(t, "GetIndex", mock.Anything, mock.Anything, mock.Anything)
}

func TestNoopSeedDoesNotKeepDelistedFunctionsAlive(t *testing.T) {
	dir := t.TempDir()
	store, err := NewPropertyCatalogCache(dir)
	require.NoError(t, err)

	items := []foundry.AgentFunctionItem{{
		FunctionSlug: "a",
		PartnerSlug:  "partner",
		Property:     "example.com",
		BaseURL:      "https://a.example",
	}, {
		FunctionSlug: "b",
		PartnerSlug:  "partner",
		Property:     "example.com",
		BaseURL:      "https://b.example",
	}}
	writeCatalogCacheFile(t, store, catalogCacheFile{
		Property:  "example.com",
		UpdatedAt: time.Now().Add(-2 * catalogCacheTTL),
		IndexedAt: time.Now().Add(-2 * catalogCacheTTL),
		Catalog:   foundry.AgentFunctionList{Functions: items},
	})

	// Stuck state from prior noop seeds: IndexedAt stale, UpdatedAt kept fresh.
	stuck := readCatalogCacheFile(t, store, "example.com")
	stuck.UpdatedAt = time.Now().Add(-time.Minute)
	writeCatalogCacheFile(t, store, stuck)

	before := readCatalogCacheFile(t, store, "example.com")
	require.NoError(t, SeedCatalogFromSearch(context.Background(), dir, items))
	afterSeed := readCatalogCacheFile(t, store, "example.com")
	require.Equal(t, before.UpdatedAt, afterSeed.UpdatedAt)

	// Both timestamps expire after 30m with only no-op seeds.
	afterSeed.UpdatedAt = time.Now().Add(-2 * catalogCacheTTL)
	afterSeed.IndexedAt = time.Now().Add(-2 * catalogCacheTTL)
	writeCatalogCacheFile(t, store, afterSeed)

	token := testAgentToken(t)
	client := new(foundrymock.Client)
	client.On("GetIndex", mock.Anything, "example.com", token).Return(foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
		FunctionSlug: "a",
		PartnerSlug:  "partner",
	}}}, nil).Once()

	runner := &Runner{
		App:          newTestApp(t, client, newTestCredentialManager(t, token, nil), false),
		Identity:     testAgentIdentity(),
		Invocation:   testInvocation{},
		Property:     "example.com",
		CatalogStore: store,
	}
	list, err := runner.LoadLaunchCatalog(context.Background())
	require.NoError(t, err)
	require.Len(t, list.Functions, 1)
	require.Equal(t, "a", list.Functions[0].FunctionSlug)
	client.AssertExpectations(t)
}

func TestLoadLaunchCatalogResolvesSeededFunctionWithoutListFunctions(t *testing.T) {
	token := testAgentToken(t)
	client := new(foundrymock.Client)
	client.On("GetIndex", mock.Anything, "example.com", token).Return(foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
		FunctionSlug: "indexed",
		PartnerSlug:  "partner",
	}}}, nil).Once()
	client.On("GetOpenAPI", mock.Anything, "partner", "seeded", token).Return(readSpecFixture(t, "sample-spec.json"), nil).Once()

	store, err := NewPropertyCatalogCache(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, store.Save(context.Background(), "example.com", foundry.AgentFunctionList{Functions: []foundry.AgentFunctionItem{{
		Name:         "Seeded",
		FunctionSlug: "seeded",
		PartnerSlug:  "partner",
	}}}, time.Time{}))

	runner := &Runner{
		App:          newTestApp(t, client, newTestCredentialManager(t, token, nil), false),
		Identity:     testAgentIdentity(),
		Invocation:   testInvocation{},
		Property:     "example.com",
		Cache:        NewSpecCache(),
		CatalogStore: store,
	}
	var out, stderr bytes.Buffer
	require.NoError(t, runner.Dispatch(context.Background(), []string{"seeded", "--help"}, &out, &stderr))
	require.Contains(t, out.String(), "seeded")
	client.AssertNotCalled(t, "ListFunctions", mock.Anything, mock.Anything, mock.Anything)
	client.AssertExpectations(t)
}
