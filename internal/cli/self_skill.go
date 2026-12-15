package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/leolaurindo/gixt/skills"
)

func selfSkill(cmd *cobra.Command, args []string) error {
	_, err := fmt.Fprint(cmd.OutOrStdout(), skills.Gixt)
	return err
}

// skillUpdateHint tells the user how to refresh an installed copy of the agent
// skill. Windows PowerShell's `>` writes UTF-16, so it needs an explicit encoding.
func skillUpdateHint(goos string) string {
	command := "mkdir -p ~/.agents/skills/gixt && gixt self skill > ~/.agents/skills/gixt/SKILL.md"
	if goos == "windows" {
		command = `New-Item -ItemType Directory -Force "$HOME\.agents\skills\gixt" | Out-Null; gixt self skill | Set-Content -Encoding ascii "$HOME\.agents\skills\gixt\SKILL.md"`
	}
	return "If you use the gixt agent skill, update it with:\n  " + command
}
