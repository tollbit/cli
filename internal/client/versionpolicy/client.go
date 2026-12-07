// Package versionpolicy reads the CLI version policy (minimum supported and
// latest released version) from Foundry. The route takes no auth so the CLI
// can check before it has, or needs, an agent token.
package versionpolicy

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/tollbit/cli/internal/client/httpx"
)

const (
	policyPath = "/cli/v1/version-policy"

	requestTimeout = 5 * time.Second
)

type (
	Config struct {
		// BaseURL is foundry.base_url, which already ends in /foundry.
		BaseURL string
	}

	Client interface {
		Get(ctx context.Context) (Policy, error)
	}

	// Policy is the server's view of supported CLI versions. Either field can
	// be empty, which means that bound is not enforced.
	Policy struct {
		Minimum string `json:"minimum"`
		Latest  string `json:"latest"`
	}

	apiClient struct {
		http *httpx.Client
	}
)

func NewClient(cfg Config) (Client, error) {
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		return nil, errors.New("foundry base URL is required")
	}
	httpClient, err := httpx.New(baseURL)
	if err != nil {
		return nil, err
	}
	return &apiClient{http: httpClient}, nil
}

func (c *apiClient) Get(ctx context.Context) (Policy, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var policy Policy
	if err := c.http.DoJSON(ctx, http.MethodGet, c.http.Resolve(policyPath).String(), nil, &policy); err != nil {
		return Policy{}, err
	}
	policy.Minimum = strings.TrimSpace(policy.Minimum)
	policy.Latest = strings.TrimSpace(policy.Latest)
	return policy, nil
}
