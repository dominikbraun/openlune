package planning

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

// Record owns one whole file or shared-document entry. Its hash is stored once. Claims map
// each client using it to that client's resource identity. A client's claim is released
// when it applies without declaring the output; the last release removes it.
type Record struct {
	Path   string
	SHA256 [32]byte
	Object string `json:",omitempty"`
	Key    string `json:",omitempty"`
	Format string `json:",omitempty"`
	// Executable records only a skill file's owner-execute requirement.
	// Nil preserves the existing byte-only ownership of other artifacts.
	Executable *bool `json:",omitempty"`
	Claims     map[client.ID]spec.Resource
}

// outputRequirements describes the contents and optional owner-execute bit that
// all clients sharing one output must agree on. Nil differs from explicit false.
type outputRequirements struct {
	SHA256     [32]byte
	Executable *bool
}

func (r outputRequirements) equal(other outputRequirements) bool {
	if (r.Executable == nil) != (other.Executable == nil) {
		return false
	}

	return r.SHA256 == other.SHA256 && (r.Executable == nil || *r.Executable == *other.Executable)
}

func (r Record) requirements() outputRequirements {
	return outputRequirements{
		SHA256:     r.SHA256,
		Executable: r.Executable,
	}
}

// holds reports whether the file is still what the record was written for.
func (r Record) holds(snapshot state.Snapshot) bool {
	return r.requirements().equal(outputRequirements{
		SHA256:     contentHash(snapshot.Content, r.Executable),
		Executable: snapshot.Executable,
	})
}

// contentHash identifies a whole file's contents for its record. A text output
// is hashed with LF line endings, so Git or an editor changing them leaves it
// the recorded file. Skill files, marked by their execute requirement, are
// byte copies and hashed as such.
func contentHash(content []byte, executable *bool) [32]byte {
	if executable == nil {
		content = withLF(content)
	}

	return sha256.Sum256(content)
}

func withLF(content []byte) []byte {
	return bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
}

// AppliedClient records which manifest to load when checking a shared output.
// This is separate from local selection.
// AcceptedDeviations holds the deviations its last apply published, so only new
// or changed ones need acceptance again.
type AppliedClient struct {
	ManifestPath       string
	AcceptedDeviations []adapter.Deviation `json:",omitempty"`
}

type Ownership struct {
	Version int
	Clients map[client.ID]AppliedClient
	Records []Record
}

func (o Ownership) clone() Ownership {
	o.Version = 2
	o.Clients = maps.Clone(o.Clients)
	if o.Clients == nil {
		o.Clients = make(map[client.ID]AppliedClient)
	}

	o.Records = slices.Clone(o.Records)

	for index := range o.Records {
		o.Records[index].Claims = maps.Clone(o.Records[index].Claims)
		o.Records[index].Executable = cloneExecutable(o.Records[index].Executable)
	}

	return o
}

func decodeOwnership(snapshot state.Snapshot, registry *adapter.Registry) (Ownership, error) {
	if !snapshot.Exists {
		return Ownership{
			Version: 2,
			Clients: make(map[client.ID]AppliedClient),
		}, nil
	}

	var ownership Ownership

	if err := state.DecodeJSON(snapshot.Content, &ownership); err != nil {
		return Ownership{}, fmt.Errorf("decode %s: %w", OwnershipPath, err)
	}

	if ownership.Version != 2 || len(ownership.Clients) == 0 {
		return Ownership{}, fmt.Errorf("decode %s: unsupported version or incomplete ownership", OwnershipPath)
	}

	for id, applied := range ownership.Clients {
		if !id.Valid() {
			return Ownership{}, fmt.Errorf("%s has unknown client %q", OwnershipPath, id)
		}

		if !safeManifestPath(applied.ManifestPath) {
			return Ownership{}, fmt.Errorf("%s has an invalid manifest path for %s", OwnershipPath, id)
		}
	}

	seen := make(map[string]bool)
	entryPaths := make(map[string]bool)

	for _, record := range ownership.Records {
		identity := recordIdentity(record)
		if seen[identity] || len(record.Claims) == 0 || (record.Object == "") != (record.Key == "") || record.Format != "" && (record.Format != "toml" || record.Key == "") {
			return Ownership{}, fmt.Errorf("invalid/duplicate ownership record for %s", record.Path)
		}

		entry := record.Key != ""
		if previous, found := entryPaths[record.Path]; found && previous != entry {
			return Ownership{}, fmt.Errorf("whole-file and shared-entry ownership overlap at %s", record.Path)
		}

		entryPaths[record.Path] = entry

		for id, resource := range record.Claims {
			if (resource.Kind == spec.SkillKind) != (record.Executable != nil) || record.Executable != nil && entry {
				return Ownership{}, fmt.Errorf("invalid executable ownership requirement at %s", identity)
			}

			if _, found := ownership.Clients[id]; !found {
				return Ownership{}, fmt.Errorf("ownership claim at %s has no applied client %s", identity, id)
			}

			implementation, err := registry.Lookup(id)
			if err != nil {
				return Ownership{}, err
			}

			valid := false
			if record.Key != "" {
				valid = resource.Kind == spec.MCPKind && resource.ID != "" && allowsEntry(implementation, record.Path, record.Format, record.Object, record.Key)
			} else {
				switch resource.Kind {
				case spec.MCPLaunchKind:
					valid = resource.ID == ""
				case spec.InstructionsKind, spec.AgentKind, spec.SkillKind:
					valid = resource.ID != ""
				}

				valid = valid && allowsFile(implementation, record.Path, resource)
			}

			if !valid {
				return Ownership{}, fmt.Errorf("invalid ownership claim for %s at %s", id, identity)
			}
		}

		seen[identity] = true
	}

	return ownership, nil
}

// LocalOutputs lists the files the plan leaves generated in the checkout
// that the repository does not commit: every recorded output except those a
// listed client uses and OpenLune's own records. A shared document counts as
// a whole, because the entries in it launch from this checkout.
func (r Result) LocalOutputs() []string {
	clients := r.Clients
	if clients == nil {
		clients = []Result{r}
	}

	committed := make(map[string]bool)

	for _, record := range r.NextOwnership.Records {
		for id := range record.Claims {
			if slices.ContainsFunc(clients, func(covered Result) bool { return covered.Listed && covered.Client == id }) {
				committed[record.Path] = true
			}
		}
	}

	var outputs []string

	for _, record := range r.NextOwnership.Records {
		if record.Path != mcp.LaunchPath && !committed[record.Path] && !slices.Contains(outputs, record.Path) {
			outputs = append(outputs, record.Path)
		}
	}

	return outputs
}

func safeManifestPath(name string) bool {
	return name != "" && utf8.ValidString(name) && filepath.IsLocal(name) && name != "." && !strings.ContainsAny(name, "\\:\x00") && filepath.ToSlash(filepath.Clean(name)) == name
}

func cloneExecutable(value *bool) *bool {
	if value == nil {
		return nil
	}

	copy := *value

	return &copy
}
