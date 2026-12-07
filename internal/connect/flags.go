package connect

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

var reservedFlags = map[string]struct{}{
	"help": {}, "body-file": {},
}

func paramFlagName(openapiName string) string {
	var b strings.Builder
	runes := []rune(openapiName)
	for i, r := range runes {
		if r == '_' {
			b.WriteByte('-')
			continue
		}
		if unicode.IsUpper(r) && i > 0 {
			prev := runes[i-1]
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
				b.WriteByte('-')
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	s := b.String()
	if _, ok := reservedFlags[s]; ok {
		return "param-" + s
	}
	return s
}

// ParsedFlags holds CLI flag values for an invocation.
type ParsedFlags struct {
	Path     map[string]string
	Query    map[string]string
	Body     map[string]any
	BodyFile string
}

// resolveFlagName accepts canonical, original schema, and legacy lowercase names.
// Exact canonical names take precedence; ambiguous aliases are rejected.
func resolveFlagName(cmd *Command, key string) (string, error) {
	if _, reserved := reservedFlags[key]; reserved {
		return key, nil
	}
	names := append([]string(nil), cmd.BodyFields...)
	for _, p := range cmd.Parameters {
		names = append(names, p.Name)
	}
	validate := func(canonical string) (string, error) {
		original := ""
		for _, name := range names {
			if paramFlagName(name) != canonical {
				continue
			}
			if original != "" && original != name {
				return "", fmt.Errorf("flag --%s maps to multiple schema fields; use --body-file for body input", canonical)
			}
			original = name
		}
		return canonical, nil
	}
	for _, name := range names {
		if paramFlagName(name) == key {
			return validate(key)
		}
	}
	match := ""
	for _, name := range names {
		legacy := strings.ToLower(strings.ReplaceAll(name, "_", "-"))
		if _, reserved := reservedFlags[legacy]; reserved {
			legacy = "param-" + legacy
		}
		if key != name && key != legacy {
			continue
		}
		canonical := paramFlagName(name)
		if match != "" && match != canonical {
			return "", fmt.Errorf("ambiguous flag --%s; use the canonical flag from --help", key)
		}
		match = canonical
	}
	if match != "" {
		return validate(match)
	}
	return key, nil
}

// ParseInvocationFlags parses --name=value and --name value flags for an operation.
func ParseInvocationFlags(cmd *Command, args []string) (ParsedFlags, []string, error) {
	var missing []string
	out := ParsedFlags{
		Path:  make(map[string]string),
		Query: make(map[string]string),
		Body:  make(map[string]any),
	}
	provided := make(map[string]string)

	for i := 0; i < len(args); {
		a := args[i]
		if a == "--help" || a == "-h" {
			return ParsedFlags{}, nil, errHelpRequested
		}
		if !strings.HasPrefix(a, "--") {
			return ParsedFlags{}, nil, fmt.Errorf("unexpected argument %q (expected --flag=value or --flag value)", a)
		}
		key, val, ok := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if !ok {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") || args[i+1] == "-h" {
				return ParsedFlags{}, nil, fmt.Errorf("flag --%s requires a value (use --%s=<value> for values beginning with --)", key, key)
			}
			i++
			val = args[i]
		}
		key, err := resolveFlagName(cmd, key)
		if err != nil {
			return ParsedFlags{}, nil, err
		}
		if key == "body-file" {
			if val == "" {
				return ParsedFlags{}, nil, fmt.Errorf("--body-file requires a path or - for stdin")
			}
			if out.BodyFile != "" {
				return ParsedFlags{}, nil, fmt.Errorf("duplicate --body-file")
			}
			out.BodyFile = val
			i++
			continue
		}
		if _, exists := provided[key]; exists {
			return ParsedFlags{}, nil, fmt.Errorf("duplicate flag --%s", key)
		}
		provided[key] = val
		i++
	}

	if out.BodyFile != "" && len(provided) > 0 {
		for k := range provided {
			if isBodyFieldFlag(cmd, k) {
				return ParsedFlags{}, nil, fmt.Errorf("--body-file is mutually exclusive with body field flags")
			}
		}
	}

	for _, p := range cmd.Parameters {
		flag := paramFlagName(p.Name)
		val, ok := provided[flag]
		if !ok {
			if p.Required {
				missing = append(missing, "--"+flag)
			}
			continue
		}
		delete(provided, flag)
		switch p.In {
		case "path":
			out.Path[p.Name] = val
		case "query":
			out.Query[p.Name] = val
		}
	}

	for k, v := range provided {
		if isBodyFieldFlag(cmd, k) {
			if err := setBodyField(cmd, out.Body, k, v); err != nil {
				return ParsedFlags{}, nil, err
			}
			continue
		}
		return ParsedFlags{}, nil, fmt.Errorf("unknown flag --%s", k)
	}

	if cmd.RequestBody && len(cmd.BodyRequired) > 0 && out.BodyFile == "" {
		for _, f := range cmd.BodyRequired {
			flag := paramFlagName(f)
			if _, ok := provided[flag]; !ok {
				if _, inBody := out.Body[f]; !inBody {
					missing = append(missing, "--"+flag)
				}
			}
		}
	}

	if len(missing) > 0 {
		return ParsedFlags{}, missing, nil
	}
	return out, nil, nil
}

func isBodyFieldFlag(cmd *Command, flag string) bool {
	if !cmd.RequestBody {
		return false
	}
	for _, f := range cmd.BodyFields {
		if paramFlagName(f) == flag {
			return true
		}
	}
	return false
}

func setBodyField(cmd *Command, body map[string]any, flagKey, val string) error {
	name, ok := bodyFieldOpenAPIName(cmd, flagKey)
	if !ok {
		name = flagKey
	}
	typed, err := coerceBodyValue(cmd.BodyFieldTypes[name], val)
	if err != nil {
		return fmt.Errorf("flag --%s: %w", flagKey, err)
	}
	if !strings.Contains(name, ".") {
		body[name] = typed
		return nil
	}
	return setBodyLeaf(body, name, typed)
}

func bodyFieldOpenAPIName(cmd *Command, flag string) (string, bool) {
	for _, f := range cmd.BodyFields {
		if paramFlagName(f) == flag {
			return f, true
		}
	}
	return "", false
}

func coerceBodyValue(schemaType, val string) (any, error) {
	switch schemaType {
	case "integer":
		n, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("expected integer, got %q", val)
		}
		return n, nil
	case "number":
		n, err := strconv.ParseFloat(val, 64)
		if err != nil {
			return nil, fmt.Errorf("expected number, got %q", val)
		}
		return n, nil
	case "boolean":
		switch strings.ToLower(val) {
		case "true", "1":
			return true, nil
		case "false", "0":
			return false, nil
		default:
			return nil, fmt.Errorf("expected boolean, got %q", val)
		}
	default:
		return val, nil
	}
}

func setBodyLeaf(body map[string]any, key string, val any) error {
	if !strings.Contains(key, ".") {
		body[key] = val
		return nil
	}
	parts := strings.Split(key, ".")
	m := body
	for i := 0; i < len(parts)-1; i++ {
		next, ok := m[parts[i]].(map[string]any)
		if !ok {
			next = make(map[string]any)
			m[parts[i]] = next
		}
		m = next
	}
	m[parts[len(parts)-1]] = val
	return nil
}

var errHelpRequested = fmt.Errorf("help requested")

func IsHelpRequested(err error) bool {
	return err == errHelpRequested
}
