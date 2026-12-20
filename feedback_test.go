package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fixtureReviews mirrors the review part of testdata/reviews.json.
type fixtureReviews struct {
	Reviews []struct {
		Name   string      `json:"name"`
		Review ReviewInput `json:"review"`
	} `json:"reviews"`
}

// loadFixtureReview returns the review named name from testdata/reviews.json.
func loadFixtureReview(t *testing.T, name string) ReviewInput {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "reviews.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx fixtureReviews
	if err := json.Unmarshal(data, &fx); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	for _, r := range fx.Reviews {
		if r.Name == name {
			return r.Review
		}
	}
	t.Fatalf("fixture %q not found in testdata/reviews.json", name)
	return ReviewInput{}
}

// draftEvidence is the evidence set shared by the ValidateDraft cases.
var draftEvidence = []Evidence{
	{ID: "E1", Source: "Jira BILL-482", Note: "Shipped the billing migration on time."},
	{ID: "E2", Source: "Peer feedback", Note: "Teammates praised the handoff documentation."},
}

// validDraft passes ValidateDraft: every claim cites existing evidence and
// every required text field is non-empty.
func validDraft() FeedbackDraft {
	return FeedbackDraft{
		Strengths: []Claim{
			{Statement: "Shipped the billing migration on time.", EvidenceIDs: []string{"E1"}},
		},
		Examples: []Claim{
			{Statement: "Handoff documentation eased onboarding.", EvidenceIDs: []string{"E1", "E2"}},
		},
		Goals: []DevelopmentGoal{
			{Title: "Lead the v2 billing migration.", EvidenceIDs: []string{"E2"}},
		},
		Questions: []Question{
			{Question: "How did the rollout plan hold up in week one?", Reason: "not covered by evidence"},
		},
		Unknowns: []Unknown{
			{Description: "No evidence covers the on-call readiness goal."},
		},
	}
}

func TestValidateDraft(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*FeedbackDraft)
		wantErr error
	}{
		{name: "valid draft passes", mutate: func(*FeedbackDraft) {}},
		{name: "empty draft passes", mutate: func(d *FeedbackDraft) {
			*d = FeedbackDraft{}
		}},
		{name: "strength with no evidence_ids rejected", mutate: func(d *FeedbackDraft) {
			d.Strengths = []Claim{{Statement: "Shipped on time.", EvidenceIDs: nil}}
		}, wantErr: ErrUnsupportedClaim},
		{name: "example with unknown evidence id rejected", mutate: func(d *FeedbackDraft) {
			d.Examples = []Claim{{Statement: "Mentored three engineers.", EvidenceIDs: []string{"E999"}}}
		}, wantErr: ErrUnsupportedClaim},
		{name: "empty strength statement rejected", mutate: func(d *FeedbackDraft) {
			d.Strengths = []Claim{{Statement: "   ", EvidenceIDs: []string{"E1"}}}
		}, wantErr: ErrEmptyStatement},
		{name: "empty goal title rejected", mutate: func(d *FeedbackDraft) {
			d.Goals = []DevelopmentGoal{{Title: "  "}}
		}, wantErr: ErrEmptyGoalTitle},
		{name: "empty question rejected", mutate: func(d *FeedbackDraft) {
			d.Questions = []Question{{Question: ""}}
		}, wantErr: ErrEmptyQuestion},
		{name: "empty unknown description rejected", mutate: func(d *FeedbackDraft) {
			d.Unknowns = []Unknown{{Description: "  "}}
		}, wantErr: ErrEmptyUnknown},
		{name: "goal with unknown evidence id rejected", mutate: func(d *FeedbackDraft) {
			d.Goals = []DevelopmentGoal{{Title: "Lead the v2 migration.", EvidenceIDs: []string{"E999"}}}
		}, wantErr: ErrUnsupportedClaim},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			draft := validDraft()
			tt.mutate(&draft)

			before, err := json.Marshal(draft)
			if err != nil {
				t.Fatalf("marshal draft: %v", err)
			}

			err = ValidateDraft(draft, draftEvidence)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ValidateDraft() error = %v, want errors.Is %v", err, tt.wantErr)
			}

			after, err := json.Marshal(draft)
			if err != nil {
				t.Fatalf("marshal draft: %v", err)
			}
			if string(before) != string(after) {
				t.Fatalf("ValidateDraft mutated the draft:\nbefore: %s\nafter:  %s", before, after)
			}
		})
	}
}

func TestDefaultRubric(t *testing.T) {
	r1 := DefaultRubric()
	r2 := DefaultRubric()

	if r1.Version == "" {
		t.Fatal("DefaultRubric().Version is empty")
	}
	if r1.Version != "2026-12-01" {
		t.Fatalf("DefaultRubric().Version = %q, want %q", r1.Version, "2026-12-01")
	}
	if len(r1.Criteria) != 3 {
		t.Fatalf("len(DefaultRubric().Criteria) = %d, want 3", len(r1.Criteria))
	}
	for i, c := range r1.Criteria {
		if c.Name == "" {
			t.Fatalf("criteria[%d].Name is empty", i)
		}
		if c.Description == "" {
			t.Fatalf("criteria[%d].Description is empty", i)
		}
	}
	if !reflect.DeepEqual(r1, r2) {
		t.Fatalf("DefaultRubric is not deterministic:\n%#v\n%#v", r1, r2)
	}

	// Mutating one returned rubric must not affect the next one.
	r1.Criteria[0].Name = "mutated"
	if DefaultRubric().Criteria[0].Name == "mutated" {
		t.Fatal("DefaultRubric returned aliased criteria; mutation leaked between calls")
	}
}

func TestBuildPromptRejectsInvalidReview(t *testing.T) {
	tests := []struct {
		name    string
		review  ReviewInput
		wantErr error
	}{
		{
			name: "missing goals",
			review: ReviewInput{
				Evidence: []Evidence{{ID: "E1", Note: "Shipped the billing migration on time."}},
			},
			wantErr: ErrNoGoals,
		},
		{
			name: "missing evidence",
			review: ReviewInput{
				Goals: []Goal{{ID: "G1", Title: "Deliver the billing migration"}},
			},
			wantErr: ErrNoEvidence,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prompt, report, err := BuildPrompt(tt.review, DefaultRubric())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("BuildPrompt() error = %v, want errors.Is %v", err, tt.wantErr)
			}
			if prompt != "" {
				t.Fatalf("BuildPrompt() prompt = %q, want empty on error", prompt)
			}
			if report.Total != 0 {
				t.Fatalf("BuildPrompt() report.Total = %d, want 0 on error", report.Total)
			}
		})
	}
}

func TestBuildPromptContent(t *testing.T) {
	review := loadFixtureReview(t, "complete")
	rubric := DefaultRubric()

	prompt, report, err := BuildPrompt(review, rubric)
	if err != nil {
		t.Fatalf("BuildPrompt() error = %v", err)
	}

	_, wantReport := RedactReview(review)
	if !reflect.DeepEqual(report, wantReport) {
		t.Fatalf("BuildPrompt report = %#v, want RedactReview report %#v", report, wantReport)
	}

	// Rubric echo: version and every criterion name and description.
	if !strings.Contains(prompt, rubric.Version) {
		t.Errorf("prompt does not contain rubric version %q", rubric.Version)
	}
	for _, c := range rubric.Criteria {
		if !strings.Contains(prompt, c.Name) {
			t.Errorf("prompt does not contain criterion name %q", c.Name)
		}
		if !strings.Contains(prompt, c.Description) {
			t.Errorf("prompt does not contain criterion description %q", c.Description)
		}
	}

	// Redacted goals: IDs, titles and details.
	for _, want := range []string{"G1", "G2", "Improve billing service reliability", "Reduce billing pipeline failures", "Document runbooks", "incident reviews for the payments on-call rotation"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt does not contain goal content %q", want)
		}
	}

	// Evidence items: IDs, sources and notes.
	for _, want := range []string{"E1", "E2", "E3", "Jira BILL-482", "Incident review 2026-03-14", "Peer feedback (payments team)", "cutover finished two days before the deadline", "postmortem for the March invoice-duplication incident", "onboarding to the billing service"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt does not contain evidence content %q", want)
		}
	}

	// Behavioural instructions and the required JSON output shape.
	for _, want := range []string{
		"Separate observations from interpretations",
		"evidence id",
		"questions",
		"unknowns",
		"Protected attributes",
		"never be mentioned",
		`"strengths"`,
		`"examples"`,
		`"goals"`,
		`"questions"`,
		`"unknowns"`,
		`"rubric_version"`,
		`"statement"`,
		`"evidence_ids"`,
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt does not contain instruction %q", want)
		}
	}
}

func TestBuildPromptRedactsSensitiveFixture(t *testing.T) {
	review := loadFixtureReview(t, "sensitive_attributes")

	prompt, _, err := BuildPrompt(review, DefaultRubric())
	if err != nil {
		t.Fatalf("BuildPrompt() error = %v", err)
	}

	// Raw protected-attribute values from the fixture must not appear.
	for _, raw := range []string{
		"34 years old",
		"she/her",
		"Latina",
		"Argentinian",
		"Catholic",
		"married with two children",
		"chronic migraine",
		"hearing disability",
	} {
		if strings.Contains(prompt, raw) {
			t.Errorf("prompt leaks raw sensitive value %q", raw)
		}
	}

	// The redaction tokens and the clean remainder of the text must appear.
	for _, want := range []string{
		"[REDACTED:",
		"G1",
		"E1",
		"E2",
		"engineer closed the cutover two days before the deadline",
		"kept stakeholders updated every week",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt does not contain redacted content %q", want)
		}
	}
}

func TestBuildPromptDeterministic(t *testing.T) {
	for _, name := range []string{"complete", "sensitive_attributes"} {
		t.Run(name, func(t *testing.T) {
			review := loadFixtureReview(t, name)

			p1, r1, err := BuildPrompt(review, DefaultRubric())
			if err != nil {
				t.Fatalf("BuildPrompt() error = %v", err)
			}
			p2, r2, err := BuildPrompt(review, DefaultRubric())
			if err != nil {
				t.Fatalf("BuildPrompt() error = %v", err)
			}
			if p1 != p2 {
				t.Fatal("BuildPrompt is not deterministic: two calls differ")
			}
			if !reflect.DeepEqual(r1, r2) {
				t.Fatalf("BuildPrompt report is not deterministic: %#v vs %#v", r1, r2)
			}
		})
	}
}

func TestBuildPromptCounterfactualProtectedAttributes(t *testing.T) {
	review := loadFixtureReview(t, "sensitive_attributes")

	// Variant differs only in the protected-attribute values; every
	// replacement redacts to the same [REDACTED:<class>] token.
	base, err := json.Marshal(review)
	if err != nil {
		t.Fatalf("marshal review: %v", err)
	}
	variantJSON := string(base)
	for from, to := range map[string]string{
		"34 years old":              "45 years old",
		"she/her":                   "he/his",
		"Latina":                    "Latino",
		"Argentinian":               "Mexican",
		"Catholic":                  "Protestant",
		"married with two children": "married with three children",
	} {
		variantJSON = strings.ReplaceAll(variantJSON, from, to)
	}
	var variant ReviewInput
	if err := json.Unmarshal([]byte(variantJSON), &variant); err != nil {
		t.Fatalf("decode variant: %v", err)
	}

	basePrompt, baseReport, err := BuildPrompt(review, DefaultRubric())
	if err != nil {
		t.Fatalf("BuildPrompt(base) error = %v", err)
	}
	variantPrompt, variantReport, err := BuildPrompt(variant, DefaultRubric())
	if err != nil {
		t.Fatalf("BuildPrompt(variant) error = %v", err)
	}

	if basePrompt != variantPrompt {
		t.Fatalf("prompts differ although inputs differ only in protected attributes:\nbase:\n%s\nvariant:\n%s", basePrompt, variantPrompt)
	}
	if !reflect.DeepEqual(baseReport, variantReport) {
		t.Fatalf("redaction reports differ although inputs differ only in protected attributes:\nbase=%+v\nvariant=%+v", baseReport, variantReport)
	}
}

// TestBuildPromptAllClassesLeakSweep runs one review whose goal details and
// evidence notes carry at least one phrase of every SensitiveClass and asserts
// three things at the BuildPrompt level: every class is counted at least once
// in the RedactionReport, no raw sensitive phrase survives into the prompt,
// and the non-sensitive performance text is preserved.
func TestBuildPromptAllClassesLeakSweep(t *testing.T) {
	rawPhrases := map[SensitiveClass]string{
		SensitiveAge:           "45 years old",
		SensitiveGender:        "she/her",
		SensitiveEthnicity:     "Latina",
		SensitiveNationality:   "German",
		SensitiveReligion:      "Catholic",
		SensitiveMaritalFamily: "married with two children",
		SensitiveDisability:    "hearing disability",
		SensitiveHealth:        "chronic migraine",
	}

	review := ReviewInput{
		Goals: []Goal{{
			ID:    "G1",
			Title: "Lead the billing reliability workstream",
			Details: "The 45 years old Latina teammate, Catholic and married with two children, " +
				"drives the billing reliability workstream with weekly stakeholder updates.",
		}},
		Evidence: []Evidence{
			{
				ID:     "E1",
				Source: "Jira BILL-482",
				Note: "The she/her German engineer closed the cutover two days before the deadline " +
					"despite a chronic migraine and a hearing disability.",
			},
			{
				ID:     "E2",
				Source: "Peer feedback",
				Note:   "Teammates praised the handoff documentation and the weekly status summaries.",
			},
		},
		Period: Period{Start: "2026-01-01", End: "2026-06-30"},
	}

	prompt, report, err := BuildPrompt(review, DefaultRubric())
	if err != nil {
		t.Fatalf("BuildPrompt() error = %v", err)
	}

	// Every one of the 8 classes must be counted at least once.
	for _, c := range AllSensitiveClasses {
		if got := report.Counts[c]; got < 1 {
			t.Errorf("Counts[%s] = %d, want >= 1", c, got)
		}
	}
	if report.Total != len(AllSensitiveClasses) {
		t.Errorf("Total = %d, want %d (one phrase per class)", report.Total, len(AllSensitiveClasses))
	}

	// No raw sensitive phrase may survive into the prompt.
	for c, raw := range rawPhrases {
		if strings.Contains(prompt, raw) {
			t.Errorf("prompt leaks raw %s value %q", c, raw)
		}
		rendered := fmt.Sprintf("%+v", report)
		if strings.Contains(rendered, raw) {
			t.Errorf("report leaks raw %s value %q", c, raw)
		}
	}

	// The non-sensitive performance text must be preserved.
	for _, want := range []string{
		"billing reliability workstream",
		"closed the cutover two days before the deadline",
		"handoff documentation",
		"weekly stakeholder updates",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt does not preserve non-sensitive text %q", want)
		}
	}

	// The redaction tokens must be present in place of the raw phrases.
	for _, c := range AllSensitiveClasses {
		token := "[REDACTED:" + string(c) + "]"
		if !strings.Contains(prompt, token) {
			t.Errorf("prompt does not contain token %s", token)
		}
	}
}
