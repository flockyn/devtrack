<!-- Target the release branch the change belongs to (0.x for now). Title: that branch in brackets, then what changed, as in Laravel: "[0.x] Add GitHub code host". -->

## What does this change?

<!-- A short description of the change, and the issue it closes, if any: "Closes #123". -->

## Why?

<!-- The problem it solves, or the use case behind it. -->

## How was it tested?

<!-- make test lint, plus how you ran it: a commit in a test repo, devtrack daily on a sample day, the OS you tried... -->

## Checklist

- [ ] The pull request targets `0.x` and its title starts with `[0.x]`.
- [ ] `make test lint` passes.
- [ ] Changed logic in `internal/`? I added or updated tests.
- [ ] Changed an interface? I ran `make mocks` and committed the generated mocks.
- [ ] Touched paths, locks, permissions or the scheduler? It works on Linux, macOS and Windows.
- [ ] No personal data, secrets or credentials, including in tests and fixtures.
- [ ] Updated the README or the docs if behaviour or settings changed.
