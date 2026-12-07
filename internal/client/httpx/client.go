// Package httpx is the request machinery shared by the TollBit API clients
// (gateway and Foundry): request logging with
// secret redaction and problem+json error parsing.
package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/tollbit/cli/internal/client"
	"github.com/tollbit/cli/internal/errorsx"
)

const (
	acceptJSON = "application/json"
	acceptRaw  = "application/json, text/plain, */*"

	requestTimeout = 30 * time.Second

	// latestVersionHeader is set by the gateway on successful responses when
	// this CLI version is outdated but still supported.
	latestVersionHeader = "X-Tollbit-Cli-Latest-Version"
)

type (
	// Client sends requests to one TollBit API base URL.
	Client struct {
		baseURL *url.URL
		http    *http.Client
		// handleLatestVersion receives the latest-version header of
		// successful responses; nil ignores it.
		handleLatestVersion func(latest string)
	}

	// Option configures a Client.
	Option func(*Client)

	// RequestOption adjusts an outgoing request, typically by setting a header.
	RequestOption func(*http.Request)
)

// New returns a Client for baseURL. Callers validate that baseURL is set, so
// each API can report its own configuration error.
func New(baseURL string, opts ...Option) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	c := &Client{
		baseURL: parsed,
		http:    client.New(requestTimeout, nil),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c, nil
}

// WithLatestVersion passes the newest released CLI version to handle whenever
// a successful response says this CLI is outdated. A nil handle ignores it.
func WithLatestVersion(handle func(latest string)) Option {
	return func(c *Client) {
		c.handleLatestVersion = handle
	}
}

// Resolve appends p to the base URL's path.
func (c *Client) Resolve(p string) *url.URL {
	u := *c.baseURL
	u.Path = strings.TrimRight(c.baseURL.Path, "/") + p
	return &u
}

// DoJSON sends a JSON request and decodes a JSON response into out (skipped
// when out is nil).
func (c *Client) DoJSON(ctx context.Context, method, rawURL string, body any, out any, opts ...RequestOption) error {
	respBody, err := c.do(ctx, method, rawURL, acceptJSON, body, opts...)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(respBody, out)
}

// DoRaw sends a request like DoJSON but returns the raw response body, for
// endpoints that serve documents (OpenAPI specs, skills) rather than JSON
// objects to decode.
func (c *Client) DoRaw(ctx context.Context, method, rawURL string, body any, opts ...RequestOption) ([]byte, error) {
	return c.do(ctx, method, rawURL, acceptRaw, body, opts...)
}

// WithBearerToken sets the Authorization header.
func WithBearerToken(token string) RequestOption {
	return func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

// do sends one request with the shared CLI headers, logs it, turns non-2xx
// responses into errors and reports the latest-version header.
func (c *Client) do(ctx context.Context, method, rawURL, accept string, body any, opts ...RequestOption) ([]byte, error) {
	bodyBytes, err := encodeBody(body)
	if err != nil {
		return nil, err
	}
	var reader io.Reader
	if bodyBytes != nil {
		reader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	if bodyBytes != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, opt := range opts {
		opt(req)
	}
	logRequest(ctx, req, bodyBytes)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	logResponse(ctx, resp)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Error responses carry their own version guidance (426
		// cli_update_required), so only successful ones report the header.
		return nil, errorsx.ParseResponseError(ctx, resp.Status, resp.StatusCode, resp.Header, respBody)
	}
	if latest := strings.TrimSpace(resp.Header.Get(latestVersionHeader)); latest != "" && c.handleLatestVersion != nil {
		c.handleLatestVersion(latest)
	}
	return respBody, nil
}

func encodeBody(body any) ([]byte, error) {
	if body == nil {
		return nil, nil
	}
	buf := new(bytes.Buffer)
	if err := json.NewEncoder(buf).Encode(body); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func logRequest(ctx context.Context, req *http.Request, body []byte) {
	e := zerolog.Ctx(ctx).Debug().
		Str("method", req.Method).
		Str("url", req.URL.String()).
		Str("accept", req.Header.Get("Accept")).
		Str("content_type", req.Header.Get("Content-Type"))
	if token := req.Header.Get("Authorization"); token != "" {
		e = e.Str("authorization", redactSecret(token))
	}
	if token := req.Header.Get("Tollbit-Token"); token != "" {
		e = e.Str("tollbit_token", redactSecret(token))
	}
	if ua := req.Header.Get("Tollbit-User-Agent"); ua != "" {
		e = e.Str("tollbit_user_agent", ua)
	}
	if len(body) > 0 {
		e = e.Str("request_body", strings.TrimSpace(string(body)))
	}
	e.Msg("tollbit request")
}

func logResponse(ctx context.Context, resp *http.Response) {
	zerolog.Ctx(ctx).Debug().
		Int("status_code", resp.StatusCode).
		Str("status", resp.Status).
		Msg("tollbit response")
}

func redactSecret(value string) string {
	if len(value) <= 10 {
		return value
	}
	return value[:6] + "..." + value[len(value)-4:]
}
