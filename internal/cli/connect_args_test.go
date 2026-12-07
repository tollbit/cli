package cli

import (
	"strings"
	"testing"
)

func TestParseConnectInvocationFunctionHelpInTail(t *testing.T) {
	var opts connectOptions
	property, tail, connectHelp, err := parseConnectInvocation(nil, []string{"cnn.com", "better-search", "--help"}, &opts)
	if err != nil {
		t.Fatal(err)
	}
	if connectHelp {
		t.Fatal("expected connectHelp false")
	}
	if property != "cnn.com" {
		t.Fatalf("property: %q", property)
	}
	if len(tail) != 2 || tail[0] != "better-search" || tail[1] != "--help" {
		t.Fatalf("tail: %#v", tail)
	}
}

func TestParseConnectInvocationConnectHelp(t *testing.T) {
	var opts connectOptions
	_, _, connectHelp, err := parseConnectInvocation(nil, []string{"--help"}, &opts)
	if err != nil {
		t.Fatal(err)
	}
	if !connectHelp {
		t.Fatal("expected connect help")
	}
}

func TestParseConnectInvocationPassesOperationFlagsInTail(t *testing.T) {
	var opts connectOptions
	property, tail, connectHelp, err := parseConnectInvocation(
		nil,
		[]string{"cnn.com", "better-search", "search", `--query=UFC at whitehouse`},
		&opts,
	)
	if err != nil {
		t.Fatal(err)
	}
	if connectHelp {
		t.Fatal("expected connectHelp false")
	}
	if property != "cnn.com" {
		t.Fatalf("property: %q", property)
	}
	want := []string{"better-search", "search", `--query=UFC at whitehouse`}
	if len(tail) != len(want) {
		t.Fatalf("tail: %#v", tail)
	}
	for i := range want {
		if tail[i] != want[i] {
			t.Fatalf("tail[%d] = %q want %q", i, tail[i], want[i])
		}
	}
}

func TestParseConnectInvocationUserAgentBeforeProperty(t *testing.T) {
	for _, args := range [][]string{
		{"--user-agent", "my-agent/1.0", "cnn.com", "better-search", "--query=x"},
		{"--user-agent=my-agent/1.0", "cnn.com", "better-search", "--query=x"},
	} {
		var opts connectOptions
		property, tail, _, err := parseConnectInvocation(nil, args, &opts)
		if err != nil {
			t.Fatal(err)
		}
		if opts.userAgent == nil || *opts.userAgent != "my-agent/1.0" {
			t.Fatalf("user agent: %v", opts.userAgent)
		}
		if property != "cnn.com" {
			t.Fatalf("property: %q", property)
		}
		if len(tail) != 2 || tail[1] != "--query=x" {
			t.Fatalf("tail: %#v", tail)
		}
	}
}

func TestParseConnectInvocationUserAgentRequiresValue(t *testing.T) {
	var opts connectOptions
	_, _, _, err := parseConnectInvocation(nil, []string{"--user-agent"}, &opts)
	if err == nil || !strings.Contains(err.Error(), "--user-agent requires a value") {
		t.Fatalf("expected missing value error, got %v", err)
	}
}

func TestParseConnectInvocationRejectsUnknownFlagBeforeProperty(t *testing.T) {
	var opts connectOptions
	_, _, _, err := parseConnectInvocation(nil, []string{"--agent-name", "my-agent", "cnn.com"}, &opts)
	if err == nil || !strings.Contains(err.Error(), `unknown flag "--agent-name"`) {
		t.Fatalf("expected unknown flag error, got %v", err)
	}
}

func TestParseConnectInvocationUserAgentAfterPropertyStaysInTail(t *testing.T) {
	var opts connectOptions
	_, tail, _, err := parseConnectInvocation(nil, []string{"cnn.com", "better-search", "search", "--user-agent=x"}, &opts)
	if err != nil {
		t.Fatal(err)
	}
	if opts.userAgent != nil {
		t.Fatalf("expected no user agent override, got %q", *opts.userAgent)
	}
	if len(tail) != 3 || tail[2] != "--user-agent=x" {
		t.Fatalf("tail: %#v", tail)
	}
}
