package cli

import (
	"fmt"

	"github.com/dominikbraun/openlune/internal/manifest"
)

func (p *presenter) help() {
	p.blank()
	p.line(margin, p.styled(p.accent, "OpenLune")+p.styled(p.muted, " · share a repository's AI development setup"))
	p.section("Usage")
	p.line(margin+margin, "openlune <command> [options]")

	for _, group := range []struct {
		title string
		rows  [][2]string
	}{
		{
			title: "Commands",
			rows: [][2]string{
				{"plan", "Preview what apply would change"},
				{"apply", "Review the setup, then install and configure it"},
				{"verify", "Check that the applied setup matches the manifest"},
				{"secret set <name>", "Store a credential in the OS credential store"},
				{"secret delete <name>", "Delete a stored credential"},
				{"mcp run", "Launch a saved MCP server; AI clients call this"},
				{"version", "Print the version of this OpenLune build"},
			},
		},
		{
			title: "Options",
			rows: [][2]string{
				{"-C, --directory <path>", "Project directory (default: current directory)"},
				{"    --client <id>", "copilot, claude-code, codex, antigravity or cursor"},
				{"    --manifest <path>", "Manifest inside the project (default: " + manifest.DefaultPath + ")"},
				{"    --details", "Show every resource in full, with file diffs"},
				{"    --prune", "Remove outputs whose declaration is gone (plan, apply)"},
				{"    --plain", "Disable color and animation"},
				{"    --color <mode>", "auto, always or never (default: auto)"},
			},
		},
		{
			title: "Apply options",
			rows: [][2]string{
				{"    --yes", "Apply without asking"},
				{"    --deviate", "Accept the deviations the plan lists"},
				{"    --retry-init <id>", "Retry a failed MCP server initializer"},
				{"    --rerun-init <id>", "Rerun a successful MCP server initializer"},
			},
		},
	} {
		p.section(group.title)

		for _, row := range group.rows {
			if p.terminal.Width < 60 {
				p.line(margin+margin, row[0])
				p.line(detailIndent+margin, p.styled(p.muted, row[1]))

				continue
			}

			p.line(margin+margin+fmt.Sprintf("%-24s", row[0]), p.styled(p.muted, row[1]))
		}
	}

	p.blank()
	p.hint("The client and manifest you choose are remembered for the checkout.")
	p.hint("Set OPENLUNE_NO_UPDATE_CHECK=1 to turn off the daily check for a newer release.")
}
