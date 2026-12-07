package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tollbit/cli/internal/version"
	"github.com/tollbit/cli/skill"
)

func TestRunGuideInstallWritesFunctionDevSkillUnderSkillName(t *testing.T) {
	parentSkillsDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"guide", "--skill", "function-dev", "--install", parentSkillsDir}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr=%q)", code, stderr.String())
	}
	wantPath := filepath.Join(parentSkillsDir, "tollbit-agent-function-dev", "SKILL.md")
	got, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("read installed skill at %s: %v", wantPath, err)
	}
	if string(got) != renderedFunctionDevSkill(t) {
		t.Fatal("installed function-dev skill differs from the rendered bundled skill")
	}
}

func TestRunGuideOutputsFunctionDevSkill(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := executeTestCommand([]string{"guide", "--skill", "function-dev"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got %q", stderr.String())
	}

	if stdout.String() != renderedFunctionDevSkill(t) {
		t.Fatalf("guide output differs from the function-dev skill rendered with version %s", version.Version)
	}
}

func TestRunGuideSkillNamesSelectBundledSkills(t *testing.T) {
	devSkill := renderedFunctionDevSkill(t)
	for _, name := range []string{"function-dev", "tollbit-agent-function-dev"} {
		var stdout, stderr bytes.Buffer
		if code := executeTestCommand([]string{"guide", "--skill", name}, nil, &stdout, &stderr); code != 0 {
			t.Fatalf("--skill %s: expected exit code 0, got %d stderr=%q", name, code, stderr.String())
		}
		if stdout.String() != devSkill {
			t.Fatalf("--skill %s: expected the function-dev skill", name)
		}
	}
	for _, name := range []string{"cli", "tollbit-cli"} {
		var stdout, stderr bytes.Buffer
		if code := executeTestCommand([]string{"guide", "--skill", name}, nil, &stdout, &stderr); code != 0 {
			t.Fatalf("--skill %s: expected exit code 0, got %d stderr=%q", name, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "name: tollbit-cli") || strings.Contains(stdout.String(), "{{") {
			t.Fatalf("--skill %s: expected the rendered tollbit-cli skill, got %q", name, stdout.String())
		}
	}
}

func TestRunHelpPointsAtFunctionDevSkill(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := executeTestCommand([]string{"help"}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if !strings.Contains(stdout.String(), "tollbit guide --skill function-dev") {
		t.Fatalf("root help should point at the function-dev skill, got %q", stdout.String())
	}
}

func TestGuideHelpAndUnknownSkillErrorCoverEveryBundledSkill(t *testing.T) {
	var help, helpErr bytes.Buffer
	if code := executeTestCommand([]string{"guide", "--help"}, nil, &help, &helpErr); code != 0 {
		t.Fatalf("expected exit code 0, got %d stderr=%q", code, helpErr.String())
	}
	var stdout, unknown bytes.Buffer
	if code := executeTestCommand([]string{"guide", "--skill", "nope"}, nil, &stdout, &unknown); code != 2 {
		t.Fatalf("expected usage exit code 2, got %d", code)
	}

	for _, option := range skill.Options() {
		if line := "Use `--skill " + option.Value + "`"; !strings.Contains(help.String(), line) {
			t.Errorf("guide help has no line for %s: %q", option.Value, help.String())
		}
		if !strings.Contains(unknown.String(), option.Value) {
			t.Errorf("unknown-skill error does not list %s: %q", option.Value, unknown.String())
		}
	}
}

// renderedFunctionDevSkill renders the bundled function-dev skill the way
// `tollbit guide` does.
func renderedFunctionDevSkill(t *testing.T) string {
	t.Helper()
	out, err := skill.Render("function-dev", skill.Auth{})
	if err != nil {
		t.Fatalf("render function-dev skill: %v", err)
	}
	return out
}
