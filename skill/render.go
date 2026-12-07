package skill

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"

	"github.com/tollbit/cli/internal/agentauth"
	"github.com/tollbit/cli/internal/version"
)

// authSkillDir is the only bundled skill that has auth details rendered into it.
const authSkillDir = "tollbit-cli"

type (
	// Auth holds the consent strategies a skill's auth details describe.
	Auth struct {
		Local  agentauth.ConsentStrategy
		Remote agentauth.ConsentStrategy
	}

	templateData struct {
		Version string
	}

	authTemplateData struct {
		templateData
		AuthInstructions   string
		AuthCompleteInputs string
		AuthRenderedFooter string
	}
)

// NeedsAuth reports whether Render needs an Auth for a `--skill` value.
func NeedsAuth(value string) bool {
	return Dir(value) == authSkillDir
}

// Render returns the skill a `--skill` value selects, rendered for this CLI's
// version. auth is only read when NeedsAuth reports true for value. A value
// that selects no skill gives an error wrapping ErrUnknown.
func Render(value string, auth Auth) (string, error) {
	markdown, err := markdownForValue(value)
	if err != nil {
		return "", err
	}
	base := templateData{Version: version.Version}
	if !NeedsAuth(value) {
		return renderTemplate(Dir(value), markdown, base)
	}
	return renderTemplate(authSkillDir, markdown, authTemplateData{
		templateData:       base,
		AuthInstructions:   authInstructions(auth.Local.Guidance(), auth.Remote.Guidance()),
		AuthCompleteInputs: completeInputs(auth.Local, auth.Remote),
		AuthRenderedFooter: fmt.Sprintf("Auth instructions rendered for local=%s, remote=%s; re-run `tollbit guide --install <SKILLS_DIR>` if the CLI's auth configuration changes.", auth.Local.Method(), auth.Remote.Method()),
	})
}

// renderTemplate renders a bundled skill; every skill takes at least
// {{ .Version }} (the CLI version) for its frontmatter.
func renderTemplate(name, markdown string, data any) (string, error) {
	tmpl, err := template.New(name + "-skill").Parse(markdown)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, data); err != nil {
		return "", err
	}
	return out.String(), nil
}

func authInstructions(local, remote agentauth.ConsentGuidance) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Configured local flow: %s\n\n", local.FlowLabel)
	fmt.Fprintf(&b, "- %s\n", local.LoginInstructions)
	fmt.Fprintf(&b, "- %s\n\n", local.CompleteInstructions)
	fmt.Fprintf(&b, "Configured remote flow: %s\n\n", remote.FlowLabel)
	fmt.Fprintf(&b, "- %s\n", remote.LoginInstructions)
	fmt.Fprintf(&b, "- %s", remote.CompleteInstructions)
	if len(remote.Troubleshooting) > 0 {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, "Remote troubleshooting:")
		for _, row := range remote.Troubleshooting {
			fmt.Fprintf(&b, "- `%s`: %s; %s.\n", row.Symptom, row.Meaning, row.Action)
		}
	}
	return strings.TrimSpace(b.String())
}

func completeInputs(local, remote agentauth.ConsentStrategy) string {
	labels := make([]string, 0, 2)
	if local.SupportsDetachedCompletion() {
		labels = append(labels, "local: "+local.Guidance().CompleteArgsLabel)
	}
	if remote.SupportsDetachedCompletion() {
		label := remote.Guidance().CompleteArgsLabel
		if len(labels) > 0 {
			label = "remote: " + label
		}
		labels = append(labels, label)
	}
	if len(labels) == 0 {
		return "not used"
	}
	return strings.Join(labels, " / ")
}
