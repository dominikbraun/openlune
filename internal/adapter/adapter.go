// Package adapter defines pure translation from resolved specs to native
// configuration. Implementations must not read files, write files, download
// dependencies, or execute processes during compilation.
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

// Compatibility describes a qualified client and execution context, not an
// inferred guarantee based on the client's name or output file locations.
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

// Tool describes the full capabilities of a native tool. Mapping must evaluate
// the complete requested set and reject grants broader than that set.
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

// Setting makes client/session inheritance visible to the reviewer. Inherited
// means the native field is omitted. Explicit values, including native inheritance
// selectors such as Claude's "inherit", are preserved in Value.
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

// Adapter compiles validated, already-loaded specs deterministically. Unknown
// or unsupported requirements must return an error, never a weaker setup.
// Inputs are read-only; returned values must not alias mutable input data.
// Definitions return independent slices that callers may inspect or modify.
type Adapter interface {
	Definition() Definition
	Compile(spec.Setup) (Compilation, error)
	// AllowsNativePath defines the whole-file output boundary for planning. Permission to write still requires centralized ownership checks.
	AllowsNativePath(string) bool
}
