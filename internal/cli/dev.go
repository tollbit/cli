package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	managefns "github.com/tollbit/cli/internal/agent-functions/manage"
	"github.com/tollbit/cli/internal/app"
	"github.com/tollbit/cli/internal/client/foundry"
)

type devFunctionOptions struct {
	openAPISpecURL  string
	openAPISpec     string
	replacesVersion string
	operationID     string
	env             bool
	property        string
	paused          bool
	unpause         bool
}

func NewDevCommand(factory app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dev",
		Short: "Manage TollBit developer resources",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return UsageError("dev requires a subcommand")
			}
			return UsageError("unknown dev command %q", args[0])
		},
	}
	cmd.AddCommand(NewDevFunctionsCommand(factory))
	return cmd
}

func NewDevFunctionsCommand(factory app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "functions",
		Short: "Create and manage agent functions",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return UsageError("dev functions requires a subcommand")
			}
			return UsageError("unknown dev functions command %q", args[0])
		},
	}
	cmd.AddCommand(
		NewDevFunctionsCreateCommand(factory),
		NewDevFunctionsDraftVersionCommand(factory),
		NewDevFunctionsUpdateDraftCommand(factory),
		NewDevFunctionsPendingCommand(factory),
		NewDevFunctionsCallPendingCommand(factory),
		NewDevFunctionsSubmitCommand(factory),
		NewDevFunctionsWithdrawCommand(factory),
		NewDevFunctionsReleaseCommand(factory),
		NewDevFunctionsStakeCommand(factory),
		NewDevFunctionsUpdateStakeCommand(factory),
		NewDevFunctionsUnstakeCommand(factory),
		NewDevFunctionsListStakesCommand(factory),
		NewDevFunctionsPauseStakesCommand(factory),
		NewDevFunctionsArchiveCommand(factory),
		NewDevFunctionsUnarchiveCommand(factory),
		NewDevFunctionsListCommand(factory),
		NewDevFunctionsGetCommand(factory),
		NewDevFunctionsScaffoldInfoCommand(factory),
	)
	return cmd
}

func NewDevFunctionsStakeCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "stake <slug> --property <hostname>",
		Short: "Publish an agent function to one property hostname",
		Long:  "A function can be staked on properties your organization owns.",
		Args:  requireArgs("dev functions stake", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionStake(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	cmd.Flags().StringVar(&opts.property, "property", "", "property hostname to stake the function to (required)")
	return cmd
}

func NewDevFunctionsUpdateStakeCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "update-stake <slug> --property <hostname>",
		Short: "Pause or unpause a property stake",
		Args:  requireArgs("dev functions update-stake", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionUpdateStake(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	cmd.Flags().StringVar(&opts.property, "property", "", "property hostname of the stake to update (required)")
	cmd.Flags().BoolVar(&opts.paused, "paused", false, "pause the stake (ineligible for delivery)")
	cmd.Flags().BoolVar(&opts.unpause, "unpause", false, "unpause a paused stake")
	return cmd
}

func NewDevFunctionsUnstakeCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "unstake <slug> --property <hostname>",
		Short: "Permanently remove an agent function's stake on one property hostname",
		Long:  "Unstaking is permanent and cannot be undone. Staking the property again creates a new stake.",
		Args:  requireArgs("dev functions unstake", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionUnstake(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	cmd.Flags().StringVar(&opts.property, "property", "", "property hostname to unstake the function from (required)")
	return cmd
}

func NewDevFunctionsListStakesCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "list-stakes <slug>",
		Short: "List active property publication stakes for an agent function",
		Args:  requireArgs("dev functions list-stakes", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionListStakes(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	return cmd
}

func NewDevFunctionsPauseStakesCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "pause-stakes <slug>",
		Short: "Pause every active stake of an agent function",
		Long:  "Pauses every active stake of the function. Stakes that are already paused stay as they are. There is no unpause-all: unpause each stake with `update-stake <slug> --property <hostname> --unpause`.",
		Args:  requireArgs("dev functions pause-stakes", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionPauseStakes(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	return cmd
}

func NewDevFunctionsArchiveCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "archive <slug>",
		Short: "Archive an agent function and permanently remove all its stakes",
		Long:  "Archiving deletes the function for agents: it disappears from discovery, the catalog and mint, and every stake is removed permanently. Versions are kept. Nothing on an archived function can change until it is unarchived, and unarchiving brings no stakes back. Check with the user before archiving.",
		Args:  requireArgs("dev functions archive", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionArchive(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	return cmd
}

func NewDevFunctionsUnarchiveCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "unarchive <slug>",
		Short: "Unarchive an agent function",
		Long:  "Unarchiving lets the function be changed and staked again. Stakes removed by the archive stay removed; stake each property again.",
		Args:  requireArgs("dev functions unarchive", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionUnarchive(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	return cmd
}

func NewDevFunctionsGetCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "get <slug>",
		Short: "Show an agent function with its live and pending versions",
		Args:  requireArgs("dev functions get", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionGet(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	return cmd
}

func NewDevFunctionsListCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List agent functions",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return UsageError("dev functions list does not accept arguments")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionList(cmd, factory, opts)
		},
	}
	addUserAgentFlag(cmd)
	return cmd
}

func NewDevFunctionsScaffoldInfoCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "scaffold-info <slug> --openapi-spec <path>",
		Short: "Print agent function scaffold information",
		Args:  requireArgs("dev functions scaffold-info", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionScaffoldInfo(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	cmd.Flags().StringVar(&opts.openAPISpec, "openapi-spec", "", "local OpenAPI YAML or JSON file path (required)")
	cmd.Flags().StringVar(&opts.operationID, "operation-id", "", "show only this OpenAPI operationId RID")
	cmd.Flags().BoolVar(&opts.env, "env", false, "print shell environment variables for function runtime config")
	return cmd
}

func requireArgs(command string, names ...string) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != len(names) {
			return UsageError("%s requires <%s>", command, strings.Join(names, "> <"))
		}
		return nil
	}
}

func runDevFunctionStake(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	property := strings.TrimSpace(opts.property)
	if property == "" {
		return UsageError("dev functions stake requires --property <hostname>")
	}
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	stake, err := service.Stake(cmd.Context(), managefns.StakeRequest{
		FunctionSlug: slug,
		Property:     property,
		Auth:         devFunctionAuthOptions(cmd),
		Invocation:   cmd,
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error staking function: %w", err))
	}
	printFunctionStake(cmd.OutOrStdout(), stake)
	return nil
}

func runDevFunctionUpdateStake(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	property := strings.TrimSpace(opts.property)
	if property == "" {
		return UsageError("dev functions update-stake requires --property <hostname>")
	}
	if opts.paused == opts.unpause {
		return UsageError("dev functions update-stake requires exactly one of --paused or --unpause")
	}
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	stake, err := service.UpdateStake(cmd.Context(), managefns.UpdateStakeRequest{
		FunctionSlug: slug,
		Property:     property,
		Paused:       opts.paused,
		Auth:         devFunctionAuthOptions(cmd),
		Invocation:   cmd,
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error updating function stake: %w", err))
	}
	printFunctionStake(cmd.OutOrStdout(), stake)
	return nil
}

func runDevFunctionUnstake(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	property := strings.TrimSpace(opts.property)
	if property == "" {
		return UsageError("dev functions unstake requires --property <hostname>")
	}
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	stake, err := service.Unstake(cmd.Context(), managefns.UnstakeRequest{
		FunctionSlug: slug,
		Property:     property,
		Auth:         devFunctionAuthOptions(cmd),
		Invocation:   cmd,
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error unstaking function: %w", err))
	}
	printFunctionStake(cmd.OutOrStdout(), stake)
	fmt.Fprintln(cmd.OutOrStdout(), "Stake removed permanently; this cannot be undone. Staking this property again creates a new stake.")
	return nil
}

func runDevFunctionListStakes(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	stakes, err := service.ListStakes(cmd.Context(), managefns.ListStakesRequest{
		FunctionSlug: slug,
		Auth:         devFunctionAuthOptions(cmd),
		Invocation:   cmd,
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error listing function stakes: %w", err))
	}
	printFunctionStakeList(cmd.OutOrStdout(), stakes.Stakes, stakes.FunctionAvailability)
	return nil
}

func runDevFunctionPauseStakes(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	stakes, err := service.PauseAllStakes(cmd.Context(), managefns.PauseAllStakesRequest{
		FunctionSlug: slug,
		Auth:         devFunctionAuthOptions(cmd),
		Invocation:   cmd,
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error pausing function stakes: %w", err))
	}
	printFunctionStakeList(cmd.OutOrStdout(), stakes.Stakes, "")
	return nil
}

func runDevFunctionArchive(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	fn, err := service.Archive(cmd.Context(), managefns.ArchiveRequest{
		FunctionSlug: slug,
		Auth:         devFunctionAuthOptions(cmd),
		Invocation:   cmd,
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error archiving function: %w", err))
	}
	printAgentFn(cmd.OutOrStdout(), fn)
	fmt.Fprintln(cmd.OutOrStdout(), "Function archived. Every stake was removed permanently; unarchiving brings none back.")
	return nil
}

func runDevFunctionUnarchive(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	fn, err := service.Unarchive(cmd.Context(), managefns.UnarchiveRequest{
		FunctionSlug: slug,
		Auth:         devFunctionAuthOptions(cmd),
		Invocation:   cmd,
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error unarchiving function: %w", err))
	}
	printAgentFn(cmd.OutOrStdout(), fn)
	fmt.Fprintln(cmd.OutOrStdout(), "Function unarchived. No stakes were restored; stake each property again.")
	return nil
}

func runDevFunctionGet(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	fn, err := service.Get(cmd.Context(), managefns.GetRequest{
		FunctionSlug: slug,
		Auth:         devFunctionAuthOptions(cmd),
		Invocation:   cmd,
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error fetching function: %w", err))
	}
	printAgentFn(cmd.OutOrStdout(), fn)
	return nil
}

func runDevFunctionList(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions) error {
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	fns, err := service.List(cmd.Context(), managefns.ListRequest{
		Auth:       devFunctionAuthOptions(cmd),
		Invocation: cmd,
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error listing functions: %w", err))
	}
	printAgentFnList(cmd.OutOrStdout(), fns)
	return nil
}

func runDevFunctionScaffoldInfo(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	openAPISpec := strings.TrimSpace(opts.openAPISpec)
	if openAPISpec == "" {
		return UsageError("dev functions scaffold-info requires --openapi-spec <path>")
	}
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	result, err := service.ScaffoldInfo(cmd.Context(), managefns.ScaffoldInfoRequest{
		FunctionSlug:    slug,
		OpenAPISpecPath: openAPISpec,
		OperationID:     opts.operationID,
		Auth:            devFunctionAuthOptions(cmd),
		Invocation:      cmd,
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error deriving function scaffold info: %w", err))
	}
	printScaffoldInfoResult(cmd.OutOrStdout(), result, opts.env)
	return nil
}

func devFunctionService(cmd *cobra.Command, factory app.Factory) (*managefns.Service, error) {
	app, err := appForCommand(factory, cmd)
	if err != nil {
		return nil, err
	}
	service, err := managefns.NewService(app)
	if err != nil {
		return nil, err
	}
	return service, nil
}

func devFunctionAuthOptions(cmd *cobra.Command) managefns.AuthOptions {
	return managefns.AuthOptions{
		UserAgent: flagChangedStr(cmd, "user-agent"),
	}
}

func printFunctionStake(w io.Writer, stake foundry.AgentFnStake) {
	fmt.Fprintf(w, "Function: %s\n", stake.FunctionSlug)
	fmt.Fprintf(w, "Property: %s\n", stake.Property)
	fmt.Fprintf(w, "Status: %s\n", stake.State)
	fmt.Fprintf(w, "Paused: %t\n", stake.Paused)
	if !stake.CreatedAt.IsZero() {
		fmt.Fprintf(w, "Created: %s\n", stake.CreatedAt.Format(timeFormatRFC3339))
	}
	if !stake.UpdatedAt.IsZero() {
		fmt.Fprintf(w, "Updated: %s\n", stake.UpdatedAt.Format(timeFormatRFC3339))
	}
	if stake.DeactivatedAt != nil && !stake.DeactivatedAt.IsZero() {
		fmt.Fprintf(w, "Deactivated: %s\n", stake.DeactivatedAt.Format(timeFormatRFC3339))
	}
}

func printFunctionStakeList(w io.Writer, stakes []foundry.AgentFnStake, availability string) {
	if len(stakes) == 0 {
		fmt.Fprintln(w, "No stakes found.")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PROPERTY\tFUNCTION SLUG\tSTATUS\tCREATED\tUPDATED")
	for _, stake := range stakes {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			stake.Property,
			stake.FunctionSlug,
			stakeStatus(stake.State, availability),
			formatOptionalTime(stake.CreatedAt),
			formatOptionalTime(stake.UpdatedAt),
		)
	}
	_ = tw.Flush()
}

const timeFormatRFC3339 = "2006-01-02T15:04:05Z07:00"

// stakeStatus shows the function's availability in place of active when the
// function isn't active, since such a stake isn't delivered.
func stakeStatus(state, availability string) string {
	if state == "active" && availability != "" && availability != "active" {
		return availability
	}
	return state
}

func formatOptionalTime(t interface {
	IsZero() bool
	Format(string) string
}) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(timeFormatRFC3339)
}

func printScaffoldInfoResult(w io.Writer, result managefns.ScaffoldInfoResult, env bool) {
	if env {
		fmt.Fprintf(w, "TOLLBIT_AGENT_FUNCTION_ORG_ID=%s\n", shellQuoteEnvValue(result.OrgID))
		fmt.Fprintf(w, "TOLLBIT_AUTH_TOKEN_REDEEM_URL=%s\n", shellQuoteEnvValue(result.TollbitAuthTokenRedeemURL))
		return
	}
	fmt.Fprintf(w, "Function: %s\n", result.FunctionSlug)
	fmt.Fprintf(w, "Org: %s\n", result.OrgID)
	fmt.Fprintf(w, "Version: %s\n", result.Version)
	fmt.Fprintf(w, "TollBit auth token redeem URL: %s\n\n", result.TollbitAuthTokenRedeemURL)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "OPERATION ID\tRID")
	for _, op := range result.Operations {
		fmt.Fprintf(tw, "%s\t%s\n", op.OperationID, op.RID)
	}
	_ = tw.Flush()
}

func shellQuoteEnvValue(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func commandPath(cmd *cobra.Command) string {
	if cmd == nil {
		return "command"
	}
	return cmd.CommandPath()
}
