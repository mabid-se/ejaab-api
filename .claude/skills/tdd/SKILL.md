---
name: tdd
description: Test-first development, one small behaviour at a time. Use for every change to behaviour after its spec is approved, and for every bug fix.
---

# Test-driven development

Adapted from [mattpocock/skills](https://github.com/mattpocock/skills) (MIT, see `LICENSE`).

## The loop

Take one acceptance criterion at a time:

1. **Red:** write one test. Run it, and check that it fails because the behaviour is missing, not because of a typo.
2. **Green:** write only enough code to pass. Nothing for later tests.
3. Repeat for the next behaviour. Don't write all the tests first: each one should use what the last one taught you.
4. When the criteria pass, tidy up with the tests green, then run every check in the project.

Record the failing and passing result for each criterion under "Test evidence" in the spec.

## Where tests go

Test at a public boundary, never inside. The approved spec lists these boundaries; if you need another, tell the owner.

| Project | Boundary |
|---|---|
| Go API | The HTTP endpoint; plain functions for rules such as matching |
| Web, admin | What the user sees and does; tRPC procedures |
| Mobile | What the user sees and does; hooks |

## A good test

- Reads like a sentence: "an unverified user cannot send an invitation".
- Checks behaviour, so it survives a rewrite of the inside.
- Has an expected value from the spec or a worked example, **never recalculated the way the code does it**.
- Creates its own fake data and doesn't depend on other tests.
- Checks through the interface: create, then read back.

## Mocks

Mock only what is outside our control: email, storage, push, the image model, time and the network. In the apps, mocked API responses must match `openapi.yaml`, so they can't describe something the real API never returns. Never mock our own functions.

## Not allowed

- Weakening, skipping or deleting a test to get a pass. If the spec is wrong, stop and tell the owner.
- Production code that no test asked for.

Exempt: configuration, generated code, shadcn primitives and documents.
