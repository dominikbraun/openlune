// Package adapter defines how to render resolved settings as client configuration.
// Rendering must not read or write files, download dependencies or run processes.
package adapter

import (
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

// Identity identifies the integration and adapter revision. The revision describes
// the current native rendering behavior.
type Identity struct {
	Client         client.ID
	AdapterVersion string
}

// Compatibility records the client and execution context checked in runtime tests.
// A client's name or output paths alone do not prove compatibility.
type Compatibility struct {
	ClientVersion    string
	OS               string
	Arch             string
	ExecutionContext string
	Limitations      []string
}

type Definition struct {
	Identity           Identity
	SupportedResources []spec.ResourceKind
	Compatibility      []Compatibility
	// InstructionPaths lists repository-wide instruction discovery locations,
	// including supported aliases. Other adapters' paths are checked for overlap.
	InstructionPaths []string
}

// Tool lists every capability a native tool grants. Mapping must check the full
// request and reject tools that grant capabilities the user did not request.
type Tool struct {
	Name         string
	Capabilities []spec.Capability
}

type CapabilityMapping struct {
	Requested   []spec.Capability
	Inherited   bool
	Granted     []Tool
	Disclosures []string
}

// Setting shows whether a value was declared or left to the client. Inherited
// means the native field is omitted. Value keeps explicit settings, including
// client-specific values such as Claude's "inherit".
type Setting struct {
	Value     string
	Inherited bool
}

type AgentCompilation struct {
	Capabilities CapabilityMapping
	Model        Setting
	Effort       Setting
}

// Compilation contains desired artifacts and review information. Agents is
// keyed by the source resource ID. It is not an executable or approved plan.
type Compilation struct {
	Identity    Identity
	Files       []artifact.File
	Agents      map[string]AgentCompilation
	Disclosures []string
}

// Adapter renders validated, already-loaded settings with repeatable output.
// Unknown or unsupported requirements must return an error. Implementations must
// leave inputs unchanged and copy any mutable data they return. Callers may
// inspect or change the slices returned by Definition.
type Adapter interface {
	Definition() Definition
	Compile(spec.Setup) (Compilation, error)
	// AllowsNativePath reports whether this adapter may render a whole file at
	// the path. Writing it still requires the shared ownership checks.
	AllowsNativePath(string) bool
}
