package spec

// Skill holds a local source snapshot and its parsed SKILL.md metadata. Metadata
// comes only from SKILL.md; the manifest map key supplies the ownership identity.
// Loading does not execute the body or any supporting files.
type Skill struct {
	Source   SkillSource
	Metadata SkillMetadata
}

// SkillMetadata contains the supported descriptive frontmatter. Nil optional
// values mean omitted. Properties preserves an omitted versus empty metadata map.
// Client-specific fields and tool approvals are not implemented.
type SkillMetadata struct {
	Name          string
	Description   string
	License       *string
	Compatibility *string
	Properties    map[string]string
}

// SkillSource snapshots all regular files beneath Path, relative to the manifest
// directory. Files are sorted by their skill-relative slash paths. Contained
// symlinks are materialized; directories themselves are not publication artifacts.
type SkillSource struct {
	Path  string
	Files []SkillFile
}

// SkillFile keeps original bytes, including binary or empty supporting assets.
// Only root SKILL.md requires text and metadata validation. Executable records
// whether any source execute bit was set. Native publication is unimplemented;
// its settled modes are 0755 for executable files and 0644 for others, without
// copying other source permissions.
// Callers own these bytes after manifest resolution and may change them.
type SkillFile struct {
	Path       string
	Content    []byte
	Executable bool
}
