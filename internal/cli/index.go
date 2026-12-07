package cli

import (
	"github.com/spf13/cobra"
	"github.com/tollbit/cli/internal/app"
)

func NewCommandTree(factory app.Factory) *cobra.Command {
	rootCmd := NewRootCommand(factory)
	factory.Process.SetStderr(rootCmd.ErrOrStderr)
	rootCmd.AddCommand(
		NewAuthCommand(factory),
		NewConnectCommand(factory),
		NewContentCommand(factory),
		NewDevCommand(factory),
		NewFeedbackCommand(factory),
		NewListFnsCommand(factory),
		NewSearchCommand(factory),
		NewRuntimeCommand(factory),
		NewGuideCommand(factory),
		NewDoctorCommand(factory),
		NewVersionCommand(),
	)
	if factory.Config.Analytics.Enabled {
		rootCmd.AddCommand(NewAnalyticsCommand(factory))
	}
	return rootCmd
}
