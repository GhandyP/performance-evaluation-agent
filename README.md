# 56 — Performance evaluation

## Goal

Turn supplied goals and evidence notes into a draft feedback document while keeping the manager responsible for the decision.

## Run the current prototype

From this case directory:

```bash
export GOOGLE_API_KEY="your-key"
go run .
```

The shared `internal/adkhelper.Run` uses ADK Go v2.2.0, Gemini, and `gemini-flash-latest`; set `ADK_MODEL` to override the model.

Sample prompt:

```text
Draft performance feedback from these goals and evidence notes. Separate observations from interpretations.
```

## What exists now

- `main.go (exists)` sends goals and notes to one focused Gemini ADK agent. It has no rubric, evidence links, or protected-attribute checks. This is intentionally text-only: it does not read an HRIS or publish an evaluation.

## Missing elements

- **Contract:** Define `ReviewInput{goals[], evidence[], period}` -> `FeedbackDraft{strengths[], examples[], goals[], questions[], unknowns[]}`.
- **ADK layer:** Add a rubric-aware output schema and a session per review; do not add a performance-write tool.
- **Domain boundary:** Add goal/evidence import, rubric versioning, redaction, and manager-review adapters.
- **Fixtures and safety:** Test missing goals, unsupported claims, sensitive attributes, and contradictory notes; require manager and HR review.

## Target structure

```text
56-performance-evaluation/
├── main.go (exists)
├── README.md (exists)
├── schema.go (next)
├── feedback.go (next)
├── adapters/hris.go (next)
├── testdata/reviews.json (next)
└── main_test.go (next)
```

## Implementation order

1. Define rubric, observation, example, development-goal, and unknown types.
2. Filter protected or irrelevant attributes before the model call.
3. Generate a draft with evidence links and uncertainty markers.
4. Test missing goals, conflicting notes, and unsupported conclusions.
5. Add review/export only as a manager-approved dry run.

## Done when

- [ ] Every claim points to an evidence note or is labeled as a question.
- [ ] Sensitive attributes do not influence the draft.
- [ ] Fixtures cover missing and contradictory evidence.
- [ ] No evaluation is published without manager and HR approval.

## Next improvement

Define `FeedbackDraft` and validate that each strength has an evidence reference.
