// Package planning reads inputs and computes offline previews. Reconcile only
// computes a result. Other packages handle client selection and apply changes.
package planning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/initialization"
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
	// Apply supplies explicit per-server choices. Plan and verify leave this nil.
	InitializationDecisions map[string]initialization.Decision
}

type Change struct {
	File   artifact.File
	Before state.Snapshot
	After  state.Snapshot
	Action string
}

// RetainedResource identifies an owned output absent from current declarations.
// NativeName identifies an old JSON entry; Path locates a retained file or document.
type RetainedResource struct {
	Resource   spec.Resource
	Path       string
	NativeName string
}

// Result is a preview kept in memory. Apply computes it again after confirmation.
// It is not a saved plan and does not guarantee that all writes succeed together.
type Result struct {
	RetainedResources []RetainedResource
	// ResourceActions contains "create" or "update" for changed resources.
	// Absence means unchanged. Shared JSON entries are compared independently
	// of document writes. MCP binding changes are recorded by MCP.ServerPlan.
	ResourceActions map[spec.Resource]string
	// Notices contains discovery overlaps that also matter in compact review.
	Notices          []string
	Client           client.ID
	Compilation      adapter.Compilation
	Ownership        state.Snapshot
	Observed         map[string]state.Snapshot
	Changes          []Change
	NextOwnership    Ownership
	OwnershipChanged bool
	Retained         []string
	MCP              mcp.Plan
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

	installationStatuses := make(map[string]mcp.ServerStatus)
	mcpPlan, servers, err := mcp.Prepare(ctx, req.RepositoryRoot, document.Path, s.Executable, setup.MCP, mcp.Overrides{
		Lock:                 lock,
		InstallationStatuses: installationStatuses,
	})
	if err != nil {
		return Result{}, err
	}

	setup.MCP = servers
	for index := range mcpPlan.Servers {
		server := &mcpPlan.Servers[index]
		if server.Initialization != nil {
			server.Initialization.Decision = req.InitializationDecisions[server.ID]
		}
	}

	compilation, err := implementation.Compile(setup)
	if err != nil {
		return Result{}, err
	}

	if mcpPlan.LaunchFile != nil {
		compilation.Files = append(compilation.Files, *mcpPlan.LaunchFile)
	}

	if err := validateSkillOutputSeparation(req.RepositoryRoot, document.Path, setup, compilation, mcpPlan.LockPath); err != nil {
		return Result{}, err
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

	// Reject the older, incompatible singleton initialization state.
	attempt, err := workspace.Read(".openlune/initialization.json")
	if err != nil {
		return Result{}, err
	}

	if attempt.Exists {
		return Result{}, fmt.Errorf("legacy initialization state at .openlune/initialization.json; inspect its effects and resolve manually before removing it")
	}

	ownershipSnapshot, err := workspace.Read(OwnershipPath)
	if err != nil {
		return Result{}, err
	}

	ownership, legacy, err := decodeOwnership(ownershipSnapshot, s.Registry)
	if err != nil {
		return Result{}, err
	}

	manifestPath, err := canonicalManifestPath(req.RepositoryRoot, document.Path)
	if err != nil {
		return Result{}, err
	}

	if legacy && ownership.Clients[req.Client].ManifestPath == "" {
		for id := range ownership.Clients {
			if id != req.Client {
				return Result{}, fmt.Errorf("legacy ownership has no manifest path; first run apply --client %s with its original --manifest to upgrade it", id)
			}
		}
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
	trackExecutable := make(map[string]bool)

	for _, file := range compilation.Files {
		if !allowsFile(implementation, file.Path, file.Resource) {
			return Result{}, fmt.Errorf("adapter returned unsupported output %s", file.Path)
		}

		if (file.Resource.Kind == spec.SkillKind) != (file.Executable != nil) {
			return Result{}, fmt.Errorf("adapter returned invalid executable requirement for %s", file.Path)
		}

		observed[file.Path] = state.Snapshot{}
		trackExecutable[file.Path] = file.Executable != nil
	}

	for _, entry := range compilation.Entries {
		if !allowsEntry(implementation, entry.Path, entry.Object, entry.Key) {
			return Result{}, fmt.Errorf("adapter returned unsupported JSON entry %s#/%s/%s", entry.Path, entry.Object, entry.Key)
		}

		observed[entry.Path] = state.Snapshot{}
	}

	for _, record := range ownership.Records {
		if _, used := record.Claims[req.Client]; used {
			observed[record.Path] = state.Snapshot{}
			trackExecutable[record.Path] = record.Executable != nil
		}
	}

	for name := range observed {
		var snapshot state.Snapshot
		var err error

		if trackExecutable[name] {
			snapshot, err = workspace.ReadExecutable(name)
		} else {
			snapshot, err = workspace.Read(name)
		}
		if err != nil {
			return Result{}, err
		}

		observed[name] = snapshot
	}

	disclosures, err := instructionOverlapDisclosures(req.RepositoryRoot, overlap)
	if err != nil {
		return Result{}, err
	}

	compilation.Disclosures = append(compilation.Disclosures, disclosures...)

	agreements, err := s.sharedAgreements(ctx, req, compilation, ownership, mcpPlan, installationStatuses)
	if err != nil {
		return Result{}, err
	}

	result, err := Reconcile(compilation, ownership, observed, agreements)
	if err != nil {
		return Result{}, err
	}

	result.NextOwnership.Clients[req.Client] = AppliedClient{ManifestPath: manifestPath}
	result.OwnershipChanged = legacy || !reflect.DeepEqual(ownership, result.NextOwnership)

	for _, record := range result.NextOwnership.Records {
		if _, used := record.Claims[req.Client]; !used || len(record.Claims) < 2 {
			continue
		}

		var users []string

		for _, id := range slices.Sorted(maps.Keys(record.Claims)) {
			users = append(users, fmt.Sprintf("%s (%s)", id, result.NextOwnership.Clients[id].ManifestPath))
		}

		result.Compilation.Disclosures = append(result.Compilation.Disclosures, fmt.Sprintf("Shared output %s is used by %s; updates require agreement.", recordIdentity(record), strings.Join(users, ", ")))
	}

	result.Notices = disclosures

	result.Client = req.Client
	result.Ownership = ownershipSnapshot
	result.MCP = mcpPlan

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	return result, nil
}

// Reconcile compares desired files with observed files and recorded ownership.
// Local edits, missing owned files and unowned destinations block apply, even if
// an unowned file already has the desired bytes. Removed ownership records stay.
// Agreements contains the requirements approved by every other client claiming
// a shared output. The caller must check their manifests before reconciliation.
func Reconcile(compilation adapter.Compilation, ownership Ownership, observed map[string]state.Snapshot, agreements map[string]OutputRequirements) (Result, error) {
	result := Result{
		ResourceActions: make(map[spec.Resource]string),
		Compilation:     compilation,
		Observed:        observed,
		NextOwnership:   ownership.clone(),
	}
	records := make(map[string]int)
	desiredPaths := make(map[string]bool)

	for _, file := range compilation.Files {
		desiredPaths[file.Path] = true
	}

	for index, record := range ownership.Records {
		if record.Key != "" {
			continue
		}

		records[record.Path] = index
		snapshot := observed[record.Path]

		if _, used := record.Claims[compilation.Identity.Client]; !used && !desiredPaths[record.Path] {
			continue
		}

		actual := OutputRequirements{
			SHA256:     sha256.Sum256(snapshot.Content),
			Executable: snapshot.Executable,
		}

		if !snapshot.Exists || !record.requirements().equal(actual) {
			return Result{}, fmt.Errorf("managed artifact %s is missing or locally modified (contents or tracked owner-execute bit); restore it before replanning", record.Path)
		}
	}

	seen := make(map[string]bool)

	for _, file := range compilation.Files {
		if (file.Resource.Kind == spec.SkillKind) != (file.Executable != nil) {
			return Result{}, fmt.Errorf("invalid executable requirement for %s", file.Path)
		}

		if seen[file.Path] {
			return Result{}, fmt.Errorf("duplicate output %s", file.Path)
		}

		seen[file.Path] = true
		before, inspected := observed[file.Path]

		if !inspected {
			return Result{}, fmt.Errorf("no target observation for %s", file.Path)
		}

		recordIndex, owned := records[file.Path]

		if owned {
			desired := OutputRequirements{
				SHA256:     sha256.Sum256(file.Content),
				Executable: file.Executable,
			}
			if err := checkClaim(ownership.Records[recordIndex], compilation.Identity.Client, file.Resource, desired, agreements); err != nil {
				return Result{}, err
			}
		}

		if !owned && before.Exists {
			return Result{}, fmt.Errorf("unmanaged collision at %s (even matching bytes cannot be adopted); review and relocate/remove the file before replanning", file.Path)
		}

		after := state.Snapshot{
			Exists:     true,
			Content:    bytes.Clone(file.Content),
			Executable: cloneExecutable(file.Executable),
		}

		if !state.EqualSnapshot(before, after) {
			action := "create"

			if owned {
				action = "update"
			}

			if result.ResourceActions[file.Resource] != "update" {
				result.ResourceActions[file.Resource] = action
			}

			result.Changes = append(result.Changes, Change{
				File:   file,
				Before: before,
				After:  after,
				Action: action,
			})
		}

		record := Record{
			Claims:     map[client.ID]spec.Resource{compilation.Identity.Client: file.Resource},
			Path:       file.Path,
			SHA256:     sha256.Sum256(file.Content),
			Executable: cloneExecutable(file.Executable),
		}

		if owned {
			record.Claims = result.NextOwnership.Records[recordIndex].Claims
			record.Claims[compilation.Identity.Client] = file.Resource
			result.NextOwnership.Records[recordIndex] = record
		} else {
			result.NextOwnership.Records = append(result.NextOwnership.Records, record)
		}
	}

	for _, record := range ownership.Records {
		if _, used := record.Claims[compilation.Identity.Client]; used && record.Key == "" && !seen[record.Path] {
			result.Retained = append(result.Retained, record.Path)
			result.RetainedResources = append(result.RetainedResources, RetainedResource{
				Resource: record.Claims[compilation.Identity.Client],
				Path:     record.Path,
			})
		}
	}

	if err := reconcileEntries(&result, ownership, seen, agreements); err != nil {
		return Result{}, err
	}

	slices.SortFunc(result.NextOwnership.Records, func(left, right Record) int {
		return bytes.Compare([]byte(recordIdentity(left)), []byte(recordIdentity(right)))
	})
	slices.Sort(result.Retained)

	return result, nil
}

func allowsFile(implementation adapter.Adapter, name string, resource spec.Resource) bool {
	if resource.Kind == spec.SkillKind {
		skillAdapter, ok := implementation.(adapter.SkillAdapter)

		return ok && skillAdapter.AllowsSkillFile(name, resource.ID)
	}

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
