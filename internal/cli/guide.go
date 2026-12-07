package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/tollbit/cli/internal/agentauth"
	"github.com/tollbit/cli/internal/app"
	"github.com/tollbit/cli/skill"
)

type guideOptions struct {
	installPath string
	skill       string
}

func NewGuideCommand(factory app.Factory) *cobra.Command {
	var opts guideOptions
	cmd := &cobra.Command{
		Use:   "guide",
		Short: "Print or install bundled agent skills",
		Long:  skill.GuideHelp(),
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return UsageError("guide does not accept positional arguments")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGuide(cmd, factory, opts)
		},
	}
	cmd.Flags().StringVar(&opts.installPath, "install", "", "install guide to <skills-dir>/<skill-name>/SKILL.md")
	cmd.Flags().StringVar(&opts.skill, "skill", skill.DefaultValue, skill.FlagUsage())
	return cmd
}

func runGuide(cmd *cobra.Command, factory app.Factory, opts guideOptions) error {
	var auth skill.Auth
	if skill.NeedsAuth(opts.skill) {
		var err error
		if auth, err = guideAuth(cmd, factory); err != nil {
			return RuntimeError(err)
		}
	}
	markdown, err := skill.Render(opts.skill, auth)
	if errors.Is(err, skill.ErrUnknown) {
		return UsageError("%s", err.Error())
	}
	if err != nil {
		return RuntimeError(err)
	}
	if opts.installPath == "" {
		fmt.Fprint(cmd.OutOrStdout(), markdown)
		return nil
	}

	installed, err := skill.Install(opts.installPath, markdown)
	if err != nil {
		return RuntimeError(err)
	}
	if installed.Overwrote {
		fmt.Fprintf(cmd.ErrOrStderr(), "overwrote existing SKILL.md at %s\n", installed.Path)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "installed SKILL.md at %s\n", installed.Path)
	return nil
}

// guideAuth resolves the consent strategies this CLI is configured with.
func guideAuth(cmd *cobra.Command, factory app.Factory) (skill.Auth, error) {
	application, err := appForCommand(factory, cmd)
	if err != nil {
		return skill.Auth{}, err
	}
	local, err := application.ConsentStrategy(agentauth.ConsentMethod(factory.Config.Auth.Consent.Strategy.Local))
	if err != nil {
		return skill.Auth{}, err
	}
	remote, err := application.ConsentStrategy(agentauth.ConsentMethod(factory.Config.Auth.Consent.Strategy.Remote))
	if err != nil {
		return skill.Auth{}, err
	}
	return skill.Auth{Local: local, Remote: remote}, nil
}
