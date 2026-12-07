package httpx

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/tollbit/cli/internal/errorsx/problemjson"
	"github.com/tollbit/cli/internal/version"
)

func TestResolveAppendsToBasePath(t *testing.T) {
	c, err := New("https://api.example.com/foundry/")
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Resolve("/agent-fns/v1/index").String(); got != "https://api.example.com/foundry/agent-fns/v1/index" {
		t.Fatalf("Resolve = %q", got)
	}
}

func TestDoJSONSendsSharedHeadersAndDecodes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}
		if got := r.Header.Get("X-Tollbit-Client"); got != version.ClientHeader() {
			t.Errorf("X-Tollbit-Client = %q, want %q", got, version.ClientHeader())
		}
		if got := r.Header.Get("User-Agent"); got != version.HTTPUserAgent() {
			t.Errorf("User-Agent = %q, want %q", got, version.HTTPUserAgent())
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer agent-token" {
			t.Errorf("Authorization = %q", got)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.DoJSON(context.Background(), http.MethodPost, c.Resolve("/x").String(), map[string]string{"a": "b"}, &out, WithBearerToken("agent-token")); err != nil {
		t.Fatal(err)
	}
	if !out.OK {
		t.Fatal("expected decoded response")
	}
}

func TestDoRawReturnsBodyWithoutContentTypeForEmptyRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); got != "application/json, text/plain, */*" {
			t.Errorf("Accept = %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "" {
			t.Errorf("expected no Content-Type without a body, got %q", got)
		}
		if got := r.Header.Get("X-Tollbit-Client"); got != version.ClientHeader() {
			t.Errorf("X-Tollbit-Client = %q", got)
		}
		_, _ = w.Write([]byte("# skill"))
	}))
	defer srv.Close()

	c, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.DoRaw(context.Background(), http.MethodGet, c.Resolve("/skill").String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "# skill" {
		t.Fatalf("body = %q", got)
	}
}

func TestNonSuccessStatusReturnsProblem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"title":"Forbidden","status":403,"detail":"OBO required","code":"obo_required"}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range []func() error{
		func() error { return c.DoJSON(context.Background(), http.MethodGet, srv.URL, nil, nil) },
		func() error { _, err := c.DoRaw(context.Background(), http.MethodGet, srv.URL, nil); return err },
	} {
		var problem problemjson.Problem
		if err := call(); !errors.As(err, &problem) || !problem.IsOBORequired() {
			t.Fatalf("expected obo_required problem, got %T %[1]v", err)
		}
	}
}

func TestLatestVersionHeaderReportedOnSuccess(t *testing.T) {
	tests := []struct {
		name   string
		status int
		header string
		want   []string
	}{
		{name: "outdated success", status: http.StatusOK, header: "0.5.0", want: []string{"0.5.0"}},
		{name: "current success", status: http.StatusOK},
		{name: "error response", status: http.StatusUpgradeRequired, header: "0.5.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.header != "" {
					w.Header().Set("X-Tollbit-Cli-Latest-Version", tt.header)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(`{}`))
			}))
			defer srv.Close()

			var handled []string
			c, err := New(srv.URL, WithLatestVersion(func(latest string) { handled = append(handled, latest) }))
			if err != nil {
				t.Fatal(err)
			}
			_ = c.DoJSON(context.Background(), http.MethodGet, srv.URL, nil, nil)

			if len(handled) != len(tt.want) || (len(tt.want) == 1 && handled[0] != tt.want[0]) {
				t.Fatalf("handled %q, want %q", handled, tt.want)
			}
		})
	}
}

func TestRequestLogRedactsSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	var logs bytes.Buffer
	ctx := zerolog.New(&logs).Level(zerolog.DebugLevel).WithContext(context.Background())
	c, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	contentToken := func(req *http.Request) { req.Header.Set("Tollbit-Token", "content-token-secret-value") }
	if err := c.DoJSON(ctx, http.MethodGet, srv.URL, nil, nil, WithBearerToken("agent-token-secret-value"), contentToken); err != nil {
		t.Fatal(err)
	}

	out := logs.String()
	for _, secret := range []string{"agent-token-secret-value", "content-token-secret-value"} {
		if strings.Contains(out, secret) {
			t.Fatalf("log contains unredacted secret %q: %s", secret, out)
		}
	}
	for _, want := range []string{`"authorization":"Bearer...alue"`, `"tollbit_token":"conten...alue"`, "tollbit request", "tollbit response"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected log to contain %q, got %s", want, out)
		}
	}
}
