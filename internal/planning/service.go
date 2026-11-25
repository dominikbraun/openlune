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

// Change replaces one file. Action "remove" deletes it; After does not exist.
type Change struct {
	File   artifact.File
	Before state.Snapshot
	After  state.Snapshot
	Action string
	// SkillDirectory is the removed skill file's own skill directory. Emptied
	// directories are removed up to it, never the parents skills share.
	SkillDirectory string
}

// RemovedOutput identifies an owned output absent from current declarations.
// NativeName identifies an old shared-document entry; Path locates the file or
// document. KeptFor lists the other clients still using the output: only the
// selected client's claim is released and the output stays.
type RemovedOutput struct {
	Resource   spec.Resource
	Path       string
	NativeName string
	KeptFor    []client.ID
}

// Result is a preview kept in memory. Apply computes it again after confirmation.
// It is not a saved plan and does not guarantee that all writes succeed together.
type Result struct {
	// Removed lists the undeclared outputs apply removes or releases.
	Removed []RemovedOutput
	// ResourceActions contains "create" or "update" for changed resources and
	// "remove" for a resource whose last outputs are removed.
	// Absence means unchanged. Shared JSON entries are compared independently
	// of document writes. MCP binding changes are recorded by MCP.ServerPlan.
	ResourceActions map[spec.Resource]string
	// Notices describes repository conditions that do not change what apply
	// does: other clients' instruction files and outputs shared between clients.
	Notices []string
	// UnacceptedDeviations lists compiled deviations the client's last apply did
	// not publish. Apply requires their explicit acceptance.
	UnacceptedDeviations []adapter.Deviation
	Client               client.ID
	Compilation          adapter.Compilation
	Ownership            state.Snapshot
	Observed             map[string]state.Snapshot
	Changes              []Change
	NextOwnership        Ownership
	OwnershipChanged     bool
	MCP                  mcp.Plan
}

type Service struct {
	Loader   manifest.Loader
	Registry *adapter.Registry
	// Executable is the absolute installed OpenLune binary used by MCP clients.
	// It is required only when the manifest declares stdio MCP servers.
	Executable string
	// InstallationStorage locates managed installations. Nil selects each
	// checkout's own storage.
	InstallationStorage mcp.StorageLocator
}

func (s Service) Plan(ctx context.Context, req Request) (Result, error) {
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

	workspace, err := state.OpenWorkspace(req.RepositoryRoot)
	if err != nil {
		return Result{}, err
	}
	defer workspace.Close()

	ownershipSnapshot, err := workspace.Read(OwnershipPath)
	if err != nil {
		return Result{}, err
	}

	ownership, err := decodeOwnership(ownershipSnapshot, s.Registry)
	if err != nil {
		return Result{}, err
	}

	installationStatuses := make(map[string]mcp.ServerStatus)
	overrides := mcp.Overrides{
		InstallationStatuses: installationStatuses,
		RemovedServers:       unclaimedServers(ownership, req.Client, setup.MCP),
	}

	mcpPlan, servers, err := mcp.Prepare(ctx, req.RepositoryRoot, s.Executable, s.InstallationStorage, setup.MCP, overrides)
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

	if err := validateSkillOutputSeparation(req.RepositoryRoot, document.Path, setup, compilation); err != nil {
		return Result{}, err
	}

	manifestPath, err := canonicalManifestPath(req.RepositoryRoot, document.Path)
	if err != nil {
		return Result{}, err
	}

	// Only discovery paths exclusive to other adapters are overlaps. Clients can
	// share instruction conventions; ownership still protects selected outputs.
	var overlap []string
	selectedPaths := implementation.Definition().InstructionPaths

	for _, definition := range s.Registry.Definitions() {
		if definition.Client != req.Client {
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
		if !allowsEntry(implementation, entry.Path, entry.Format, entry.Object, entry.Key) {
			return Result{}, fmt.Errorf("adapter returned unsupported shared entry %s#/%s/%s", entry.Path, entry.Object, entry.Key)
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

	notices, err := instructionOverlapNotices(req.RepositoryRoot, overlap)
	if err != nil {
		return Result{}, err
	}

	agreements, err := s.sharedAgreements(ctx, req, compilation, ownership, mcpPlan, installationStatuses)
	if err != nil {
		return Result{}, err
	}

	jsonc, _ := implementation.(adapter.JSONCAdapter)
	result, err := Reconcile(compilation, ownership, observed, agreements, jsonc)
	if err != nil {
		return Result{}, err
	}

	if mcpPlan.LaunchFile != nil && mcpPlan.LaunchUnused {
		result.releaseLaunchFile()
	}

	if skills, ok := implementation.(adapter.SkillAdapter); ok {
		for index, change := range result.Changes {
			if change.Action == "remove" && change.File.Resource.Kind == spec.SkillKind {
				result.Changes[index].SkillDirectory = skillDirectory(skills, change.File)
			}
		}
	}

	result.NextOwnership.Clients[req.Client] = AppliedClient{
		ManifestPath:       manifestPath,
		AcceptedDeviations: compilation.Deviations,
	}
	result.OwnershipChanged = !reflect.DeepEqual(ownership, result.NextOwnership)

	for _, deviation := range compilation.Deviations {
		if !slices.Contains(ownership.Clients[req.Client].AcceptedDeviations, deviation) {
			result.UnacceptedDeviations = append(result.UnacceptedDeviations, deviation)
		}
	}

	for _, record := range result.NextOwnership.Records {
		if _, used := record.Claims[req.Client]; !used || len(record.Claims) < 2 {
			continue
		}

		var users []string

		for _, id := range slices.Sorted(maps.Keys(record.Claims)) {
			users = append(users, fmt.Sprintf("%s (%s)", id, result.NextOwnership.Clients[id].ManifestPath))
		}

		notices = append(notices, fmt.Sprintf("Shared output %s is used by %s; updates require agreement.", recordIdentity(record), strings.Join(users, ", ")))
	}

	result.Notices = notices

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
// an unowned file already has the desired bytes. Outputs the client no longer
// declares are removed with their ownership; an output another client still
// uses stays and only the client's claim is released.
// Agreements contains the requirements approved by every other client claiming
// a shared output. The caller must check their manifests before reconciliation.
// JSONC support is path-scoped by the selected adapter; nil keeps JSON strict.
func Reconcile(compilation adapter.Compilation, ownership Ownership, observed map[string]state.Snapshot, agreements map[string]OutputRequirements, jsonc adapter.JSONCAdapter) (Result, error) {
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

		if _, used := record.Claims[compilation.Client]; !used && !desiredPaths[record.Path] {
			continue
		}

		// An undeclared output that is already gone needs no restoring: an
		// interrupted apply or the contributor removed it first.
		if !snapshot.Exists && !desiredPaths[record.Path] {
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
			if err := checkClaim(ownership.Records[recordIndex], compilation.Client, file.Resource, desired, agreements); err != nil {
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
			Claims:     map[client.ID]spec.Resource{compilation.Client: file.Resource},
			Path:       file.Path,
			SHA256:     sha256.Sum256(file.Content),
			Executable: cloneExecutable(file.Executable),
		}

		if owned {
			record.Claims = result.NextOwnership.Records[recordIndex].Claims
			record.Claims[compilation.Client] = file.Resource
			result.NextOwnership.Records[recordIndex] = record
		} else {
			result.NextOwnership.Records = append(result.NextOwnership.Records, record)
		}
	}

	for index, record := range ownership.Records {
		if _, used := record.Claims[compilation.Client]; !used || record.Key != "" || seen[record.Path] {
			continue
		}

		if !observed[record.Path].Exists {
			delete(result.NextOwnership.Records[index].Claims, compilation.Client)

			continue
		}

		// The check above established that the file still matches its record.
		if result.undeclared(index, record) {
			result.Changes = append(result.Changes, Change{
				File: artifact.File{
					Resource: record.Claims[compilation.Client],
					Path:     record.Path,
				},
				Before: observed[record.Path],
				Action: "remove",
			})
		}
	}

	if err := reconcileEntries(&result, ownership, seen, agreements, jsonc); err != nil {
		return Result{}, err
	}

	declared := make(map[spec.Resource]bool)

	for _, file := range compilation.Files {
		declared[file.Resource] = true
	}

	for _, entry := range compilation.Entries {
		declared[entry.Resource] = true
	}

	// Instructions the client cannot express stay declared without an output.
	for id := range compilation.Instructions {
		declared[spec.Resource{
			Kind: spec.InstructionsKind,
			ID:   id,
		}] = true
	}

	for _, removed := range result.Removed {
		if len(removed.KeptFor) != 0 {
			continue
		}

		// A declared resource that loses an old output, such as a renamed native
		// entry, is updated rather than removed.
		if !declared[removed.Resource] {
			result.ResourceActions[removed.Resource] = "remove"
		} else if result.ResourceActions[removed.Resource] == "" {
			result.ResourceActions[removed.Resource] = "update"
		}
	}

	result.NextOwnership.Records = slices.DeleteFunc(result.NextOwnership.Records, func(record Record) bool { return len(record.Claims) == 0 })
	slices.SortFunc(result.NextOwnership.Records, func(left, right Record) int {
		return bytes.Compare([]byte(recordIdentity(left)), []byte(recordIdentity(right)))
	})

	return result, nil
}

// undeclared records an owned output the selected client no longer declares.
// Index locates the record in both the applied and the next ownership. It
// reports whether the output itself must be removed: no other client claims it.
func (r *Result) undeclared(index int, record Record) bool {
	output := RemovedOutput{
		Resource: record.Claims[r.Compilation.Client],
		Path:     record.Path,
	}

	if record.Key != "" {
		output.NativeName = record.Key
	}

	for _, id := range slices.Sorted(maps.Keys(record.Claims)) {
		if id != r.Compilation.Client {
			output.KeptFor = append(output.KeptFor, id)
		}
	}

	r.Removed = append(r.Removed, output)
	delete(r.NextOwnership.Records[index].Claims, r.Compilation.Client)

	return len(output.KeptFor) == 0
}

// skillDirectory finds the outermost directory of a skill file that the
// adapter accepts as the skill's own, whatever its subdirectories are named.
func skillDirectory(skills adapter.SkillAdapter, file artifact.File) string {
	for end := 0; ; end++ {
		next := strings.IndexByte(file.Path[end:], '/')
		if next < 0 {
			return ""
		}

		end += next

		if skills.AllowsSkillFile(file.Path[:end]+"/SKILL.md", file.Resource.ID) {
			return file.Path[:end]
		}
	}
}

// releaseLaunchFile gives up the client's claim on launch settings it rewrote
// only to drop bindings. Other clients keep the rewritten file; without them
// it is removed instead.
func (r *Result) releaseLaunchFile() {
	index := slices.IndexFunc(r.NextOwnership.Records, func(record Record) bool { return record.Path == mcp.LaunchPath })
	if index < 0 {
		return
	}

	// The rewrite is already a reviewed change, not an output kept as it was.
	delete(r.NextOwnership.Records[index].Claims, r.Compilation.Client)

	if len(r.NextOwnership.Records[index].Claims) != 0 {
		return
	}

	launch := spec.Resource{Kind: spec.MCPLaunchKind}
	r.Removed = append(r.Removed, RemovedOutput{
		Resource: launch,
		Path:     mcp.LaunchPath,
	})
	r.NextOwnership.Records = slices.Delete(r.NextOwnership.Records, index, index+1)
	r.Changes = slices.DeleteFunc(r.Changes, func(change Change) bool { return change.File.Path == mcp.LaunchPath })
	r.Changes = append(r.Changes, Change{
		File: artifact.File{
			Resource: launch,
			Path:     mcp.LaunchPath,
		},
		Before: r.Observed[mcp.LaunchPath],
		Action: "remove",
	})
	r.ResourceActions[launch] = "remove"
}

// unclaimedServers lists the MCP servers the client published and no longer
// declares, unless another client still claims them. Their saved launch
// bindings are removed with their native entries.
func unclaimedServers(ownership Ownership, selected client.ID, declared map[string]spec.MCPServer) []string {
	published := make(map[string]bool)
	shared := make(map[string]bool)

	for _, record := range ownership.Records {
		for id, resource := range record.Claims {
			if resource.Kind != spec.MCPKind {
				continue
			}

			if id == selected {
				published[resource.ID] = true
			} else {
				shared[resource.ID] = true
			}
		}
	}

	var servers []string

	for _, id := range slices.Sorted(maps.Keys(published)) {
		if _, active := declared[id]; !active && !shared[id] {
			servers = append(servers, id)
		}
	}

	return servers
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

func allowsEntry(implementation adapter.Adapter, name, format, object, key string) bool {
	if format == "toml" {
		tomlAdapter, ok := implementation.(adapter.TOMLAdapter)

		return ok && tomlAdapter.AllowsTOMLEntry(name, object, key)
	}

	if format != "" {
		return false
	}

	jsonAdapter, ok := implementation.(adapter.JSONAdapter)

	return ok && jsonAdapter.AllowsJSONEntry(name, object, key)
}

// Equal compares the reviewed behavior, not raw manifest bytes or repository
// identities. Changes that produce the same preview do not need another review.
func Equal(left, right Result) bool {
	return reflect.DeepEqual(left, right)
}
