package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/leolaurindo/gixt/skills"
)

func TestSelfSkillPrintsEmbeddedSkill(t *testing.T) {
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"self", "skill"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if out.String() != skills.Gixt || !strings.HasPrefix(out.String(), "---") || !strings.Contains(out.String(), "name: gixt") {
		t.Fatalf("unexpected skill output: %q", out.String())
	}
}

// The Windows command saves the skill as ASCII, which would corrupt other text.
func TestSkillIsASCII(t *testing.T) {
	for i, r := range skills.Gixt {
		if r > 127 {
			t.Fatalf("SKILL.md has non-ASCII character %q at byte %d", r, i)
		}
	}
}

func TestSkillUpdateHintMatchesPlatform(t *testing.T) {
	for goos, want := range map[string]string{
		"linux":   "gixt self skill > ~/.agents/skills/gixt/SKILL.md",
		"darwin":  "gixt self skill > ~/.agents/skills/gixt/SKILL.md",
		"windows": `Set-Content -Encoding ascii "$HOME\.agents\skills\gixt\SKILL.md"`,
	} {
		if got := skillUpdateHint(goos); !strings.Contains(got, want) {
			t.Errorf("hint for %s = %q, want it to contain %q", goos, got, want)
		}
	}
}
