package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tollbit/cli/internal/app"
	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/connect"
	"github.com/tollbit/cli/internal/credentials/agenttoken"
)

const (
	noFunctionsAvailableFormat = "No functions are currently available at %s.\n"
	noFunctionsMatchedFormat   = "No functions matched. Browse this property's functions with: tollbit functions --property %s\n"
)

type listFnsOptions struct {
	property string
	limit    int
}

func NewListFnsCommand(factory app.Factory) *cobra.Command {
	var opts listFnsOptions

	cmd := &cobra.Command{
		Use:     `functions ["query"]`,
		Aliases: []string{"list-fns"},
		Short:   "Browse agent functions or search by intent",
		Long:    "Browse available functions with no argument, or provide an intent to search. Requires --property.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return UsageError(`functions accepts at most one query argument`)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if (len(args) == 0 && opts.property == "") || (len(args) == 1 && connect.IsListFnsHelpArg(args[0])) {
				connect.PrintListFnsHelp(cmd.OutOrStdout(), "")
				return nil
			}
			query := ""
			if len(args) == 1 {
				query = args[0]
			}
			if strings.TrimSpace(query) == "" && !cmd.Flags().Changed("limit") {
				opts.limit = 50
			}
			return runListFns(cmd, factory, opts, query)
		},
	}
	cmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		connect.PrintListFnsHelp(cmd.OutOrStdout(), "")
	})

	cmd.Flags().StringVar(&opts.property, "property", "", "staked property hostname (required)")
	addUserAgentFlag(cmd)
	cmd.Flags().IntVar(&opts.limit, "limit", 10, "maximum number of results")

	return cmd
}

func runListFns(cmd *cobra.Command, factory app.Factory, opts listFnsOptions, query string) error {
	app, err := appForCommand(factory, cmd)
	if err != nil {
		return RuntimeError(err)
	}
	credentials, err := app.Credentials()
	if err != nil {
		return RuntimeError(err)
	}
	foundryClient, err := app.Foundry()
	if err != nil {
		return RuntimeError(err)
	}
	if opts.limit < 1 || opts.limit > 50 {
		return UsageError("limit must be between 1 and 50")
	}
	property := strings.TrimSpace(opts.property)
	if property == "" {
		return UsageError("functions requires --property <hostname>")
	}
	query = strings.Trim(query, `"'`)

	identity, err := credentials.ResolveIdentity(cmd.Context(), agenttoken.ResolveIdentityOptions{
		UserAgent: flagChangedStr(cmd, "user-agent"),
	})
	if err != nil {
		return RuntimeError(fmt.Errorf("error resolving agent profile: %w", err))
	}
	token, err := credentials.GetAgentToken(cmd, identity)
	if err != nil {
		return RuntimeError(fmt.Errorf("error fetching agent token: %w", err))
	}
	resp, err := foundryClient.ListFunctions(cmd.Context(), foundry.ListFunctionsParams{
		Property: property,
		Intent:   query,
		Limit:    opts.limit,
	}, token)
	if err != nil {
		return RuntimeError(fmt.Errorf("error fetching functions: %w", err))
	}
	if len(resp.Functions) == 0 {
		if strings.TrimSpace(query) == "" {
			fmt.Fprintf(cmd.OutOrStdout(), noFunctionsAvailableFormat, property)
		} else {
			fmt.Fprintf(cmd.OutOrStdout(), noFunctionsMatchedFormat, property)
		}
		return nil
	}
	connect.PrintListFnsResults(cmd.OutOrStdout(), resp, opts.limit)
	return nil
}
