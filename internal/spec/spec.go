// Package spec describes the configuration an adapter will render. A Setup holds
// validated declarations, loaded instruction text and the selected client's
// settings. These types are used in memory and do not define a file format.
package spec

// ResourceKind identifies an ownership namespace.
type ResourceKind string

const (
	InstructionsKind ResourceKind = "instructions"
	AgentKind        ResourceKind = "agent"
)

// Resource identifies a declaration separately from its native name. Project
// instructions have an empty ID because there is only one such resource. Named
// resources use their manifest map key. Changing an ID does not transfer ownership.
type Resource struct {
	Kind ResourceKind
	ID   string
}

// Source holds the path and original bytes of one instruction file. Path is
// relative to the manifest directory. The file must be read and validated within
// that directory before the adapter runs. Source does not contain the YAML
// manifest or a complete native agent profile.
type Source struct {
	Path    string
	Content []byte
}

type Instructions struct {
	Source Source
}

// Capability declares a required ability. Adapters must check support for each
// capability before accepting it. This does not define a universal permission
// system or sandbox.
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
	// Model and effort come only from the selected client's manifest settings.
	// Nil values intentionally inherit client/session defaults.
	Model  *string
	Effort *string
}

// Setup is the configuration to render for a client. Map keys keep the resource
// IDs used for ownership. Skills, MCP access and provisioning are not represented
// yet. Loaders must reject those declarations rather than silently discard them.
type Setup struct {
	Instructions *Instructions
	Agents       map[string]Agent
}
