# OpenLune implementation instructions

Read [PROJECT_BRIEF.md](PROJECT_BRIEF.md) for product direction and scope, and [ARCHITECTURE.md](ARCHITECTURE.md) for manifest semantics, technical boundaries, and implementation constraints before designing or implementing changes.

Distinguish settled decisions from proposals and open questions, and report unimplemented functionality honestly. Record product decisions in the brief and technical decisions in the architecture document; keep working instructions here without duplicating those contracts.

## Design and code quality

- Make domain distinctions explicit in names and types. Prefer names such as `AdapterVersion` and `ClientVersion` when a generic `Version` would leave the meaning ambiguous.
- Give each type, function, and package a focused responsibility. Keep contracts small and dependencies explicit; avoid hidden state and side effects across architectural boundaries.
- Keep the design open to different uses. Represent user choices and varying numbers of resources as data and collections. Do not turn example packages, runtimes or tested combinations into fixed production rules or closed lists.
- Let dependencies do the work they own. Use their supported interfaces and reported results. Do not copy their resolution rules, interpret private formats or add guessed policies. Keep OpenLune's checks within the boundaries in [ARCHITECTURE.md](ARCHITECTURE.md#boundaries-and-dependencies).
- Represent meaningful differences in data, including omitted versus explicitly empty values. Document invariants, ownership, mutability, and side-effect constraints where callers need them.
- Use the simplest implementation that satisfies the current requirements. Add abstractions and helpers when they clarify a real responsibility or remove meaningful duplication; avoid speculative frameworks, unnecessary wrappers, and generic utility packages.
- State current limits and which combinations have been tested. Keep the model broad enough for other uses. Add support through data and focused integration points when needed; accepting an input does not mean every combination has been tested.
- Handle errors explicitly and add useful operation or resource context. Unsupported behavior must fail clearly rather than silently produce partial results or pretend to succeed.
- Before adding or retaining a rejection, identify its concrete reason: invalid input, a documented dependency limitation, an implementation gap, or a necessary OpenLune boundary. Record the reason with the relevant contract. Missing runtime evidence alone normally calls for a disclosure, not a rejection; follow the [validation policy](ARCHITECTURE.md#validation-and-compatibility-policy).
- Check dependency documentation and supported interfaces before imposing syntax or resolution rules. Do not infer restrictions from examples or a small set of tested inputs.
- Keep changes cohesive and reviewable. Remove dead code, redundant branches, stale comments, and unused scaffolding introduced by the change. Avoid unrelated refactoring.
- Verify behavior with focused tests for meaningful outcomes, edge cases, and failure paths. Run checks appropriate to the change and report any remaining gaps honestly.
- Review whether each validation rule is justified before testing its rejection. Cover valid choices that the rule must preserve. Existing code, tests and documentation establish current behavior, not proof that a restriction is desirable. Revisit inherited restrictions when evidence or requirements change.

## Comments and documentation

- Start with what the function, type or feature does. Then explain the result, side effects and limits that the reader needs to know.
- Use plain words, active sentences and concrete verbs. Explain necessary technical terms when they first appear. Prefer "reads and writes no files" to "performs no filesystem I/O" when it makes the meaning easier to follow.
- Keep one main idea per sentence. Split long explanations into short paragraphs or a list of related points. Avoid packing several rules into one sentence with slashes, semicolons or long strings of nouns.
- Explain intent and constraints rather than narrating obvious code. Keep details that matter to callers: who owns the data, whether it can change, what is validated, and what happens on failure.
- Preserve the technical meaning when simplifying. Distinguish implemented behavior from plans and tested cases from broader support. Claim only guarantees the code enforces, and update comments when behavior changes.

For example:

```go
// Install asks mise to install the requested tools and reports the discovered
// executables and environment. It may download mise, contact registries and run
// package installation code. It does not initialize or launch an MCP server.
```

## Go code style

- Use blank lines within functions to separate logical steps and control structures from surrounding variable definitions and function calls. Keep closely related statements grouped together. Exception: an error check such as `if err != nil` should follow the operation it checks directly, without an intervening blank line. Apply this to named error variables and checks combined with other conditions as well.
- Put each field assignment in a struct literal with multiple named fields on its own line, including nested literals and test fixtures. Keep single-field literals compact where readable.
- Follow the existing variable naming style: use clear, descriptive names of moderate length, such as `repositoryRoot`, `manifestPath`, and `clientID`. Short conventional names such as `ctx`, `err`, and loop variables are appropriate when their meaning is clear from the immediate context.
- Apply these conventions to production code and tests, and run `gofmt` after Go changes.
