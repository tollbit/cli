package tollbit

import (
	"context"
	"encoding/json"
	"errors"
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
	cfg := Config{BaseURL: " https://gateway.example.com "}
	cfg.Normalize()
	if cfg.BaseURL != "https://gateway.example.com" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
}

func TestNewClientRequiresBaseURL(t *testing.T) {
	_, err := NewClient(Config{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestSearch(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/agents/v1/search" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("q") != "climate policy" {
			t.Fatalf("unexpected q: %q", r.URL.Query().Get("q"))
		}
		if r.URL.Query().Get("size") != "5" {
			t.Fatalf("unexpected size: %q", r.URL.Query().Get("size"))
		}
		if r.URL.Query().Get("next-token") != "page-2" {
			t.Fatalf("unexpected next-token: %q", r.URL.Query().Get("next-token"))
		}
		if r.URL.Query().Get("properties") != "example.com,other.com" {
			t.Fatalf("unexpected properties: %q", r.URL.Query().Get("properties"))
		}
		if r.URL.Query().Get("readyToLicense") != "true" {
			t.Fatalf("unexpected readyToLicense: %q", r.URL.Query().Get("readyToLicense"))
		}
		if r.URL.Query().Get("includeFunctions") != "true" {
			t.Fatalf("unexpected includeFunctions: %q", r.URL.Query().Get("includeFunctions"))
		}
		if r.Header.Get("Authorization") != "Bearer "+token.RawToken {
			t.Fatalf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("User-Agent") != version.HTTPUserAgent() {
			t.Fatalf("unexpected user agent: %q", r.Header.Get("User-Agent"))
		}
		_ = json.NewEncoder(w).Encode(PagedSearchResultResponse{
			NextToken: "page-3",
			Items: []SearchResult{{
				Title:         "Article",
				URL:           "https://example.com/article",
				PublishedDate: "2024-01-01",
				Publisher:     Publisher{Domain: "example.com", Name: "Example"},
				Availability:  Availability{Discoverable: true, ReadyToLicense: false},
			}},
		})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Search(context.Background(), SearchParams{
		Query:               "climate policy",
		Size:                5,
		NextToken:           "page-2",
		Properties:          "example.com,other.com",
		ProgrammaticOnly:    true,
		ProgrammaticOnlySet: true,
	}, token)
	if err != nil {
		t.Fatal(err)
	}
	if resp.NextToken != "page-3" || len(resp.Items) != 1 {
		t.Fatalf("unexpected response: %#v", resp)
	}
	if resp.Items[0].Title != "Article" {
		t.Fatalf("unexpected item title: %q", resp.Items[0].Title)
	}
}

func TestSearchDecodesFunctionsWithProperty(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"nextToken": "",
			"items": [],
			"functions": [{
				"name": "Convert HTML",
				"description": "Converts HTML to plain text",
				"version": "1.0.0",
				"partnerSlug": "acme",
				"functionSlug": "convert",
				"property": "example.com",
				"baseUrl": "https://api.example.com",
				"openapiSpecPath": "/openapi.yaml",
				"skillPath": "/skill"
			}]
		}`))
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Search(context.Background(), SearchParams{Query: "convert"}, token)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Functions == nil || len(*resp.Functions) != 1 {
		t.Fatalf("unexpected functions: %#v", resp.Functions)
	}
	fn := (*resp.Functions)[0]
	if fn.Name != "Convert HTML" || fn.FunctionSlug != "convert" || fn.Property != "example.com" {
		t.Fatalf("unexpected function item: %#v", fn)
	}
	if fn.BaseURL != "https://api.example.com" || fn.PartnerSlug != "acme" {
		t.Fatalf("unexpected function fields: %#v", fn)
	}
}

func TestSearchRequiresQuery(t *testing.T) {
	c, err := NewClient(Config{BaseURL: "https://gateway.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Search(context.Background(), SearchParams{}, validAgentToken(t))
	if err == nil || !strings.Contains(err.Error(), "search query is required") {
		t.Fatalf("expected query required error, got %v", err)
	}
}

func TestBatchGetRates(t *testing.T) {
	token := validAgentToken(t)
	urls := []string{"https://example.com/a", "https://example.com/b"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/agents/v1/rates/batch" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+token.RawToken {
			t.Fatalf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("User-Agent") != version.HTTPUserAgent() {
			t.Fatalf("unexpected user agent: %q", r.Header.Get("User-Agent"))
		}
		var req BatchGetRateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if len(req.URLs) != 2 || req.URLs[0] != urls[0] || req.URLs[1] != urls[1] {
			t.Fatalf("unexpected request body: %#v", req)
		}
		_ = json.NewEncoder(w).Encode([]BatchRateResponseV2{{
			URL: urls[0],
			Rates: []BatchDeveloperRateResponse{{
				Price:   RatePriceResponse{PriceMicros: 50000, Currency: "USD"},
				License: BatchRateLicenseResponse{LicenseType: "standard"},
			}},
		}})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.BatchGetRates(context.Background(), urls, token)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp) != 1 || resp[0].URL != urls[0] {
		t.Fatalf("unexpected response: %#v", resp)
	}
	if len(resp[0].Rates) != 1 || resp[0].Rates[0].License.LicenseType != "standard" {
		t.Fatalf("unexpected rates: %#v", resp[0].Rates)
	}
}

func TestBatchGetRatesRequiresURLs(t *testing.T) {
	c, err := NewClient(Config{BaseURL: "https://gateway.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.BatchGetRates(context.Background(), nil, validAgentToken(t))
	if err == nil || !strings.Contains(err.Error(), "at least one URL is required") {
		t.Fatalf("expected URL required error, got %v", err)
	}
}

func TestSearchReturnsProblemJSONError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(problemjson.Problem{
			Type:   "about:blank",
			Title:  "Bad Request",
			Status: http.StatusBadRequest,
			Detail: strPtr("invalid query"),
		})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Search(context.Background(), SearchParams{Query: "test"}, validAgentToken(t))
	if err == nil {
		t.Fatal("expected error")
	}
	var problem problemjson.Problem
	if !errors.As(err, &problem) {
		t.Fatalf("expected problemjson error, got %T: %v", err, err)
	}
	if problem.Status != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", problem.Status)
	}
}

func validAgentToken(t *testing.T) agent.Token {
	t.Helper()
	now := time.Now()
	claims := jwt.MapClaims{
		"tbt": "agent-token",
		"exp": now.Add(time.Hour).Unix(),
		"nbf": now.Add(-time.Minute).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatal(err)
	}
	return agent.Token{RawToken: signed}
}

func strPtr(s string) *string {
	return &s
}

func TestCreateContentAccessToken(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/agents/v1/tokens/content" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+token.RawToken {
			t.Fatalf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("User-Agent") != version.HTTPUserAgent() {
			t.Fatalf("unexpected user agent: %q", r.Header.Get("User-Agent"))
		}
		var req CreateContentAccessTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.URL != "https://example.com/article" || req.UserAgent != "MyAgent-User" {
			t.Fatalf("unexpected request body: %#v", req)
		}
		_ = json.NewEncoder(w).Encode(CreateContentAccessTokenResponse{Token: "content-jwt"})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.CreateContentAccessToken(context.Background(), CreateContentAccessTokenRequest{
		URL:            "https://example.com/article",
		UserAgent:      "MyAgent-User",
		MaxPriceMicros: 50000,
		Currency:       "USD",
		LicenseType:    "ON_DEMAND_LICENSE",
		LicenseCuid:    "lic_1",
		Format:         "markdown",
	}, token)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Token != "content-jwt" {
		t.Fatalf("unexpected token: %q", resp.Token)
	}
}

func TestCreateContentAccessTokenOmitsUserAgent(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if _, ok := req["userAgent"]; ok {
			t.Fatalf("expected userAgent to be omitted, got %#v", req["userAgent"])
		}
		_ = json.NewEncoder(w).Encode(CreateContentAccessTokenResponse{Token: "content-jwt"})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.CreateContentAccessToken(context.Background(), CreateContentAccessTokenRequest{
		URL:            "https://example.com/article",
		MaxPriceMicros: 50000,
		Currency:       "USD",
		LicenseType:    "ON_DEMAND_LICENSE",
		LicenseCuid:    "lic_1",
		Format:         "markdown",
	}, token)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetContent(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/agents/v1/content/example.com/article" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+token.RawToken {
			t.Fatalf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Tollbit-Token") != "content-jwt" {
			t.Fatalf("unexpected tollbit token: %q", r.Header.Get("Tollbit-Token"))
		}
		// The agent's own user agent travels in Tollbit-User-Agent; the
		// CLI's identity headers are the same as on every other request.
		if r.Header.Get("Tollbit-User-Agent") != "MyAgent-User" {
			t.Fatalf("unexpected tollbit user agent: %q", r.Header.Get("Tollbit-User-Agent"))
		}
		if got := r.Header.Get("User-Agent"); got != version.HTTPUserAgent() {
			t.Errorf("User-Agent = %q, want %q", got, version.HTTPUserAgent())
		}
		if got := r.Header.Get("X-Tollbit-Client"); got != version.ClientHeader() {
			t.Errorf("X-Tollbit-Client = %q, want %q", got, version.ClientHeader())
		}
		_ = json.NewEncoder(w).Encode(GetContentResponse{
			Content: PageContent{Body: "article body"},
		})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.GetContent(context.Background(), "https://example.com/article", "content-jwt", "MyAgent-User", token)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content.Body != "article body" {
		t.Fatalf("unexpected body: %q", resp.Content.Body)
	}
}

func TestGetContentStripsTrailingSlash(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/agents/v1/content/example.com/article" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(GetContentResponse{Content: PageContent{Body: "ok"}})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetContent(context.Background(), "https://example.com/article/", "content-jwt", "MyAgent-User", token)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetContentOmitsTollbitUserAgent(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Tollbit-User-Agent") != "" {
			t.Fatalf("expected empty tollbit user agent, got %q", r.Header.Get("Tollbit-User-Agent"))
		}
		_ = json.NewEncoder(w).Encode(GetContentResponse{Content: PageContent{Body: "ok"}})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetContent(context.Background(), "https://example.com/article", "content-jwt", "", token)
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetContentRequiresAgentToken(t *testing.T) {
	c, err := NewClient(Config{BaseURL: "https://gateway.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetContent(context.Background(), "https://example.com/article", "content-jwt", "", agent.Token{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestSubmitFeedback(t *testing.T) {
	token := validAgentToken(t)
	rating := 4
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/agents/v1/feedback" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+token.RawToken {
			t.Fatalf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("User-Agent") != version.HTTPUserAgent() {
			t.Fatalf("unexpected user agent: %q", r.Header.Get("User-Agent"))
		}
		var body SubmitFeedbackRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Message != "search felt off" {
			t.Fatalf("unexpected message: %q", body.Message)
		}
		if body.Rating == nil || *body.Rating != 4 {
			t.Fatalf("unexpected rating: %#v", body.Rating)
		}
		if body.Category != "search" {
			t.Fatalf("unexpected category: %q", body.Category)
		}
		if body.Metadata["source"] != "cli" {
			t.Fatalf("unexpected metadata: %#v", body.Metadata)
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(SubmitFeedbackResponse{Accepted: true})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.SubmitFeedback(context.Background(), SubmitFeedbackRequest{
		Message:  "  search felt off  ",
		Rating:   &rating,
		Category: "search",
		Metadata: map[string]string{"source": "cli"},
	}, token)
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Accepted {
		t.Fatal("expected accepted")
	}
}

func TestSubmitFeedbackRequiresMessage(t *testing.T) {
	c, err := NewClient(Config{BaseURL: "https://gateway.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.SubmitFeedback(context.Background(), SubmitFeedbackRequest{}, validAgentToken(t))
	if err == nil || !strings.Contains(err.Error(), "feedback message is required") {
		t.Fatalf("expected message required error, got %v", err)
	}
}

func TestSubmitFeedbackRejectsInvalidRating(t *testing.T) {
	c, err := NewClient(Config{BaseURL: "https://gateway.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	rating := 9
	_, err = c.SubmitFeedback(context.Background(), SubmitFeedbackRequest{
		Message: "hi",
		Rating:  &rating,
	}, validAgentToken(t))
	if err == nil || !strings.Contains(err.Error(), "rating must be between 1 and 5") {
		t.Fatalf("expected rating error, got %v", err)
	}
}

func TestClientVersionHeaderSent(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Tollbit-Client")
		if got != version.ClientHeader() {
			t.Errorf("X-Tollbit-Client = %q, want %q", got, version.ClientHeader())
		}
		if !strings.HasPrefix(got, "search-cli/") {
			t.Errorf("X-Tollbit-Client %q missing search-cli/ product prefix", got)
		}
		_ = json.NewEncoder(w).Encode(PagedSearchResultResponse{})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Search(context.Background(), SearchParams{Query: "q"}, token); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateRequiredBlocksWithProblemJSON(t *testing.T) {
	token := validAgentToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUpgradeRequired)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":           "about:blank",
			"title":          "Upgrade Required",
			"status":         http.StatusUpgradeRequired,
			"detail":         "TollBit CLI version 0.0.1 is below the minimum supported version 0.1.0. Update the CLI to continue.",
			"code":           "cli_update_required",
			"minimumVersion": "0.1.0",
			"latestVersion":  "0.2.0",
		})
	}))
	defer srv.Close()

	c, err := NewClient(Config{BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Search(context.Background(), SearchParams{Query: "q"}, token)
	if err == nil {
		t.Fatal("expected error")
	}

	var problem problemjson.Problem
	if !errors.As(err, &problem) {
		t.Fatalf("expected problemjson.Problem, got %T: %v", err, err)
	}
	if problem.Status != http.StatusUpgradeRequired {
		t.Fatalf("problem status = %d, want %d", problem.Status, http.StatusUpgradeRequired)
	}
	if !problem.IsCLIUpdateRequired() {
		t.Fatalf("problem code = %v, want cli_update_required", problem.Code)
	}
	if problem.IsOBORequired() {
		t.Fatal("426 must not be classified as obo_required (would trigger token retry)")
	}
	if minimum, ok := problem.StringProperty("minimumVersion"); !ok || minimum != "0.1.0" {
		t.Fatalf("minimumVersion = %q (ok=%v), want 0.1.0", minimum, ok)
	}
	if latest, ok := problem.StringProperty("latestVersion"); !ok || latest != "0.2.0" {
		t.Fatalf("latestVersion = %q (ok=%v), want 0.2.0", latest, ok)
	}
}
