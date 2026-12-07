package connect

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/tollbit/cli/internal/agentauth"
	"github.com/tollbit/cli/internal/app"
	"github.com/tollbit/cli/internal/client/auth"
	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/credentials/agenttoken"
	"github.com/tollbit/cli/internal/errorsx/problemjson"
	"github.com/tollbit/cli/internal/tokens/agent"
)

// Runner executes connect dispatch for a property.
type Runner struct {
	App          *app.App
	Identity     auth.AgentIdentity
	Invocation   agentauth.Invocation
	Property     string
	Interactive  bool
	Cache        *SpecCache
	Catalog      foundry.AgentFunctionList
	CatalogStore *PropertyCatalogCache
}

func (r *Runner) credentials() (*agenttoken.CredentialManager, error) {
	return r.App.Credentials()
}

func (r *Runner) foundry() (foundry.Client, error) {
	return r.App.Foundry()
}

// Dispatch handles connect trailing args after property.
func (r *Runner) Dispatch(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("internal error: dispatch requires args")
	}
	if TailIsOnlyHelp(args) {
		return r.PrintPropertyHelp(ctx, stdout)
	}
	switch args[0] {
	case "help":
		return r.PrintPropertyHelp(ctx, stdout)
	case "functions", "list-fns":
		return r.runListFns(ctx, args[1:], stdout)
	default:
		return r.runFunction(ctx, args, stdout, stderr)
	}
}

// PrintPropertyHelp writes connect launch help (index + cached discoveries).
func (r *Runner) PrintPropertyHelp(ctx context.Context, w io.Writer) error {
	list, err := r.LoadLaunchCatalog(ctx)
	if err != nil {
		return err
	}
	PrintConnectHelp(w, r.Property, list)
	return nil
}

// LoadLaunchCatalog returns the property function catalog: in-memory if set,
// otherwise the disk cache when the index is fresh, otherwise GetIndex merged
// with any cached entries.
func (r *Runner) LoadLaunchCatalog(ctx context.Context) (foundry.AgentFunctionList, error) {
	if len(r.Catalog.Functions) > 0 {
		return r.Catalog, nil
	}
	cached, ok := r.loadCachedCatalog()
	if ok && cached.IndexFresh {
		r.Catalog = cached.Catalog
		return r.Catalog, nil
	}
	credentials, err := r.credentials()
	if err != nil {
		return foundry.AgentFunctionList{}, err
	}
	foundryClient, err := r.foundry()
	if err != nil {
		return foundry.AgentFunctionList{}, err
	}
	token, err := credentials.GetAgentToken(r.Invocation, r.Identity)
	if err != nil {
		return foundry.AgentFunctionList{}, err
	}
	list, err := foundryClient.GetIndex(ctx, r.Property, token)
	if err != nil {
		return foundry.AgentFunctionList{}, err
	}
	r.Catalog = MergeCatalogItems(list, cached.Catalog)
	r.persistCatalog(ctx, time.Now())
	return r.Catalog, nil
}

func (r *Runner) loadCachedCatalog() (CatalogCacheLoad, bool) {
	if r.CatalogStore == nil {
		return CatalogCacheLoad{}, false
	}
	return r.CatalogStore.Load(r.Property)
}

func (r *Runner) hydrateCatalogFromCache() time.Time {
	cached, ok := r.loadCachedCatalog()
	if !ok {
		return time.Time{}
	}
	if len(r.Catalog.Functions) == 0 {
		r.Catalog = cached.Catalog
	}
	return cached.IndexedAt
}

func (r *Runner) persistCatalog(ctx context.Context, indexedAt time.Time) {
	if r.CatalogStore == nil || len(r.Catalog.Functions) == 0 {
		return
	}
	_ = r.CatalogStore.Save(ctx, r.Property, r.Catalog, indexedAt)
}

func (r *Runner) mergeAndPersistCatalog(ctx context.Context, extra foundry.AgentFunctionList) {
	indexedAt := r.hydrateCatalogFromCache()
	before := len(r.Catalog.Functions)
	r.Catalog = MergeCatalogItems(r.Catalog, extra)
	if len(r.Catalog.Functions) == before {
		return
	}
	r.persistCatalog(ctx, indexedAt)
}

func (r *Runner) runListFns(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 1 && IsListFnsHelpArg(args[0]) {
		PrintListFnsHelp(stdout, r.Property)
		return nil
	}
	if len(args) > 1 {
		return fmt.Errorf("functions accepts at most one query argument (or functions help)")
	}
	query := ""
	if len(args) == 1 {
		query = strings.Trim(args[0], `"'`)
	}
	if IsListFnsHelpArg(query) {
		PrintListFnsHelp(stdout, r.Property)
		return nil
	}
	limit := 10
	if strings.TrimSpace(query) == "" {
		limit = 50
	}
	resp, err := r.discoverFunctions(ctx, query, limit)
	if err != nil {
		return err
	}
	if len(resp.Functions) == 0 {
		if strings.TrimSpace(query) == "" {
			fmt.Fprintf(stdout, "No functions are currently available at %s.\n", r.Property)
		} else {
			fmt.Fprintf(stdout, "No functions matched. Browse this property's catalog with: tollbit connect %s functions\n", r.Property)
		}
		return nil
	}
	PrintListFnsResults(stdout, resp, limit)
	if len(resp.Functions) >= limit {
		fmt.Fprintln(stdout, "Results reached the limit; use a more specific intent to discover other functions.")
	}
	return nil
}

// discoverFunctions retrieves property-scoped results and makes them callable immediately.
func (r *Runner) discoverFunctions(ctx context.Context, intent string, limit int) (foundry.AgentFunctionList, error) {
	credentials, err := r.credentials()
	if err != nil {
		return foundry.AgentFunctionList{}, err
	}
	client, err := r.foundry()
	if err != nil {
		return foundry.AgentFunctionList{}, err
	}
	token, err := credentials.GetAgentToken(r.Invocation, r.Identity)
	if err != nil {
		return foundry.AgentFunctionList{}, err
	}
	resp, err := client.ListFunctions(ctx, foundry.ListFunctionsParams{Property: r.Property, Intent: intent, Limit: limit}, token)
	if err != nil {
		return foundry.AgentFunctionList{}, err
	}
	r.mergeAndPersistCatalog(ctx, resp)
	return resp, nil
}

func (r *Runner) runFunction(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fnName := args[0]
	tail := args[1:]

	list, err := r.LoadLaunchCatalog(ctx)
	if err != nil {
		return err
	}
	item, ok := FindFunction(list, fnName)
	if !ok {
		discovered, err := r.discoverFunctions(ctx, fnName, 10)
		if err != nil {
			return err
		}
		item, ok = FindFunction(discovered, fnName)
		if !ok {
			return fmt.Errorf("unknown function %q at property %s; browse with: tollbit connect %s functions", fnName, r.Property, r.Property)
		}
	}

	resolved, err := r.resolveFunction(ctx, item)
	if err != nil {
		return err
	}

	if len(tail) == 0 || TailIsOnlyHelp(tail) {
		PrintFunctionHelp(stdout, r.Property, resolved)
		return nil
	}

	if len(tail) == 1 && tail[0] == "skill" {
		credentials, err := r.credentials()
		if err != nil {
			return err
		}
		foundryClient, err := r.foundry()
		if err != nil {
			return err
		}
		token, err := credentials.GetAgentToken(r.Invocation, r.Identity)
		if err != nil {
			return err
		}
		raw, err := foundryClient.GetSkill(ctx, item.PartnerSlug, item.FunctionSlug, token)
		if err != nil {
			return err
		}
		formatted := FormatSkill(raw, r.Property, item.FunctionSlug)
		_, err = stdout.Write(formatted)
		return err
	}

	cmdName := tail[0]
	flagArgs := tail[1:]

	cmd, ok := FindCommand(resolved.Commands, cmdName)
	if !ok {
		return fmt.Errorf("unknown command %q for function %s", cmdName, item.FunctionSlug)
	}

	err = r.operationCall(resolved, cmd, flagArgs).Run(ctx, stdout, stderr)
	if !isStaleVersion(err) {
		return err
	}
	return r.callNewRelease(ctx, resolved, cmd, flagArgs, stdout, stderr)
}

func (r *Runner) operationCall(resolved *ResolvedFunction, cmd *Command, args []string) OperationCall {
	return OperationCall{
		Function: resolved,
		Command:  cmd,
		Args:     args,
		Help:     OperationHelpOptions{Property: r.Property, Interactive: r.Interactive},
		Mint: func(ctx context.Context, operationID string) (string, error) {
			minted, err := r.mintTollbitAuthToken(ctx, foundry.MintTollbitAuthTokenRequest{
				Property:     r.Property,
				FunctionSlug: resolved.Item.FunctionSlug,
				OperationID:  operationID,
				Version:      resolved.Version,
			})
			if err != nil {
				r.Cache.Invalidate(resolved.Item.PartnerSlug, resolved.Item.FunctionSlug)
				return "", err
			}
			return minted.Token, nil
		},
	}
}

// callNewRelease fetches the function's spec again and calls the same command
// on it once. It stops when the price changed, so the caller never pays a price
// they haven't seen.
func (r *Runner) callNewRelease(ctx context.Context, stale *ResolvedFunction, staleCmd *Command, args []string, stdout, stderr io.Writer) error {
	slug := stale.Item.FunctionSlug
	current, err := r.resolveFunction(ctx, stale.Item)
	if err != nil {
		return err
	}
	cmd, ok := FindCommand(current.Commands, staleCmd.Name)
	if !ok {
		return fmt.Errorf("%s is now version %s, which has no command %q", slug, current.Version, staleCmd.Name)
	}
	if cmd.Price != staleCmd.Price {
		return fmt.Errorf("%s is now version %s, and %s costs %s (was %s); run the command again to call it", slug, current.Version, cmd.Name, FormatPricePerCall(cmd.Price), FormatPricePerCall(staleCmd.Price))
	}
	fmt.Fprintf(stderr, "%s is now version %s (was %s).\n", slug, current.Version, stale.Version)
	return r.operationCall(current, cmd, args).Run(ctx, stdout, stderr)
}

func isStaleVersion(err error) bool {
	var problem problemjson.Problem
	if !errors.As(err, &problem) {
		return false
	}
	_, ok := problem.LiveVersion()
	return ok
}

func (r *Runner) resolveFunction(ctx context.Context, item foundry.AgentFunctionItem) (*ResolvedFunction, error) {
	spec, ok := r.Cache.get(item.PartnerSlug, item.FunctionSlug)
	if !ok {
		credentials, err := r.credentials()
		if err != nil {
			return nil, err
		}
		foundryClient, err := r.foundry()
		if err != nil {
			return nil, err
		}
		token, err := credentials.GetAgentToken(r.Invocation, r.Identity)
		if err != nil {
			return nil, err
		}
		raw, err := foundryClient.GetOpenAPI(ctx, item.PartnerSlug, item.FunctionSlug, token)
		if err != nil {
			return nil, err
		}
		spec, err = parseSpec(raw)
		if err != nil {
			return nil, err
		}
		r.Cache.set(item.PartnerSlug, item.FunctionSlug, spec)
	}
	return &ResolvedFunction{
		Item:        item,
		Property:    r.Property,
		Version:     spec.version,
		ServerURL:   spec.serverURL,
		Commands:    spec.commands,
		DocGuidance: spec.docGuidance,
	}, nil
}

func parseSpec(raw []byte) (parsedSpec, error) {
	commands, docGuidance, err := ParseOpenAPI(raw)
	if err != nil {
		return parsedSpec{}, err
	}
	version, serverURL, err := ParseSpecInfo(raw)
	if err != nil {
		return parsedSpec{}, err
	}
	return parsedSpec{version: version, serverURL: serverURL, commands: commands, docGuidance: docGuidance}, nil
}

func (r *Runner) mintTollbitAuthToken(ctx context.Context, req foundry.MintTollbitAuthTokenRequest) (foundry.MintTollbitAuthTokenResponse, error) {
	credentials, err := r.credentials()
	if err != nil {
		return foundry.MintTollbitAuthTokenResponse{}, err
	}
	foundryClient, err := r.foundry()
	if err != nil {
		return foundry.MintTollbitAuthTokenResponse{}, err
	}
	if !r.App.Config().Auth.RetryOnOBORequired {
		token, err := credentials.GetAgentToken(r.Invocation, r.Identity)
		if err != nil {
			return foundry.MintTollbitAuthTokenResponse{}, err
		}
		return foundryClient.MintTollbitAuthToken(ctx, req, token)
	}
	return agenttoken.WithOBORetry(r.Invocation, credentials, r.Identity, func(token agent.Token) (foundry.MintTollbitAuthTokenResponse, error) {
		return foundryClient.MintTollbitAuthToken(ctx, req, token)
	})
}

// PrintListFnsResults formats functions output (same lines as help Functions section).
func PrintListFnsResults(w io.Writer, resp foundry.AgentFunctionList, limit int) {
	if limit <= 0 {
		limit = 10
	}
	n := len(resp.Functions)
	if n > limit {
		n = limit
	}
	printAlignedHelpRows(w, functionCatalogRows(resp.Functions[:n]))
}

// NewRunner builds a connect runner with an optional property catalog cache.
func NewRunner(application *app.App, identity auth.AgentIdentity, invocation agentauth.Invocation, property string) (*Runner, error) {
	catalogStore, err := NewPropertyCatalogCache(application.Config().Credentials.StorageDir)
	if err != nil {
		return nil, err
	}
	return &Runner{
		App:          application,
		Identity:     identity,
		Invocation:   invocation,
		Property:     property,
		Cache:        NewSpecCache(),
		CatalogStore: catalogStore,
	}, nil
}
