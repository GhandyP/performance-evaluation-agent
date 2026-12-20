# ODD Feature: Performance Evaluation Feedback Agent (GitHub Portfolio)

- **Objective:** Turn Case 56 (`56-performance-evaluation`) into a standalone Go + ADK Go v2 GitHub portfolio repository that drafts evidence-linked performance feedback while keeping the manager responsible for the decision.
- **Branch & Delivery:** `feat/performance-evaluation-portfolio` (after `git init` on `main`) | Delivery strategy: `ask-on-risk` (work-unit commits on the feature branch; push/PR/merge stay human decisions) | Forecast: ~950–1,100 authored changed lines across 7 work-unit commits (~120–220 lines each).
- **Test Runner:** `go test -race ./...` and `go vet ./...` (Go 1.27.4); no check may require `GOOGLE_API_KEY`.

## Specs

- **S1 — Standalone repository and Go module bootstrap**
  - Initialize Git (`main` as default branch) and work on `feat/performance-evaluation-portfolio`.
  - `go.mod` module `github.com/GhandyP/performance-evaluation-agent` (confirm name), Go 1.27.4, requiring `google.golang.org/adk/v2 v2.9.2` and `google.golang.org/genai v1.77.0` (mirrors `55-employee-onboarding/go.mod`).
  - Add `.gitignore` (`.atl/`, `skills/`, binary names, `/bin/`, `coverage.out`, `.env`/`.env.*` with `!.env.example`, editor/OS noise), `LICENSE` (MIT, "Copyright (c) 2026 GhandyP"), and `Makefile` with targets `test`, `lint`, `build`, `demo`, `demo-json`, `clean`.
  - *Check:* `go build ./... && go vet ./... && go test -race ./...` passes with `GOOGLE_API_KEY` unset.

- **S2 — Domain contract**
  - User spec (verbatim): `Define ReviewInput{goals[], evidence[], period} -> FeedbackDraft{strengths[], examples[], goals[], questions[], unknowns[]}.`
  - `schema.go` defines `ReviewInput{Goals []Goal, Evidence []Evidence, Period Period}` and `FeedbackDraft{Strengths []Claim, Examples []Claim, Goals []DevelopmentGoal, Questions []Question, Unknowns []Unknown}`, where every `Claim` carries `EvidenceIDs []string`.
  - Reject input with no goals or no evidence notes (typed validation error; no empty draft is produced).
  - *Check:* `schema_test.go` pins the JSON shape, the evidence-reference field, and both rejection paths (exact error text and exit behavior).

- **S3 — Protected-attribute filter and redaction**
  - User spec (verbatim): `Filter protected or irrelevant attributes before the model call.` and `Sensitive attributes do not influence the draft.`
  - `feedback.go` deterministically filters/redacts protected attributes (age, gender, ethnicity, nationality, religion, marital/family status, disability, health) from goals and evidence before any model call, and reports counts of what was removed without leaking the values.
  - Counterfactual test: changing a protected attribute in the same fixture yields a byte-identical filtered prompt.
  - *Check:* tests cover every listed class and assert the redacted values never appear in the model request.

- **S4 — Rubric-aware ADK Go v2 layer**
  - User spec (verbatim): `Add a rubric-aware output schema and a session per review; do not add a performance-write tool.`
  - README prototype note (verbatim): `The shared internal/adkhelper.Run uses ADK Go v2.2.0, Gemini, and gemini-flash-latest; set ADK_MODEL to override the model.` — the standalone repo owns its own `adkrunner.go` (ADK v2 APIs of 55: `google.golang.org/adk/v2/agent`, `.../agent/llmagent`, `.../model`, `.../model/gemini`, `.../runner`, `.../session`) instead of the cookbook's shared helper.
  - `llmagent.Config{Name, Description, Model, Instruction, OutputSchema, OutputKey, Tools: nil}` with a `genai.Schema` output schema; one in-memory session per review (`session.InMemoryService()`, `session.CreateRequest`); `ADK_MODEL` override, default `gemini-flash-latest`; live mode requires `GOOGLE_API_KEY`.
  - Zero-key offline mode: deterministic `StaticOfflineModel` implementing `model.LLM` (`Name`, `Capabilities`, `GenerateContent`) returning a `FeedbackDraft` JSON.
  - No performance-write tool exists anywhere; a test asserts `Tools` is empty on the configured agent.
  - Rubric is versioned: `Rubric{Version string, Criteria []Criterion}` goes into the instruction and the version is echoed on the draft.
  - *Check:* tests pass with `GOOGLE_API_KEY=""`; live mode without a key errors mentioning `GOOGLE_API_KEY`; unknown mode errors.

- **S5 — Evidence-linked draft generation**
  - User spec (verbatim): `Generate a draft with evidence links and uncertainty markers.` and `Every claim points to an evidence note or is labeled as a question.`
  - `feedback.go` validates every `Strengths`/`Examples` claim: it must reference at least one existing evidence id, otherwise the draft is rejected and ungrounded statements must be expressed as `Questions`/`Unknowns`. Observations are separated from interpretations; missing goals or evidence produce explicit `Unknowns`.
  - *Check:* tests reject an unsupported claim, accept a referenced claim, and route ungrounded statements to `questions`/`unknowns`.

- **S6 — Fixtures and safety tests**
  - User spec (verbatim): `Test missing goals, unsupported claims, sensitive attributes, and contradictory notes; require manager and HR review.` and `Fixtures cover missing and contradictory evidence.`
  - `testdata/reviews.json` holds five classes: complete review, missing goals, unsupported claims, protected-attribute-bearing notes, contradictory notes.
  - Tests assert each fixture yields the expected typed outcome and never produces an ungrounded strength.
  - *Check:* `go test -race ./...` covers all five fixture classes.

- **S7 — Manager+HR approval gate and dry-run adapters**
  - User spec (verbatim): `Add goal/evidence import, rubric versioning, redaction, and manager-review adapters.` / `Add review/export only as a manager-approved dry run.` / `No evaluation is published without manager and HR approval.`
  - `approval.go` implements the two-phase gate: `Draft -> ManagerReview(approve|reject) -> HRReview(approve|reject) -> Exportable`; export is a dry run that writes nothing until both approvals; any rejection stops with zero side effects.
  - `adapters/hris.go` imports goals/evidence from a local JSON/CSV fixture and exports an approved draft only as a dry-run artifact (stdout/plan, never to a system of record); no network write path.
  - `main.go` is the CLI: offline demo (`--demo`) and dry-run export (`--format json|markdown`).
  - *Check:* tests prove export refuses without both approvals and that rejected runs leave stored data/counters unchanged.

- **S8 — GitHub portfolio polish**
  - Rewrite `README.md` with H2 sections mirroring 55: Why This Project Exists · Architecture & Guardrails · Quickstart (Zero-Key Offline Mode) · Live Gemini Mode · CLI Reference · Project Structure · Development & Testing · License; keep the "Done when" checklist ticked and drop the "next"/"missing" placeholders.
  - Add `.github/workflows/ci.yml` (push `main`/`feat/**`, pull_request): `go vet ./...`, `go test -race -v ./...`, `go build ./...`, offline smoke `go run . --demo --format json > /dev/null`.
  - Close the ODD log with the delivered commit per task.

## Tasks

- [x] `T1` (`S1`) — Bootstrap standalone Go module + ADK v2 deps, git init on `main`/branch, `.gitignore`, `LICENSE`, `Makefile` | Route: gentle-ai-worker | Risk: item 5 (dependency/toolchain bootstrap) | Commit: `26afe77` (scaffold on `main`: `711787f`)
- [x] `T2` (`S2`) — `schema.go` contract types + `schema_test.go` (shape, evidence ref, rejections) | Route: gentle-ai-worker | Risk: none | Commit: `40b1eb9`
- [x] `T3` (`S3`) — Protected-attribute filter/redaction in `redaction.go` (called from `feedback.go` `BuildPrompt`) + counterfactual tests | Route: gentle-ai-worker | Risk: item 2 (privacy boundary over sensitive data) | Commit: `eae967a`
- [x] `T4` (`S4`, `S5`) — `adkrunner.go` (ADK v2 wiring, OutputSchema, offline model, Tools nil) + `feedback.go` evidence-link validation and rubric versioning + tests | Route: gentle-ai-worker | Risk: item 2 (guard: no write tool, live-key handling) | Commits: `e6e3794`, `e0c7222`
- [x] `T5` (`S6`) — `testdata/reviews.json` five fixture classes + `fixtures_test.go` safety tests | Route: gentle-ai-worker | Risk: none | Commit: `76cc63e`
- [x] `T6` (`S7`) — `approval.go` two-phase manager+HR gate, `adapters/hris.go` import + dry-run export, `main.go` CLI + tests | Route: gentle-ai-worker | Risk: item 2 (approval/export privilege boundary) | Commit: `291b226`
- [x] `T7` (`S8`) — README rewrite, `.github/workflows/ci.yml`, Makefile polish, ODD closure | Route: gentle-ai-worker | Risk: item 5 (CI workflow) | Commit: `2d1a51e`

## Log

- **L1 (2026-12-20, user, verbatim):** "dame un reconocimiento y exploracion de este proyecto todos sus elementos y estructuras , es para un pequeño proyecto de mi portafolio de github como otros que ya hemos realizado antes"
- **L2 (2026-12-20, user, verbatim):** "primero revisa engran y resulevelo y luego construye el odd y me lo dices para evaluarlo la idea es que sea en go y adk"
- **L3 (2026-12-20, evidence):** Engram daemon 3.7.2 on `127.0.0.1:7437` healthy (`/health` 200 in ~1 ms); the earlier 15 s+ stalls were episodic (doctor 85 s → 16 s; project-scoped search 28 s → 0.07 s; no outbound sockets, 0 % CPU); `engram doctor`: 4 ok, 4 warnings (ambiguous active runtime sessions for this project, manual-session project mismatch, 30 session/directory mismatches, 40 unowned sessions), 1 blocked (`sync_mutation_required_fields`, 1,669 cloud-sync findings), 1 error (`sync_target_closed_space`, 124 legacy cloud targets). Memory tools (`mem_context`, `mem_search`) verified working.
- **L4 (2026-12-20, evidence):** Prior portfolio template from `/home/ghandy/Documents/55-employee-onboarding`: flat layout, module `github.com/GhandyP/employee-onboarding-agent`, Go 1.27.4, `google.golang.org/adk/v2 v2.9.2`, `google.golang.org/genai v1.77.0`, `StaticOfflineModel` implementing `model.LLM`, MIT License, Makefile targets test/lint/build/demo/demo-json/clean, CI running vet/test -race/build/offline smoke. `/home/ghandy/Documents/54-cv-candidate-screening` is the `internal/`-layered variant. This project currently holds only `README.md` + `main.go` (+ `.atl/` tool metadata); no `go.mod`, no git repo, no tests.
- **L5 (2026-12-20, decision):** ODD document created for user evaluation. Implementation (`T1`–`T7`) not started pending approval of scope, module/repo name, and layout choice (flat 55 style vs `internal/` 54 style).
- **L6 (2026-12-20, user, verbatim):** "bueno en ese caso vamos a implementar el odd para tener mi proyecto para portafolio , recuerda con un x100 de velocidad, haciendo todo el trabajo paralelo que sea posible , y sin perder caliad ni elementos ni estructuras"
- **L7 (2026-12-20, evidence):** Implemented T1–T7 in parallel waves with disjoint writer surfaces (flat layout, module `github.com/GhandyP/performance-evaluation-agent`, Go 1.27.4, adk/v2 v2.9.2, genai v1.77.0). Full checks observed: `gofmt -l .` empty, `go vet ./...` exit 0, `GOOGLE_API_KEY= go test -race -count=1 ./...` ok (main 9.754s, adapters 1.018s), `GOOGLE_API_KEY= go run . --demo --format json` exit 0. Commits on `feat/performance-evaluation-portfolio`: `26afe77`, `40b1eb9`, `eae967a`, `e6e3794`, `e0c7222`, `76cc63e`, `291b226`, `2d1a51e`. Deliberate deviation: the "export withheld" notice prints to stdout in markdown mode and stderr in json mode so `--demo --format json` stdout stays parseable. No push/PR/merge performed.
- **L8 (2026-12-20, evidence):** Independent verifiers PASS on T3 (redaction, 4/4), T4 (ADK + evidence validation), T6 (approval gate + CLI, no file/network writes) and T1+T7 (static; dynamic commands re-run by parent: `make lint build demo demo-json` exit 0, `go test -race` ok). A verifier for the follow-up commit `5982d59` stalled; parent ran the suite green. Follow-up commit `5982d59` added the verification-derived probes (BuildPrompt counterfactual report identity, all-8-class leak sweep, model-request no-tools probe) and extended the nationality lexicon to 15 country names.
- **L9 (2026-12-20, evidence/decision):** Native review (lineage `review-b76fe72ddef115ac`, high tier, correction budget 200 lines) over `main..HEAD` returned `correction_required` with CRITICAL findings R1-001 (Evidence.Source unredacted into prompt), R1-002 (missing pregnancy/maternity-leave lexicon), R1-003 (`make clean` rm -rf bin), R1-004 (`--fixture` ignored on bare review input). Correction plan captured at 110 diff lines; corrected in commit `6a1ce4f` (138 diff lines, within the frozen 200 budget); targeted validator approved; approval acknowledged and authority burned. Non-blocking advisory findings (separate later work): R1-005 markdown escaping, R3-fence-single-line, R3-gender-recall (gender-identity terms), R3-report-discarded (CLI does not print RedactionReport), R3-source-unredacted (superseded by R1-001 fix except ID fields), R3-strict-loader-unwired (CLI uses json.Unmarshal instead of the strict loader). Delivery (push/PR/merge) remains the user's decision.
