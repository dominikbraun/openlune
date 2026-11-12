# OpenLune implementation instructions

Read [PROJECT_BRIEF.md](PROJECT_BRIEF.md) for product direction and scope, and [ARCHITECTURE.md](ARCHITECTURE.md) for manifest semantics, technical boundaries, and implementation constraints before designing or implementing changes.

Distinguish settled decisions from proposals and open questions, and report unimplemented functionality honestly. Record product decisions in the brief and technical decisions in the architecture document; keep working instructions here without duplicating those contracts.

## Design and code quality

- Make domain distinctions explicit in names and types. Prefer names such as `AdapterVersion` and `ClientVersion` when a generic `Version` would leave the meaning ambiguous.
- Give each type, function, and package a focused responsibility. Keep contracts small and dependencies explicit; avoid hidden state and side effects across architectural boundaries.
- Represent meaningful differences in data, including omitted versus explicitly empty values. Document invariants, ownership, mutability, and side-effect constraints where callers need them.
- Use the simplest implementation that satisfies the current requirements. Add abstractions and helpers when they clarify a real responsibility or remove meaningful duplication; avoid speculative frameworks, unnecessary wrappers, and generic utility packages.
- Write comments that explain intent, constraints, tradeoffs, and limitations. Do not narrate obvious code or claim guarantees that the implementation does not enforce. Keep comments accurate as code changes.
- Handle errors explicitly and add useful operation or resource context. Unsupported behavior must fail clearly rather than silently produce partial results or pretend to succeed.
- Keep changes cohesive and reviewable. Remove dead code, redundant branches, stale comments, and unused scaffolding introduced by the change. Avoid unrelated refactoring.
- Verify behavior with focused tests for meaningful outcomes, edge cases, and failure paths. Run checks appropriate to the change and report any remaining gaps honestly.

## Go code style

- Use blank lines within functions to separate logical steps and control structures from surrounding variable definitions and function calls. Keep closely related statements grouped together. Exception: an error check such as `if err != nil` should follow the operation it checks directly, without an intervening blank line. Apply this to named error variables and checks combined with other conditions as well.
- Put each field assignment in a struct literal with multiple named fields on its own line, including nested literals and test fixtures. Keep single-field literals compact where readable.
- Follow the existing variable naming style: use clear, descriptive names of moderate length, such as `repositoryRoot`, `manifestPath`, and `clientID`. Short conventional names such as `ctx`, `err`, and loop variables are appropriate when their meaning is clear from the immediate context.
- Apply these conventions to production code and tests, and run `gofmt` after Go changes.
