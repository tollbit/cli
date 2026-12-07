package connect

import (
	"context"
	"fmt"
	"io"
)

type OperationCall struct {
	Function *ResolvedFunction
	Command  *Command
	Args     []string
	Help     OperationHelpOptions
	Mint     func(ctx context.Context, operationID string) (string, error)
}

func (c OperationCall) Run(ctx context.Context, stdout, stderr io.Writer) error {
	if TailIsOnlyHelp(c.Args) {
		PrintOperationHelp(stdout, c.Function, c.Command, c.Help)
		return nil
	}

	flags, missing, err := ParseInvocationFlags(c.Command, c.Args)
	if err != nil {
		if IsHelpRequested(err) {
			PrintOperationHelp(stdout, c.Function, c.Command, c.Help)
			return nil
		}
		return err
	}
	if len(missing) > 0 {
		PrintMissingFlags(stderr, missing)
		PrintOperationHelp(stderr, c.Function, c.Command, c.Help)
		return fmt.Errorf("missing required parameters")
	}

	if c.Function.ServerURL == "" {
		return fmt.Errorf("%s's OpenAPI document has no server URL", c.Function.Item.FunctionSlug)
	}

	token, err := c.Mint(ctx, c.Command.OperationID)
	if err != nil {
		return err
	}

	invokeReq, err := BuildInvokeRequest(c.Function.ServerURL, c.Command, flags, token, c.Function.Property)
	if err != nil {
		return err
	}

	code, err := DoInvoke(ctx, invokeReq, stdout)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("invocation failed")
	}
	return nil
}
