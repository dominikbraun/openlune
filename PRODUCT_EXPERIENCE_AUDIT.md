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
