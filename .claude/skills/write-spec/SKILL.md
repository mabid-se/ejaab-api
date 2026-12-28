---
name: write-spec
description: Write the spec for a slice before any test or code. Use at the start of every slice, and whenever agreed behaviour has to change.
---

# Write a spec

No approved spec, no work. Setup tasks in `docs/SETUP.md` are the only exception.

## Steps

1. Find the slice in its milestone file in `docs/milestones/`. Read the requirement files it needs, and search the decisions log for each DEC number it mentions.
2. Look at the existing code for something to reuse.
3. Copy `docs/specs/_TEMPLATE.spec.md` to `docs/specs/<slice-id>-<slug>.spec.md`. Keep every heading in order; write `Not applicable: <reason>` where one doesn't apply.
4. Fill it in:
   - **Goal:** one or two sentences. **Non-goals:** what this slice will not build.
   - **Acceptance criteria:** `AC-1`, `AC-2`… as Given / When / Then with named people (Ali, Hafsa). About ten at most; if there are more, split the slice. Include the matching criteria from `docs/requirements/`.
   - **API contract:** method, path, request, response and errors.
   - **Authorization:** who may do this, and what everyone else sees.
   - **Test evidence:** a table of criterion, test level and where the test goes.
5. Look up facts yourself. Ask the owner only for decisions, in plain words, each with a real example and a recommendation. In a milestone run, ask **all questions together**. For a mockup or a single slice, ask one at a time.
6. Stop with `Status: draft`. Only the owner approves. When they do, set `Status: approved`.

## Keep it simple

- 60 to 120 lines: what, not how. Say each thing once.
- Choose the simplest design that meets the criteria. Nothing for a possible future need.
- New dependency? Name it and say why, so approving the spec approves it.
