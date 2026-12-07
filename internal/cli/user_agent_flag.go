package cli

import "github.com/spf13/cobra"

// addUserAgentFlag registers --user-agent on agent-functions commands. It
// overrides the saved agent profile's user agent for one call; switch agent
// profiles with `tollbit auth set`.
func addUserAgentFlag(cmd *cobra.Command) {
	cmd.Flags().String("user-agent", "", "user agent for request")
}
