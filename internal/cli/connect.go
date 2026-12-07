package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tollbit/cli/internal/app"
	"github.com/tollbit/cli/internal/connect"
	"github.com/tollbit/cli/internal/credentials/agenttoken"
)

type connectOptions struct {
	// userAgent overrides the saved agent profile's user agent when set.
	// connect parses its own arguments, so this is filled by
	// parseConnectInvocation rather than by cobra.
	userAgent *string
}

func NewConnectCommand(factory app.Factory) *cobra.Command {
	var opts connectOptions
	cmd := &cobra.Command{
		Use:                "connect PROPERTY [args...]",
		Aliases:            []string{"c"},
		Short:              "Connect to agent functions at a property",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			property, tail, connectHelp, err := parseConnectInvocation(cmd, args, &opts)
			if err != nil {
				return err
			}
			if connectHelp {
				return cmd.Help()
			}
			if len(tail) == 0 {
				return runConnectREPL(cmd, factory, opts, property)
			}
			return runConnectOnce(cmd, factory, opts, property, tail)
		},
	}
	// Registered for help output only: flag parsing is disabled and
	// parseConnectInvocation reads --user-agent itself.
	cmd.Flags().String("user-agent", "", "user agent for request")
	return cmd
}

func runConnectOnce(cmd *cobra.Command, factory app.Factory, opts connectOptions, property string, tail []string) error {
	runner, err := newConnectRunner(cmd, factory, opts, property)
	if err != nil {
		return err
	}
	if err := runner.Dispatch(cmd.Context(), tail, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
		if strings.Contains(err.Error(), "missing required") {
			return ExitError{Code: 1, Err: err}
		}
		return RuntimeError(err)
	}
	return nil
}

func newConnectRunner(cmd *cobra.Command, factory app.Factory, opts connectOptions, property string) (*connect.Runner, error) {
	app, err := appForCommand(factory, cmd)
	if err != nil {
		return nil, RuntimeError(err)
	}
	credentials, err := app.Credentials()
	if err != nil {
		return nil, RuntimeError(err)
	}
	identity, err := credentials.ResolveIdentity(cmd.Context(), agenttoken.ResolveIdentityOptions{
		UserAgent: opts.userAgent,
	})
	if err != nil {
		return nil, RuntimeError(fmt.Errorf("error resolving agent profile: %w", err))
	}
	runner, err := connect.NewRunner(app, identity, cmd, property)
	if err != nil {
		return nil, RuntimeError(err)
	}
	return runner, nil
}
