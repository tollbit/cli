package manage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/tollbit/cli/internal/agentauth"
	"github.com/tollbit/cli/internal/app"
	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/credentials/agenttoken"
	"github.com/tollbit/cli/internal/tokens/agent"
)

type (
	Service struct {
		app *app.App
	}

	// AuthOptions overrides the saved agent profile for one call. Only the
	// user agent can be overridden; switch profiles with `tollbit auth set`.
	AuthOptions struct {
		UserAgent *string
	}

	GetRequest struct {
		FunctionSlug string
		Auth         AuthOptions
		Invocation   agentauth.Invocation
	}

	ListRequest struct {
		Auth       AuthOptions
		Invocation agentauth.Invocation
	}

	ScaffoldInfoRequest struct {
		FunctionSlug    string
		OpenAPISpecPath string
		OperationID     string
		Auth            AuthOptions
		Invocation      agentauth.Invocation
	}

	ScaffoldInfoResult struct {
		FunctionSlug              string
		OrgID                     string
		Version                   string
		TollbitAuthTokenRedeemURL string
		Operations                []OperationRID
	}

	OperationRID struct {
		OperationID string
		RID         string
	}

	StakeRequest struct {
		FunctionSlug string
		Property     string
		Auth         AuthOptions
		Invocation   agentauth.Invocation
	}

	UpdateStakeRequest struct {
		FunctionSlug string
		Property     string
		Paused       bool
		Auth         AuthOptions
		Invocation   agentauth.Invocation
	}

	ListStakesRequest struct {
		FunctionSlug string
		Auth         AuthOptions
		Invocation   agentauth.Invocation
	}

	FunctionStakes struct {
		FunctionAvailability string
		Stakes               []foundry.AgentFnStake
	}

	UnstakeRequest struct {
		FunctionSlug string
		Property     string
		Auth         AuthOptions
		Invocation   agentauth.Invocation
	}

	PauseAllStakesRequest struct {
		FunctionSlug string
		Auth         AuthOptions
		Invocation   agentauth.Invocation
	}

	ArchiveRequest struct {
		FunctionSlug string
		Auth         AuthOptions
		Invocation   agentauth.Invocation
	}

	UnarchiveRequest struct {
		FunctionSlug string
		Auth         AuthOptions
		Invocation   agentauth.Invocation
	}
)

func NewService(app *app.App) (*Service, error) {
	if app == nil {
		return nil, errors.New("app is required")
	}
	return &Service{app: app}, nil
}

func (s *Service) Get(ctx context.Context, req GetRequest) (foundry.AgentFn, error) {
	slug := strings.TrimSpace(req.FunctionSlug)
	if slug == "" {
		return foundry.AgentFn{}, errors.New("function slug is required")
	}
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFn{}, err
	}
	fn, err := foundryClient.GetManagedFunction(ctx, slug, token)
	if err != nil {
		return foundry.AgentFn{}, fmt.Errorf("fetch function: %w", err)
	}
	return fn, nil
}

func (s *Service) List(ctx context.Context, req ListRequest) (foundry.AgentFnList, error) {
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFnList{}, err
	}
	fns, err := foundryClient.ListManagedFunctions(ctx, token)
	if err != nil {
		return foundry.AgentFnList{}, fmt.Errorf("list functions: %w", err)
	}
	return fns, nil
}

func (s *Service) ScaffoldInfo(ctx context.Context, req ScaffoldInfoRequest) (ScaffoldInfoResult, error) {
	slug := strings.TrimSpace(req.FunctionSlug)
	if slug == "" {
		return ScaffoldInfoResult{}, errors.New("function slug is required")
	}
	specPath := strings.TrimSpace(req.OpenAPISpecPath)
	if specPath == "" {
		return ScaffoldInfoResult{}, errors.New("OpenAPI spec path is required")
	}

	token, err := s.oboAgentToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return ScaffoldInfoResult{}, err
	}
	claims, err := token.Claims()
	if err != nil {
		return ScaffoldInfoResult{}, fmt.Errorf("parse agent token claims: %w", err)
	}
	if claims.OBO == nil || strings.TrimSpace(claims.OBO.Org) == "" {
		return ScaffoldInfoResult{}, errors.New("linked organization context missing from agent token")
	}
	orgID := strings.TrimSpace(claims.OBO.Org)
	redeemURL, err := s.TollbitAuthTokenRedeemURL()
	if err != nil {
		return ScaffoldInfoResult{}, err
	}

	spec, err := os.ReadFile(specPath)
	if err != nil {
		return ScaffoldInfoResult{}, fmt.Errorf("read OpenAPI spec: %w", err)
	}
	version, operationIDs, err := capabilityOperations(spec)
	if err != nil {
		return ScaffoldInfoResult{}, err
	}

	filter := strings.TrimSpace(req.OperationID)
	operations := make([]OperationRID, 0, len(operationIDs))
	for _, operationID := range operationIDs {
		if filter != "" && operationID != filter {
			continue
		}
		operations = append(operations, OperationRID{
			OperationID: operationID,
			RID:         orgID + "/" + slug + "/" + version + "/" + operationID,
		})
	}
	if filter != "" && len(operations) == 0 {
		return ScaffoldInfoResult{}, fmt.Errorf("operationId %q not found among x-tollbit.price operations", filter)
	}

	return ScaffoldInfoResult{
		FunctionSlug:              slug,
		OrgID:                     orgID,
		Version:                   version,
		TollbitAuthTokenRedeemURL: redeemURL,
		Operations:                operations,
	}, nil
}

func (s *Service) TollbitAuthTokenRedeemURL() (string, error) {
	baseURL := strings.TrimSpace(s.app.Config().Foundry.BaseURL)
	if baseURL == "" {
		return "", errors.New("Foundry base URL is required")
	}
	return strings.TrimRight(baseURL, "/") + "/agent-fns/v1/tollbit-auth-tokens/redeem", nil
}

func (s *Service) Stake(ctx context.Context, req StakeRequest) (foundry.AgentFnStake, error) {
	slug := strings.TrimSpace(req.FunctionSlug)
	property := strings.TrimSpace(req.Property)
	if slug == "" {
		return foundry.AgentFnStake{}, errors.New("function slug is required")
	}
	if property == "" {
		return foundry.AgentFnStake{}, errors.New("property is required")
	}
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFnStake{}, err
	}
	stake, err := foundryClient.StakeManagedFunction(ctx, slug, foundry.StakeManagedFunctionRequest{
		Property: property,
	}, token)
	if err != nil {
		return foundry.AgentFnStake{}, fmt.Errorf("stake function: %w", err)
	}
	return stake, nil
}

func (s *Service) UpdateStake(ctx context.Context, req UpdateStakeRequest) (foundry.AgentFnStake, error) {
	slug := strings.TrimSpace(req.FunctionSlug)
	property := strings.TrimSpace(req.Property)
	if slug == "" {
		return foundry.AgentFnStake{}, errors.New("function slug is required")
	}
	if property == "" {
		return foundry.AgentFnStake{}, errors.New("property is required")
	}
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFnStake{}, err
	}
	stake, err := foundryClient.UpdateManagedFunctionStake(ctx, slug, property, foundry.UpdateManagedFunctionStakeRequest{
		Paused: req.Paused,
	}, token)
	if err != nil {
		return foundry.AgentFnStake{}, fmt.Errorf("update function stake: %w", err)
	}
	return stake, nil
}

func (s *Service) ListStakes(ctx context.Context, req ListStakesRequest) (FunctionStakes, error) {
	slug := strings.TrimSpace(req.FunctionSlug)
	if slug == "" {
		return FunctionStakes{}, errors.New("function slug is required")
	}
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return FunctionStakes{}, err
	}
	fn, err := foundryClient.GetManagedFunction(ctx, slug, token)
	if err != nil {
		return FunctionStakes{}, fmt.Errorf("fetch function: %w", err)
	}
	stakes, err := foundryClient.ListManagedFunctionStakes(ctx, slug, token)
	if err != nil {
		return FunctionStakes{}, fmt.Errorf("list function stakes: %w", err)
	}
	return FunctionStakes{FunctionAvailability: fn.Availability, Stakes: stakes.Stakes}, nil
}

func (s *Service) Unstake(ctx context.Context, req UnstakeRequest) (foundry.AgentFnStake, error) {
	slug := strings.TrimSpace(req.FunctionSlug)
	property := strings.TrimSpace(req.Property)
	if slug == "" {
		return foundry.AgentFnStake{}, errors.New("function slug is required")
	}
	if property == "" {
		return foundry.AgentFnStake{}, errors.New("property is required")
	}
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFnStake{}, err
	}
	stake, err := foundryClient.UnstakeManagedFunction(ctx, slug, property, token)
	if err != nil {
		return foundry.AgentFnStake{}, fmt.Errorf("unstake function: %w", err)
	}
	return stake, nil
}

func (s *Service) PauseAllStakes(ctx context.Context, req PauseAllStakesRequest) (foundry.AgentFnStakeList, error) {
	slug := strings.TrimSpace(req.FunctionSlug)
	if slug == "" {
		return foundry.AgentFnStakeList{}, errors.New("function slug is required")
	}
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFnStakeList{}, err
	}
	stakes, err := foundryClient.PauseAllFunctionStakes(ctx, slug, token)
	if err != nil {
		return foundry.AgentFnStakeList{}, fmt.Errorf("pause function stakes: %w", err)
	}
	return stakes, nil
}

func (s *Service) Archive(ctx context.Context, req ArchiveRequest) (foundry.AgentFn, error) {
	slug := strings.TrimSpace(req.FunctionSlug)
	if slug == "" {
		return foundry.AgentFn{}, errors.New("function slug is required")
	}
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFn{}, err
	}
	fn, err := foundryClient.ArchiveManagedFunction(ctx, slug, token)
	if err != nil {
		return foundry.AgentFn{}, fmt.Errorf("archive function: %w", err)
	}
	return fn, nil
}

func (s *Service) Unarchive(ctx context.Context, req UnarchiveRequest) (foundry.AgentFn, error) {
	slug := strings.TrimSpace(req.FunctionSlug)
	if slug == "" {
		return foundry.AgentFn{}, errors.New("function slug is required")
	}
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFn{}, err
	}
	fn, err := foundryClient.UnarchiveManagedFunction(ctx, slug, token)
	if err != nil {
		return foundry.AgentFn{}, fmt.Errorf("unarchive function: %w", err)
	}
	return fn, nil
}

func (s *Service) clientAndToken(ctx context.Context, inv agentauth.Invocation, authOptions AuthOptions) (foundry.Client, agent.Token, error) {
	if inv == nil {
		return nil, agent.Token{}, errors.New("invocation is required")
	}
	foundryClient, err := s.app.Foundry()
	if err != nil {
		return nil, agent.Token{}, fmt.Errorf("build foundry client: %w", err)
	}
	token, err := s.oboAgentToken(ctx, inv, authOptions)
	if err != nil {
		return nil, agent.Token{}, err
	}
	return foundryClient, token, nil
}

func (s *Service) oboAgentToken(ctx context.Context, inv agentauth.Invocation, authOptions AuthOptions) (agent.Token, error) {
	if inv == nil {
		return agent.Token{}, errors.New("invocation is required")
	}
	credentials, err := s.app.Credentials()
	if err != nil {
		return agent.Token{}, fmt.Errorf("build credentials: %w", err)
	}
	identity, err := credentials.ResolveIdentity(ctx, agenttoken.ResolveIdentityOptions{
		UserAgent: authOptions.UserAgent,
	})
	if err != nil {
		return agent.Token{}, fmt.Errorf("resolve agent profile: %w", err)
	}
	token, err := credentials.GetAgentToken(inv, identity, agenttoken.WithOBO())
	if err != nil {
		return agent.Token{}, fmt.Errorf("fetch agent token: %w", err)
	}
	return token, nil
}

func capabilityOperations(spec []byte) (string, []string, error) {
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromData(spec)
	if err != nil {
		return "", nil, fmt.Errorf("load OpenAPI spec: %w", err)
	}
	if doc.Info == nil || strings.TrimSpace(doc.Info.Version) == "" {
		return "", nil, errors.New("OpenAPI spec missing info.version")
	}
	if doc.Paths == nil {
		return "", nil, errors.New("OpenAPI spec has no operations with x-tollbit.price")
	}

	seen := map[string]struct{}{}
	var operationIDs []string
	for _, pathItem := range doc.Paths.Map() {
		if pathItem == nil {
			continue
		}
		for _, op := range pathItem.Operations() {
			if op == nil || !hasTollbitPrice(op) {
				continue
			}
			operationID := strings.TrimSpace(op.OperationID)
			if operationID == "" {
				continue
			}
			if _, ok := seen[operationID]; ok {
				continue
			}
			seen[operationID] = struct{}{}
			operationIDs = append(operationIDs, operationID)
		}
	}
	if len(operationIDs) == 0 {
		return "", nil, errors.New("OpenAPI spec has no operations with x-tollbit.price")
	}
	sort.Strings(operationIDs)
	return strings.TrimSpace(doc.Info.Version), operationIDs, nil
}

func hasTollbitPrice(op *openapi3.Operation) bool {
	if op.Extensions == nil {
		return false
	}
	ext, ok := op.Extensions["x-tollbit"]
	if !ok {
		return false
	}
	m, ok := ext.(map[string]any)
	if !ok {
		return false
	}
	_, ok = m["price"]
	return ok
}
