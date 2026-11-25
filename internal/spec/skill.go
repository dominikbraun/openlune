package spec

// Skill holds metadata read from SKILL.md and a snapshot of a local directory.
// Its setup map key is the stable resource ID. Metadata.Name is a native name,
// independent of that ID and the source directory name.
type Skill struct {
	Metadata SkillMetadata
	Source   SkillSource
}

// SkillMetadata describes the supported descriptive frontmatter. Name and
// Description are required. Other fields are optional; nil means omitted.
// Compatibility describes prerequisites but does not install or enforce them.
// AllowedTools pre-approves tools in the client's native names without
// restricting the skill to them; it is carried unchanged and never interpreted.
// Client-specific behavior fields are not implemented.
type SkillMetadata struct {
	Name          string            `yaml:"name"`
	Description   string            `yaml:"description"`
	License       *string           `yaml:"license"`
	Compatibility *string           `yaml:"compatibility"`
	AllowedTools  *string           `yaml:"allowed-tools"`
	Metadata      map[string]string `yaml:"metadata"`
}

// SkillSource owns the loaded files below Path, relative to the manifest
// directory. Files are sorted by their slash-separated paths. Empty directories
// are not recorded. Contained symlinks are read as copies at their logical paths.
type SkillSource struct {
	Path  string
	Files []SkillFile
}

// SkillFile owns the original bytes of a regular file. Path is relative to the
// skill directory. Only SKILL.md must be UTF-8 text; supporting files may contain
// any bytes. Executable records the owner's execute bit, not other permissions.
// Loading and native publication never execute these files.
type SkillFile struct {
	Path       string
	Content    []byte
	Executable bool
}
