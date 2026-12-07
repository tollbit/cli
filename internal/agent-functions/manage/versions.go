package manage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/tollbit/cli/internal/agentauth"
	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/connect"
	"github.com/tollbit/cli/internal/tokens/agent"
)

type (
	CreateRequest struct {
		FunctionSlug   string
		OpenAPISpecURL string
		Auth           AuthOptions
		Invocation     agentauth.Invocation
	}

	DraftVersionRequest struct {
		FunctionSlug    string
		OpenAPISpecURL  string
		ReplacesVersion string
		Auth            AuthOptions
		Invocation      agentauth.Invocation
	}

	UpdateDraftRequest struct {
		FunctionSlug   string
		OpenAPISpecURL string
		Auth           AuthOptions
		Invocation     agentauth.Invocation
	}

	// PendingVersionRequest names the pending version to submit, withdraw or
	// release.
	PendingVersionRequest struct {
		FunctionSlug string
		Version      string
		Auth         AuthOptions
		Invocation   agentauth.Invocation
	}

	PendingRequest struct {
		FunctionSlug string
		Auth         AuthOptions
		Invocation   agentauth.Invocation
	}

	PendingVersion struct {
		foundry.AgentFnVersion
		ServerURL  string
		Operations []connect.Command
	}

	CallPendingRequest struct {
		Property      string
		FunctionSlug  string
		Version       string
		Operation     string
		OperationArgs []string
		// CommandPrefix is the command up to the operation, for usage help.
		CommandPrefix string
		Auth          AuthOptions
		Invocation    agentauth.Invocation
	}

	pendingVersionCall func(client foundry.Client, ctx context.Context, slug string, req foundry.VersionRequest, token agent.Token) (foundry.AgentFn, error)
)

func (s *Service) Create(ctx context.Context, req CreateRequest) (foundry.AgentFn, error) {
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFn{}, err
	}
	fn, err := foundryClient.CreateManagedFunction(ctx, foundry.CreateManagedFunctionRequest{
		Slug:           req.FunctionSlug,
		OpenAPISpecURL: req.OpenAPISpecURL,
	}, token)
	if err != nil {
		return foundry.AgentFn{}, fmt.Errorf("create function: %w", err)
	}
	return fn, nil
}

func (s *Service) DraftVersion(ctx context.Context, req DraftVersionRequest) (foundry.AgentFn, error) {
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFn{}, err
	}
	fn, err := foundryClient.CreateVersion(ctx, req.FunctionSlug, foundry.CreateVersionRequest{
		OpenAPISpecURL:  req.OpenAPISpecURL,
		ReplacesVersion: req.ReplacesVersion,
	}, token)
	if err != nil {
		return foundry.AgentFn{}, fmt.Errorf("draft version: %w", err)
	}
	return fn, nil
}

func (s *Service) UpdateDraft(ctx context.Context, req UpdateDraftRequest) (foundry.AgentFn, error) {
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFn{}, err
	}
	fn, err := foundryClient.UpdatePendingVersion(ctx, req.FunctionSlug, foundry.UpdatePendingVersionRequest{
		OpenAPISpecURL: req.OpenAPISpecURL,
	}, token)
	if err != nil {
		return foundry.AgentFn{}, fmt.Errorf("update draft: %w", err)
	}
	return fn, nil
}

func (s *Service) Submit(ctx context.Context, req PendingVersionRequest) (foundry.AgentFn, error) {
	return s.actOnPending(ctx, "submit version", req, foundry.Client.SubmitPendingVersion)
}

func (s *Service) Withdraw(ctx context.Context, req PendingVersionRequest) (foundry.AgentFn, error) {
	return s.actOnPending(ctx, "withdraw version", req, foundry.Client.WithdrawPendingVersion)
}

func (s *Service) Release(ctx context.Context, req PendingVersionRequest) (foundry.AgentFn, error) {
	return s.actOnPending(ctx, "release version", req, foundry.Client.ReleasePendingVersion)
}

// Pending returns the pending version with its operations, sorted by name.
func (s *Service) Pending(ctx context.Context, req PendingRequest) (PendingVersion, error) {
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return PendingVersion{}, err
	}
	fn, err := foundryClient.GetManagedFunction(ctx, req.FunctionSlug, token)
	if err != nil {
		return PendingVersion{}, fmt.Errorf("fetch function: %w", err)
	}
	if fn.PendingVersion == nil {
		return PendingVersion{}, fmt.Errorf("%s has no pending version", fn.Slug)
	}
	spec, err := foundryClient.GetPendingVersionOpenAPI(ctx, req.FunctionSlug, token)
	if err != nil {
		return PendingVersion{}, fmt.Errorf("fetch pending version's OpenAPI document: %w", err)
	}
	_, serverURL, operations, err := parsePendingSpec(spec)
	if err != nil {
		return PendingVersion{}, err
	}
	return PendingVersion{AgentFnVersion: *fn.PendingVersion, ServerURL: serverURL, Operations: operations}, nil
}

// CallPending calls one operation of the pending version with a token minted
// for that version, and writes the provider's response to stdout.
func (s *Service) CallPending(ctx context.Context, req CallPendingRequest, stdout, stderr io.Writer) error {
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return err
	}
	spec, err := foundryClient.GetPendingVersionOpenAPI(ctx, req.FunctionSlug, token)
	if err != nil {
		return fmt.Errorf("fetch pending version's OpenAPI document: %w", err)
	}
	version, serverURL, operations, err := parsePendingSpec(spec)
	if err != nil {
		return err
	}
	operation, ok := connect.FindCommand(operations, req.Operation)
	if !ok {
		return fmt.Errorf("unknown operation %q; pending version %s has: %s", req.Operation, version, operationNames(operations))
	}
	if serverURL == "" {
		return errors.New("pending version's OpenAPI document has no server URL")
	}
	return connect.OperationCall{
		Function: &connect.ResolvedFunction{
			Item:      foundry.AgentFunctionItem{FunctionSlug: req.FunctionSlug},
			Property:  req.Property,
			ServerURL: serverURL,
		},
		Command: operation,
		Args:    req.OperationArgs,
		Help:    connect.OperationHelpOptions{CommandPrefix: req.CommandPrefix},
		Mint: func(ctx context.Context, operationID string) (string, error) {
			minted, err := foundryClient.MintPendingTollbitAuthToken(ctx, req.FunctionSlug, foundry.MintPendingTollbitAuthTokenRequest{
				Version:     req.Version,
				OperationID: operationID,
			}, token)
			if err != nil {
				return "", fmt.Errorf("mint token for pending version: %w", err)
			}
			return minted.Token, nil
		},
	}.Run(ctx, stdout, stderr)
}

func (s *Service) actOnPending(ctx context.Context, action string, req PendingVersionRequest, call pendingVersionCall) (foundry.AgentFn, error) {
	foundryClient, token, err := s.clientAndToken(ctx, req.Invocation, req.Auth)
	if err != nil {
		return foundry.AgentFn{}, err
	}
	fn, err := call(foundryClient, ctx, req.FunctionSlug, foundry.VersionRequest{Version: req.Version}, token)
	if err != nil {
		return foundry.AgentFn{}, fmt.Errorf("%s: %w", action, err)
	}
	return fn, nil
}

func parsePendingSpec(spec []byte) (version, serverURL string, operations []connect.Command, err error) {
	version, serverURL, err = connect.ParseSpecInfo(spec)
	if err != nil {
		return "", "", nil, fmt.Errorf("read pending version's OpenAPI document: %w", err)
	}
	operations, _, err = connect.ParseOpenAPI(spec)
	if err != nil {
		return "", "", nil, fmt.Errorf("read pending version's OpenAPI document: %w", err)
	}
	sort.Slice(operations, func(i, j int) bool { return operations[i].Name < operations[j].Name })
	return version, serverURL, operations, nil
}

func operationNames(operations []connect.Command) string {
	if len(operations) == 0 {
		return "none"
	}
	names := make([]string, len(operations))
	for i, operation := range operations {
		names[i] = operation.Name
	}
	return strings.Join(names, ", ")
}
