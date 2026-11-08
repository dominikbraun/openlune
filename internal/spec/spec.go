// Package spec defines resolved inputs to adapter compilation.
// These types model configuration after manifest validation, source loading,
// and client-specific override resolution.
package spec

// ResourceKind identifies an ownership namespace.
type ResourceKind string

const (
	InstructionsKind ResourceKind = "instructions"
	AgentKind        ResourceKind = "agent"
)

// Resource identifies a declared resource independently of its native name.
// Instructions are a singleton and have an empty ID; named resources use their
// manifest map key. Changing an ID must never imply ownership adoption.
type Resource struct {
	Kind ResourceKind
	ID   string
}

// Source contains already-loaded input. Path is relative to the manifest.
// Loading, containment checks, and validation precede adapter compilation.
type Source struct {
	Path    string
	Content []byte
}

type Instructions struct {
	Source Source
}

// Capability is a requirement, not a universal permission or sandbox policy.
// Adapters must qualify individual capabilities before accepting them.
type Capability string

// Agent contains settings resolved for the selected client. Native name
// defaults and client overrides must be resolved before compilation.
type Agent struct {
	Name         string
	Description  string
	Instructions Source
	// Preserve nil (omitted) versus non-nil empty (explicitly empty). Their
	// behavior still requires qualification for each client and context.
	Capabilities []Capability
	// Nil model and effort intentionally inherit client/session defaults.
	Model  *string
	Effort *string
}

// Setup is the input to a client, with map keys retaining ownership IDs.
// Skill metadata, MCP access, and provisioning specs are deliberately absent
// until their contracts are designed. Loaders must reject unimplemented
// declarations rather than discard them when constructing a Setup.
type Setup struct {
	Instructions *Instructions
	Agents       map[string]Agent
}
