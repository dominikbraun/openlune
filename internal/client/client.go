// Package client identifies the AI tools configured by OpenLune.
package client

type ID string

const (
	Copilot    ID = "copilot"
	ClaudeCode ID = "claude-code"
	Codex      ID = "codex"
	GeminiCLI  ID = "gemini-cli"
	Cursor     ID = "cursor"
)

// Valid reports whether the ID names a reserved integration. It does not mean
// the adapter's runtime behavior has been tested.
func (id ID) Valid() bool {
	return id == Copilot || id == ClaudeCode || id == Codex || id == GeminiCLI || id == Cursor
}
