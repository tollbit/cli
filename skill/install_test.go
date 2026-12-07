package skill

import (
	"os"
	"path/filepath"
	"testing"
)

func TestName(t *testing.T) {
	markdown, err := Markdown("tollbit-cli")
	if err != nil {
		t.Fatal(err)
	}
	name, err := Name(markdown)
	if err != nil {
		t.Fatalf("Name: %v", err)
	}
	if name != "tollbit-cli" {
		t.Fatalf("name=%q want tollbit-cli", name)
	}
}

func TestOptionsDescribeEverySkillWithTheDefaultFirst(t *testing.T) {
	options := Options()
	if len(options) != len(Names()) {
		t.Fatalf("got %d options for skills %v", len(options), Names())
	}
	if options[0].Value != DefaultValue {
		t.Fatalf("first option is %q, want the default %q", options[0].Value, DefaultValue)
	}
	for _, option := range options {
		if option.Description == "" {
			t.Errorf("%s has no description in shortOptions, so the guide help says nothing about it", option.Value)
		}
	}
}

func TestInstallReportsPathAndOverwrite(t *testing.T) {
	markdown, err := Render("function-dev", Auth{})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	want := filepath.Join(dir, "tollbit-agent-function-dev", "SKILL.md")

	first, err := Install(dir, markdown)
	if err != nil {
		t.Fatalf("first install: %v", err)
	}
	if first.Path != want || first.Overwrote {
		t.Fatalf("first install = %+v, want a new file at %s", first, want)
	}
	second, err := Install(dir, markdown)
	if err != nil {
		t.Fatalf("second install: %v", err)
	}
	if second.Path != want || !second.Overwrote {
		t.Fatalf("second install = %+v, want an overwrite of %s", second, want)
	}
	got, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != markdown {
		t.Fatal("installed SKILL.md differs from the rendered skill")
	}
}

func TestInstallDir(t *testing.T) {
	const skillName = "tollbit-cli"
	tmp := t.TempDir()

	t.Run("parent_skills_dir", func(t *testing.T) {
		got := InstallDir(tmp, skillName)
		want := filepath.Join(tmp, "tollbit-cli")
		if got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	})

	t.Run("already_skill_dir", func(t *testing.T) {
		skillDir := filepath.Join(tmp, "already", skillName)
		if err := os.MkdirAll(skillDir, 0o755); err != nil {
			t.Fatal(err)
		}
		got := InstallDir(skillDir, skillName)
		if got != filepath.Clean(skillDir) {
			t.Fatalf("got %q want %q", got, skillDir)
		}
	})

	t.Run("skill_dir_with_trailing_separator", func(t *testing.T) {
		skillDir := filepath.Join(t.TempDir(), "trail", skillName) + string(os.PathSeparator)
		got := InstallDir(skillDir, skillName)
		want := filepath.Clean(skillDir)
		if got != want {
			t.Fatalf("got %q want %q", got, want)
		}
		if filepath.Base(got) != skillName {
			t.Fatalf("base %q", filepath.Base(got))
		}
	})
}
