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
	// Client is the contributor's client. A manifest that commits clients
	// covers those; Client may then be empty, and a client it does not list
	// is set up beside them for this checkout.
	Client client.ID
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

// ReplacedOutput is an output of a listed client whose current content apply
// replaces although this checkout has no record of writing it. NativeName
// identifies a shared-document entry.
type ReplacedOutput struct {
	Resource   spec.Resource
	Path       string
	NativeName string
}

// Result is a preview kept in memory. Apply computes it again after confirmation.
// It is not a saved plan and does not guarantee that all writes succeed together.
//
// A run that covers several clients has one Result per client in Clients, in
// run order. The run's Result then holds what apply does for all of them:
// Changes (one per file), Ownership, NextOwnership, OwnershipChanged,
// RecordOnly, UnacceptedDeviations and MCP, the plan the clients share; the
// client Results leave MCP empty.
type Result struct {
	Clients []Result
	// Removed lists the undeclared outputs apply removes or releases.
	Removed []RemovedOutput
	// Replaced lists listed clients' outputs whose current content this
	// checkout has no record of writing.
	Replaced []ReplacedOutput
	// ResourceActions contains "create" or "update" for changed resources and
	// "remove" for a resource whose last outputs are removed.
	// Absence means unchanged. Shared JSON entries are compared independently
	// of document writes. MCP binding changes are recorded by MCP.ServerPlan.
	ResourceActions map[spec.Resource]string
	// Notices describes repository conditions that do not change what apply
	// does: other clients' instruction files and outputs shared between clients.
	Notices []string
	// Unlaunched lists clients outside the plan whose entries still start MCP
	// servers through OpenLune, although the plan drops the saved launches they
	// use. They work again once those clients are applied.
	Unlaunched []client.ID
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
	// RecordOnly reports that the ownership change concerns only listed
	// outputs and releases none that still exists: it records listed outputs
	// in place, renamed or already gone, and a listed client's deviations,
	// which the manifest decides rather than the record. It needs no review.
	RecordOnly bool
	// Listed reports a client the manifest commits. Its deviations are
	// accepted only when the run writes its outputs, not merely recorded.
	Listed bool
	MCP    mcp.Plan
	// writes maps the identity of each output the client's changes write,
	// not remove, to "create" or "update".
	writes map[string]string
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

	if document.Committed() != nil {
		return s.planRun(ctx, req, document)
	}

	return s.planClient(ctx, req, document, nil)
}

// run carries one run's earlier clients into the plan of the next one, so
// each sees the files and ownership the earlier ones leave. Listed holds the
// identities of the listed outputs: those a listed client renders or has a
// record of. They follow the manifest for every client that renders them.
type run struct {
	committed      []client.ID
	covered        []client.ID
	ownership      Ownership
	files          map[string]state.Snapshot
	removedServers []string
	listed         map[string]bool
}

// planRun plans the listed clients, then a contributor's client the manifest
// does not list, as one run.
func (s Service) planRun(ctx context.Context, req Request, document manifest.Manifest) (Result, error) {
	committed := document.Committed()
	covered := slices.Clone(committed)

	if req.Client != "" && !slices.Contains(covered, req.Client) {
		covered = append(covered, req.Client)
	}

	if err := s.checkCommitted(req.RepositoryRoot, document); err != nil {
		return Result{}, err
	}

	setup, err := document.Resolve(covered[0])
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

	// Servers are declared alike for every client, so the run drops the
	// bindings of the ones it releases once, for all clients together.
	progress := &run{
		committed:      committed,
		covered:        covered,
		ownership:      ownership,
		files:          make(map[string]state.Snapshot),
		removedServers: unclaimedServers(ownership, covered, setup.MCP),
		listed:         make(map[string]bool),
	}
	var results []Result

	for _, record := range ownership.Records {
		for id := range record.Claims {
			if slices.Contains(committed, id) && record.Path != mcp.LaunchPath {
				progress.listed[recordIdentity(record)] = true
			}
		}
	}

	for _, id := range covered {
		clientRequest := req
		clientRequest.Client = id
		result, err := s.planClient(ctx, clientRequest, document, progress)
		if err != nil {
			if len(covered) == 1 {
				return Result{}, err
			}

			return Result{}, fmt.Errorf("client %s: %w", id, err)
		}

		progress.ownership = result.NextOwnership

		for _, change := range result.Changes {
			progress.files[change.File.Path] = change.After
		}

		results = append(results, result)
	}

	// The run writes a shared output once, for the first of its clients that
	// finds it differing; the later ones find it written.
	written := make(map[string]string)

	for _, result := range results {
		for identity, action := range result.writes {
			if _, found := written[identity]; !found {
				written[identity] = action
			}
		}
	}

	for index := range results {
		results[index].Removed = keptAfterRun(results[index].Removed, results[index+1:])
		results[index].followRun(written)
	}

	if len(results) == 1 {
		return results[0], nil
	}

	last := results[len(results)-1]
	combined := Result{
		Clients:          results,
		Changes:          runChanges(results),
		Ownership:        ownershipSnapshot,
		NextOwnership:    last.NextOwnership,
		OwnershipChanged: !reflect.DeepEqual(ownership, last.NextOwnership),
		RecordOnly:       true,
		MCP:              results[0].MCP,
	}

	for index := range results {
		combined.UnacceptedDeviations = append(combined.UnacceptedDeviations, results[index].UnacceptedDeviations...)
		combined.RecordOnly = combined.RecordOnly && (!results[index].OwnershipChanged || results[index].RecordOnly)
		results[index].MCP = mcp.Plan{}
	}

	combined.RecordOnly = combined.RecordOnly && combined.OwnershipChanged

	return combined, nil
}

// keptAfterRun drops the clients that release an output later in the run
// from the clients it is kept for. An output none of them keeps is reported
// by the client that removes it.
func keptAfterRun(removed []RemovedOutput, later []Result) []RemovedOutput {
	var outputs []RemovedOutput

	for _, output := range removed {
		if len(output.KeptFor) == 0 {
			outputs = append(outputs, output)

			continue
		}

		output.KeptFor = slices.DeleteFunc(slices.Clone(output.KeptFor), func(id client.ID) bool {
			return slices.ContainsFunc(later, func(result Result) bool {
				return result.Client == id && slices.ContainsFunc(result.Removed, func(other RemovedOutput) bool {
					return other.Path == output.Path && other.NativeName == output.NativeName
				})
			})
		})

		if len(output.KeptFor) != 0 {
			outputs = append(outputs, output)
		}
	}

	return outputs
}

// followRun marks the client's outputs the run writes, whichever of its
// clients writes them, so the client's own review shows them changing. A
// listed client's deviations need acceptance only when the run writes one of
// its outputs.
func (r *Result) followRun(written map[string]string) {
	writes := false
	mark := func(resource spec.Resource, identity string) {
		action, found := written[identity]
		if !found {
			return
		}

		writes = true

		if r.ResourceActions[resource] == "" {
			r.ResourceActions[resource] = action
		}
	}

	for _, file := range r.Compilation.Files {
		if file.Resource.Kind != spec.MCPLaunchKind {
			mark(file.Resource, file.Path)
		}
	}

	for _, entry := range r.Compilation.Entries {
		mark(entry.Resource, entryIdentity(entry))
	}

	if r.Listed && !writes {
		r.UnacceptedDeviations = nil
	}
}

// runChanges merges the clients' changes into one per file: what the file
// is before the run and after its last client.
func runChanges(results []Result) []Change {
	var changes []Change
	positions := make(map[string]int)

	for _, result := range results {
		for _, change := range result.Changes {
			position, found := positions[change.File.Path]
			if !found {
				positions[change.File.Path] = len(changes)
				changes = append(changes, change)

				continue
			}

			merged := &changes[position]
			merged.File = change.File
			merged.After = change.After
			merged.SkillDirectory = change.SkillDirectory

			switch {
			case !merged.After.Exists:
				merged.Action = "remove"
			case merged.Before.Exists:
				merged.Action = "update"
			default:
				merged.Action = "create"
			}
		}
	}

	return slices.DeleteFunc(changes, func(change Change) bool { return state.EqualSnapshot(change.Before, change.After) })
}

// planClient plans one client. Within a run it starts from the files and
// ownership the run's earlier clients leave.
func (s Service) planClient(ctx context.Context, req Request, document manifest.Manifest, progress *run) (Result, error) {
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

	removedServers := unclaimedServers(ownership, []client.ID{req.Client}, setup.MCP)
	listed := false
	var listedOutputs map[string]bool

	if progress != nil {
		ownership = progress.ownership
		removedServers = progress.removedServers
		listed = slices.Contains(progress.committed, req.Client)
		listedOutputs = progress.listed
	}

	installationStatuses := make(map[string]mcp.ServerStatus)
	overrides := mcp.Overrides{
		InstallationStatuses: installationStatuses,
		RemovedServers:       removedServers,
		Plain:                document.Committed() != nil,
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

		if pending, found := progress.file(name); found {
			observed[name] = pending

			continue
		}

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

	if listed {
		for _, file := range compilation.Files {
			if file.Resource.Kind != spec.MCPLaunchKind {
				listedOutputs[file.Path] = true
			}
		}

		for _, entry := range compilation.Entries {
			listedOutputs[entryIdentity(entry)] = true
		}
	}

	agreements, err := s.sharedAgreements(ctx, req, compilation, ownership, mcpPlan, overrides)
	if err != nil {
		return Result{}, err
	}

	jsonc, _ := implementation.(adapter.JSONCAdapter)
	result, err := reconcile(compilation, ownership, observed, agreements, jsonc, listed, listedOutputs)
	if err != nil {
		return Result{}, err
	}

	if mcpPlan.LaunchFile != nil && mcpPlan.LaunchUnused {
		result.releaseLaunchFile()

		covered := []client.ID{req.Client}
		if progress != nil {
			covered = progress.covered
		}

		result.Unlaunched = result.unlaunchedClients(covered)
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

	// Listed outputs follow the manifest. Recording them, renamed or in
	// place, a listed client's deviations and the outputs already gone needs
	// no review; releasing an output that is still there does, and is listed
	// in Removed. A personal client's own outputs and deviations keep the
	// record's rules. The run decides which deviations need acceptance.
	if progress != nil {
		result.Listed = listed
		result.RecordOnly = result.OwnershipChanged && len(result.Removed) == 0 && (listed || onlyListedRecords(req.Client, ownership, result.NextOwnership, listedOutputs))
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

func (r *run) file(name string) (state.Snapshot, bool) {
	if r == nil {
		return state.Snapshot{}, false
	}

	snapshot, found := r.files[name]

	return snapshot, found
}

// onlyListedRecords reports whether a personal client's plan leaves its
// applied setup as it is and changes only records of listed outputs.
func onlyListedRecords(id client.ID, previous, next Ownership, listed map[string]bool) bool {
	applied, found := previous.Clients[id]
	if !found || !reflect.DeepEqual(applied, next.Clients[id]) {
		return false
	}

	records := func(ownership Ownership) map[string]Record {
		byIdentity := make(map[string]Record)

		for _, record := range ownership.Records {
			byIdentity[recordIdentity(record)] = record
		}

		return byIdentity
	}
	before, after := records(previous), records(next)

	for _, identities := range []map[string]Record{before, after} {
		for identity := range identities {
			if !listed[identity] && !reflect.DeepEqual(before[identity], after[identity]) {
				return false
			}
		}
	}

	return true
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
	return reconcile(compilation, ownership, observed, agreements, jsonc, false, nil)
}

// reconcile applies the rule for a listed client's outputs when listed is
// set: the rendering, not this checkout's record, decides whether an output
// is up to date, so an unrecorded or differing output is a reviewed change
// rather than a refusal. Outputs it no longer renders keep the record's rule.
// ListedOutputs holds the identities of the run's listed outputs, which any
// of its clients may render or have a record of.
func reconcile(compilation adapter.Compilation, ownership Ownership, observed map[string]state.Snapshot, agreements map[string]OutputRequirements, jsonc adapter.JSONCAdapter, listed bool, listedOutputs map[string]bool) (Result, error) {
	result := Result{
		ResourceActions: make(map[spec.Resource]string),
		Compilation:     compilation,
		Observed:        observed,
		NextOwnership:   ownership.clone(),
		writes:          make(map[string]string),
	}
	records := make(map[string]int)
	desiredPaths := make(map[string]bool)
	committedPaths := make(map[string]bool)

	for _, file := range compilation.Files {
		desiredPaths[file.Path] = true
		// Launch settings hold this checkout's paths and stay local.
		committedPaths[file.Path] = listed && file.Resource.Kind != spec.MCPLaunchKind
	}

	// Git may check a listed output out with CRLF line endings, which then
	// count as LF. Skill files, marked by their execute requirement, are byte
	// copies of sources checked out the same way and are compared as such.
	ignoresLineEndings := func(path string, executable *bool) bool {
		return executable == nil && (committedPaths[path] || listedOutputs[path])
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
		if !snapshot.Exists && !desiredPaths[record.Path] || committedPaths[record.Path] {
			continue
		}

		if !snapshot.Exists || !record.holds(snapshot, ignoresLineEndings(record.Path, record.Executable)) {
			return Result{}, fmt.Errorf("%s was changed or deleted after OpenLune wrote it; undo that change and edit the manifest's sources instead, then run the command again", record.Path)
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
			if err := checkClaim(ownership.Records[recordIndex], compilation.Client, desired, agreements); err != nil {
				return Result{}, err
			}
		}

		if !owned && before.Exists && !committedPaths[file.Path] {
			return Result{}, fmt.Errorf("%s already exists and OpenLune did not write it; move or delete it, then run the command again", file.Path)
		}

		after := state.Snapshot{
			Exists:     true,
			Content:    bytes.Clone(file.Content),
			Executable: cloneExecutable(file.Executable),
		}

		anyLineEndings := ignoresLineEndings(file.Path, file.Executable)
		upToDate := state.EqualSnapshot(before, after)

		if !upToDate && before.Exists && anyLineEndings {
			upToDate = bytes.Equal(withLF(before.Content), withLF(after.Content))
		}

		if !upToDate {
			action := "create"

			if before.Exists {
				action = "update"
			}

			if committedPaths[file.Path] && before.Exists && !(owned && ownership.Records[recordIndex].holds(before, anyLineEndings)) {
				result.Replaced = append(result.Replaced, ReplacedOutput{
					Resource: file.Resource,
					Path:     file.Path,
				})
			}

			if result.ResourceActions[file.Resource] != "update" {
				result.ResourceActions[file.Resource] = action
			}

			if file.Resource.Kind != spec.MCPLaunchKind {
				result.writes[file.Path] = action
			}

			result.Changes = append(result.Changes, Change{
				File:   file,
				Before: before,
				After:  after,
				Action: action,
			})
		}

		// The record describes the file itself: one left in place may differ
		// from the rendering in line endings, and must still be recognized
		// once it is no longer a listed output.
		recorded := file.Content
		if upToDate {
			recorded = before.Content
		}

		record := Record{
			Claims:     map[client.ID]spec.Resource{compilation.Client: file.Resource},
			Path:       file.Path,
			SHA256:     sha256.Sum256(recorded),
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

	if err := reconcileEntries(&result, ownership, seen, agreements, jsonc, listed); err != nil {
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

// unlaunchedClients lists the clients outside covered that still claim launch
// settings this plan rewrites. The rewrite only drops bindings, so their
// entries lose the saved launches they start.
func (r Result) unlaunchedClients(covered []client.ID) []client.ID {
	index := slices.IndexFunc(r.NextOwnership.Records, func(record Record) bool { return record.Path == mcp.LaunchPath })
	rewrites := slices.ContainsFunc(r.Changes, func(change Change) bool { return change.File.Path == mcp.LaunchPath })

	if index < 0 || !rewrites {
		return nil
	}

	var unlaunched []client.ID

	for _, id := range slices.Sorted(maps.Keys(r.NextOwnership.Records[index].Claims)) {
		if !slices.Contains(covered, id) {
			unlaunched = append(unlaunched, id)
		}
	}

	return unlaunched
}

// unclaimedServers lists the MCP servers the covered clients published and no
// longer declare, unless a client outside them still claims them. Their saved launch
// bindings are removed with their native entries.
func unclaimedServers(ownership Ownership, covered []client.ID, declared map[string]spec.MCPServer) []string {
	published := make(map[string]bool)
	shared := make(map[string]bool)

	for _, record := range ownership.Records {
		for id, resource := range record.Claims {
			if resource.Kind != spec.MCPKind {
				continue
			}

			if slices.Contains(covered, id) {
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
