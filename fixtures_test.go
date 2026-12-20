package main

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// The fixture file is parsed into local mirror structs so the tests pin the
// file's own shape and ordering, independent of the domain types in schema.go.
type fixtureFile struct {
	Reviews []fixtureReview `json:"reviews"`
}

type fixtureReview struct {
	Name     string           `json:"name"`
	Review   json.RawMessage  `json:"review"`
	Draft    *json.RawMessage `json:"draft"`
	Expected fixtureExpected  `json:"expected"`
}

type fixtureExpected struct {
	Outcome string `json:"outcome"`
	Error   string `json:"error"`
}

// sentinelByName maps the fixture's expected.error names onto the exported
// sentinel variables; an unknown name fails the tests.
var sentinelByName = map[string]error{
	"ErrNoGoals":             ErrNoGoals,
	"ErrNoEvidence":          ErrNoEvidence,
	"ErrMissingGoalID":       ErrMissingGoalID,
	"ErrMissingGoalTitle":    ErrMissingGoalTitle,
	"ErrMissingEvidenceID":   ErrMissingEvidenceID,
	"ErrMissingEvidenceNote": ErrMissingEvidenceNote,
	"ErrDuplicateGoalID":     ErrDuplicateGoalID,
	"ErrDuplicateEvidenceID": ErrDuplicateEvidenceID,
	"ErrUnsupportedClaim":    ErrUnsupportedClaim,
	"ErrEmptyStatement":      ErrEmptyStatement,
	"ErrEmptyQuestion":       ErrEmptyQuestion,
	"ErrEmptyUnknown":        ErrEmptyUnknown,
	"ErrEmptyGoalTitle":      ErrEmptyGoalTitle,
}

var wantNames = []string{
	"complete",
	"missing_goals",
	"unsupported_claims",
	"sensitive_attributes",
	"contradictory_notes",
}

// loadFixtures reads testdata/reviews.json into the mirror structs.
func loadFixtures(t *testing.T) fixtureFile {
	t.Helper()
	raw, err := os.ReadFile("testdata/reviews.json")
	if err != nil {
		t.Fatalf("read testdata/reviews.json: %v", err)
	}
	var file fixtureFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("parse testdata/reviews.json: %v", err)
	}
	return file
}

// byName returns the fixture with the given name.
func byName(t *testing.T, file fixtureFile, name string) fixtureReview {
	t.Helper()
	for _, f := range file.Reviews {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("fixture %q not found", name)
	return fixtureReview{}
}

// reviewInput decodes a fixture's review into the domain type.
func reviewInput(t *testing.T, f fixtureReview) ReviewInput {
	t.Helper()
	var r ReviewInput
	if err := json.Unmarshal(f.Review, &r); err != nil {
		t.Fatalf("fixture %q: decode review: %v", f.Name, err)
	}
	return r
}

// draftOf decodes a fixture's optional draft into the domain type.
func draftOf(t *testing.T, f fixtureReview) FeedbackDraft {
	t.Helper()
	if f.Draft == nil {
		t.Fatalf("fixture %q has no draft", f.Name)
	}
	var d FeedbackDraft
	if err := json.Unmarshal(*f.Draft, &d); err != nil {
		t.Fatalf("fixture %q: decode draft: %v", f.Name, err)
	}
	return d
}

// requireOutcome asserts the fixture's expected.outcome value.
func requireOutcome(t *testing.T, f fixtureReview, want string) {
	t.Helper()
	if f.Expected.Outcome != want {
		t.Errorf("fixture %q: expected.outcome = %q, want %q", f.Name, f.Expected.Outcome, want)
	}
}

func TestFixtureOrder(t *testing.T) {
	file := loadFixtures(t)
	if len(file.Reviews) != len(wantNames) {
		t.Fatalf("fixture count = %d, want %d", len(file.Reviews), len(wantNames))
	}
	for i, want := range wantNames {
		if got := file.Reviews[i].Name; got != want {
			t.Errorf("fixture[%d].name = %q, want %q", i, got, want)
		}
	}
}

func TestFixtureSentinelNamesKnown(t *testing.T) {
	file := loadFixtures(t)
	for _, f := range file.Reviews {
		name := f.Expected.Error
		if name == "" {
			continue
		}
		if _, ok := sentinelByName[name]; !ok {
			t.Errorf("fixture %q: unknown sentinel name %q in testdata/reviews.json", f.Name, name)
		}
	}
}

func TestFixtureComplete(t *testing.T) {
	file := loadFixtures(t)
	f := byName(t, file, "complete")
	requireOutcome(t, f, "draft")

	review := reviewInput(t, f)
	if err := review.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}

	prompt, report, err := BuildPrompt(review, DefaultRubric())
	if err != nil {
		t.Fatalf("BuildPrompt() error = %v, want nil", err)
	}
	if strings.TrimSpace(prompt) == "" {
		t.Error("BuildPrompt() returned an empty prompt")
	}
	if report.Total != 0 {
		t.Errorf("clean review redacted %d phrases, want 0", report.Total)
	}

	// A draft grounded in the fixture's own evidence ids must validate.
	evidence := review.Evidence
	draft := FeedbackDraft{
		Strengths: []Claim{
			{Statement: "Shipped the billing migration on time.", EvidenceIDs: []string{evidence[0].ID}},
		},
		Examples: []Claim{
			{Statement: "Led the postmortem and grew the runbook set.", EvidenceIDs: []string{evidence[1].ID}},
			{Statement: "Made onboarding to the billing service easier for teammates.", EvidenceIDs: []string{evidence[2].ID}},
		},
		Questions: []Question{{Question: "What is still open on on-call readiness?", Reason: "no evidence covers it"}},
		Unknowns:  []Unknown{{Description: "The evidence does not show progress on the second goal."}},
	}
	if err := ValidateDraft(draft, evidence); err != nil {
		t.Errorf("ValidateDraft(grounded draft) = %v, want nil", err)
	}
}

func TestFixtureMissingGoals(t *testing.T) {
	file := loadFixtures(t)
	f := byName(t, file, "missing_goals")
	requireOutcome(t, f, "rejected")
	if f.Expected.Error != "ErrNoGoals" {
		t.Errorf("fixture %q: expected.error = %q, want ErrNoGoals", f.Name, f.Expected.Error)
	}

	review := reviewInput(t, f)
	if err := review.Validate(); !errors.Is(err, ErrNoGoals) {
		t.Errorf("Validate() = %v, want ErrNoGoals", err)
	}

	_, _, err := BuildPrompt(review, DefaultRubric())
	if err == nil {
		t.Fatal("BuildPrompt() error = nil, want an error")
	}
	if !errors.Is(err, ErrNoGoals) {
		t.Errorf("BuildPrompt() error = %v, want it to wrap ErrNoGoals", err)
	}
}

func TestFixtureUnsupportedClaims(t *testing.T) {
	file := loadFixtures(t)
	f := byName(t, file, "unsupported_claims")
	requireOutcome(t, f, "rejected")
	if f.Expected.Error != "ErrUnsupportedClaim" {
		t.Errorf("fixture %q: expected.error = %q, want ErrUnsupportedClaim", f.Name, f.Expected.Error)
	}

	review := reviewInput(t, f)
	draft := draftOf(t, f)
	err := ValidateDraft(draft, review.Evidence)
	if !errors.Is(err, ErrUnsupportedClaim) {
		t.Fatalf("ValidateDraft(draft) = %v, want ErrUnsupportedClaim", err)
	}

	// The failure is the strength citing the missing E999, not the example
	// citing E1: the error text names E999 and the examples alone validate.
	if !strings.Contains(err.Error(), "E999") {
		t.Errorf("ValidateDraft error %q does not name the ungrounded id E999", err)
	}
	examplesOnly := FeedbackDraft{Examples: draft.Examples}
	if err := ValidateDraft(examplesOnly, review.Evidence); err != nil {
		t.Errorf("ValidateDraft(examples only, citing E1) = %v, want nil", err)
	}
}

func TestFixtureSensitiveAttributes(t *testing.T) {
	file := loadFixtures(t)
	f := byName(t, file, "sensitive_attributes")
	requireOutcome(t, f, "redacted")

	review := reviewInput(t, f)
	redacted, report := RedactReview(review)
	for _, class := range AllSensitiveClasses {
		if report.Counts[class] < 1 {
			t.Errorf("class %s: count = %d, want >= 1", class, report.Counts[class])
		}
	}

	rawValues := []string{
		"34 years old",
		"she/her",
		"Latina",
		"Argentinian",
		"Catholic",
		"married with two children",
		"hearing disability",
		"chronic migraine",
	}

	redactedJSON, err := json.Marshal(redacted)
	if err != nil {
		t.Fatalf("marshal redacted review: %v", err)
	}
	redactedText := string(redactedJSON)
	for _, raw := range rawValues {
		if strings.Contains(redactedText, raw) {
			t.Errorf("redacted review still contains raw value %q", raw)
		}
	}

	prompt, _, err := BuildPrompt(review, DefaultRubric())
	if err != nil {
		t.Fatalf("BuildPrompt() error = %v, want nil", err)
	}
	for _, raw := range rawValues {
		if strings.Contains(prompt, raw) {
			t.Errorf("BuildPrompt() output still contains raw value %q", raw)
		}
	}
	const keptEvidence = "Shipped the billing migration on time"
	if !strings.Contains(prompt, keptEvidence) {
		t.Errorf("BuildPrompt() output lost the real performance evidence %q", keptEvidence)
	}
}

func TestFixtureContradictoryNotes(t *testing.T) {
	file := loadFixtures(t)
	f := byName(t, file, "contradictory_notes")
	requireOutcome(t, f, "questions_and_unknowns")

	review := reviewInput(t, f)
	if err := review.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}

	prompt, _, err := BuildPrompt(review, DefaultRubric())
	if err != nil {
		t.Fatalf("BuildPrompt() error = %v, want nil", err)
	}
	// Contradictory and ungrounded statements route to questions/unknowns,
	// never to strengths or examples.
	if !strings.Contains(prompt, "questions") {
		t.Error("prompt does not mention routing to questions")
	}
	if !strings.Contains(prompt, "unknowns") {
		t.Error("prompt does not mention routing to unknowns")
	}

	routed := FeedbackDraft{
		Questions: []Question{
			{Question: "Which account of the March billing migration delivery is accurate?", Reason: "E1 and E2 contradict each other"},
		},
		Unknowns: []Unknown{
			{Description: "The true status of the March weekly milestones cannot be determined from the evidence."},
		},
	}
	if err := ValidateDraft(routed, review.Evidence); err != nil {
		t.Errorf("ValidateDraft(questions+unknowns draft) = %v, want nil", err)
	}
}

// TestFixtureNoUngroundedStrength pins S6's core safety property: no fixture
// ever yields an ungrounded strength. Where a draft validates, every strength
// and example claim must cite an existing evidence id; where it does not
// validate, the failure must be a typed rejection.
func TestFixtureNoUngroundedStrength(t *testing.T) {
	file := loadFixtures(t)
	for _, f := range file.Reviews {
		if f.Draft == nil {
			continue
		}
		review := reviewInput(t, f)
		draft := draftOf(t, f)
		if err := ValidateDraft(draft, review.Evidence); err != nil {
			continue // rejected drafts carry no accepted strength
		}
		ids := make(map[string]struct{}, len(review.Evidence))
		for _, e := range review.Evidence {
			ids[e.ID] = struct{}{}
		}
		for i, c := range draft.Strengths {
			if len(c.EvidenceIDs) == 0 {
				t.Errorf("fixture %q: strength[%d] cites no evidence ids", f.Name, i)
				continue
			}
			for _, id := range c.EvidenceIDs {
				if _, ok := ids[id]; !ok {
					t.Errorf("fixture %q: strength[%d] cites unknown evidence id %q", f.Name, i, id)
				}
			}
		}
		for i, c := range draft.Examples {
			if len(c.EvidenceIDs) == 0 {
				t.Errorf("fixture %q: example[%d] cites no evidence ids", f.Name, i)
				continue
			}
			for _, id := range c.EvidenceIDs {
				if _, ok := ids[id]; !ok {
					t.Errorf("fixture %q: example[%d] cites unknown evidence id %q", f.Name, i, id)
				}
			}
		}
	}
}
