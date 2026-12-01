// Package client identifies the AI tools configured by OpenLune.
package client

type ID string

const (
	Copilot     ID = "copilot"
	ClaudeCode  ID = "claude-code"
	Codex       ID = "codex"
	Antigravity ID = "antigravity"
	GrokBuild   ID = "grok-build"
)

// Valid reports whether the ID names a reserved integration. It does not mean
// the adapter's runtime behavior has been tested.
func (id ID) Valid() bool {
	return id == Copilot || id == ClaudeCode || id == Codex || id == Antigravity || id == GrokBuild
}
