// Package skills embeds the agent skill, so each gixt build carries the
// version that describes it.
package skills

import _ "embed"

//go:embed gixt/SKILL.md
var Gixt string
