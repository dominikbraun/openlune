// Package spec describes the configuration an adapter will render. A Setup holds
// validated declarations, loaded instruction text and the selected client's
// settings. The manifest, skill frontmatter and saved launch settings decode
// some of these types directly; their loaders validate what they read.
package spec

// ResourceKind identifies an ownership namespace.
type ResourceKind string

const (
	InstructionsKind ResourceKind = "instructions"
	AgentKind        ResourceKind = "agent"
	SkillKind        ResourceKind = "skill"
	MCPKind          ResourceKind = "mcp"
	MCPLaunchKind    ResourceKind = "mcp-launch"
)

// Resource identifies a declaration separately from its native name. Declared
// resources use their manifest map key; the shared MCP launch settings have an
// empty ID.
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

// Instructions applies Source to the files Paths match. Nil Paths applies it
// to the whole repository; a non-nil list is never empty. Patterns are passed
// to the client's native matcher unchanged.
type Instructions struct {
	Source Source
	Paths  []string
}

// Capability declares a required ability. Adapters must check support for each
// capability before accepting it. This does not define a universal permission
// system or sandbox.
type Capability string

// Agent contains settings resolved for the selected client. Native name
// defaults and client overrides must be resolved before compilation.
// Name is native metadata; the setup's resource ID determines the output filename.
type Agent struct {
	Name         string
	Description  string
	Instructions Source
	// Preserve nil (omitted) versus non-nil empty (explicitly empty). Their
	// behavior still requires qualification for each client and context.
	Capabilities []Capability
	// NativeTools contains only the selected client's additions. Nil and empty
	// add nothing. Nonempty additions require explicit Capabilities.
	NativeTools []string
	// Skills lists the declared skill IDs the agent uses. Nil leaves skill
	// access to the client; non-nil empty requests none. A list grants skill
	// access; no client limits an agent to the listed skills.
	Skills []string
	// MCP lists the declared server IDs the agent can use, each as exposed by
	// its own Tools. Nil leaves MCP access to the client; non-nil empty requests
	// none. Inherited tools already include every server.
	MCP []string
	// Model comes from the selected client's manifest settings. Effort may
	// also come from the agent-wide default. Nil inherits the session setting.
	Model  *string
	Effort *string
	// EffortIsDefault distinguishes portable intent from a client override.
	EffortIsDefault bool
}

// Setup is the configuration to render for a client. Map keys keep the resource
// IDs used for ownership.
type Setup struct {
	Instructions map[string]Instructions
	Agents       map[string]Agent
	Skills       map[string]Skill
	MCP          map[string]MCPServer
}

// Initializer describes one direct command, without shell or variable expansion.
// Arguments retain their order and empty strings. Omitted and empty argument
// lists or environment maps have the same meaning. No server arguments are inherited.
type Initializer struct {
	Command     string            `json:"command" yaml:"command"`
	Arguments   []string          `json:"args,omitempty" yaml:"args"`
	Environment map[string]string `json:"env,omitempty" yaml:"env"`
}

// MCPServer declares a stdio or HTTP server. Tools preserves omitted versus explicitly
// empty exposure. Exposure does not grant an agent access to those tools.
type MCPServer struct {
	Name      string
	Transport string
	URL       string
	// Headers holds literal HTTP request headers. HeadersFrom holds headers whose
	// values reference variables the client reads from its own environment.
	Headers         map[string]string
	HeadersFrom     map[string]HeaderTemplate
	Command         string
	Arguments       []string
	Environment     map[string]string
	EnvironmentFrom map[string]EnvironmentSources
	Initialize      *Initializer
	Install         *MCPInstallation
	Tools           []string
	// Launcher is supplied by planning for a stdio server of a repository that
	// commits no generated files. Adapters then render only this saved launch
	// command, keeping literal server settings out of native interpolation
	// rules. Nil renders a plain entry of the declared command, args and env.
	Launcher *MCPLauncher
}

// MCPInstallation declares managed tools and the environment for installing
// them. Environment settings do not reach the server's launch environment.
type MCPInstallation struct {
	Tools           []MCPToolRequirement          `yaml:"tools"`
	Environment     map[string]string             `yaml:"env"`
	EnvironmentFrom map[string]EnvironmentSources `yaml:"envFrom"`
}

// MCPToolRequirement passes the tool identifier and version request to mise.
type MCPToolRequirement struct {
	Tool    string `yaml:"tool"`
	Version string `yaml:"version"`
}

type MCPLauncher struct {
	Command   string
	Arguments []string
}
