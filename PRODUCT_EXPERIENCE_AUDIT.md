# Independent product-experience audit

Audit the current OpenLune implementation against the intended contributor
experience. This is a review assignment, not an implementation task. Do not
change code or treat the previous implementation session's conclusions as evidence.

## Read first

Read [AGENTS.md](AGENTS.md), then the product principles and intended experience in
[PROJECT_BRIEF.md](PROJECT_BRIEF.md). Read [ARCHITECTURE.md](ARCHITECTURE.md),
[README.md](README.md) and [CLI_EXPERIENCE_PLAN.md](CLI_EXPERIENCE_PLAN.md) for
contracts, usage and presentation intent. Distinguish settled product decisions,
implemented behavior, proposals and qualification evidence. Inspect the working
tree as well as committed code; record the revision and any uncommitted changes
covered by the audit.

## The experience to evaluate

Contributors declare the runtime they need, any runtime version requirement, the
package and its version, and commands to initialize and run it. OpenLune should
turn that intent into a working development environment with little setup burden.
Mise owns package management. Reproducing every transitive dependency or internal
installation detail is not a product goal.

The default CLI should explain the environment, changes, commands and actions
that matter to the contributor. Internal records, hashes and generated-file
details should not dominate routine use. Preserve explicit requirements and
native client meaning, local client choice, working installations and contributor
edits. Safeguards should protect concrete outcomes at a proportionate cost.

Milestone 7d deliberately removes dependency locking and separate resolution and
lock review. Check that this simplifies the actual workflow, rather than merely
renaming its machinery. Do not replace locking with another completeness goal.

## Review approach

Review the whole implemented contributor journey, with particular attention to
provisioning and initialization. Follow representative scenarios through manifest
handling, planning, review, apply, native client configuration, launch and verify:

- First setup with declared runtimes, packages, versions and commands.
- Unchanged reuse, changed declarations and use with a second client.
- Initialization success, failure, retry and intentional rerun.
- Missing installations, partial failures, legacy state and local edits.
- Default output, detailed output and actionable recovery instructions.

Use these as starting points, not an exhaustive checklist. Trace where a
contributor must learn internals, repeat work, make an unnecessary decision or
repair state manually. Check whether declared intent survives each boundary.
Distinguish a runnable server from actual client integration and model behavior.

Challenge existing validation, state, identities, review steps and abstractions.
Code, passing tests and technical documentation describe current behavior; they
do not prove that behavior is desirable. For each restriction, identify its
concrete purpose: invalid input, a documented dependency limitation, an
implementation gap or a necessary OpenLune boundary. Check valid alternatives it
may exclude. Missing qualification alone should normally prompt disclosure.

Prioritize demonstrable friction and credible supported use cases over hypothetical
incompatibilities. Consider a simpler alternative and the user protection it would
retain or lose. Do not classify explicitly deferred capabilities as regressions,
but flag misleading claims or unnecessary obstacles within current scope.

## Evidence and deliverable

Use focused code inspection and proportionate tests or reproductions. Keep probes
in disposable environments and preserve existing contributor state. Label static
inferences, mocked tests, real installation evidence and client runtime evidence
separately. Historical qualification is not proof of current behavior.

Produce a concise report ordered by user impact. For each finding, give:

1. The contributor scenario and expected versus actual behavior.
2. The practical consequence, with file/line references and reproduction evidence.
3. The smallest useful improvement and its tradeoff.
4. Whether it is confirmed, needs evidence or requires a product decision.

Include important areas that align with the intent, checks performed and remaining
coverage gaps. Do not invent findings to meet a quota. Leave implementation for a
separate request.

## Design-source follow-up — 2026-11-14

The increment 8 findings were traced against committed design text and its
implementation at `ba05b5c0`. Several restrictions were explicitly prescribed in
the architecture despite the brief's instruction that complexity serve user
outcomes. Other passages recorded implementation choices as if they were lasting
product boundaries. This is evidence of guidance that could reinforce the
implementation, not proof of an implementing agent's reasoning or whether prose
preceded code in the same commit.

| Finding | Design evidence before correction | Correction |
| --- | --- | --- |
| 8a: Launch edits reinstall tools | Installation and launch explicitly included the full recipe, including launch arguments and environment, in installation identity. | Separate installation requirements from launch settings and preserve successful initialization. |
| 8b: Acquisition failure needs manual repair | Installation and launch directed contributors to move every incomplete installation aside, without distinguishing whether package code had run. | Make failures before package execution retryable; retain inspection for uncertain effects and invalid existing state. |
| 8c: Reused launch changes hidden | No document explicitly authorized hiding these changes. The CLI plan focused on presentation while preserving the existing workflow; the brief already required review of what would run. | Require changed launch details independently of installation readiness. This closes a specification gap rather than reversing an intentional product rule. |
| 8d: Identical MCP declarations conflict | MCP workflow presented the adapters' different type values as a coexistence limit and directed users to separate manifests. | Label this an adapter limitation and temporary workaround; require supported native-format investigation before choosing the replacement. |
| 8e: Relative commands rejected | MCP workflow explicitly said relative executable paths fail; initialization accepted only names or absolute paths. | Classify the restriction as an implementation gap and specify repository-root resolution for explicit relative paths. |
| 8f: Pin changes invalidate launches | Installation and matching placed the mise pin and integration revision in storage and initialization identities. The docs did not explicitly require the exact-version rejection implemented in `Installation.Validate`. | Separate provenance from saved-state compatibility; require an identified incompatibility before invalidation. |
| 8g: Missing preparation files block launch | Installation and launch required checking integration configuration during saved launch and reuse. This could encourage the shared environment validator's broader directory checks. | Separate mise preparation checks from direct-launch prerequisites. |
| 8h: Shadowed values force rerun | Identity and matching explicitly instructed preserving server overrides shadowed by initializer values in the digest. | Match the effective contribution of declarations; retain full declarations for review. |
| 8i: Discovery forces another approval | Apply integration required concrete review whenever an initializer was pending; the CLI plan said to keep existing confirmation stages. | Reassess after discovery and ask again only for material work outside the original approval. |

Git history places the shadowed-override and unconditional-review wording in
`eeb3dd2f6`, the CLI stage-preservation instruction in `4a43a6bf0`, and the normal
installation identity and broad repair/check wording in `ba05b5c02`. Removing
locking in the latter change did not remove these other sources of contributor
work. The obsolete locking example in `AGENTS.md` was also replaced; it was stale
guidance, not evidence that the current installation path still uses locks.

Corrections are recorded in the owning architecture sections, product principles
and CLI plan. Increment 8 now implements those corrections; its qualification record
distinguishes current tests from the historical audit observations. Ownership, literal settings, managed
containment, review-time change detection and explicit retry after uncertain
initializer effects remain justified boundaries. A requirement to preserve all
internal metadata or every existing confirmation stage does not follow from them.
