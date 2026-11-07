// Package provider defines pure translation from resolved specs to native
// configuration. Implementations must not read files, write files, download
// dependencies, or execute processes during compilation.
package provider

import (
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

type ID string

const (
	CopilotCLI ID = "copilot-cli"
	ClaudeCode ID = "claude-code"
)

// Identity identifies the integration and adapter revision. The placeholder
// "development" revision must be replaced with a reproducible adapter identity
// before saved or executable plans are supported.
type Identity struct {
	Provider       ID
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

// Setting makes provider/session inheritance visible to the reviewer.
type Setting struct {
	Value     string
	Inherited bool
}

type AgentReport struct {
	Capabilities CapabilityMapping
	Model        Setting
	Effort       Setting
}

// Compilation contains desired artifacts and review information. Agents is
// keyed by the source resource ID. It is not an executable or approved plan.
type Compilation struct {
	Identity    Identity
	Files       []artifact.File
	Agents      map[string]AgentReport
	Disclosures []string
}

// Provider compiles validated, already-loaded specs deterministically. Unknown
// or unsupported requirements must return an error, never a weaker setup.
// Inputs are read-only; returned values must not alias mutable input data.
type Provider interface {
	Definition() Definition
	Compile(spec.Setup) (Compilation, error)
}
