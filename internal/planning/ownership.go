package planning

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

// Record owns one whole file or shared-document entry. Its hash is stored once. Claims map
// each client using it to that client's resource identity. Removed claims remain
// protected until an explicit cleanup workflow is implemented.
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

// OutputRequirements describes the contents and optional owner-execute bit that
// all clients sharing one output must agree on. Nil differs from explicit false.
type OutputRequirements struct {
	SHA256     [32]byte
	Executable *bool
}

func (r OutputRequirements) equal(other OutputRequirements) bool {
	if (r.Executable == nil) != (other.Executable == nil) {
		return false
	}

	return r.SHA256 == other.SHA256 && (r.Executable == nil || *r.Executable == *other.Executable)
}

func (r Record) requirements() OutputRequirements {
	return OutputRequirements{
		SHA256:     r.SHA256,
		Executable: r.Executable,
	}
}

// AppliedClient records which manifest to load when checking a shared output.
// Each apply still targets one client; this is separate from local selection.
type AppliedClient struct {
	ManifestPath string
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

// Version 1 had one owning client and no manifest path. Read it without adopting
// files; apply for its original client records the supplied manifest on upgrade.
func decodeOwnership(snapshot state.Snapshot, registry *adapter.Registry) (Ownership, bool, error) {
	ownership := Ownership{
		Version: 2,
		Clients: make(map[client.ID]AppliedClient),
	}
	if !snapshot.Exists {
		return ownership, false, nil
	}

	var header struct{ Version int }
	if err := json.Unmarshal(snapshot.Content, &header); err != nil {
		return Ownership{}, false, fmt.Errorf("decode %s: %w", OwnershipPath, err)
	}

	if header.Version != 1 && header.Version != 2 {
		return Ownership{}, false, fmt.Errorf("%s has an unsupported ownership version", OwnershipPath)
	}

	legacy := header.Version == 1
	if legacy {
		var previous struct {
			Version int
			Client  client.ID
			Records []struct {
				Resource spec.Resource
				Path     string
				SHA256   [32]byte
				Object   string
				Key      string
			}
		}
		// Older permission metadata was deliberately ignored by version 1.
		if err := json.Unmarshal(snapshot.Content, &previous); err != nil {
			return Ownership{}, false, fmt.Errorf("decode %s: %w", OwnershipPath, err)
		}

		ownership.Clients[previous.Client] = AppliedClient{}

		for _, record := range previous.Records {
			ownership.Records = append(ownership.Records, Record{
				Path:   record.Path,
				SHA256: record.SHA256,
				Object: record.Object,
				Key:    record.Key,
				Claims: map[client.ID]spec.Resource{previous.Client: record.Resource},
			})
		}
	} else if err := state.DecodeJSON(snapshot.Content, &ownership); err != nil {
		return Ownership{}, false, fmt.Errorf("decode %s: %w", OwnershipPath, err)
	}

	if ownership.Version != 2 || len(ownership.Clients) == 0 {
		return Ownership{}, false, fmt.Errorf("%s has an unsupported version or incomplete ownership", OwnershipPath)
	}

	for id, applied := range ownership.Clients {
		if !id.Valid() {
			return Ownership{}, false, fmt.Errorf("%s has unknown client %q", OwnershipPath, id)
		}

		if !legacy && !safeManifestPath(applied.ManifestPath) {
			return Ownership{}, false, fmt.Errorf("%s has an invalid manifest path for %s", OwnershipPath, id)
		}
	}

	seen := make(map[string]bool)
	entryPaths := make(map[string]bool)

	for _, record := range ownership.Records {
		identity := recordIdentity(record)
		if seen[identity] || len(record.Claims) == 0 || (record.Object == "") != (record.Key == "") || record.Format != "" && (record.Format != "toml" || record.Key == "") {
			return Ownership{}, false, fmt.Errorf("invalid/duplicate ownership record for %s", record.Path)
		}

		entry := record.Key != ""
		if previous, found := entryPaths[record.Path]; found && previous != entry {
			return Ownership{}, false, fmt.Errorf("whole-file and shared-entry ownership overlap at %s", record.Path)
		}

		entryPaths[record.Path] = entry

		for id, resource := range record.Claims {
			if (resource.Kind == spec.SkillKind) != (record.Executable != nil) || record.Executable != nil && entry {
				return Ownership{}, false, fmt.Errorf("invalid executable ownership requirement at %s", identity)
			}

			if _, found := ownership.Clients[id]; !found {
				return Ownership{}, false, fmt.Errorf("ownership claim at %s has no applied client %s", identity, id)
			}

			implementation, err := registry.Lookup(id)
			if err != nil {
				return Ownership{}, false, err
			}

			valid := false
			if record.Key != "" {
				valid = resource.Kind == spec.MCPKind && resource.ID != "" && allowsEntry(implementation, record.Path, record.Format, record.Object, record.Key)
			} else {
				switch resource.Kind {
				case spec.InstructionsKind, spec.MCPLaunchKind:
					valid = resource.ID == ""
				case spec.AgentKind, spec.SkillKind:
					valid = resource.ID != ""
				}

				valid = valid && allowsFile(implementation, record.Path, resource)
			}

			if !valid {
				return Ownership{}, false, fmt.Errorf("invalid ownership claim for %s at %s", id, identity)
			}
		}

		seen[identity] = true
	}

	return ownership, legacy, nil
}

func safeManifestPath(name string) bool {
	return name != "" && utf8.ValidString(name) && filepath.IsLocal(name) && name != "." && !strings.HasPrefix(name, "~") && !strings.ContainsAny(name, "\\:\x00") && filepath.ToSlash(filepath.Clean(name)) == name
}

func checkClaim(record Record, id client.ID, resource spec.Resource, desired OutputRequirements, agreements map[string]OutputRequirements) error {
	if previous, found := record.Claims[id]; found && previous != resource {
		return fmt.Errorf("ownership identity conflict at %s", recordIdentity(record))
	}

	for other := range record.Claims {
		if other != id {
			if agreed, found := agreements[recordIdentity(record)]; !found || !agreed.equal(desired) {
				return fmt.Errorf("shared output conflict at %s with client %s", recordIdentity(record), other)
			}
		}
	}

	return nil
}

func cloneExecutable(value *bool) *bool {
	if value == nil {
		return nil
	}

	copy := *value

	return &copy
}
