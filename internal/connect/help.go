package connect

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/tollbit/cli/internal/client/foundry"
)

type baseCommand struct {
	Usage       string
	Description string
}

var connectBaseCommands = []baseCommand{
	{Usage: "help", Description: "Show available commands and functions at this property"},
	{Usage: "functions", Description: "Browse available functions (up to 50)"},
	{Usage: `functions "<intent>"`, Description: "Search functions by describing your task (up to 10)"},
}

// PrintConnectHelp writes property launch / connect help content.
func PrintConnectHelp(w io.Writer, property string, catalog foundry.AgentFunctionList) {
	fmt.Fprintf(w, "%s\n\n", property)
	fmt.Fprintln(w, "Available commands:")
	printAlignedHelpRows(w, baseCommandRows(connectBaseCommands))
	fmt.Fprintln(w, "\nFunctions available here (more may be available):")
	fmt.Fprintf(w, "Browse functions: tollbit connect %s functions\n\n", property)
	if len(catalog.Functions) == 0 {
		fmt.Fprintln(w, "  (none yet — use functions to discover functions at this property)")
		return
	}
	printAlignedHelpRows(w, functionCatalogRows(catalog.Functions))
}

func baseCommandRows(cmds []baseCommand) []helpRow {
	rows := make([]helpRow, len(cmds))
	for i, cmd := range cmds {
		rows[i] = helpRow{name: cmd.Usage, detail: cmd.Description}
	}
	return rows
}

func functionCatalogRows(functions []foundry.AgentFunctionItem) []helpRow {
	rows := make([]helpRow, len(functions))
	for i, fn := range functions {
		name := strings.TrimSpace(fn.FunctionSlug)
		if name == "" {
			name = strings.TrimSpace(fn.Name)
		}
		rows[i] = helpRow{name: name, detail: strings.TrimSpace(fn.Description)}
	}
	return rows
}

// FormatFunctionLine returns a single function entry (slug - description).
func FormatFunctionLine(fn foundry.AgentFunctionItem) string {
	rows := functionCatalogRows([]foundry.AgentFunctionItem{fn})
	var buf strings.Builder
	printAlignedHelpRows(&buf, rows)
	return strings.TrimRight(buf.String(), "\n")
}

// PrintLaunch is an alias for PrintConnectHelp.
func PrintLaunch(w io.Writer, property string, list foundry.AgentFunctionList) {
	PrintConnectHelp(w, property, list)
}

// PrintListFnsHelp writes usage for the functions command.
// property is optional; when set, examples use connect-scoped invocation.
func PrintListFnsHelp(w io.Writer, property string) {
	fmt.Fprintln(w, "Find callable functions at a property.")
	fmt.Fprintln(w, "  No argument: browse available functions (up to 50).")
	fmt.Fprintln(w, "  Intent argument: search by describing your task (up to 10 by default).")
	fmt.Fprintln(w, "  Put a multi-word intent in quotes.")
	fmt.Fprintln(w, "\nExamples:")
	if property != "" {
		fmt.Fprintln(w, "  # Browse")
		fmt.Fprintf(w, "  tollbit connect %s functions\n", property)
		fmt.Fprintln(w, "  # Search")
		fmt.Fprintf(w, "  tollbit connect %s functions \"convert html to markdown\"\n", property)
		fmt.Fprintln(w, "  # Help")
		fmt.Fprintf(w, "  tollbit connect %s functions --help\n", property)
	} else {
		fmt.Fprintln(w, "  # Browse")
		fmt.Fprintln(w, "  tollbit functions --property example.com")
		fmt.Fprintln(w, "  # Search")
		fmt.Fprintln(w, "  tollbit functions \"convert html to markdown\" --property example.com")
	}
	fmt.Fprintln(w, "\nTo choose a result limit, use the top-level command:")
	exampleProperty := property
	if exampleProperty == "" {
		exampleProperty = "example.com"
	}
	fmt.Fprintf(w, "  tollbit functions \"convert html to markdown\" --property %s --limit 20\n", exampleProperty)
	fmt.Fprintln(w, "\nResults: functionSlug - description")
	fmt.Fprintln(w, "Use a returned function slug to see its operations:")
	fmt.Fprintf(w, "  tollbit connect %s <function-slug> --help\n", exampleProperty)
	fmt.Fprintln(w, "\nTop-level command flags:")
	fmt.Fprintln(w, "  --property string     property hostname (required)")
	fmt.Fprintln(w, "  --limit int           maximum results, 1-50 (default: 50 browse / 10 search)")
	fmt.Fprintln(w, "  --user-agent string   agent user agent for token request")
	fmt.Fprintln(w, "\nMore help: tollbit functions --help")
}

// IsHelpArg reports whether an argument requests help.
func IsHelpArg(arg string) bool {
	switch strings.Trim(strings.TrimSpace(arg), `"'`) {
	case "help", "-h", "--help":
		return true
	default:
		return false
	}
}

// IsListFnsHelpArg is an alias for IsHelpArg.
func IsListFnsHelpArg(arg string) bool {
	return IsHelpArg(arg)
}

// FormatPricePerCall formats x-tollbit.price for display (e.g. $0.05 USD per call, or free).
func FormatPricePerCall(p PricePerCall) string {
	if p.PriceMicros == 0 {
		return "free"
	}
	currency := strings.TrimSpace(p.Currency)
	if currency == "" {
		currency = "USD"
	}
	return fmt.Sprintf("%s %s per call", formatDollarAmount(p.PriceMicros), currency)
}

func formatDollarAmount(micros int64) string {
	if micros == 0 {
		return "$0"
	}
	const microPerDollar int64 = 1_000_000
	whole := micros / microPerDollar
	frac := micros % microPerDollar
	if frac == 0 {
		return fmt.Sprintf("$%d", whole)
	}
	amount := fmt.Sprintf("$%d.%06d", whole, frac)
	return strings.TrimRight(strings.TrimRight(amount, "0"), ".")
}

// TailIsOnlyHelp reports whether tail args are exclusively help flags.
func TailIsOnlyHelp(tail []string) bool {
	if len(tail) == 0 {
		return false
	}
	for _, a := range tail {
		if !IsHelpArg(a) {
			return false
		}
	}
	return true
}

// PrintFunctionHelp writes function-level help to stdout.
func PrintFunctionHelp(w io.Writer, property string, resolved *ResolvedFunction) {
	fn := resolved.Item
	fmt.Fprintf(w, "Function: %s (%s)\n", fn.Name, fn.FunctionSlug)
	if fn.Description != "" {
		fmt.Fprintf(w, "Description: %s\n", fn.Description)
	}
	if resolved.DocGuidance != "" {
		fmt.Fprintf(w, "\n%s\n", resolved.DocGuidance)
	}
	fmt.Fprintln(w)
	printAlignedHelpRows(w, functionCommandRows(resolved.Commands))
}

func functionCommandRows(commands []Command) []helpRow {
	rows := []helpRow{{
		name:   "skill",
		detail: "fetch SKILL.md for this function",
	}}
	for _, cmd := range commands {
		detail := strings.TrimSpace(cmd.Summary)
		if detail == "" {
			detail = strings.TrimSpace(cmd.Description)
		}
		rows = append(rows, helpRow{
			name:   cmd.Name,
			detail: detail,
			suffix: FormatPricePerCall(cmd.Price),
		})
	}
	return rows
}

type helpRow struct {
	name   string
	detail string
	suffix string
}

func printAlignedHelpRows(w io.Writer, rows []helpRow) {
	width := 0
	for _, row := range rows {
		if n := len(row.name); n > width {
			width = n
		}
	}
	for _, row := range rows {
		switch {
		case row.detail == "" && row.suffix == "":
			fmt.Fprintln(w, row.name)
		case row.detail == "":
			fmt.Fprintf(w, "%-*s — %s\n", width, row.name, row.suffix)
		default:
			line := fmt.Sprintf("%-*s - %s", width, row.name, row.detail)
			if row.suffix != "" {
				line += " — " + row.suffix
			}
			fmt.Fprintln(w, line)
		}
	}
}

// OperationHelpOptions configures operation-level help output.
type OperationHelpOptions struct {
	Property    string
	Interactive bool
	// CommandPrefix, when set, replaces "tollbit connect <property> <slug>"
	// in the usage line.
	CommandPrefix string
}

// PrintOperationHelp writes help for a single operational command.
func PrintOperationHelp(w io.Writer, resolved *ResolvedFunction, cmd *Command, opts OperationHelpOptions) {
	fnSlug := resolved.Item.FunctionSlug
	detail := strings.TrimSpace(cmd.Summary)
	if detail == "" {
		detail = strings.TrimSpace(cmd.Description)
	}
	headline := fnSlug + " " + cmd.Name
	if detail != "" {
		headline += " - " + detail
	}
	if price := FormatPricePerCall(cmd.Price); price != "" {
		headline += " — " + price
	}
	fmt.Fprintln(w, headline)
	if guidance := strings.TrimSpace(cmd.Guidance); guidance != "" {
		fmt.Fprintf(w, "\n%s\n", guidance)
	}
	fmt.Fprintln(w, "\nUsage:")
	params := formatCommandUsageParams(cmd)
	prefix := opts.CommandPrefix
	switch {
	case prefix != "":
	case opts.Interactive:
		prefix = fnSlug
	default:
		prefix = "tollbit connect " + opts.Property + " " + fnSlug
	}
	fmt.Fprintf(w, "%s %s%s\n", prefix, cmd.Name, formatUsageSuffix(params))
	printParameterHelp(w, cmd)
	fmt.Fprintln(w, "\nFlags accept --name=value or --name value. Original schema names and legacy lowercase flags are also accepted.")
	if cmd.RequestBody {
		fmt.Fprintln(w, "\nJSON input (instead of body field flags; keep any required path/query flags):")
		fmt.Fprintln(w, "  --body-file=request.json   Read the JSON request body from a file")
		fmt.Fprintln(w, "  --body-file=-              Read the JSON request body from stdin")
		fmt.Fprintln(w, "Use original schema field names inside JSON.")
	}
}

func formatUsageSuffix(params string) string {
	if params == "" {
		return ""
	}
	return " " + params
}

// formatCommandUsageParams lists required and optional invocation flags.
func formatCommandUsageParams(cmd *Command) string {
	var parts []string
	for _, p := range cmd.Parameters {
		if p.Required {
			parts = append(parts, fmt.Sprintf("--%s=<value>", paramFlagName(p.Name)))
		} else {
			parts = append(parts, fmt.Sprintf("[--%s=<value>]", paramFlagName(p.Name)))
		}
	}
	if cmd.RequestBody {
		if len(cmd.BodyFields) > 0 {
			required := make(map[string]struct{}, len(cmd.BodyRequired))
			for _, f := range cmd.BodyRequired {
				required[f] = struct{}{}
			}
			for _, f := range cmd.BodyFields {
				if _, ok := required[f]; !ok {
					continue
				}
				parts = append(parts, fmt.Sprintf("--%s=<value>", paramFlagName(f)))
			}
			for _, f := range cmd.BodyFields {
				if _, ok := required[f]; ok {
					continue
				}
				parts = append(parts, fmt.Sprintf("[--%s=<value>]", paramFlagName(f)))
			}
		} else {
			parts = append(parts, "[--body-file=<path>]")
		}
	}
	return strings.Join(parts, " ")
}

// PrintMissingFlags reports missing required parameters.
func PrintMissingFlags(w io.Writer, missing []string) {
	if len(missing) == 0 {
		return
	}
	fmt.Fprintf(w, "missing required flag(s): %s\n", strings.Join(missing, ", "))
}

func printParameterHelp(w io.Writer, cmd *Command) {
	parameters := append(append([]Parameter(nil), cmd.Parameters...), cmd.BodyParameters...)
	if len(parameters) == 0 {
		return
	}
	fmt.Fprintln(w, "\nFlags:")
	rows := make([]helpRow, 0, len(parameters))
	for _, p := range parameters {
		requirement := "optional"
		if p.Required {
			requirement = "required"
		}
		labels := []string{requirement}
		if p.Schema != "" {
			labels = append(labels, p.Schema)
		}
		if p.Default != nil {
			labels = append(labels, "default: "+formatSchemaValue(p.Default))
		}
		if len(p.Enum) > 0 {
			values := make([]string, len(p.Enum))
			for i, value := range p.Enum {
				values[i] = formatSchemaValue(value)
			}
			labels = append(labels, "choices: "+strings.Join(values, ", "))
		}
		detail := strings.Join(labels, "; ")
		if description := strings.Join(strings.Fields(p.Description), " "); description != "" {
			detail += ". " + description
		}
		rows = append(rows, helpRow{name: "  --" + paramFlagName(p.Name), detail: detail})
	}
	printAlignedHelpRows(w, rows)
}

func formatSchemaValue(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(encoded)
}
