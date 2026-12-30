# M4-09: Match explanations

Status: implemented

Built together with M4-10.

## Goal

Every recommendation gets a short explanation in words, made from ready sentences (DEC-009, DEC-102).

## Non-goals

- An AI model. Other languages than English (DEC-110).
- Explanations in search results.
- What must stay hidden: M4-10.

## Acceptance criteria

- **AC-1 (AC-AI-001):** Given Ali prefers 25 to 30 and living in Pakistan, and Hafsa is 28 and lives in the UK, then it says that her age fits, and that she lives in the United Kingdom rather than Pakistan.
- **AC-2 (AC-PRF-006):** Given Ali chose "With my family" as Preferred and Hafsa "Flexible", then it says that she is flexible about living arrangements.
- **AC-3:** Given a result is Worth discussing, then it says what each of them chose and that it is worth talking about.
- **AC-4:** Given several sentences, then matches come first, then things to discuss, then differences.
- **AC-5 (FR-AI-030):** Given any explanation, then it ends with one sentence about why she may still be worth considering.
- **AC-6 (AC-AI-002):** Given any explanation, then it has no percentage or score. An age or height is allowed.
- **AC-7 (FR-AI-031):** Given any explanation, then it never promises a happy marriage or calls someone "perfect".
- **AC-8:** Given Ali has no preferences, then there is only the last sentence.

## Affected modules

`internal/matching`. No migration, endpoint or new dependency.

## API contract

M4-12 and M4-13 return it as `"explanation": { "points": [{ "result", "field", "text" }], "summary" }`. `result` is `match`, `discuss` or `different`.

| Result | Example |
| --- | --- |
| `match` | "Hafsa is 28, which is in the age range you prefer." |
| `discuss` | "You prefer a separate home, and Hafsa would live with your family. This is worth talking about." |
| `different` | "Hafsa lives in the United Kingdom rather than Pakistan." |
| Summary | "You agree on most of what matters to you, and the rest may be worth a conversation." |

## Data and transaction behaviour

A plain function without database access. It covers the viewer's own Preferred and Mandatory items. The text is made when the user opens it and is never stored, so it can't be out of date. This differs from `TECHNICAL_DESIGN` §5, which stores it.

## Authorization behaviour

See M4-10.

## Error behaviour

Not applicable: it always gives at least the summary.

## Observability behaviour

Nothing. Never log an explanation.

## Test evidence

| Criterion | Test | Where |
| --- | --- | --- |
| AC-1 to AC-8 | The function alone, a table of pairs | `internal/matching` |
| Every field has a sentence for each result that it can have | One test that goes through all of them | `internal/matching` |
| The words | Owner reads all sentences | By hand |

Results (2026-12-31):

| Criterion | First run | Now |
| --- | --- | --- |
| AC-1 to AC-5, AC-8 | An empty function: no points and no summary | pass |
| Every field has a sentence, with AC-6 and AC-7 | No points for any field | pass |

Decided while building:

- The function is `explain`, and all sentences are in `sentences.go`. M4-12 and M4-13 must give it the names of the other person's options, of the options above them, and of the options that the viewer prefers.
- "Rather than ..." names at most 3 countries or cities. With more it says "which is different from what you prefer".
- The height is not named, because users choose between cm and feet (DEC-094).
- The API now has the English name of each country, in `internal/profiles/countries.go`.
