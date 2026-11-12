// Package planning reads inputs and computes offline previews. Reconcile only
// computes a result. Other packages handle client selection and apply changes.
package planning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

const OwnershipPath = ".openlune/ownership.json"

type Request struct {
	RepositoryRoot string
	ManifestPath   string
	Client         client.ID
}

// Record owns either a whole file (empty Object and Key) or one JSON entry (both
// set). SHA256 covers file bytes or the entry's deterministic JSON encoding.
type Record struct {
	Resource spec.Resource
	Path     string
	SHA256   [32]byte
	Object   string `json:",omitempty"`
	Key      string `json:",omitempty"`
}

// Ownership records the client and its resources, including removed declarations.
// Choosing another client does not let it take over existing state or outputs.
type Ownership struct {
	Version int
	Client  client.ID
	Records []Record
}

type Change struct {
	File   artifact.File
	Before state.Snapshot
	After  state.Snapshot
	Action string
}

// Result is a preview kept in memory. Apply computes it again after confirmation.
// It is not a saved plan and does not guarantee that all writes succeed together.
type Result struct {
	Client        client.ID
	Compilation   adapter.Compilation
	Ownership     state.Snapshot
	Observed      map[string]state.Snapshot
	Changes       []Change
	NextOwnership Ownership
	Retained      []string
	MCP           mcp.Plan
}

type Service struct {
	Loader   manifest.Loader
	Registry *adapter.Registry
	// Executable is the absolute installed OpenLune binary used by MCP clients.
	// It is required only when the manifest declares MCP servers.
	Executable string
}

func (s Service) Plan(ctx context.Context, req Request) (Result, error) {
	return s.plan(ctx, req, nil)
}

// PlanWithLock previews locks resolved by this apply before publishing them.
func (s Service) PlanWithLock(ctx context.Context, req Request, lock mcp.Lock) (Result, error) {
	return s.plan(ctx, req, &lock)
}

func (s Service) plan(ctx context.Context, req Request, lock *mcp.Lock) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	if s.Loader == nil || s.Registry == nil {
		return Result{}, fmt.Errorf("planner requires a manifest loader and adapter registry")
	}

	document, err := s.Loader.Load(ctx, manifest.Request{
		RepositoryRoot: req.RepositoryRoot,
		Path:           req.ManifestPath,
	})
	if err != nil {
		return Result{}, err
	}

	setup, err := document.Resolve(req.Client)
	if err != nil {
		return Result{}, err
	}

	implementation, err := s.Registry.Lookup(req.Client)
	if err != nil {
		return Result{}, err
	}

	mcpPlan, servers, err := mcp.Prepare(ctx, req.RepositoryRoot, document.Path, s.Executable, setup.MCP, lock)
	if err != nil {
		return Result{}, err
	}

	setup.MCP = servers
	compilation, err := implementation.Compile(setup)
	if err != nil {
		return Result{}, err
	}

	if mcpPlan.LaunchFile != nil {
		compilation.Files = append(compilation.Files, *mcpPlan.LaunchFile)
	}

	workspace, err := state.OpenWorkspace(req.RepositoryRoot)
	if err != nil {
		return Result{}, err
	}
	defer workspace.Close()

	// Never silently ignore an interrupted transaction from the older writer.
	journal, err := workspace.Read(".openlune/transaction.json")
	if err != nil {
		return Result{}, err
	}

	if journal.Exists {
		return Result{}, fmt.Errorf("legacy transaction at .openlune/transaction.json; automatic recovery is no longer supported; inspect the recorded files and resolve manually before removing the journal")
	}

	// Dependency locks are observed by the loader in its pinned source directory.
	// Initialization receipts remain unsupported private workflow state.
	receipt, err := workspace.Read(".openlune/initialization.json")
	if err != nil {
		return Result{}, err
	}

	if receipt.Exists {
		return Result{}, fmt.Errorf(".openlune/initialization.json exists but initialization receipts are not supported by this configuration slice")
	}

	ownershipSnapshot, err := workspace.Read(OwnershipPath)
	if err != nil {
		return Result{}, err
	}

	ownership, err := DecodeOwnership(ownershipSnapshot, implementation)
	if err != nil {
		return Result{}, err
	}

	// Only discovery paths exclusive to other adapters are overlaps. Clients can
	// share instruction conventions; ownership still protects selected outputs.
	var overlap []string
	selectedPaths := implementation.Definition().InstructionPaths

	for _, definition := range s.Registry.Definitions() {
		if definition.Identity.Client != req.Client {
			for _, name := range definition.InstructionPaths {
				if !slices.Contains(selectedPaths, name) {
					overlap = append(overlap, name)
				}
			}
		}
	}

	slices.Sort(overlap)
	overlap = slices.Compact(overlap)

	observed := make(map[string]state.Snapshot)

	for _, file := range compilation.Files {
		if !allowsFile(implementation, file.Path, file.Resource) {
			return Result{}, fmt.Errorf("adapter returned unsupported output %s", file.Path)
		}

		observed[file.Path] = state.Snapshot{}
	}

	for _, entry := range compilation.Entries {
		if !allowsEntry(implementation, entry.Path, entry.Object, entry.Key) {
			return Result{}, fmt.Errorf("adapter returned unsupported JSON entry %s#/%s/%s", entry.Path, entry.Object, entry.Key)
		}

		observed[entry.Path] = state.Snapshot{}
	}

	for _, record := range ownership.Records {
		observed[record.Path] = state.Snapshot{}
	}

	for name := range observed {
		snapshot, err := workspace.Read(name)
		if err != nil {
			return Result{}, err
		}

		observed[name] = snapshot
	}

	for _, name := range overlap {
		snapshot, err := workspace.Read(name)
		if err != nil {
			return Result{}, err
		}

		if snapshot.Exists {
			return Result{}, fmt.Errorf("client instruction overlap at %s; client switching/discovery isolation is unqualified", name)
		}

		observed[name] = snapshot
	}

	result, err := Reconcile(compilation, ownership, observed)
	if err != nil {
		return Result{}, err
	}

	result.Client = req.Client
	result.Ownership = ownershipSnapshot
	result.MCP = mcpPlan

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	return result, nil
}

func DecodeOwnership(snapshot state.Snapshot, implementation adapter.Adapter) (Ownership, error) {
	id := implementation.Definition().Identity.Client
	ownership := Ownership{
		Version: 1,
		Client:  id,
	}

	if !snapshot.Exists {
		return ownership, nil
	}

	ownership = Ownership{}

	if err := json.Unmarshal(snapshot.Content, &ownership); err != nil {
		return Ownership{}, fmt.Errorf("decode %s: %w", OwnershipPath, err)
	}

	if ownership.Version != 1 || ownership.Client != id || !id.Valid() || len(ownership.Records) == 0 {
		return Ownership{}, fmt.Errorf("%s has an unsupported version or belongs to a different client; switching is unqualified", OwnershipPath)
	}

	seen := make(map[string]bool)

	for _, record := range ownership.Records {
		identity := recordIdentity(record)
		if seen[identity] {
			return Ownership{}, fmt.Errorf("invalid/duplicate ownership record for %s", record.Path)
		}

		if record.Key != "" || record.Object != "" {
			validIdentity := record.Resource.Kind == spec.MCPKind && record.Resource.ID != "" && record.Object != "" && record.Key != ""
			if !validIdentity || !allowsEntry(implementation, record.Path, record.Object, record.Key) {
				return Ownership{}, fmt.Errorf("invalid JSON ownership record for %s", record.Path)
			}
		} else {
			validIdentity := false

			switch record.Resource.Kind {
			case spec.InstructionsKind, spec.MCPLaunchKind:
				validIdentity = record.Resource.ID == ""
			case spec.AgentKind:
				validIdentity = record.Resource.ID != ""
			}

			if !validIdentity || !allowsFile(implementation, record.Path, record.Resource) {
				return Ownership{}, fmt.Errorf("invalid resource identity or path for %s", record.Path)
			}
		}

		seen[identity] = true
	}

	return ownership, nil
}

// Reconcile compares desired files with observed files and recorded ownership.
// Local edits, missing owned files and unowned destinations block apply, even if
// an unowned file already has the desired bytes. Removed ownership records stay.
func Reconcile(compilation adapter.Compilation, ownership Ownership, observed map[string]state.Snapshot) (Result, error) {
	result := Result{
		Compilation: compilation,
		Observed:    observed,
		NextOwnership: Ownership{
			Version: ownership.Version,
			Client:  ownership.Client,
			Records: slices.Clone(ownership.Records),
		},
	}
	records := make(map[string]int)

	for index, record := range ownership.Records {
		if record.Key != "" {
			continue
		}

		records[record.Path] = index
		snapshot := observed[record.Path]

		if !snapshot.Exists || sha256.Sum256(snapshot.Content) != record.SHA256 {
			return Result{}, fmt.Errorf("managed artifact %s is missing or locally modified; restore it before replanning", record.Path)
		}
	}

	seen := make(map[string]bool)

	for _, file := range compilation.Files {
		if seen[file.Path] {
			return Result{}, fmt.Errorf("duplicate output %s", file.Path)
		}

		seen[file.Path] = true
		before, inspected := observed[file.Path]

		if !inspected {
			return Result{}, fmt.Errorf("no target observation for %s", file.Path)
		}

		recordIndex, owned := records[file.Path]

		if owned && ownership.Records[recordIndex].Resource != file.Resource {
			return Result{}, fmt.Errorf("ownership identity conflict at %s", file.Path)
		}

		if !owned && before.Exists {
			return Result{}, fmt.Errorf("unmanaged collision at %s (even matching bytes cannot be adopted); review and relocate/remove the file before replanning", file.Path)
		}

		after := state.Snapshot{
			Exists:  true,
			Content: bytes.Clone(file.Content),
		}

		if !state.EqualSnapshot(before, after) {
			action := "create"

			if owned {
				action = "update"
			}

			result.Changes = append(result.Changes, Change{
				File:   file,
				Before: before,
				After:  after,
				Action: action,
			})
		}

		record := Record{
			Resource: file.Resource,
			Path:     file.Path,
			SHA256:   sha256.Sum256(file.Content),
		}

		if owned {
			result.NextOwnership.Records[recordIndex] = record
		} else {
			result.NextOwnership.Records = append(result.NextOwnership.Records, record)
		}
	}

	for _, record := range ownership.Records {
		if record.Key == "" && !seen[record.Path] {
			result.Retained = append(result.Retained, record.Path)
		}
	}

	if err := reconcileEntries(&result, ownership, seen); err != nil {
		return Result{}, err
	}

	slices.SortFunc(result.NextOwnership.Records, func(left, right Record) int {
		return bytes.Compare([]byte(recordIdentity(left)), []byte(recordIdentity(right)))
	})
	slices.Sort(result.Retained)

	return result, nil
}

func allowsFile(implementation adapter.Adapter, name string, resource spec.Resource) bool {
	if resource.Kind == spec.MCPLaunchKind {
		return resource.ID == "" && name == mcp.LaunchPath
	}

	return implementation.AllowsNativePath(name)
}

func allowsEntry(implementation adapter.Adapter, name, object, key string) bool {
	jsonAdapter, ok := implementation.(adapter.JSONAdapter)

	return ok && jsonAdapter.AllowsJSONEntry(name, object, key)
}

// Equal compares the reviewed behavior, not raw manifest bytes or repository
// identities. Changes that produce the same preview do not need another review.
func Equal(left, right Result) bool {
	return reflect.DeepEqual(left, right)
}
