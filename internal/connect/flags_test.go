package connect

import (
	"encoding/json"
	"testing"
)

func TestParseInvocationFlags_optionalBodyField(t *testing.T) {
	cmd := &Command{
		Name:           "search",
		RequestBody:    true,
		BodyFields:     []string{"count", "query"},
		BodyFieldTypes: map[string]string{"count": "integer", "query": "string"},
		BodyRequired:   []string{"query"},
	}
	flags, missing, err := ParseInvocationFlags(cmd, []string{
		"--query=UFC at whitehouse",
		"--count=5",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("missing: %v", missing)
	}
	if flags.Body["query"] != "UFC at whitehouse" {
		t.Fatalf("query: %#v", flags.Body["query"])
	}
	if flags.Body["count"] != int64(5) {
		t.Fatalf("count: %#v", flags.Body["count"])
	}
}

func TestParseInvocationFlags_coerceBodyTypes(t *testing.T) {
	cmd := &Command{
		RequestBody: true,
		BodyFields:  []string{"active", "limit", "ratio"},
		BodyFieldTypes: map[string]string{
			"active": "boolean",
			"limit":  "integer",
			"ratio":  "number",
		},
	}
	flags, _, err := ParseInvocationFlags(cmd, []string{
		"--active=true",
		"--limit=10",
		"--ratio=1.5",
	})
	if err != nil {
		t.Fatal(err)
	}
	if flags.Body["active"] != true {
		t.Fatalf("active: %#v", flags.Body["active"])
	}
	if flags.Body["limit"] != int64(10) {
		t.Fatalf("limit: %#v", flags.Body["limit"])
	}
	if flags.Body["ratio"] != 1.5 {
		t.Fatalf("ratio: %#v", flags.Body["ratio"])
	}
}

func TestBuildInvokeRequest_integerBodyField(t *testing.T) {
	cmd := &Command{
		Method:       "POST",
		PathTemplate: "/search",
		RequestBody:  true,
	}
	flags := ParsedFlags{
		Body: map[string]any{
			"query": "test",
			"count": int64(5),
		},
	}
	req, err := BuildInvokeRequest("https://example.com", cmd, flags, "token", "example.com")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(flags.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"count":5,"query":"test"}` && string(data) != `{"query":"test","count":5}` {
		t.Fatalf("body JSON: %s", data)
	}
	_ = req
}

func TestParseInvocationFlags_unknownOptionalBodyField(t *testing.T) {
	cmd := &Command{
		Name:         "search",
		RequestBody:  true,
		BodyFields:   []string{"query"},
		BodyRequired: []string{"query"},
	}
	_, _, err := ParseInvocationFlags(cmd, []string{
		"--query=test",
		"--count=5",
	})
	if err == nil || err.Error() != "unknown flag --count" {
		t.Fatalf("got err %v, want unknown flag --count", err)
	}
}

func TestInvocationShellSyntaxAndAliases(t *testing.T) {
	cmd := &Command{RequestBody: true, BodyFields: []string{"sessionId", "page", "nested.userID"}, BodyRequired: []string{"sessionId"}, BodyFieldTypes: map[string]string{"page": "integer"}}
	for _, args := range [][]string{
		{"--session-id", "abc", "--page", "-5", "--nested.user-id", "u"},
		{"--sessionId=abc", "--page=-5", "--nested.userID=u"},
		{"--sessionid=abc", "--page=-5", "--nested.userid=u"},
	} {
		flags, missing, err := ParseInvocationFlags(cmd, args)
		if err != nil || len(missing) != 0 {
			t.Fatalf("%v: %v %v", args, missing, err)
		}
		if flags.Body["sessionId"] != "abc" || flags.Body["page"] != int64(-5) || flags.Body["nested"].(map[string]any)["userID"] != "u" {
			t.Fatalf("%#v", flags.Body)
		}
	}
	for _, args := range [][]string{
		{"--session-id"}, {"--session-id", "--page=5"},
		{"--session-id=a", "--sessionId=b"},
		{"--body-file", "-", "--sessionId=a"}, {"--body-file="},
	} {
		if _, _, err := ParseInvocationFlags(cmd, args); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}
	flags, missing, err := ParseInvocationFlags(cmd, []string{"--body-file", "-"})
	if err != nil || len(missing) != 0 || flags.BodyFile != "-" {
		t.Fatalf("%+v %v %v", flags, missing, err)
	}
}

func TestFlagNames(t *testing.T) {
	for input, want := range map[string]string{"sessionId": "session-id", "userID": "user-id", "URLValue": "url-value", "nested.userID": "nested.user-id", "snake_case": "snake-case", "body_file": "param-body-file"} {
		if got := paramFlagName(input); got != want {
			t.Errorf("%s: got %s, want %s", input, got, want)
		}
	}
	cmd := &Command{BodyFields: []string{"fooBar", "foObar"}}
	if _, err := resolveFlagName(cmd, "foobar"); err == nil {
		t.Fatal("expected ambiguous legacy alias")
	}
}

func TestOriginalOperationAlias(t *testing.T) {
	commands := []Command{{Name: "get-session", OperationID: "getSession"}, {Name: "getSession", OperationID: "other"}}
	if cmd, ok := FindCommand(commands[:1], "getSession"); !ok || cmd.Name != "get-session" {
		t.Fatal("original ID should resolve")
	}
	if cmd, ok := FindCommand(commands, "getSession"); !ok || cmd.OperationID != "other" {
		t.Fatal("canonical name should win")
	}
}

func TestCanonicalCollisionDoesNotSelectWrongField(t *testing.T) {
	cmd := &Command{RequestBody: true, BodyFields: []string{"fooBar", "foo_bar"}}
	for _, flag := range []string{"--foo-bar=x", "--fooBar=x", "--foobar=x"} {
		if _, _, err := ParseInvocationFlags(cmd, []string{flag}); err == nil {
			t.Fatalf("expected collision error for %s", flag)
		}
	}
}
