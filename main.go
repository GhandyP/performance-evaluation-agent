package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/GhandyP/performance-evaluation-agent/adapters"
	"google.golang.org/adk/v2/model"
)

const (
	cliAppName    = "performance-evaluation-agent"
	cliUserID     = "user"
	defaultInput  = "testdata/reviews.json"
	defaultFormat = "markdown"

	offlineModelName  = "offline-demo"
	withheldNotice    = "export withheld: manager and HR approval required"
	outputKeyFeedback = "feedback_draft"
	agentDescription  = "Drafts evidence-linked performance evaluation feedback for manager and HR review."
)

// main is the CLI entry point; run returns the process exit code so tests
// can exercise the CLI without spawning a process.
func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one CLI invocation: load the review, build the rubric-aware
// prompt, run one ADK session, validate the draft, apply the approval gate,
// and render either the dry-run export or a withheld notice. It never writes
// a file and returns 0 on success, 1 on any error (message to stderr).
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(cliAppName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	demo := fs.Bool("demo", false, "run the deterministic offline demo (no API key required)")
	input := fs.String("input", defaultInput, "path to the review input JSON file")
	fixture := fs.String("fixture", "complete", "fixture name to select from the reviews wrapper file")
	format := fs.String("format", defaultFormat, "output format: json or markdown")
	mode := fs.String("mode", ModeOffline, "ADK mode: offline or live")
	modelName := fs.String("model", "", "model name for live mode (default "+DefaultModelName+")")
	approveManager := fs.String("approve-manager", "", "manager reviewer name; records a manager approval")
	approveHR := fs.String("approve-hr", "", "HR reviewer name; records an HR approval")

	if err := fs.Parse(args); err != nil {
		return 1
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected positional arguments: %s\n", strings.Join(fs.Args(), " "))
		return 1
	}
	if *format != "json" && *format != "markdown" {
		fmt.Fprintf(stderr, "unsupported format: %s\n", *format)
		return 1
	}

	// --demo pins the run to deterministic offline mode unless the caller
	// explicitly chose a mode.
	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	if *demo && !explicit["mode"] {
		*mode = ModeOffline
	}

	review, err := loadReviewInput(*input, *fixture, explicit["fixture"])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	rubric := DefaultRubric()
	prompt, _, err := BuildPrompt(review, rubric)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	cfg := ADKConfig{
		AppName:      cliAppName,
		AgentName:    cliAppName,
		Description:  agentDescription,
		Instruction:  prompt,
		Mode:         *mode,
		ModelName:    *modelName,
		OutputSchema: FeedbackDraftOutputSchema(),
		OutputKey:    outputKeyFeedback,
		OfflineModel: NewStaticOfflineModel(offlineModelName, offlineResponder(rubric.Version, review)),
	}

	res, err := RunADKSession(context.Background(), cfg, cliUserID, "session-"+*fixture, prompt)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	draft, err := ParseFeedbackDraft([]byte(trimCodeFences(res.Text)))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := ValidateDraft(draft, review.Evidence); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	ap := NewApproval()
	if *approveManager != "" {
		if err := ap.ManagerReview(*approveManager, DecisionApprove); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if *approveHR != "" {
		if err := ap.HRReview(*approveHR, DecisionApprove); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}

	if ap.Exportable() {
		if err := DryRunExport(stdout, draft, ap, *format); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}

	// Without both approvals nothing is exported: the draft renders for the
	// manager's eyes only. The withheld notice goes to stdout in markdown
	// mode; in json mode stdout must stay a pure FeedbackDraft document so it
	// parses with ParseFeedbackDraft, so the notice goes to stderr there.
	if *format == "json" {
		fmt.Fprintln(stderr, withheldNotice)
		if err := renderJSON(stdout, draft); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	fmt.Fprintln(stdout, withheldNotice)
	if err := renderMarkdown(stdout, draft); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// loadReviewInput reads the review input from path. A wrapper file
// {"reviews":[{"name":...,"review":...}]} yields the entry whose name matches
// fixture; a bare ReviewInput-shaped object is used directly, but only when
// the caller did not explicitly pass --fixture (fixtureExplicit), in which
// case the mismatch is rejected instead of silently ignoring the flag.
func loadReviewInput(path, fixture string, fixtureExplicit bool) (ReviewInput, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ReviewInput{}, fmt.Errorf("read review input %s: %w", path, err)
	}

	var wrapper struct {
		Reviews *[]struct {
			Name   string                `json:"name"`
			Review adapters.ReviewRecord `json:"review"`
		} `json:"reviews"`
	}
	if err := json.Unmarshal(data, &wrapper); err != nil {
		return ReviewInput{}, fmt.Errorf("parse review input %s: %w", path, err)
	}

	if wrapper.Reviews != nil {
		for _, entry := range *wrapper.Reviews {
			if entry.Name == fixture {
				return reviewRecordToInput(entry.Review), nil
			}
		}
		return ReviewInput{}, fmt.Errorf("fixture %q not found in %s", fixture, path)
	}

	var rec adapters.ReviewRecord
	if fixtureExplicit {
		return ReviewInput{}, fmt.Errorf("--fixture %q was given, but %s is a bare review object, not a reviews wrapper; omit --fixture or use a wrapper file", fixture, path)
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return ReviewInput{}, fmt.Errorf("parse review input %s: %w", path, err)
	}
	return reviewRecordToInput(rec), nil
}

// reviewRecordToInput converts an adapters.ReviewRecord to the domain
// ReviewInput contract.
func reviewRecordToInput(rec adapters.ReviewRecord) ReviewInput {
	in := ReviewInput{Period: Period(rec.Period)}
	for _, g := range rec.Goals {
		in.Goals = append(in.Goals, Goal{ID: g.ID, Title: g.Title, Details: g.Details})
	}
	for _, e := range rec.Evidence {
		in.Evidence = append(in.Evidence, Evidence{ID: e.ID, Source: e.Source, Note: e.Note})
	}
	return in
}

// offlineResponder returns the deterministic responder for the offline demo
// model: a valid FeedbackDraft JSON grounded in the review's evidence IDs
// and derived only from redacted content, so no protected attribute can
// leak into the draft.
func offlineResponder(rubricVersion string, review ReviewInput) func(*model.LLMRequest) string {
	return func(_ *model.LLMRequest) string {
		draft := offlineDraftFor(review, rubricVersion)
		data, err := json.Marshal(draft)
		if err != nil {
			// The draft is built from plain strings; marshalling cannot
			// fail in practice. Fall back to the minimal valid draft.
			return defaultOfflineDraftJSON
		}
		return string(data)
	}
}

// offlineDraftFor assembles a deterministic, evidence-grounded draft: the
// first evidence note grounds the strength, the second grounds the example,
// each goal becomes a development goal and an open question, and any gap is
// reported under unknowns. Goal titles come from the redacted review so
// protected attributes never appear in the output.
func offlineDraftFor(review ReviewInput, rubricVersion string) FeedbackDraft {
	redacted, _ := RedactReview(review)

	draft := FeedbackDraft{RubricVersion: rubricVersion}
	if len(redacted.Evidence) > 0 {
		first := redacted.Evidence[0].ID
		draft.Strengths = append(draft.Strengths, Claim{
			Statement:   "Evidence note " + first + " reports completed work for the review period.",
			EvidenceIDs: []string{first},
		})
	}
	if len(redacted.Evidence) > 1 {
		second := redacted.Evidence[1].ID
		draft.Examples = append(draft.Examples, Claim{
			Statement:   "Evidence note " + second + " describes a concrete example for the review.",
			EvidenceIDs: []string{second},
		})
	}
	for _, g := range redacted.Goals {
		goal := DevelopmentGoal{Title: "Continue goal: " + g.Title}
		if len(redacted.Evidence) > 0 {
			goal.EvidenceIDs = []string{redacted.Evidence[0].ID}
		}
		draft.Goals = append(draft.Goals, goal)
	}
	for _, g := range redacted.Goals {
		draft.Questions = append(draft.Questions, Question{
			Question: "What progress on goal " + g.ID + " should carry into the next period?",
			Reason:   "the evidence does not fully cover this goal",
		})
	}
	if len(redacted.Evidence) == 0 {
		draft.Unknowns = append(draft.Unknowns, Unknown{Description: "No evidence notes were provided for this review."})
	}
	return draft
}

// trimCodeFences removes an optional markdown code fence around a JSON
// document, so model output wrapped in ```json ... ``` parses cleanly.
func trimCodeFences(s string) string {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "```"); ok {
		if i := strings.IndexByte(rest, '\n'); i >= 0 {
			s = rest[i+1:]
		} else {
			s = rest
		}
	}
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}
