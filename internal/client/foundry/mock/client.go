package mock

import (
	"context"

	"github.com/stretchr/testify/mock"
	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/tokens/agent"
)

// Client is a testify mock of foundry.Client.
type Client struct {
	mock.Mock
}

var _ foundry.Client = (*Client)(nil)

func (m *Client) GetIndex(ctx context.Context, property string, token agent.Token) (foundry.AgentFunctionList, error) {
	args := m.Called(ctx, property, token)
	return args.Get(0).(foundry.AgentFunctionList), args.Error(1)
}

func (m *Client) ListFunctions(ctx context.Context, params foundry.ListFunctionsParams, token agent.Token) (foundry.AgentFunctionList, error) {
	args := m.Called(ctx, params, token)
	return args.Get(0).(foundry.AgentFunctionList), args.Error(1)
}

func (m *Client) GetPlainList(ctx context.Context, params foundry.PlainListParams) (foundry.AgentFunctionPlainList, error) {
	args := m.Called(ctx, params)
	return args.Get(0).(foundry.AgentFunctionPlainList), args.Error(1)
}

func (m *Client) ListManagedFunctions(ctx context.Context, token agent.Token) (foundry.AgentFnList, error) {
	args := m.Called(ctx, token)
	return args.Get(0).(foundry.AgentFnList), args.Error(1)
}

func (m *Client) CreateManagedFunction(ctx context.Context, req foundry.CreateManagedFunctionRequest, token agent.Token) (foundry.AgentFn, error) {
	args := m.Called(ctx, req, token)
	return args.Get(0).(foundry.AgentFn), args.Error(1)
}

func (m *Client) GetManagedFunction(ctx context.Context, slug string, token agent.Token) (foundry.AgentFn, error) {
	args := m.Called(ctx, slug, token)
	return args.Get(0).(foundry.AgentFn), args.Error(1)
}

func (m *Client) CreateVersion(ctx context.Context, slug string, req foundry.CreateVersionRequest, token agent.Token) (foundry.AgentFn, error) {
	args := m.Called(ctx, slug, req, token)
	return args.Get(0).(foundry.AgentFn), args.Error(1)
}

func (m *Client) UpdatePendingVersion(ctx context.Context, slug string, req foundry.UpdatePendingVersionRequest, token agent.Token) (foundry.AgentFn, error) {
	args := m.Called(ctx, slug, req, token)
	return args.Get(0).(foundry.AgentFn), args.Error(1)
}

func (m *Client) SubmitPendingVersion(ctx context.Context, slug string, req foundry.VersionRequest, token agent.Token) (foundry.AgentFn, error) {
	args := m.Called(ctx, slug, req, token)
	return args.Get(0).(foundry.AgentFn), args.Error(1)
}

func (m *Client) WithdrawPendingVersion(ctx context.Context, slug string, req foundry.VersionRequest, token agent.Token) (foundry.AgentFn, error) {
	args := m.Called(ctx, slug, req, token)
	return args.Get(0).(foundry.AgentFn), args.Error(1)
}

func (m *Client) ReleasePendingVersion(ctx context.Context, slug string, req foundry.VersionRequest, token agent.Token) (foundry.AgentFn, error) {
	args := m.Called(ctx, slug, req, token)
	return args.Get(0).(foundry.AgentFn), args.Error(1)
}

func (m *Client) GetPendingVersionOpenAPI(ctx context.Context, slug string, token agent.Token) ([]byte, error) {
	args := m.Called(ctx, slug, token)
	return args.Get(0).([]byte), args.Error(1)
}

func (m *Client) MintPendingTollbitAuthToken(ctx context.Context, slug string, req foundry.MintPendingTollbitAuthTokenRequest, token agent.Token) (foundry.MintTollbitAuthTokenResponse, error) {
	args := m.Called(ctx, slug, req, token)
	return args.Get(0).(foundry.MintTollbitAuthTokenResponse), args.Error(1)
}

func (m *Client) StakeManagedFunction(ctx context.Context, slug string, req foundry.StakeManagedFunctionRequest, token agent.Token) (foundry.AgentFnStake, error) {
	args := m.Called(ctx, slug, req, token)
	return args.Get(0).(foundry.AgentFnStake), args.Error(1)
}

func (m *Client) UpdateManagedFunctionStake(ctx context.Context, slug, property string, req foundry.UpdateManagedFunctionStakeRequest, token agent.Token) (foundry.AgentFnStake, error) {
	args := m.Called(ctx, slug, property, req, token)
	return args.Get(0).(foundry.AgentFnStake), args.Error(1)
}

func (m *Client) ListManagedFunctionStakes(ctx context.Context, slug string, token agent.Token) (foundry.AgentFnStakeList, error) {
	args := m.Called(ctx, slug, token)
	return args.Get(0).(foundry.AgentFnStakeList), args.Error(1)
}

func (m *Client) UnstakeManagedFunction(ctx context.Context, slug, property string, token agent.Token) (foundry.AgentFnStake, error) {
	args := m.Called(ctx, slug, property, token)
	return args.Get(0).(foundry.AgentFnStake), args.Error(1)
}

func (m *Client) GetOpenAPI(ctx context.Context, partnerSlug, functionSlug string, token agent.Token) ([]byte, error) {
	args := m.Called(ctx, partnerSlug, functionSlug, token)
	return args.Get(0).([]byte), args.Error(1)
}

func (m *Client) GetSkill(ctx context.Context, partnerSlug, functionSlug string, token agent.Token) ([]byte, error) {
	args := m.Called(ctx, partnerSlug, functionSlug, token)
	return args.Get(0).([]byte), args.Error(1)
}

func (m *Client) MintTollbitAuthToken(ctx context.Context, req foundry.MintTollbitAuthTokenRequest, token agent.Token) (foundry.MintTollbitAuthTokenResponse, error) {
	args := m.Called(ctx, req, token)
	return args.Get(0).(foundry.MintTollbitAuthTokenResponse), args.Error(1)
}

func (m *Client) PauseAllFunctionStakes(ctx context.Context, slug string, token agent.Token) (foundry.AgentFnStakeList, error) {
	args := m.Called(ctx, slug, token)
	return args.Get(0).(foundry.AgentFnStakeList), args.Error(1)
}

func (m *Client) ArchiveManagedFunction(ctx context.Context, slug string, token agent.Token) (foundry.AgentFn, error) {
	args := m.Called(ctx, slug, token)
	return args.Get(0).(foundry.AgentFn), args.Error(1)
}

func (m *Client) UnarchiveManagedFunction(ctx context.Context, slug string, token agent.Token) (foundry.AgentFn, error) {
	args := m.Called(ctx, slug, token)
	return args.Get(0).(foundry.AgentFn), args.Error(1)
}
