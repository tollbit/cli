package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"strings"

	"github.com/tollbit/cli/internal/errorsx/problemjson"
	"github.com/tollbit/cli/internal/installmethod"
)

// ExitCodeAuthorizationPending signals that a detached authorization flow was
// started or is still awaiting end-user browser consent.
const ExitCodeAuthorizationPending = 3

type ExitError struct {
	Code int
	Err  error
}

func (e ExitError) Error() string {
	return e.Err.Error()
}

func (e ExitError) Unwrap() error {
	return e.Err
}

func UsageError(format string, args ...any) error {
	return ExitError{Code: 2, Err: fmt.Errorf(format, args...)}
}

func RuntimeError(err error) error {
	if err == nil {
		return nil
	}
	return ExitError{Code: 1, Err: err}
}

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	if strings.HasPrefix(err.Error(), "unknown command") {
		return 2
	}
	return 1
}

// RenderError returns the user-facing message for a command error. Backend
// "CLI update required" rejections are rewritten into an update instruction
// matching this binary's install method, and "entitlement required" rejections
// gain instructions for obtaining the entitlement; everything else renders
// as-is, plus a pointer to `tollbit doctor` when the cause is likely this
// machine rather than TollBit.
func RenderError(err error) string {
	var problem problemjson.Problem
	if errors.As(err, &problem) {
		switch {
		case problem.IsCLIUpdateRequired():
			minimum, _ := problem.StringProperty("minimumVersion")
			latest, _ := problem.StringProperty("latestVersion")
			return installmethod.RequiredInstructions(installmethod.Detect(), minimum, latest)
		case problem.IsEntitlementRequired():
			return renderEntitlementRequired(err, problem)
		case problem.IsFunctionArchived():
			return renderFunctionArchived(err, problem)
		}
		if version, _ := problem.StringProperty("pendingVersion"); version != "" {
			lifecycle, _ := problem.StringProperty("pendingLifecycle")
			return err.Error() + "\nPending version: " + pendingVersionLabel(version, lifecycle)
		}
	}
	if suggestsDoctor(err) {
		return err.Error() + "\n" + doctorHint
	}
	return err.Error()
}

// renderFunctionArchived names the command that unarchives the function. The
// server's detail already says to unarchive it; unarchiving is the owner's
// call because it doesn't bring back the stakes the archive removed.
func renderFunctionArchived(err error, problem problemjson.Problem) string {
	slug, _ := problem.StringProperty("slug")
	if slug == "" {
		slug = "<slug>"
	}
	return err.Error() + "\nCheck with the user before unarchiving: tollbit dev functions unarchive " + slug
}

const doctorHint = "Run `tollbit doctor` to check this machine's network, proxy and directories."

// suggestsDoctor reports whether err came from the transport (DNS, proxy,
// TLS, timeout) or the file system refusing a write; HTTP responses from
// TollBit, cancellations and usage errors do not qualify.
func suggestsDoctor(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	var urlErr *url.Error
	return errors.As(err, &urlErr) || errors.Is(err, fs.ErrPermission)
}

// renderEntitlementRequired keeps the original error line and, when accepting
// terms grants the entitlement, adds the server's terms_url. Otherwise the
// server's detail already says to contact TollBit, so the CLI adds that only
// when the problem has no detail.
func renderEntitlementRequired(err error, problem problemjson.Problem) string {
	var b strings.Builder
	b.WriteString(err.Error())
	if termsURL, _ := problem.StringProperty("terms_url"); termsURL != "" {
		b.WriteString("\nRelay ONLY this URL to the end user. The end user must open it in their browser, sign in, and accept the terms:\n")
		b.WriteString(termsURL)
		b.WriteString("\n\nAfter the end user accepts the terms, re-run the command.")
		return b.String()
	}
	if problem.Detail == nil || *problem.Detail == "" {
		b.WriteString("\nContact TollBit to enable it for your organization.")
	}
	return b.String()
}
