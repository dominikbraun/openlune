# OpenLune implementation instructions

For implementation work, read [PROJECT_BRIEF.md](PROJECT_BRIEF.md) once per task
and relevant [ARCHITECTURE.md](ARCHITECTURE.md) sections. Reuse unchanged context;
do not reread it each turn. Consult the example and
[QUALIFICATION.md](QUALIFICATION.md) only for a task-specific question. Links
are not a reading checklist.

Do not modify [README.md](README.md); only humans maintain it. It is a loose
project introduction and marketing document, not product documentation.

## Complexity must earn its place

- Justify complexity in the changed area: what contributor outcome it protects,
  why a simpler approach is insufficient, and what failure its removal causes.
  Otherwise simplify or remove it. This includes restrictions, state, abstractions,
  dependencies, approvals, tests, scripts and documents. Existing code is not
  its own justification.
- Prefer removing code and maintenance burden while preserving required behavior.
  Try deletion before adding machinery; remove dead code and superseded scaffolding.
  Avoid speculative frameworks, hidden side effects and unrelated refactoring.
- Explain non-obvious retained complexity in the change summary. Do not create
  justification files, evidence requirements or approval steps.

## Implementation and checks

- Follow the architecture's [validation policy](ARCHITECTURE.md#validation-and-compatibility-policy).
  Let dependencies own syntax and resolution. Check supported interfaces before
  narrowing inputs; tested examples are not allowlists and missing evidence is
  not a reason to reject a valid choice.
- Use focused responsibilities, explicit dependencies and domain-specific names.
  Represent user choices and resource counts as data. Preserve meaningful
  omitted-versus-empty distinctions. Give errors operation/resource context.
- Use the existing Go test suite for implementation and platform checks. Add a
  script or harness only for meaningful behavior it cannot reasonably exercise.
  Cross-platform work alone does not justify platform scripts, evidence files
  or new documents.
- Pull request CI runs on Linux only; macOS and Windows tests first run on main.
  For a change to platform-specific code, run the CI workflow manually on the
  branch before merging (`gh workflow run CI --ref <branch>`); it covers every
  platform.
- Test implementation behavior, valid alternatives and failures at the layer that
  owns them; higher layers test only their own wiring. Tests use production entry
  points; do not export code only for tests. Tests must catch product regressions,
  not enforce evidence bookkeeping or restate constants, pins, digests, styling
  or handwritten examples. Report checks and unverified limits briefly in the
  change summary.

## Documentation

Keep product decisions in the brief, technical boundaries in the architecture,
and working rules here. Update the owner; do not repeat contracts. Keep format
details with code/tests. Distinguish implemented behavior, future work and
proposals; temporary limits are not product rules.

Record routine verification in the change summary. Update
[QUALIFICATION.md](QUALIFICATION.md) only when runtime observations change a
support claim; include versions, environments and limits. Do not create other
qualification or evidence documents. Keep logs ignored and runtime history out
of production data. Commit fixtures only for behavioral tests. Do not duplicate
pins, hashes or assertions in prose. Remove completed plans and superseded
reports; Git retains history. Documents should not record busywork or narrate
code; comments explain caller-relevant intent. Keep responses concise. More text
or artifacts is not progress.

## Go style

- Use clear domain names; `ctx` and `err` are fine when their meaning is immediate.
- Separate logical steps/control structures with blank lines; error checks
  immediately follow their operation.
- Put each named field of multi-field struct literals on its own line, including
  nested literals and tests. Single-field literals may stay compact.
- Group imports as standard library, OpenLune (`github.com/dominikbraun/openlune/...`)
  and third-party, in that order, separated by blank lines.
- Apply these conventions to code and tests; run `gofmt` after Go changes.
