# Environment-centered CLI implementation plan

Status: the original presentation slice and increment 8 corrections are
implemented. Product intent lives in
[PROJECT_BRIEF.md](PROJECT_BRIEF.md#environment-centered-cli--current).
Technical boundaries live in [ARCHITECTURE.md](ARCHITECTURE.md#environment-presentation--current).

This records the completed presentation slice. Its original constraint to keep
all confirmation stages unchanged did not establish their product value.
Increment 8c corrects missing launch changes in default review; 8i replaces
unconditional post-discovery review with initial authorization for expected
command discovery and rechecks for material changes. See the
[product brief](PROJECT_BRIEF.md#increment-8-contributor-workflow-simplification--current)
and [increment 8 evidence](internal/provision/testdata/qualification/increment8/README.md).

## Scope and sequence

Items affected by 8c/8i state the implemented direction. The historical validation
record below describes the original slice; increment 8 has separate evidence.

1. Carry the small amount of typed resource metadata needed for presentation
   through compilation/planning and verification. Include native agent names and
   descriptions; preserve IDs, inherited settings and explicit empty tool lists.
   Derive resource actions from existing artifact identities and plan results.
   Keep meaningful notices structured if they need different presentation.
2. Add `--details` to plan, apply and verify. Render a deterministic, compact
   environment tree by default, including project instructions, agents and MCP
   servers. Use existing terminal styles, wrapping and escaping. Keep complete
   diffs and technical review accessible with details. Plain output changes
   styling only. Include a short hint showing how to request details.
3. Present apply preparation and results in environment terms. Keep the information
   needed to approve commands and effects. Show launch changes even when tools
   are already installed. Additional approval requires a material decision;
   discovery or reconstruction of internal metadata alone does not justify it.
   Distinguish planned configuration, prepared prerequisites and actual runtime
   execution. Make unchanged apply concise. Keep failure and repair guidance.
4. Present verification using the same resource vocabulary and existing offline
   result. Group findings where useful, keeping actionable errors and nonzero
   exit status. Show technical paths in details unless needed to locate a problem.
5. Update README, runnable walkthroughs and output-sensitive tests. Validate both
   clients with fresh plan/apply/verify and unchanged apply in temporary projects.
   Run focused tests and the full Go suite; inspect representative actual CLI
   output in plain, detailed and narrow-terminal modes. Record what ran and any
   remaining gaps here. Mark the contracts current only after implementation.

## Acceptance checks

- A fresh default plan makes the intended agents and servers understandable
  without reading JSON, hashes, native generated paths or ownership records.
- Multiple resources remain data, not a fixed example-specific layout. A custom
  native name and description appear correctly; stable IDs remain available
  where needed to identify commands or distinguish resources.
- Added, changed and unchanged resources are distinguishable. Changed launch
  commands, arguments and declared overrides remain visible when installations
  are reused. Internal records do not masquerade as extra user resources.
- Tool inheritance, explicit empty lists, model/effort and server exposure are
  accurate. The display never implies agent MCP access that is unimplemented.
- Retained resources and discovery overlaps remain visible, while routine
  compatibility explanations do not overwhelm the normal view.
- Pending installation/initialization and explicit retry/rerun needs remain
  understandable. Concrete commands are reviewed before execution. Technical
  detail selection never changes authorization or application behavior.
- `--details` preserves full technical inspection. `--plain`, redirected output,
  color flags, cancellation, escaping and MCP protocol separation still work.
- Verify and apply success wording claims only checked/configured behavior.
  No runtime qualification is inferred from offline tests.

## Deferred

Interactive tree navigation, a new status command, machine-readable JSON output,
persisted presentation preferences, resource deletion/adoption, new manifest
features and changes to provisioning/approval semantics are outside this slice.
That historical scope does not constrain increment 8's workflow corrections.

## Implementation and validation — 2026-11-13

The default presentation is implemented in `internal/cli/environment.go`.
Compilation carries agent names and descriptions. Reconciliation records actions
per resource and per JSON entry; MCP planning compares each saved launch binding.
Managed replacement recipes show their final recipe-derived launch target before
installation. Increment 7d removed unresolved/lock-review presentation; apply
reviews declared runtimes, packages and commands and reports installation progress.

`--details` preserves full review for plan/apply and adds technical inspection to
verify. Presentation flags do not change requests, approvals, rechecks or side
effects. Default initialization review shows quoted command arguments, declared
environment overrides, execution context, explicit retry/rerun needs and remaining
effects. Unchanged initialization stays compact. Retained native profiles and
server entries remain visible; retained internal launch settings are identified
as settings rather than discoverable client resources.

Validation completed:

- `env GOCACHE=/private/tmp/openlune-cli-review-cache go test ./...` passed.
- `env GOCACHE=/private/tmp/openlune-cli-review-cache go vet ./...` passed.
- Focused CLI/MCP tests passed after the final presentation refinements. New
  coverage includes both clients, multiple shared JSON entries, independent
  server updates, launch-only changes, native renames and retained entries,
  omitted/empty tool choices, initialization states, pending command discovery,
  terminal escaping and 32-column output. Existing approval, cancellation,
  recheck, zero-write reuse and protocol tests continue to pass.
- Built `/private/tmp/openlune-cli-environment` and ran fresh plain plan,
  detailed plan, apply, verify and unchanged apply in separate temporary copies
  of `examples` for both clients. All commands returned zero. The default
  fresh plan used 15 lines, compared with 56/59 in detailed mode. Captured outputs
  live in `/private/tmp/openlune-environment-check-vnjamjt8` for this review.
- Inspected actual 32-column PTY output and normal redirected output. Narrow
  layouts preserve text and escape controls; the suggested next shell command
  remains unbroken so its literal arguments remain copyable.
- Independent review exercised two external MCP servers and an external
  initializer through plan, apply, verify and unchanged apply in a temporary
  repository, including detailed inspection.

These are offline configuration and local fixture checks. No new client runtime
qualification, registry resolution or real managed installation was performed.
The existing runtime evidence and platform limits remain unchanged.

### Presentation hierarchy refinement

Resource names now use the existing accent; branches, field labels and unchanged
items are muted. Added resources and checked/reused prerequisites use green,
updates and pending work use amber, and verification failures use red. Details
reuse the same typed preparation styles. Plain output preserves identical text,
including terminal escaping and narrow layouts. No planning or execution behavior
changed, and no dependencies were added.

Focused styling tests check colored spans, escaped declaration controls, color
policy, and equality between stripped colored output and plain output at 80 and
32 columns. Independent actual PTY checks at both widths passed using temporary
external-server fixtures; normal-width captures also cover plan, apply and verify.
Captured outputs are in `/private/tmp/openlune-style-review-xeb_w6n1`; the executable
is `/private/tmp/openlune-cli-styled`.

After this refinement, the focused CLI tests, full `go test ./...` suite,
`go vet ./...`, and `git diff --check` passed using the temporary Go cache
described above.
