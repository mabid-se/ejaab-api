---
name: diagnosing-bugs
description: Find the real cause of a bug before fixing it. Use when something is broken, failing, throwing an error, flaky or slow.
---

# Diagnosing bugs

Adapted from [mattpocock/skills](https://github.com/mattpocock/skills) (MIT, see `LICENSE`).

**Secrets first:** never show passwords, tokens or personal data in commands or output; write `<REDACTED>`. Never open `.env`: if a setting may be wrong, ask the owner to check it.

## 1. Get a signal

Before forming a theory, find **one command that fails because of this bug**. In order of preference: a failing test, a `curl` request, a small script, steps the owner does by hand.

Run it. It must show the exact problem the owner described, give the same result every time, and take seconds. For a bug that comes and goes, repeat it until it fails often enough to work with.

Can't get one? Stop, say what you tried, and ask for what is missing.

## 2. Make it small

Remove inputs, data and steps one at a time, re-running after each, until only what causes the failure is left.

## 3. List possible causes

Write 3 to 5, most likely first, each with a prediction: "If X is the cause, changing Y will make it pass." Drop any without a prediction. Show the owner the list, then carry on.

## 4. Test the causes

Change one thing at a time. Tag temporary logs, e.g. `[DEBUG-a4f2]`, so they are easy to find and remove. For something slow, measure first.

## 5. Fix it

1. Turn the small case into a test, and see it fail.
2. Fix the cause, not the symptom, with the smallest change.
3. See the test pass, then run the original command again.

If no good place for a test exists, say so: that is a finding too.

## 6. Clean up

- [ ] The original problem is gone.
- [ ] Temporary logs and scripts are removed.
- [ ] The cause is explained in one or two plain sentences, and in the commit message.
