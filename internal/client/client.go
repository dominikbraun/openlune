// Package client identifies the AI tools configured by OpenLune.
package client

type ID string

const (
	CopilotCLI ID = "copilot-cli"
	ClaudeCode ID = "claude-code"
)

// Valid identifies reserved integrations, not qualified adapter support.
func (id ID) Valid() bool {
	return id == CopilotCLI || id == ClaudeCode
}
