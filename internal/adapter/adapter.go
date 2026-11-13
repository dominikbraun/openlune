// Package adapter defines how to render resolved settings as client configuration.
// Rendering must not read or write files, download dependencies or run processes.
package adapter

import (
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

// Identity identifies the integration and adapter revision. The revision describes
// the adapter's complete native rendering contract, independently of the client's
// version. Each adapter increments its own revision when that contract changes.
type Identity struct {
	Client         client.ID
	AdapterVersion string
}

// Compatibility records the client and execution context checked in runtime tests.
// A client's name or output paths alone do not prove compatibility.
type Compatibility struct {
	// Resources bounds this evidence. Testing MCP launch does not qualify agents.
	Resources        []spec.ResourceKind
	ClientVersion    string
	OS               string
	Arch             string
	ExecutionContext string
	Limitations      []string
}

type Definition struct {
	Identity      Identity
	Compatibility []Compatibility
	// InstructionPaths lists repository-wide instruction discovery locations,
	// including supported aliases. Several adapters may share a path. Planning
	// discloses other-client instruction overlaps independently of ownership.
	InstructionPaths []string
}

// Tool lists every capability a native tool grants in a portable mapping.
// Mapping must check the full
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

// AgentCompilation preserves native display metadata and resolved settings.
// The containing map key remains the stable declaration ID.
type AgentCompilation struct {
	NativeName   string
	Description  string
	Capabilities CapabilityMapping
	// NativeTools preserves explicit requests separately from portable grants.
	NativeTools []string
	// Tools is the final ordered allowlist. Nil means client inheritance.
	Tools  []string
	Model  Setting
	Effort Setting
}

// SkillCompilation describes a rendered skill without claiming client discovery.
// Metadata and Files are independent copies. Source paths are relative to the
// manifest directory; output paths are relative to the repository.
type SkillCompilation struct {
	Metadata        spec.SkillMetadata
	Source          string
	Directory       string
	Files           []SkillFileMapping
	InvocationNames []string
	Disclosures     []string
}

type SkillFileMapping struct {
	Source     string
	Output     string
	Executable bool
}

// MCPCompilation describes server exposure separately from agent access.
// Inherited exposure includes all tools the server advertises, including future
// additions. An explicit Tools list names only the declared tools.
type MCPCompilation struct {
	NativeName string
	Tools      []string
	Inherited  bool
}

// Compilation contains desired artifacts and review information. Resource maps
// are keyed by source resource ID. It is not an executable or approved plan.
type Compilation struct {
	Identity    Identity
	Files       []artifact.File
	Entries     []artifact.JSONEntry
	Agents      map[string]AgentCompilation
	Skills      map[string]SkillCompilation
	MCP         map[string]MCPCompilation
	Disclosures []string
}

// JSONAdapter declares the shared-document locations supported by an adapter.
// Whole-file permission never grants permission to edit a JSON entry.
type JSONAdapter interface {
	AllowsJSONEntry(path, object, key string) bool
}

// SkillAdapter checks a skill file's path against its resource identity. File
// ownership never grants ownership of the containing skill directory.
type SkillAdapter interface {
	AllowsSkillFile(path, resourceID string) bool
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
