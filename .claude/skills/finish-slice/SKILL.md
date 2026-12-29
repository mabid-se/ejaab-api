---
name: finish-slice
description: Check a finished slice and hand it over. Use before saying any slice, fix or change is done.
---

# Finish a slice

## 1. Run every check

Run all the checks in `AGENTS.md` or `package.json` and read the output. If one fails, fix the cause. If one can't run, say which and why.

## 2. Review the change twice

Read the whole `git diff` and any new files. Don't start extra agents for this.

**Against the spec**
- Is every acceptance criterion built and tested?
- Is anything there that the spec didn't ask for? Remove it.

**Against `docs/STANDARDS.md`** (use its review checklist)
- Would something simpler do? Look for unused options, wrappers that only pass values on, and tiny files.
- Is something copied that should be reused?

**Privacy**
- Can anyone see a field they shouldn't? Could a message reveal a rejection, a block or a dealbreaker?
- Any personal data, token or message content in logs, errors or tests?
- No `.env` file or secret among the changed files. Check names only; never open one.

## 3. Hand over

1. Set the spec to `Status: implemented` and update `docs/PROGRESS.md`.
2. Tell the owner in about 5 lines: what works now, how to try it, what you assumed, anything not tested.
3. In a milestone run, commit with a Conventional Commits message and push the slice's branch, as the Workflow in `AGENTS.md` says. Otherwise **do not commit or push**: give the message to copy.
