package foundry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tollbit/cli/internal/client/httpx"
	"github.com/tollbit/cli/internal/tokens/agent"
)

const pendingVersionPath = "/versions/pending"

type (
	Config struct {
		BaseURL string
		// HandleVersionUpgradeNotice receives the newest released CLI
		// version whenever a successful response says this CLI is outdated.
		HandleVersionUpgradeNotice func(latest string)
	}

	// Client is the agent-functions (Foundry) API, served from
	// foundry.base_url. Requests go through httpx, so they carry the shared
	// CLI headers, request logging and update handling.
	Client interface {
		GetIndex(ctx context.Context, property string, token agent.Token) (AgentFunctionList, error)
		ListFunctions(ctx context.Context, params ListFunctionsParams, token agent.Token) (AgentFunctionList, error)
		GetPlainList(ctx context.Context, params PlainListParams) (AgentFunctionPlainList, error)
		ListManagedFunctions(ctx context.Context, token agent.Token) (AgentFnList, error)
		CreateManagedFunction(ctx context.Context, req CreateManagedFunctionRequest, token agent.Token) (AgentFn, error)
		GetManagedFunction(ctx context.Context, slug string, token agent.Token) (AgentFn, error)
		CreateVersion(ctx context.Context, slug string, req CreateVersionRequest, token agent.Token) (AgentFn, error)
		UpdatePendingVersion(ctx context.Context, slug string, req UpdatePendingVersionRequest, token agent.Token) (AgentFn, error)
		SubmitPendingVersion(ctx context.Context, slug string, req VersionRequest, token agent.Token) (AgentFn, error)
		WithdrawPendingVersion(ctx context.Context, slug string, req VersionRequest, token agent.Token) (AgentFn, error)
		ReleasePendingVersion(ctx context.Context, slug string, req VersionRequest, token agent.Token) (AgentFn, error)
		GetPendingVersionOpenAPI(ctx context.Context, slug string, token agent.Token) ([]byte, error)
		MintPendingTollbitAuthToken(ctx context.Context, slug string, req MintPendingTollbitAuthTokenRequest, token agent.Token) (MintTollbitAuthTokenResponse, error)
		StakeManagedFunction(ctx context.Context, slug string, req StakeManagedFunctionRequest, token agent.Token) (AgentFnStake, error)
		UpdateManagedFunctionStake(ctx context.Context, slug, property string, req UpdateManagedFunctionStakeRequest, token agent.Token) (AgentFnStake, error)
		ListManagedFunctionStakes(ctx context.Context, slug string, token agent.Token) (AgentFnStakeList, error)
		UnstakeManagedFunction(ctx context.Context, slug, property string, token agent.Token) (AgentFnStake, error)
		PauseAllFunctionStakes(ctx context.Context, slug string, token agent.Token) (AgentFnStakeList, error)
		ArchiveManagedFunction(ctx context.Context, slug string, token agent.Token) (AgentFn, error)
		UnarchiveManagedFunction(ctx context.Context, slug string, token agent.Token) (AgentFn, error)
		GetOpenAPI(ctx context.Context, partnerSlug, functionSlug string, token agent.Token) ([]byte, error)
		GetSkill(ctx context.Context, partnerSlug, functionSlug string, token agent.Token) ([]byte, error)
		MintTollbitAuthToken(ctx context.Context, req MintTollbitAuthTokenRequest, token agent.Token) (MintTollbitAuthTokenResponse, error)
	}

	apiClient struct {
		http *httpx.Client
	}

	AgentFunctionItem struct {
		Name            string `json:"name"`
		Description     string `json:"description"`
		Version         string `json:"version"`
		PartnerSlug     string `json:"partnerSlug"`
		FunctionSlug    string `json:"functionSlug"`
		Property        string `json:"property"`
		BaseURL         string `json:"baseUrl"`
		OpenapiSpecPath string `json:"openapiSpecPath"`
		SkillPath       string `json:"skillPath"`
	}

	AgentFunctionList struct {
		Hash      string              `json:"hash"`
		Functions []AgentFunctionItem `json:"functions"`
	}

	AgentFunctionCatalogItem struct {
		Name         string `json:"name"`
		Description  string `json:"description"`
		PartnerSlug  string `json:"partnerSlug"`
		FunctionSlug string `json:"functionSlug"`
	}

	AgentFunctionPlainList struct {
		Page      int32                      `json:"page"`
		PageSize  int32                      `json:"pageSize"`
		Total     int32                      `json:"total"`
		Functions []AgentFunctionCatalogItem `json:"functions"`
	}

	AgentFn struct {
		ID             string          `json:"id"`
		Slug           string          `json:"slug"`
		Name           string          `json:"name"`
		SuspendedAt    *time.Time      `json:"suspendedAt"`
		ArchivedAt     *time.Time      `json:"archivedAt"`
		Availability   string          `json:"availability"`
		StatusSummary  string          `json:"statusSummary"`
		LiveVersion    *AgentFnVersion `json:"liveVersion"`
		PendingVersion *AgentFnVersion `json:"pendingVersion"`
		CreatedAt      time.Time       `json:"createdAt"`
	}

	AgentFnList struct {
		Functions []AgentFn `json:"functions"`
	}

	AgentFnVersion struct {
		Version          string                     `json:"version"`
		Lifecycle        string                     `json:"lifecycle"`
		OpenAPISpecURL   string                     `json:"openapiSpecUrl"`
		ValidationErrors []AgentFnSpecProblem       `json:"validationErrors"`
		RecentHistory    []AgentFnVersionTransition `json:"recentHistory"`
		CreatedAt        time.Time                  `json:"createdAt"`
		UpdatedAt        time.Time                  `json:"updatedAt"`
	}

	AgentFnVersionTransition struct {
		FromLifecycle string         `json:"fromLifecycle"`
		ToLifecycle   string         `json:"toLifecycle"`
		OccurredAt    time.Time      `json:"occurredAt"`
		Reason        string         `json:"reason"`
		Details       map[string]any `json:"details,omitempty"`
	}

	AgentFnSpecProblem struct {
		Path    string `json:"path"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}

	AgentFnStake struct {
		ID            string     `json:"id"`
		FunctionSlug  string     `json:"functionSlug"`
		Property      string     `json:"property"`
		Paused        bool       `json:"paused"`
		State         string     `json:"state"`
		DeactivatedAt *time.Time `json:"deactivatedAt,omitempty"`
		CreatedAt     time.Time  `json:"createdAt"`
		UpdatedAt     time.Time  `json:"updatedAt"`
	}

	AgentFnStakeList struct {
		Stakes []AgentFnStake `json:"stakes"`
	}

	CreateManagedFunctionRequest struct {
		Slug           string `json:"slug"`
		OpenAPISpecURL string `json:"openapiSpecUrl"`
	}

	CreateVersionRequest struct {
		OpenAPISpecURL string `json:"openapiSpecUrl"`
		// ReplacesVersion is required when a version is pending, and must be
		// empty when none is.
		ReplacesVersion string `json:"replacesVersion,omitempty"`
	}

	UpdatePendingVersionRequest struct {
		OpenAPISpecURL string `json:"openapiSpecUrl"`
	}

	VersionRequest struct {
		Version string `json:"version"`
	}

	StakeManagedFunctionRequest struct {
		Property string `json:"property"`
	}

	UpdateManagedFunctionStakeRequest struct {
		Paused bool `json:"paused"`
	}

	MintTollbitAuthTokenRequest struct {
		Property     string `json:"property"`
		FunctionSlug string `json:"functionSlug"`
		OperationID  string `json:"operationId"`
		Version      string `json:"version,omitempty"`
	}

	MintPendingTollbitAuthTokenRequest struct {
		Version     string `json:"version"`
		OperationID string `json:"operationId"`
	}

	MintTollbitAuthTokenResponse struct {
		Token      string `json:"token"`
		Settlement string `json:"settlement"`
	}

	ListFunctionsParams struct {
		Property string
		Intent   string
		Limit    int
	}

	PlainListParams struct {
		Property string
		Page     int
	}
)

// NewClient builds a Foundry client for cfg.BaseURL (foundry.base_url).
// Paths such as /agent-fns/v1/index are appended to it.
func NewClient(cfg Config) (Client, error) {
	cfg.Normalize()
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, errors.New("foundry base URL is required")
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

func (c *apiClient) GetIndex(ctx context.Context, property string, token agent.Token) (AgentFunctionList, error) {
	property, err := ParsePropertyHost(property)
	if err != nil {
		return AgentFunctionList{}, err
	}
	if err := requireAgentToken(token); err != nil {
		return AgentFunctionList{}, err
	}
	u := c.http.Resolve("/agent-fns/v1/index")
	u.RawQuery = url.Values{"property": {property}}.Encode()
	var out AgentFunctionList
	return out, c.http.DoJSON(ctx, http.MethodGet, u.String(), nil, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) ListFunctions(ctx context.Context, params ListFunctionsParams, token agent.Token) (AgentFunctionList, error) {
	property, err := ParsePropertyHost(params.Property)
	if err != nil {
		return AgentFunctionList{}, err
	}
	if err := requireAgentToken(token); err != nil {
		return AgentFunctionList{}, err
	}
	q := url.Values{"property": {property}}
	if intent := strings.TrimSpace(params.Intent); intent != "" {
		q.Set("intent", intent)
	}
	if params.Limit > 0 {
		q.Set("limit", strconv.Itoa(params.Limit))
	}
	u := c.http.Resolve("/agent-fns/v1/functions")
	u.RawQuery = q.Encode()
	var out AgentFunctionList
	return out, c.http.DoJSON(ctx, http.MethodGet, u.String(), nil, &out, httpx.WithBearerToken(token.RawToken))
}

// GetPlainList is the unauthenticated catalog listing. Nothing calls it yet.
func (c *apiClient) GetPlainList(ctx context.Context, params PlainListParams) (AgentFunctionPlainList, error) {
	property, err := ParsePropertyHost(params.Property)
	if err != nil {
		return AgentFunctionPlainList{}, err
	}
	page := params.Page
	if page < 1 {
		page = 1
	}
	u := c.http.Resolve("/agent-fns/v1/plain-list")
	u.RawQuery = url.Values{"property": {property}, "page": {fmt.Sprintf("%d", page)}}.Encode()
	var out AgentFunctionPlainList
	return out, c.http.DoJSON(ctx, http.MethodGet, u.String(), nil, &out)
}

func (c *apiClient) ListManagedFunctions(ctx context.Context, token agent.Token) (AgentFnList, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFnList{}, err
	}
	u := c.http.Resolve("/agent-fns/v1/manage/functions")
	var out AgentFnList
	return out, c.http.DoJSON(ctx, http.MethodGet, u.String(), nil, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) CreateManagedFunction(ctx context.Context, req CreateManagedFunctionRequest, token agent.Token) (AgentFn, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFn{}, err
	}
	req.Slug = strings.TrimSpace(req.Slug)
	req.OpenAPISpecURL = strings.TrimSpace(req.OpenAPISpecURL)
	if req.Slug == "" {
		return AgentFn{}, errors.New("function slug is required")
	}
	if req.OpenAPISpecURL == "" {
		return AgentFn{}, errors.New("openapi spec url is required")
	}
	u := c.http.Resolve("/agent-fns/v1/manage/functions")
	var out AgentFn
	return out, c.http.DoJSON(ctx, http.MethodPost, u.String(), req, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) GetManagedFunction(ctx context.Context, slug string, token agent.Token) (AgentFn, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFn{}, err
	}
	u, err := c.managedFunctionURL(slug, "")
	if err != nil {
		return AgentFn{}, err
	}
	var out AgentFn
	return out, c.http.DoJSON(ctx, http.MethodGet, u, nil, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) CreateVersion(ctx context.Context, slug string, req CreateVersionRequest, token agent.Token) (AgentFn, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFn{}, err
	}
	req.OpenAPISpecURL = strings.TrimSpace(req.OpenAPISpecURL)
	req.ReplacesVersion = strings.TrimSpace(req.ReplacesVersion)
	if req.OpenAPISpecURL == "" {
		return AgentFn{}, errors.New("openapi spec url is required")
	}
	u, err := c.managedFunctionURL(slug, "/versions")
	if err != nil {
		return AgentFn{}, err
	}
	var out AgentFn
	return out, c.http.DoJSON(ctx, http.MethodPost, u, req, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) UpdatePendingVersion(ctx context.Context, slug string, req UpdatePendingVersionRequest, token agent.Token) (AgentFn, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFn{}, err
	}
	req.OpenAPISpecURL = strings.TrimSpace(req.OpenAPISpecURL)
	if req.OpenAPISpecURL == "" {
		return AgentFn{}, errors.New("openapi spec url is required")
	}
	u, err := c.managedFunctionURL(slug, pendingVersionPath)
	if err != nil {
		return AgentFn{}, err
	}
	var out AgentFn
	return out, c.http.DoJSON(ctx, http.MethodPut, u, req, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) SubmitPendingVersion(ctx context.Context, slug string, req VersionRequest, token agent.Token) (AgentFn, error) {
	return c.actOnPendingVersion(ctx, slug, "submit", req, token)
}

func (c *apiClient) WithdrawPendingVersion(ctx context.Context, slug string, req VersionRequest, token agent.Token) (AgentFn, error) {
	return c.actOnPendingVersion(ctx, slug, "withdraw", req, token)
}

func (c *apiClient) ReleasePendingVersion(ctx context.Context, slug string, req VersionRequest, token agent.Token) (AgentFn, error) {
	return c.actOnPendingVersion(ctx, slug, "release", req, token)
}

func (c *apiClient) GetPendingVersionOpenAPI(ctx context.Context, slug string, token agent.Token) ([]byte, error) {
	if err := requireAgentToken(token); err != nil {
		return nil, err
	}
	u, err := c.managedFunctionURL(slug, pendingVersionPath+"/openapi")
	if err != nil {
		return nil, err
	}
	return c.http.DoRaw(ctx, http.MethodGet, u, nil, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) MintPendingTollbitAuthToken(ctx context.Context, slug string, req MintPendingTollbitAuthTokenRequest, token agent.Token) (MintTollbitAuthTokenResponse, error) {
	if err := requireAgentToken(token); err != nil {
		return MintTollbitAuthTokenResponse{}, err
	}
	req.Version = strings.TrimSpace(req.Version)
	req.OperationID = strings.TrimSpace(req.OperationID)
	if req.Version == "" {
		return MintTollbitAuthTokenResponse{}, errors.New("version is required")
	}
	if req.OperationID == "" {
		return MintTollbitAuthTokenResponse{}, errors.New("operationId is required")
	}
	u, err := c.managedFunctionURL(slug, pendingVersionPath+"/tollbit-auth-tokens")
	if err != nil {
		return MintTollbitAuthTokenResponse{}, err
	}
	var out MintTollbitAuthTokenResponse
	return out, c.http.DoJSON(ctx, http.MethodPost, u, req, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) StakeManagedFunction(ctx context.Context, slug string, req StakeManagedFunctionRequest, token agent.Token) (AgentFnStake, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFnStake{}, err
	}
	property, err := ParsePropertyHost(req.Property)
	if err != nil {
		return AgentFnStake{}, err
	}
	req.Property = property
	u, err := c.managedFunctionURL(slug, "/stakes")
	if err != nil {
		return AgentFnStake{}, err
	}
	var out AgentFnStake
	return out, c.http.DoJSON(ctx, http.MethodPost, u, req, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) UpdateManagedFunctionStake(ctx context.Context, slug, property string, req UpdateManagedFunctionStakeRequest, token agent.Token) (AgentFnStake, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFnStake{}, err
	}
	property, err := ParsePropertyHost(property)
	if err != nil {
		return AgentFnStake{}, err
	}
	u, err := c.managedFunctionURL(slug, "/stakes/"+url.PathEscape(property))
	if err != nil {
		return AgentFnStake{}, err
	}
	var out AgentFnStake
	return out, c.http.DoJSON(ctx, http.MethodPut, u, req, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) ListManagedFunctionStakes(ctx context.Context, slug string, token agent.Token) (AgentFnStakeList, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFnStakeList{}, err
	}
	u, err := c.managedFunctionURL(slug, "/stakes")
	if err != nil {
		return AgentFnStakeList{}, err
	}
	var out AgentFnStakeList
	return out, c.http.DoJSON(ctx, http.MethodGet, u, nil, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) UnstakeManagedFunction(ctx context.Context, slug, property string, token agent.Token) (AgentFnStake, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFnStake{}, err
	}
	property, err := ParsePropertyHost(property)
	if err != nil {
		return AgentFnStake{}, err
	}
	u, err := c.managedFunctionURL(slug, "/stakes/"+url.PathEscape(property))
	if err != nil {
		return AgentFnStake{}, err
	}
	var out AgentFnStake
	return out, c.http.DoJSON(ctx, http.MethodDelete, u, nil, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) PauseAllFunctionStakes(ctx context.Context, slug string, token agent.Token) (AgentFnStakeList, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFnStakeList{}, err
	}
	u, err := c.managedFunctionURL(slug, "/stakes/pause")
	if err != nil {
		return AgentFnStakeList{}, err
	}
	var out AgentFnStakeList
	return out, c.http.DoJSON(ctx, http.MethodPost, u, nil, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) ArchiveManagedFunction(ctx context.Context, slug string, token agent.Token) (AgentFn, error) {
	return c.actOnFunction(ctx, slug, "archive", token)
}

func (c *apiClient) UnarchiveManagedFunction(ctx context.Context, slug string, token agent.Token) (AgentFn, error) {
	return c.actOnFunction(ctx, slug, "unarchive", token)
}

func (c *apiClient) GetOpenAPI(ctx context.Context, partnerSlug, functionSlug string, token agent.Token) ([]byte, error) {
	if err := requireAgentToken(token); err != nil {
		return nil, err
	}
	u := c.http.Resolve(fmt.Sprintf("/agent-fns/v1/partners/%s/functions/%s/openapi", url.PathEscape(partnerSlug), url.PathEscape(functionSlug)))
	return c.http.DoRaw(ctx, http.MethodGet, u.String(), nil, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) GetSkill(ctx context.Context, partnerSlug, functionSlug string, token agent.Token) ([]byte, error) {
	if err := requireAgentToken(token); err != nil {
		return nil, err
	}
	u := c.http.Resolve(fmt.Sprintf("/agent-fns/v1/partners/%s/functions/%s/skill", url.PathEscape(partnerSlug), url.PathEscape(functionSlug)))
	return c.http.DoRaw(ctx, http.MethodGet, u.String(), nil, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) MintTollbitAuthToken(ctx context.Context, req MintTollbitAuthTokenRequest, token agent.Token) (MintTollbitAuthTokenResponse, error) {
	if err := requireAgentToken(token); err != nil {
		return MintTollbitAuthTokenResponse{}, err
	}
	if strings.TrimSpace(req.OperationID) == "" {
		return MintTollbitAuthTokenResponse{}, errors.New("operationId is required")
	}
	property, err := ParsePropertyHost(req.Property)
	if err != nil {
		return MintTollbitAuthTokenResponse{}, err
	}
	req.Property = property
	req.OperationID = strings.TrimSpace(req.OperationID)
	u := c.http.Resolve("/agent-fns/v1/tollbit-auth-tokens")
	var out MintTollbitAuthTokenResponse
	return out, c.http.DoJSON(ctx, http.MethodPost, u.String(), req, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) actOnPendingVersion(ctx context.Context, slug, action string, req VersionRequest, token agent.Token) (AgentFn, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFn{}, err
	}
	req.Version = strings.TrimSpace(req.Version)
	if req.Version == "" {
		return AgentFn{}, errors.New("version is required")
	}
	u, err := c.managedFunctionURL(slug, pendingVersionPath+"/"+action)
	if err != nil {
		return AgentFn{}, err
	}
	var out AgentFn
	return out, c.http.DoJSON(ctx, http.MethodPost, u, req, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) actOnFunction(ctx context.Context, slug, action string, token agent.Token) (AgentFn, error) {
	if err := requireAgentToken(token); err != nil {
		return AgentFn{}, err
	}
	u, err := c.managedFunctionURL(slug, "/"+action)
	if err != nil {
		return AgentFn{}, err
	}
	var out AgentFn
	return out, c.http.DoJSON(ctx, http.MethodPost, u, nil, &out, httpx.WithBearerToken(token.RawToken))
}

func (c *apiClient) managedFunctionURL(slug, suffix string) (string, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return "", errors.New("function slug is required")
	}
	u := c.http.Resolve(fmt.Sprintf("/agent-fns/v1/manage/functions/%s%s", url.PathEscape(slug), suffix))
	return u.String(), nil
}

func requireAgentToken(token agent.Token) error {
	if strings.TrimSpace(token.RawToken) == "" {
		return errors.New("agent token is required")
	}
	return token.Validate()
}
