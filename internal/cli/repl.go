package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tollbit/cli/internal/app"
	"github.com/tollbit/cli/internal/connect"
)

// splitReplArgs splits a line into tokens; spaces separate tokens outside of double quotes.
func splitReplArgs(line string) ([]string, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, nil
	}
	var args []string
	var b strings.Builder
	inQuote := false
	escaped := false
	for _, r := range line {
		if escaped {
			b.WriteRune(r)
			escaped = false
			continue
		}
		if inQuote {
			switch r {
			case '\\':
				escaped = true
			case '"':
				inQuote = false
			default:
				b.WriteRune(r)
			}
			continue
		}
		switch r {
		case '"':
			inQuote = true
		case ' ', '\t':
			if b.Len() > 0 {
				args = append(args, b.String())
				b.Reset()
			}
		default:
			b.WriteRune(r)
		}
	}
	if inQuote {
		return nil, fmt.Errorf("unterminated \"")
	}
	if b.Len() > 0 {
		args = append(args, b.String())
	}
	return args, nil
}

type replSession struct {
	property string
	runner   *connect.Runner
	opts     connectOptions
}

func runConnectREPL(cmd *cobra.Command, factory app.Factory, opts connectOptions, property string) error {
	runner, err := newConnectRunner(cmd, factory, opts, property)
	if err != nil {
		return err
	}
	runner.Interactive = true
	if _, err := runner.LoadLaunchCatalog(cmd.Context()); err != nil {
		return RuntimeError(err)
	}

	stdin := cmd.InOrStdin()
	stdout := cmd.OutOrStdout()
	stderr := cmd.ErrOrStderr()

	connect.PrintConnectHelp(stderr, property, runner.Catalog)
	fmt.Fprintf(stderr, "tollbit interactive — type commands without the connect prefix (help, exit). Ctrl-D to quit.\n")

	session := replSession{property: property, runner: runner, opts: opts}
	rd := bufio.NewReader(stdin)
	for {
		fmt.Fprintf(stderr, "tollbit (%s) > ", property)
		line, err := rd.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				if strings.TrimSpace(line) != "" {
					if stop, code := session.runLine(cmd.Context(), line, stdout, stderr); stop {
						if code != 0 {
							return ExitError{Code: code, Err: fmt.Errorf("interactive session exited with code %d", code)}
						}
						return nil
					}
				}
				fmt.Fprintln(stderr, "exit")
				return nil
			}
			return RuntimeError(err)
		}
		line = strings.TrimRight(line, "\r\n")
		if stop, code := session.runLine(cmd.Context(), line, stdout, stderr); stop {
			if code != 0 {
				return ExitError{Code: code, Err: fmt.Errorf("interactive session exited with code %d", code)}
			}
			return nil
		}
	}
}

func (s *replSession) runLine(ctx context.Context, line string, stdout, stderr io.Writer) (stop bool, exitCode int) {
	line = strings.TrimSpace(line)
	if line == "" {
		return false, 0
	}
	parts, err := splitReplArgs(line)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return false, 0
	}
	if len(parts) == 0 {
		return false, 0
	}
	switch parts[0] {
	case "exit", "quit":
		return true, 0
	case "connect":
		fmt.Fprintln(stderr, "already in interactive session; type exit or quit to leave.")
		return false, 0
	case "help":
		if err := s.runner.PrintPropertyHelp(ctx, stdout); err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return false, 1
		}
		return false, 0
	}

	err = s.runner.Dispatch(ctx, parts, stdout, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return false, 1
	}
	return false, 0
}
