package tollbit

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/client/httpx"
	"github.com/tollbit/cli/internal/tokens/agent"
)

type (
	Config struct {
		BaseURL string
		// HandleVersionUpgradeNotice receives the newest released CLI
		// version whenever a successful response says this CLI is outdated.
		HandleVersionUpgradeNotice func(latest string)
	}

	Client interface {
		Search(ctx context.Context, params SearchParams, token agent.Token) (PagedSearchResultResponse, error)
		BatchGetRates(ctx context.Context, urls []string, token agent.Token) ([]BatchRateResponseV2, error)
		CreateContentAccessToken(ctx context.Context, req CreateContentAccessTokenRequest, token agent.Token) (CreateContentAccessTokenResponse, error)
		GetContent(ctx context.Context, articleURL, contentToken, userAgent string, token agent.Token) (GetContentResponse, error)
		SubmitFeedback(ctx context.Context, req SubmitFeedbackRequest, token agent.Token) (SubmitFeedbackResponse, error)
	}

	apiClient struct {
		http *httpx.Client
	}

	SearchParams struct {
		Query               string
		Size                int
		NextToken           string
		Properties          string
		ProgrammaticOnly    bool
		ProgrammaticOnlySet bool
	}

	PagedSearchResultResponse struct {
		NextToken string                       `json:"nextToken"`
		Items     []SearchResult               `json:"items"`
		Functions *[]foundry.AgentFunctionItem `json:"functions,omitempty"`
	}

	SearchResult struct {
		Title         string       `json:"title"`
		URL           string       `json:"url"`
		PublishedDate string       `json:"publishedDate"`
		Publisher     Publisher    `json:"publisher"`
		Availability  Availability `json:"availability"`
	}

	Publisher struct {
		Domain string `json:"domain"`
		Name   string `json:"name"`
	}

	Availability struct {
		Discoverable   bool `json:"discoverable"`
		ReadyToLicense bool `json:"readyToLicense"`
	}

	BatchGetRateRequest struct {
		URLs []string `json:"urls"`
	}

	BatchRateResponseV2 struct {
		URL   string                       `json:"url"`
		Rates []BatchDeveloperRateResponse `json:"rates"`
	}

	BatchDeveloperRateResponse struct {
		Price   RatePriceResponse        `json:"price"`
		License BatchRateLicenseResponse `json:"license"`
		Error   string                   `json:"error"`
	}

	BatchRateLicenseResponse struct {
		Cuid        string                  `json:"cuid"`
		LicenseType string                  `json:"licenseType"`
		LicensePath string                  `json:"licensePath"`
		Permissions []RateLicensePermission `json:"permissions"`
		ValidUntil  string                  `json:"validUntil"`
	}

	RatePriceResponse struct {
		PriceMicros int64  `json:"priceMicros"`
		Currency    string `json:"currency"`
	}

	RateLicensePermission struct {
		Name string `json:"name"`
	}

	CreateContentAccessTokenRequest struct {
		URL            string `json:"url"`
		UserAgent      string `json:"userAgent,omitempty"`
		MaxPriceMicros int64  `json:"maxPriceMicros"`
		Currency       string `json:"currency"`
		LicenseType    string `json:"licenseType"`
		LicenseCuid    string `json:"licenseCuid"`
		Format         string `json:"format,omitempty"`
	}

	CreateContentAccessTokenResponse struct {
		Token string `json:"token"`
	}

	GetContentResponse struct {
		Content  PageContent     `json:"content"`
		Metadata ContentMetadata `json:"metadata"`
		Rate     *ContentRate    `json:"rate,omitempty"`
	}

	PageContent struct {
		Header string `json:"header"`
		Body   string `json:"body"`
		Footer string `json:"footer"`
	}

	ContentMetadata struct {
		Title       string `json:"title,omitempty"`
		Description string `json:"description,omitempty"`
		ImageURL    string `json:"imageUrl,omitempty"`
		Author      string `json:"author,omitempty"`
		Published   string `json:"published,omitempty"`
		Modified    string `json:"modified,omitempty"`
	}

	ContentRate struct {
		Price   RatePriceResponse        `json:"price"`
		License BatchRateLicenseResponse `json:"license"`
	}

	SubmitFeedbackRequest struct {
		Message  string            `json:"message"`
		Rating   *int              `json:"rating,omitempty"`
		Category string            `json:"category,omitempty"`
		Metadata map[string]string `json:"metadata,omitempty"`
	}

	SubmitFeedbackResponse struct {
		Accepted bool `json:"accepted"`
	}
)

func NewClient(cfg Config) (Client, error) {
	cfg.Normalize()
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, errors.New("gateway base URL is required")
	}
	httpClient, err := httpx.New(cfg.BaseURL, httpx.WithLatestVersion(cfg.HandleVersionUpgradeNotice))
	if err != nil {
		return nil, err
	}
	return &apiClient{http: httpClient}, nil
}

func (c *Config) Normalize() {
	c.BaseURL = strings.TrimSpace(c.BaseURL)
}

func (c *apiClient) Search(ctx context.Context, params SearchParams, token agent.Token) (PagedSearchResultResponse, error) {
	query := strings.TrimSpace(params.Query)
	if query == "" {
		return PagedSearchResultResponse{}, errors.New("search query is required")
	}
	if err := requireAgentToken(token); err != nil {
		return PagedSearchResultResponse{}, err
	}

	q := url.Values{"q": {query}}
	q.Set("includeFunctions", "true")
	if params.Size > 0 {
		q.Set("size", strconv.Itoa(params.Size))
	}
	if nextToken := strings.TrimSpace(params.NextToken); nextToken != "" {
		q.Set("next-token", nextToken)
	}
	if properties := strings.TrimSpace(params.Properties); properties != "" {
		q.Set("properties", properties)
	}
	if params.ProgrammaticOnlySet {
		q.Set("readyToLicense", strconv.FormatBool(params.ProgrammaticOnly))
	}

	u := c.http.Resolve("/agents/v1/search")
	u.RawQuery = q.Encode()
	var out PagedSearchResultResponse
	return out, c.http.DoJSON(ctx, http.MethodGet, u.String(), nil, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) BatchGetRates(ctx context.Context, urls []string, token agent.Token) ([]BatchRateResponseV2, error) {
	if len(urls) == 0 {
		return nil, errors.New("at least one URL is required")
	}
	if err := requireAgentToken(token); err != nil {
		return nil, err
	}

	u := c.http.Resolve("/agents/v1/rates/batch")
	var out []BatchRateResponseV2
	return out, c.http.DoJSON(ctx, http.MethodPost, u.String(), BatchGetRateRequest{URLs: urls}, &out,
		httpx.WithBearerToken(token.RawToken),
	)
}

func (c *apiClient) CreateContentAccessToken(ctx context.Context, req CreateContentAccessTokenRequest, token agent.Token) (CreateContentAccessTokenResponse, error) {
	if err := requireAgentToken(token); err != nil {
		return CreateContentAccessTokenResponse{}, err
	}
	if strings.TrimSpace(req.URL) == "" {
		return CreateContentAccessTokenResponse{}, errors.New("content URL is required")
	}

	u := c.http.Resolve("/agents/v1/tokens/content")
	var out CreateContentAccessTokenResponse
	return out, c.http.DoJSON(ctx, http.MethodPost, u.String(), req, &out,
		httpx.WithBearerToken(token.RawToken),
	)
}

func (c *apiClient) GetContent(ctx context.Context, articleURL, contentToken, userAgent string, token agent.Token) (GetContentResponse, error) {
	if err := requireAgentToken(token); err != nil {
		return GetContentResponse{}, err
	}
	contentToken = strings.TrimSpace(contentToken)
	if contentToken == "" {
		return GetContentResponse{}, errors.New("content token is required")
	}
	resourcePath, err := contentResourcePath(articleURL)
	if err != nil {
		return GetContentResponse{}, err
	}

	u := c.http.Resolve("/agents/v1/content/" + escapeContentResourcePath(resourcePath))
	if parsed, err := url.Parse(strings.TrimSpace(articleURL)); err == nil && parsed.RawQuery != "" {
		u.RawQuery = parsed.RawQuery
	}
	var out GetContentResponse
	return out, c.http.DoJSON(ctx, http.MethodGet, u.String(), nil, &out,
		httpx.WithBearerToken(token.RawToken),
		withTollbitToken(contentToken),
		withTollbitUserAgent(userAgent),
	)
}

func (c *apiClient) SubmitFeedback(ctx context.Context, req SubmitFeedbackRequest, token agent.Token) (SubmitFeedbackResponse, error) {
	if err := requireAgentToken(token); err != nil {
		return SubmitFeedbackResponse{}, err
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		return SubmitFeedbackResponse{}, errors.New("feedback message is required")
	}
	req.Message = message
	if cat := strings.TrimSpace(req.Category); cat != "" {
		req.Category = cat
	} else {
		req.Category = ""
	}
	if req.Rating != nil && (*req.Rating < 1 || *req.Rating > 5) {
		return SubmitFeedbackResponse{}, errors.New("rating must be between 1 and 5")
	}

	u := c.http.Resolve("/agents/v1/feedback")
	var out SubmitFeedbackResponse
	return out, c.http.DoJSON(ctx, http.MethodPost, u.String(), req, &out, httpx.WithBearerToken(token.RawToken))
}

func contentResourcePath(articleURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(articleURL))
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(parsed.Scheme) == "" || strings.TrimSpace(parsed.Host) == "" {
		return "", errors.New("article URL must include scheme and host")
	}
	path := parsed.Path
	if path == "" {
		path = "/"
	}
	if path != "/" && strings.HasSuffix(path, "/") {
		path = strings.TrimSuffix(path, "/")
	}
	return parsed.Host + path, nil
}

func escapeContentResourcePath(resource string) string {
	resource = strings.TrimSpace(resource)
	for strings.HasSuffix(resource, "/") {
		resource = strings.TrimSuffix(resource, "/")
	}
	segments := strings.Split(resource, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}

func requireAgentToken(token agent.Token) error {
	if strings.TrimSpace(token.RawToken) == "" {
		return errors.New("agent token is required")
	}
	return token.Validate()
}

func withTollbitUserAgent(userAgent string) httpx.RequestOption {
	return func(req *http.Request) {
		if ua := strings.TrimSpace(userAgent); ua != "" {
			req.Header.Set("Tollbit-User-Agent", ua)
		}
	}
}

func withTollbitToken(token string) httpx.RequestOption {
	return func(req *http.Request) {
		req.Header.Set("Tollbit-Token", token)
	}
}
