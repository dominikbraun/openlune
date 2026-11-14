# OpenLune implementation instructions

Read [PROJECT_BRIEF.md](PROJECT_BRIEF.md) for product intent and priorities.
For design or code changes, read the relevant sections of
[ARCHITECTURE.md](ARCHITECTURE.md). Consult examples and qualification records
only when they help the current task; do not load every document by default.

## Working rules

- Start from the contributor outcome. Before adding or retaining a rejection,
  record, abstraction, approval, test, script or document, identify the concrete
  problem it solves. This is a reasoning check, not a requirement to write a justification.
  Existing code, tests and documentation do not justify their own retention.
  Follow the architecture's [validation policy](ARCHITECTURE.md#validation-and-compatibility-policy).
- Let dependencies own their syntax and resolution. Check supported interfaces
  before narrowing inputs; tested examples are not production allowlists.
- Use focused responsibilities, explicit dependencies and domain-specific names
  such as `AdapterVersion` and `ClientVersion`. Represent user choices and varying
  resource counts as data. Preserve meaningful omitted-versus-empty distinctions.
- Prefer the simplest implementation that serves the current requirement.
  Avoid speculative frameworks, hidden side effects and unrelated refactoring.
  Remove dead code and scaffolding introduced by the change.
- Handle errors with operation/resource context. Verify meaningful outcomes,
  valid alternatives and failure paths with checks appropriate to the change.
  Report what ran, current limits and any unverified claims.
- Tests should catch a product regression. Do not add tests that merely require
  evidence records, dates or source counts, or validate handwritten examples
  without exercising the implementation. Prefer existing test infrastructure;
  add a separate harness only for behavior it cannot reasonably exercise.

## Documentation

Keep product decisions in the brief, technical boundaries in the architecture,
and working instructions here. Update the owning document instead of repeating
a contract elsewhere. Keep format details with code and tests. Qualification
needs executable checks and a concise summary of observed results, tested
versions/environments and remaining limits. Use one existing guide rather than
adding reports per increment, platform or run. Keep generated logs local and
ignored; commit qualification data only when a test uses it to check behavior.
Do not duplicate pins, hashes or test assertions in prose. Remove completed task
plans and superseded reports; Git retains history.

Distinguish implemented behavior, agreed future work and proposals. Write brief,
plain explanations of purpose, effects, ownership and limits. Do not narrate code
or turn a temporary implementation limitation into a permanent product rule.
Comments should explain what callers need to know, not restate each operation.

## Go style

- Use clear domain names; short conventional names such as `ctx` and `err` are
  appropriate where their meaning is immediate.
- Separate logical steps and control structures with blank lines. An error check
  immediately follows the operation it checks.
- Put each named field of a multi-field struct literal on its own line, including
  nested literals and test fixtures. Single-field literals may stay compact.
- Apply these conventions to code and tests, and run `gofmt` after Go changes.
