package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tollbit/cli/internal/client/foundry"
	"github.com/tollbit/cli/internal/errorsx/problemjson"
)

func TestRunDevFunctionsPauseStakes(t *testing.T) {
	code, stdout, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/foundry/agent-fns/v1/manage/functions/example-search/stakes/pause" {
			t.Fatalf("unexpected foundry request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(foundry.AgentFnStakeList{Stakes: []foundry.AgentFnStake{
			{FunctionSlug: "example-search", Property: "a.example.com", Paused: true, State: "paused"},
			{FunctionSlug: "example-search", Property: "b.example.com", Paused: true, State: "paused"},
		}})
	}, "pause-stakes", "example-search")
	if code != 0 {
		t.Fatalf("exit code %d stderr=%q", code, stderr)
	}
	for _, want := range []string{"a.example.com", "b.example.com", "paused"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected stdout to contain %q, got %q", want, stdout)
		}
	}
}

func TestRunDevFunctionsArchive(t *testing.T) {
	archivedAt := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	code, stdout, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/foundry/agent-fns/v1/manage/functions/example-search/archive" {
			t.Fatalf("unexpected foundry request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(foundry.AgentFn{Slug: "example-search", ArchivedAt: &archivedAt})
	}, "archive", "example-search")
	if code != 0 {
		t.Fatalf("exit code %d stderr=%q", code, stderr)
	}
	for _, want := range []string{"Function: example-search", "Archived: 2026-11-30T12:00:00Z", "Every stake was removed permanently"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected stdout to contain %q, got %q", want, stdout)
		}
	}
}

func TestRunDevFunctionsUnarchive(t *testing.T) {
	code, stdout, stderr := runDevFunctions(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/foundry/agent-fns/v1/manage/functions/example-search/unarchive" {
			t.Fatalf("unexpected foundry request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(foundry.AgentFn{Slug: "example-search"})
	}, "unarchive", "example-search")
	if code != 0 {
		t.Fatalf("exit code %d stderr=%q", code, stderr)
	}
	if strings.Contains(stdout, "Archived:") || !strings.Contains(stdout, "No stakes were restored") {
		t.Fatalf("unexpected stdout %q", stdout)
	}
}

func TestRenderErrorArchivedFunctionNamesUnarchive(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "names the slug",
			body: `{"title":"Conflict","status":409,"code":"function_archived","slug":"example-search","detail":"Agent function \"example-search\" is archived. Unarchive it first."}`,
			want: "stake function: 409 Conflict: Agent function \"example-search\" is archived. Unarchive it first.\nCheck with the user before unarchiving: tollbit dev functions unarchive example-search",
		},
		{
			name: "without a slug",
			body: `{"title":"Conflict","status":409,"code":"function_archived","detail":"Agent function \"example-search\" is archived. Unarchive it first."}`,
			want: "stake function: 409 Conflict: Agent function \"example-search\" is archived. Unarchive it first.\nCheck with the user before unarchiving: tollbit dev functions unarchive <slug>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			problem, err := problemjson.Parse([]byte(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			if got := RenderError(RuntimeError(fmt.Errorf("stake function: %w", problem))); got != tt.want {
				t.Fatalf("RenderError = %q, want %q", got, tt.want)
			}
		})
	}
}
