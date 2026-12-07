package cli

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/tollbit/cli/internal/cli/globalflags"
	"github.com/tollbit/cli/internal/client/foundry"
)

// parseConnectInvocation splits raw connect args (after "connect") into property and tail.
// Before PROPERTY it accepts --user-agent, --help/-h and active global config flags.
// Connect-level --help before PROPERTY requests connect command help.
// --help after PROPERTY is left in tail for dispatch (function/functions help).
func parseConnectInvocation(cmd *cobra.Command, args []string, opts *connectOptions) (property string, tail []string, connectHelp bool, err error) {
	var positional []string
	parsedProperty := false
	for i := 0; i < len(args); i++ {
		if parsedProperty {
			positional = append(positional, args[i:]...)
			break
		}
		a := args[i]
		if consumed, next, err := consumeConnectConfigFlag(cmd, args, i); consumed || err != nil {
			if err != nil {
				return "", nil, false, err
			}
			i = next
			continue
		}
		switch a {
		case "--help", "-h":
			if len(positional) == 0 {
				connectHelp = true
				continue
			}
			positional = append(positional, a)
		case "--user-agent":
			if i+1 >= len(args) {
				return "", nil, false, UsageError("connect: --user-agent requires a value")
			}
			userAgent := strings.TrimSpace(args[i+1])
			opts.userAgent = &userAgent
			i++
		default:
			if value, ok := strings.CutPrefix(a, "--user-agent="); ok {
				userAgent := strings.TrimSpace(value)
				opts.userAgent = &userAgent
				continue
			}
			if strings.HasPrefix(a, "-") {
				return "", nil, false, UsageError("connect: unknown flag %q", a)
			}
			positional = append(positional, a)
			parsedProperty = true
		}
	}
	if connectHelp && len(positional) == 0 {
		return "", nil, true, nil
	}
	if len(positional) < 1 {
		return "", nil, false, UsageError("connect: property is required\nusage: tollbit connect <property>")
	}
	property, err = foundry.ParsePropertyHost(positional[0])
	if err != nil {
		return "", nil, false, UsageError("connect: %s", err.Error())
	}
	tail = positional[1:]
	return property, tail, false, nil
}

func consumeConnectConfigFlag(cmd *cobra.Command, args []string, i int) (bool, int, error) {
	if cmd == nil {
		return false, i, nil
	}
	name, value, hasInlineValue, ok := splitLongFlag(args[i])
	if !ok || !isConfigFlag(name) {
		return false, i, nil
	}
	if !hasInlineValue {
		if globalflags.ConfigFlagTakesValue(name) {
			if i+1 >= len(args) {
				return true, i, UsageError("connect: --%s requires a value", name)
			}
			value = args[i+1]
			i++
		} else {
			value = "true"
		}
	}
	if err := cmd.Root().PersistentFlags().Set(name, value); err != nil {
		return true, i, UsageError("connect: invalid --%s: %s", name, err.Error())
	}
	return true, i, nil
}

func splitLongFlag(arg string) (name, value string, hasValue bool, ok bool) {
	if !strings.HasPrefix(arg, "--") {
		return "", "", false, false
	}
	name = strings.TrimPrefix(arg, "--")
	if name == "" {
		return "", "", false, false
	}
	if before, after, found := strings.Cut(name, "="); found {
		return before, after, true, true
	}
	return name, "", false, true
}

func isConfigFlag(name string) bool {
	return globalflags.IsConfigFlag(name)
}
