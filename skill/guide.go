package skill

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// ErrUnknown is wrapped by the error for a `--skill` value that selects no
// bundled skill.
var ErrUnknown = errors.New("unknown guide skill")

// DefaultValue is the `--skill` value that `tollbit guide` uses when the flag
// is not set.
const DefaultValue = "cli"

// Option is how `tollbit guide --skill` offers a bundled skill.
type Option struct {
	// Value is the `--skill` value that selects the skill.
	Value string
	// Description says what the skill is for. It finishes the sentence "Use
	// this skill for".
	Description string
}

//go:embed */SKILL.md
var skills embed.FS

// shortOptions holds the short `--skill` value and description of a bundled
// skill, by skill directory. A directory with no entry is selected by its own
// name, so a new skill needs no entry to work.
var shortOptions = map[string]Option{
	"tollbit-cli":                {Value: DefaultValue, Description: "using the TollBit CLI, including existing agent functions"},
	"tollbit-analytics":          {Value: "analytics", Description: "querying your organization's site analytics"},
	"tollbit-agent-function-dev": {Value: "function-dev", Description: "building agent functions"},
}

// Names returns the directory name of every skill this package embeds, which
// `tollbit guide --skill` accepts. The Claude plugin ships each one
// (internal/generator/plugin) and `tollbit doctor` reports each one.
func Names() []string {
	// Glob only fails on a malformed pattern, and this one is constant.
	paths, _ := fs.Glob(skills, "*/SKILL.md")
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, path.Dir(p))
	}
	return names
}

// Options returns every bundled skill as `--skill` offers it: the default
// first, then the rest in alphabetical order.
func Options() []Option {
	names := Names()
	options := make([]Option, 0, len(names))
	for _, name := range names {
		options = append(options, Option{Value: Value(name), Description: shortOptions[name].Description})
	}
	slices.SortFunc(options, func(a, b Option) int {
		if a.Value == DefaultValue {
			return -1
		}
		if b.Value == DefaultValue {
			return 1
		}
		return strings.Compare(a.Value, b.Value)
	})
	return options
}

// Value is the `--skill` value to show for the skill in the directory name.
func Value(name string) string {
	if option, ok := shortOptions[name]; ok {
		return option.Value
	}
	return name
}

// Dir is the skill directory a `--skill` value selects.
func Dir(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	for dir, option := range shortOptions {
		if option.Value == normalized {
			return dir
		}
	}
	return normalized
}

// GuideHelp is the `tollbit guide` help text, with a line for every bundled
// skill.
func GuideHelp() string {
	var b strings.Builder
	b.WriteString("Print or install bundled skills for agent harnesses.\n")
	for _, option := range Options() {
		fmt.Fprintf(&b, "\nUse `--skill %s`", option.Value)
		if option.Value == DefaultValue {
			b.WriteString(" (the default)")
		}
		if option.Description != "" {
			b.WriteString(" for " + option.Description)
		}
		b.WriteString(".")
	}
	return b.String()
}

// FlagUsage is the usage text of the `tollbit guide --skill` flag.
func FlagUsage() string {
	return "bundled skill to print or install: " + strings.Join(values(), ", ")
}

// markdownForValue returns the SKILL.md of the skill a `--skill` value selects.
func markdownForValue(value string) (string, error) {
	markdown, err := Markdown(Dir(value))
	if err != nil {
		all := values()
		last := len(all) - 1
		return "", fmt.Errorf("%w %q; expected %s or %s", ErrUnknown, value, strings.Join(all[:last], ", "), all[last])
	}
	return markdown, nil
}

// values returns the `--skill` value of every bundled skill, in Options order.
func values() []string {
	options := Options()
	all := make([]string, 0, len(options))
	for _, option := range options {
		all = append(all, option.Value)
	}
	return all
}

// Markdown returns the SKILL.md of the skill in the directory name, one of
// Names.
func Markdown(name string) (string, error) {
	data, err := skills.ReadFile(path.Join(name, "SKILL.md"))
	if err != nil {
		return "", err
	}
	return string(data), nil
}
