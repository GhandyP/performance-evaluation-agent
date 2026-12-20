# Performance Evaluation Agent

Draft evidence-based performance feedback from goals and evidence notes while keeping the manager responsible for the decision. Built as a Go CLI on **Google ADK Go v2** (`google.golang.org/adk/v2 v2.9.2`, Gemini), with deterministic zero-key offline execution, protected-attribute redaction, and a two-phase manager + HR approval gate before any export.

**Demo only, not an HR system.** Use synthetic data. Every run works on local fixture files; the export step is always a dry run that writes the artifact to stdout and never touches a system of record.

---

## Why This Project Exists

AI-drafted performance reviews fail in real workplaces when the model states conclusions nobody can trace back to observations. A feedback draft must be auditable: if a manager cannot point to the note behind every strength, the draft is not feedback — it is an unverified claim about a person.

This project turns **Case #56 ("Performance evaluation")** from a text-only prompt prototype into a standalone, testable agent that demonstrates the engineering patterns required for that auditability:

- **Typed domain contract:** `ReviewInput{goals[], evidence[], period}` is transformed into `FeedbackDraft{strengths[], examples[], goals[], questions[], unknowns[]}`, where every strength and example claim carries explicit evidence references.
- **Evidence-linked claims:** every claim points to an evidence note or is labeled as a question; ungrounded statements are routed to `questions`/`unknowns` instead of being asserted.
- **Privacy boundary before inference:** protected attributes are filtered and redacted deterministically before any model call, so sensitive attributes cannot influence the draft.
- **Approval-gated dry-run export:** no draft leaves the process unless both a manager and an HR reviewer have approved it, and even then the export is a dry-run artifact only.
- **Deterministic zero-key offline mode** for reproducible demos, tests, and CI, alongside live Gemini execution.

---

## Architecture & Guardrails

```mermaid
flowchart LR
    CLI["CLI (--demo, --input, --fixture, --approve-manager, --approve-hr)"] --> Redact["Redaction: protected-attribute filter before any model call"]
    Redact --> Agent["ADK Go v2 llmagent (rubric-aware OutputSchema, no tools)"]
    Agent --> Draft["FeedbackDraft (evidence-linked claims, questions, unknowns)"]
    Draft --> Gate["Two-phase approval gate: Manager review → HR review"]
    Gate --> Export["DryRunExport: dry-run artifact to stdout only"]
```

### Key Guardrails

- **Evidence-linked claims (`feedback.go`):** every `Strengths`/`Examples` claim must reference at least one existing evidence id, otherwise the draft is rejected and the ungrounded statement must be expressed as a `Question` or `Unknown`. Observations are separated from interpretations, and missing goals or evidence produce explicit `Unknowns` rather than silent gaps.
- **Protected-attribute redaction (`redaction.go`):** age, gender, ethnicity, nationality, religion, marital/family status, disability, and health mentions are filtered and redacted from goals and evidence **before any model call**, with counts of removals reported without leaking the values.
- **Rubric versioning (`adkrunner.go`):** the rubric (`Rubric{Version, Criteria[]}`) is versioned, embedded in the agent instruction, and echoed on the draft so a draft is always traceable to the rubric version it was scored against.
- **Structured output, no write tool (`adkrunner.go`):** the agent is an ADK Go v2 `llmagent` with a typed `genai.Schema` output schema, one in-memory session per review, and **no tools at all** — there is no performance-write tool anywhere in the codebase.
- **Two-phase approval gate (`approval.go`):** a draft must pass `Draft → ManagerReview (approve|reject) → HRReview (approve|reject) → Exportable`. Without both approvals the draft is printed with the line `export withheld: manager and HR approval required`; any rejection stops the flow with zero side effects.
- **Dry-run export only (`adapters/hris.go`):** an approved draft is exported as a dry-run artifact to stdout — never to an HRIS or any system of record. There is no network write path.

### Done When

- [x] Every claim points to an evidence note or is labeled as a question.
- [x] Sensitive attributes do not influence the draft.
- [x] Fixtures cover missing and contradictory evidence.
- [x] No evaluation is published without manager and HR approval.

---

## Quickstart (Zero-Key Offline Mode)

No API key is required. The default `--mode offline` runs the full pipeline — redaction, rubric instruction, deterministic ADK model, evidence-link validation, and the approval gate — against the bundled `testdata/reviews.json` fixture.

```bash
# 1. Run the offline demo (Markdown draft, zero API key)
go run . --demo

# 2. Same demo via Make
make demo

# 3. Structured JSON output for tooling
make demo-json
```

Without `--approve-manager` and `--approve-hr`, the draft still prints, but the output ends with:

```text
export withheld: manager and HR approval required
```

---

## Live Gemini Mode

To run the same agent against Google Gemini, export `GOOGLE_API_KEY` and pass `--mode live`:

```bash
export GOOGLE_API_KEY="your-key"
go run . --mode live --model gemini-flash-latest
```

Live mode requires `GOOGLE_API_KEY`; without it the CLI exits with an error naming the variable. The environment variable `ADK_MODEL` overrides the default model (`gemini-flash-latest`).

---

## CLI Reference

| Flag | Default | Description |
| --- | --- | --- |
| `--demo` | `false` | Run the deterministic offline demo against the bundled fixture; no API key needed. |
| `--input` | `testdata/reviews.json` | Path to the review input JSON file containing the review fixtures. |
| `--fixture` | `complete` | Fixture class to load: `complete`, `missing_goals`, `unsupported_claims`, `sensitive_attributes`, or `contradictory_notes`. |
| `--format` | `markdown` | Output format for the draft: `markdown` or `json`. |
| `--mode` | `offline` | Execution mode: `offline` (deterministic zero-key model) or `live` (Gemini API, requires `GOOGLE_API_KEY`). |
| `--model` | `gemini-flash-latest` | Gemini model for live mode (the `ADK_MODEL` environment variable also overrides it). |
| `--approve-manager` | `""` | Manager name approving the draft (non-interactive approval, e.g., `--approve-manager "A. Rivera"`). |
| `--approve-hr` | `""` | HR reviewer name approving the draft; both approvals are required before the dry-run export. |

---

## Project Structure

```text
performance-evaluation-agent/
├── .github/
│   └── workflows/
│       └── ci.yml               # CI: vet, race tests, build, zero-key offline smoke
├── adapters/
│   └── hris.go                  # Goal/evidence import from local fixtures + dry-run export (no network writes)
├── testdata/
│   └── reviews.json             # Fixtures: complete, missing_goals, unsupported_claims, sensitive_attributes, contradictory_notes
├── adkrunner.go                 # ADK Go v2 llmagent wiring, rubric instruction, output schema, static offline model
├── adkrunner_test.go            # Agent configuration, mode resolution, and no-write-tool tests
├── approval.go                  # Two-phase manager + HR approval gate and withheld-export behavior
├── approval_test.go             # Approval-gate side-effect and rejection tests
├── feedback.go                  # Evidence-linked draft generation and claim validation
├── feedback_test.go             # Evidence-link validation and ungrounded-claim routing tests
├── redaction.go                 # Protected-attribute filtering and redaction before any model call
├── redaction_test.go            # Redaction class coverage and no-leak tests
├── schema.go                    # ReviewInput/FeedbackDraft contract types
├── schema_test.go               # JSON shape, evidence-reference, and rejection tests
├── fixtures_test.go             # Five fixture-class safety tests
├── main.go                      # CLI entrypoint and flag wiring
├── Makefile                     # Developer workflows (test, lint, build, demo, demo-json, clean)
├── go.mod                       # Module github.com/GhandyP/performance-evaluation-agent
├── go.sum                       # Dependency checksums
├── .gitignore                   # Binary, coverage, env, and editor noise exclusions
├── LICENSE                      # MIT License
└── README.md                    # This document
```

---

## Development & Testing

Run the verification suite locally with zero API keys:

```bash
make lint        # go vet ./...
make test        # go test -race -v ./...
make build       # go build -o bin/performance-evaluation-agent .
```

Or run Go's tooling directly:

```bash
go test -race ./...
go vet ./...
```

`GOOGLE_API_KEY` is never required for tests or CI; every check runs offline.

---

## License

Released under the [MIT License](LICENSE) — Copyright (c) 2026 GhandyP.
