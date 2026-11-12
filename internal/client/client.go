// Package client identifies the AI tools configured by OpenLune.
package client

type ID string

const (
	CopilotCLI ID = "copilot-cli"
	ClaudeCode ID = "claude-code"
)

// Valid reports whether the ID names a reserved integration. It does not mean
// the adapter's runtime behavior has been tested.
func (id ID) Valid() bool {
	return id == CopilotCLI || id == ClaudeCode
}
