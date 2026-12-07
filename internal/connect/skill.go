package connect

import (
	"bytes"
	"fmt"
	"strings"
)

const howToCallTemplate = `> **How to call:** Use ` + "`tollbit connect %s %s <command> [--flag=value ...]`" + ` to invoke any operation in this skill. Run ` + "`tollbit connect %s %s <command> --help`" + ` for the params and flags of a specific command. Flags also accept --flag value. Commands use kebab-case; original operation IDs and parameter names are accepted as aliases. Use --body-file=path or --body-file=- for JSON request bodies from a file or stdin.

`

// FormatSkill injects the how-to-call note after YAML frontmatter.
func FormatSkill(raw []byte, property, functionSlug string) []byte {
	text := string(raw)
	note := fmt.Sprintf(howToCallTemplate, property, functionSlug, property, functionSlug)
	if !strings.HasPrefix(text, "---") {
		return append([]byte(note), raw...)
	}
	// Find closing --- of frontmatter
	rest := text[3:]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return append([]byte(note), raw...)
	}
	end := 3 + idx + len("\n---")
	if end < len(text) && text[end] == '\r' {
		end++
	}
	if end < len(text) && text[end] == '\n' {
		end++
	}
	var buf bytes.Buffer
	buf.WriteString(text[:end])
	buf.WriteString("\n")
	buf.WriteString(note)
	buf.WriteString(text[end:])
	return buf.Bytes()
}
