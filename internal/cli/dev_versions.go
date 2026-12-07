package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	managefns "github.com/tollbit/cli/internal/agent-functions/manage"
	"github.com/tollbit/cli/internal/app"
	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/connect"
)

type pendingAction func(*managefns.Service, context.Context, managefns.PendingVersionRequest) (foundry.AgentFn, error)

func NewDevFunctionsCreateCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "create <slug> --openapi-spec-url <url>",
		Short: "Create an agent function with its first draft version",
		Args:  requireArgs("dev functions create", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionCreate(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	addOpenAPISpecURLFlag(cmd, &opts)
	return cmd
}

func NewDevFunctionsDraftVersionCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:     "draft-version <slug> --openapi-spec-url <url>",
		Aliases: []string{"draft-release"},
		Short:   "Start the next version of an agent function as a draft",
		Long:    "Start the next version of an agent function as a draft. The live version keeps serving agents.\nThe document's info.version must be higher than every earlier version.",
		Args:    requireArgs("dev functions draft-version", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionDraftVersion(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	addOpenAPISpecURLFlag(cmd, &opts)
	cmd.Flags().StringVar(&opts.replacesVersion, "replace", "", "pending version to discard (required when one is pending)")
	return cmd
}

func NewDevFunctionsUpdateDraftCommand(factory app.Factory) *cobra.Command {
	var opts devFunctionOptions
	cmd := &cobra.Command{
		Use:   "update-draft <slug> --openapi-spec-url <url>",
		Short: "Change the pending version's OpenAPI document",
		Long:  "Change the pending version's OpenAPI document while it is a draft, in_validation, or validated.\nEditing an in_validation or validated version returns it to in_validation and reruns the checks.\nIts info.version may stay the same or change.",
		Args:  requireArgs("dev functions update-draft", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionUpdateDraft(cmd, factory, opts, args[0])
		},
	}
	addUserAgentFlag(cmd)
	addOpenAPISpecURLFlag(cmd, &opts)
	return cmd
}

func NewDevFunctionsPendingCommand(factory app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pending <slug>",
		Short: "Show the pending version and its operations",
		Args:  requireArgs("dev functions pending", "slug"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionPending(cmd, factory, args[0])
		},
	}
	addUserAgentFlag(cmd)
	return cmd
}

func NewDevFunctionsCallPendingCommand(factory app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "call-pending [flags] <property> <slug> <version> <operation> [--flag=value ...]",
		Short: "Call an operation of the pending version, uncharged",
		Long:  "Call an operation of your own pending version, once it is validated (or later), without being charged.\nFlags for this command go before <property>; everything after <operation> goes to the operation.\nAdd --help after <operation> for its flags.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) < 4 || connect.IsHelpArg(args[3]) {
				return UsageError("dev functions call-pending requires <property> <slug> <version> <operation>")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionCallPending(cmd, factory, args[0], args[1], args[2], args[3], args[4:])
		},
	}
	addUserAgentFlag(cmd)
	cmd.Flags().SetInterspersed(false)
	return cmd
}

func NewDevFunctionsSubmitCommand(factory app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "submit <slug> <version>",
		Short: "Submit the pending version for checks, then again for TollBit review",
		Long:  "From draft, starts automated checks (in_validation). From validated, submits for TollBit review (in_verification) without rerunning checks.",
		Args:  requireArgs("dev functions submit", "slug", "version"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionPendingAction(cmd, factory, args[0], args[1], (*managefns.Service).Submit)
		},
	}
	addUserAgentFlag(cmd)
	return cmd
}

func NewDevFunctionsWithdrawCommand(factory app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "withdraw <slug> <version>",
		Short: "Discard the pending version after it was submitted",
		Long:  "Discard the pending version after it was submitted. Its info.version can't be used again.\nChange a draft with update-draft instead.",
		Args:  requireArgs("dev functions withdraw", "slug", "version"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionPendingAction(cmd, factory, args[0], args[1], (*managefns.Service).Withdraw)
		},
	}
	addUserAgentFlag(cmd)
	return cmd
}

func NewDevFunctionsReleaseCommand(factory app.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release <slug> <version>",
		Short: "Make the verified pending version live (released)",
		Long:  "Make the verified pending version live (lifecycle released). It keeps the function's stakes, and the previous live version is retired.",
		Args:  requireArgs("dev functions release", "slug", "version"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevFunctionPendingAction(cmd, factory, args[0], args[1], (*managefns.Service).Release)
		},
	}
	addUserAgentFlag(cmd)
	return cmd
}

func addOpenAPISpecURLFlag(cmd *cobra.Command, opts *devFunctionOptions) {
	cmd.Flags().StringVar(&opts.openAPISpecURL, "openapi-spec-url", "", "URL where TollBit fetches the OpenAPI YAML (required)")
}

func requireOpenAPISpecURL(cmd *cobra.Command, opts devFunctionOptions) (string, error) {
	openAPISpecURL := strings.TrimSpace(opts.openAPISpecURL)
	if openAPISpecURL == "" {
		return "", UsageError("%s requires --openapi-spec-url <url>", commandPath(cmd))
	}
	return openAPISpecURL, nil
}

func runDevFunctionCreate(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	openAPISpecURL, err := requireOpenAPISpecURL(cmd, opts)
	if err != nil {
		return err
	}
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	fn, err := service.Create(cmd.Context(), managefns.CreateRequest{
		FunctionSlug:   slug,
		OpenAPISpecURL: openAPISpecURL,
		Auth:           devFunctionAuthOptions(cmd),
		Invocation:     cmd,
	})
	if err != nil {
		return RuntimeError(err)
	}
	printAgentFn(cmd.OutOrStdout(), fn)
	return nil
}

func runDevFunctionDraftVersion(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	openAPISpecURL, err := requireOpenAPISpecURL(cmd, opts)
	if err != nil {
		return err
	}
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	fn, err := service.DraftVersion(cmd.Context(), managefns.DraftVersionRequest{
		FunctionSlug:    slug,
		OpenAPISpecURL:  openAPISpecURL,
		ReplacesVersion: opts.replacesVersion,
		Auth:            devFunctionAuthOptions(cmd),
		Invocation:      cmd,
	})
	if err != nil {
		return RuntimeError(err)
	}
	printAgentFn(cmd.OutOrStdout(), fn)
	return nil
}

func runDevFunctionUpdateDraft(cmd *cobra.Command, factory app.Factory, opts devFunctionOptions, slug string) error {
	openAPISpecURL, err := requireOpenAPISpecURL(cmd, opts)
	if err != nil {
		return err
	}
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	fn, err := service.UpdateDraft(cmd.Context(), managefns.UpdateDraftRequest{
		FunctionSlug:   slug,
		OpenAPISpecURL: openAPISpecURL,
		Auth:           devFunctionAuthOptions(cmd),
		Invocation:     cmd,
	})
	if err != nil {
		return RuntimeError(err)
	}
	printAgentFn(cmd.OutOrStdout(), fn)
	return nil
}

func runDevFunctionPending(cmd *cobra.Command, factory app.Factory, slug string) error {
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	pending, err := service.Pending(cmd.Context(), managefns.PendingRequest{
		FunctionSlug: slug,
		Auth:         devFunctionAuthOptions(cmd),
		Invocation:   cmd,
	})
	if err != nil {
		return RuntimeError(err)
	}
	printPendingVersion(cmd.OutOrStdout(), slug, pending)
	return nil
}

func runDevFunctionCallPending(cmd *cobra.Command, factory app.Factory, property, slug, version, operation string, operationArgs []string) error {
	property, err := foundry.ParsePropertyHost(property)
	if err != nil {
		return UsageError("dev functions call-pending: %s", err.Error())
	}
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	return RuntimeError(service.CallPending(cmd.Context(), managefns.CallPendingRequest{
		Property:      property,
		FunctionSlug:  slug,
		Version:       version,
		Operation:     operation,
		OperationArgs: operationArgs,
		CommandPrefix: strings.Join([]string{commandPath(cmd), property, slug, version}, " "),
		Auth:          devFunctionAuthOptions(cmd),
		Invocation:    cmd,
	}, cmd.OutOrStdout(), cmd.ErrOrStderr()))
}

func runDevFunctionPendingAction(cmd *cobra.Command, factory app.Factory, slug, version string, action pendingAction) error {
	service, err := devFunctionService(cmd, factory)
	if err != nil {
		return RuntimeError(err)
	}
	fn, err := action(service, cmd.Context(), managefns.PendingVersionRequest{
		FunctionSlug: slug,
		Version:      version,
		Auth:         devFunctionAuthOptions(cmd),
		Invocation:   cmd,
	})
	if err != nil {
		return RuntimeError(err)
	}
	printAgentFn(cmd.OutOrStdout(), fn)
	return nil
}

func printAgentFn(w io.Writer, fn foundry.AgentFn) {
	fmt.Fprintf(w, "Function: %s\n", fn.Slug)
	if strings.TrimSpace(fn.Name) != "" {
		fmt.Fprintf(w, "Name: %s\n", fn.Name)
	}
	fmt.Fprintf(w, "Status: %s\n", fn.StatusSummary)
	if fn.ArchivedAt != nil {
		fmt.Fprintf(w, "Archived: %s\n", fn.ArchivedAt.Format(timeFormatRFC3339))
	}
	if fn.SuspendedAt != nil {
		fmt.Fprintf(w, "Suspended: %s\n", fn.SuspendedAt.Format(timeFormatRFC3339))
	}
	printAgentFnVersion(w, "Live version", fn.LiveVersion)
	printAgentFnVersion(w, "Pending version", fn.PendingVersion)
}

func printAgentFnVersion(w io.Writer, label string, version *foundry.AgentFnVersion) {
	if version == nil {
		fmt.Fprintf(w, "%s: none\n", label)
		return
	}
	fmt.Fprintf(w, "%s: %s\n", label, version.Version)
	fmt.Fprintf(w, "  Lifecycle: %s\n", version.Lifecycle)
	fmt.Fprintf(w, "  OpenAPI spec URL: %s\n", version.OpenAPISpecURL)
	if len(version.ValidationErrors) > 0 {
		fmt.Fprintln(w, "  Validation errors:")
		for _, problem := range version.ValidationErrors {
			fmt.Fprintf(w, "    %s %s: %s\n", problem.Path, problem.Code, problem.Message)
		}
	}
}

func printAgentFnList(w io.Writer, fns foundry.AgentFnList) {
	if len(fns.Functions) == 0 {
		fmt.Fprintln(w, "No functions found.")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "FUNCTION SLUG\tNAME\tSTATUS\tLIVE\tPENDING\tSUSPENDED\tARCHIVED")
	for _, fn := range fns.Functions {
		live, pending, suspended, archived := "none", "none", "", ""
		if fn.LiveVersion != nil {
			live = fn.LiveVersion.Version
		}
		if fn.PendingVersion != nil {
			pending = pendingVersionLabel(fn.PendingVersion.Version, fn.PendingVersion.Lifecycle)
		}
		if fn.ArchivedAt != nil {
			archived = fn.ArchivedAt.Format(timeFormatRFC3339)
		}
		if fn.SuspendedAt != nil {
			suspended = fn.SuspendedAt.Format(timeFormatRFC3339)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", fn.Slug, fn.Name, fn.StatusSummary, live, pending, suspended, archived)
	}
	_ = tw.Flush()
}

func printPendingVersion(w io.Writer, slug string, pending managefns.PendingVersion) {
	printAgentFnVersion(w, "Pending version", &pending.AgentFnVersion)
	serverURL := pending.ServerURL
	if serverURL == "" {
		serverURL = "none"
	}
	fmt.Fprintf(w, "Server: %s\n\n", serverURL)
	if len(pending.Operations) == 0 {
		fmt.Fprintln(w, "No operations with x-tollbit.price.")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "OPERATION\tPRICE\tSUMMARY")
	for _, operation := range pending.Operations {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", operation.Name, connect.FormatPricePerCall(operation.Price), strings.Join(strings.Fields(operation.Summary), " "))
	}
	_ = tw.Flush()
	fmt.Fprintf(w, "\nOnce validated, call one: tollbit dev functions call-pending <property> %s %s <operation> --help\n", slug, pending.Version)
}

func pendingVersionLabel(version, lifecycle string) string {
	if lifecycle == "" {
		return version
	}
	return version + " (" + lifecycle + ")"
}
