package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

// validReviewInput returns a ReviewInput that passes Validate.
func validReviewInput() ReviewInput {
	return ReviewInput{
		Goals: []Goal{
			{ID: "g1", Title: "Improve delivery predictability", Details: "Ship the release plan on time."},
		},
		Evidence: []Evidence{
			{ID: "e1", Source: "1:1 2025-03-04", Note: "Delivered the release plan two weeks early."},
		},
		Period: Period{Start: "2025-01-01", End: "2025-06-30"},
	}
}

// fullFeedbackDraft returns a FeedbackDraft with every field populated, used to
// pin the exact JSON key names.
func fullFeedbackDraft() FeedbackDraft {
	return FeedbackDraft{
		Strengths:     []Claim{{Statement: "Moved the release forward.", EvidenceIDs: []string{"e1"}}},
		Examples:      []Claim{{Statement: "Ran the migration.", EvidenceIDs: []string{"e1"}}},
		Goals:         []DevelopmentGoal{{Title: "Delegate more.", EvidenceIDs: []string{"e1"}}},
		Questions:     []Question{{Question: "What blocked the Q2 goal?", Reason: "No evidence covers Q2."}},
		Unknowns:      []Unknown{{Description: "No evidence about stakeholder feedback."}},
		RubricVersion: "rubric-2025-1",
	}
}

func TestReviewInputJSONShape(t *testing.T) {
	in := validReviewInput()
	in.Goals[0].Details = "Ship the release plan on time."
	in.Evidence[0].Source = "1:1 2025-03-04"

	got, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("json.Marshal(ReviewInput): %v", err)
	}
	want := `{"goals":[{"id":"g1","title":"Improve delivery predictability","details":"Ship the release plan on time."}],` +
		`"evidence":[{"id":"e1","source":"1:1 2025-03-04","note":"Delivered the release plan two weeks early."}],` +
		`"period":{"start":"2025-01-01","end":"2025-06-30"}}`
	if string(got) != want {
		t.Errorf("ReviewInput JSON keys mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestReviewInputJSONShapeOmittedOptionals(t *testing.T) {
	in := ReviewInput{
		Goals:    []Goal{{ID: "g1", Title: "Ship"}},
		Evidence: []Evidence{{ID: "e1", Note: "Shipped."}},
	}
	got, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("json.Marshal(ReviewInput): %v", err)
	}
	want := `{"goals":[{"id":"g1","title":"Ship"}],"evidence":[{"id":"e1","note":"Shipped."}],"period":{"start":"","end":""}}`
	if string(got) != want {
		t.Errorf("ReviewInput JSON mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestFeedbackDraftJSONShape(t *testing.T) {
	got, err := json.Marshal(fullFeedbackDraft())
	if err != nil {
		t.Fatalf("json.Marshal(FeedbackDraft): %v", err)
	}
	want := `{"strengths":[{"statement":"Moved the release forward.","evidence_ids":["e1"]}],` +
		`"examples":[{"statement":"Ran the migration.","evidence_ids":["e1"]}],` +
		`"goals":[{"title":"Delegate more.","evidence_ids":["e1"]}],` +
		`"questions":[{"question":"What blocked the Q2 goal?","reason":"No evidence covers Q2."}],` +
		`"unknowns":[{"description":"No evidence about stakeholder feedback."}],` +
		`"rubric_version":"rubric-2025-1"}`
	if string(got) != want {
		t.Errorf("FeedbackDraft JSON keys mismatch:\n got: %s\nwant: %s", got, want)
	}

	// Optional fields (evidence_ids on DevelopmentGoal, reason on Question,
	// rubric_version) must be omitted when empty.
	minimal := FeedbackDraft{
		Strengths: []Claim{{Statement: "Moved the release forward.", EvidenceIDs: []string{"e1"}}},
		Goals:     []DevelopmentGoal{{Title: "Delegate more."}},
		Questions: []Question{{Question: "What blocked the Q2 goal?"}},
	}
	got, err = json.Marshal(minimal)
	if err != nil {
		t.Fatalf("json.Marshal(minimal FeedbackDraft): %v", err)
	}
	want = `{"strengths":[{"statement":"Moved the release forward.","evidence_ids":["e1"]}],` +
		`"examples":null,"goals":[{"title":"Delegate more."}],` +
		`"questions":[{"question":"What blocked the Q2 goal?"}],"unknowns":null}`
	if string(got) != want {
		t.Errorf("minimal FeedbackDraft JSON mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestReviewInputValidate(t *testing.T) {
	t.Run("valid input returns nil", func(t *testing.T) {
		if err := validReviewInput().Validate(); err != nil {
			t.Errorf("Validate() on valid input = %v, want nil", err)
		}
	})

	t.Run("period is optional", func(t *testing.T) {
		in := validReviewInput()
		in.Period = Period{}
		if err := in.Validate(); err != nil {
			t.Errorf("Validate() with empty period = %v, want nil", err)
		}
	})

	cases := []struct {
		name   string
		mutate func(in *ReviewInput)
		want   error
	}{
		{
			name:   "no goals",
			mutate: func(in *ReviewInput) { in.Goals = nil },
			want:   ErrNoGoals,
		},
		{
			name:   "no evidence",
			mutate: func(in *ReviewInput) { in.Evidence = nil },
			want:   ErrNoEvidence,
		},
		{
			name:   "missing goal id",
			mutate: func(in *ReviewInput) { in.Goals[0].ID = "" },
			want:   ErrMissingGoalID,
		},
		{
			name:   "missing goal title",
			mutate: func(in *ReviewInput) { in.Goals[0].Title = "" },
			want:   ErrMissingGoalTitle,
		},
		{
			name:   "missing evidence id",
			mutate: func(in *ReviewInput) { in.Evidence[0].ID = "" },
			want:   ErrMissingEvidenceID,
		},
		{
			name:   "missing evidence note",
			mutate: func(in *ReviewInput) { in.Evidence[0].Note = "" },
			want:   ErrMissingEvidenceNote,
		},
		{
			name: "duplicate goal id",
			mutate: func(in *ReviewInput) {
				in.Goals = append(in.Goals, Goal{ID: "g1", Title: "Another goal"})
			},
			want: ErrDuplicateGoalID,
		},
		{
			name: "duplicate evidence id",
			mutate: func(in *ReviewInput) {
				in.Evidence = append(in.Evidence, Evidence{ID: "e1", Note: "Another note"})
			},
			want: ErrDuplicateEvidenceID,
		},
		// Boundary cases: whitespace-only values count as missing.
		{
			name:   "whitespace-only goal id",
			mutate: func(in *ReviewInput) { in.Goals[0].ID = " \t\n" },
			want:   ErrMissingGoalID,
		},
		{
			name:   "whitespace-only goal title",
			mutate: func(in *ReviewInput) { in.Goals[0].Title = "   " },
			want:   ErrMissingGoalTitle,
		},
		{
			name:   "whitespace-only evidence id",
			mutate: func(in *ReviewInput) { in.Evidence[0].ID = "\n" },
			want:   ErrMissingEvidenceID,
		},
		{
			name:   "whitespace-only evidence note",
			mutate: func(in *ReviewInput) { in.Evidence[0].Note = "\t" },
			want:   ErrMissingEvidenceNote,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validReviewInput()
			tc.mutate(&in)

			before := ReviewInput{
				Goals:    append([]Goal(nil), in.Goals...),
				Evidence: append([]Evidence(nil), in.Evidence...),
				Period:   in.Period,
			}

			err := in.Validate()
			if !errors.Is(err, tc.want) {
				t.Errorf("Validate() error = %v, want errors.Is %v", err, tc.want)
			}
			if err == nil {
				t.Fatalf("Validate() = nil, want error %v", tc.want)
			}

			// A rejected input must be left unchanged.
			after := ReviewInput{
				Goals:    append([]Goal(nil), in.Goals...),
				Evidence: append([]Evidence(nil), in.Evidence...),
				Period:   in.Period,
			}
			if !reflect.DeepEqual(before, after) {
				t.Errorf("Validate() mutated its input:\nbefore: %+v\nafter:  %+v", before, after)
			}
		})
	}
}

func TestParseFeedbackDraft(t *testing.T) {
	valid := []byte(`{"strengths":[{"statement":"Moved the release forward.","evidence_ids":["e1"]}],` +
		`"goals":[{"title":"Delegate more."}],` +
		`"questions":[{"question":"What blocked the Q2 goal?"}],` +
		`"unknowns":[{"description":"No evidence about Q2."}],` +
		`"rubric_version":"rubric-2025-1"}`)
	want := FeedbackDraft{
		Strengths:     []Claim{{Statement: "Moved the release forward.", EvidenceIDs: []string{"e1"}}},
		Goals:         []DevelopmentGoal{{Title: "Delegate more."}},
		Questions:     []Question{{Question: "What blocked the Q2 goal?"}},
		Unknowns:      []Unknown{{Description: "No evidence about Q2."}},
		RubricVersion: "rubric-2025-1",
	}

	t.Run("valid draft parses", func(t *testing.T) {
		got, err := ParseFeedbackDraft(valid)
		if err != nil {
			t.Fatalf("ParseFeedbackDraft(valid) error = %v, want nil", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ParseFeedbackDraft(valid):\n got: %+v\nwant: %+v", got, want)
		}
	})

	cases := []struct {
		name  string
		input []byte
	}{
		{
			name:  "unknown field rejected",
			input: []byte(`{"strengths":[],"sentiment":"positive"}`),
		},
		{
			name:  "trailing garbage rejected",
			input: append(append([]byte(nil), valid...), []byte(` {"extra":true}`)...),
		},
		{
			name:  "empty input rejected",
			input: nil,
		},
		{
			name:  "blank input rejected",
			input: []byte(" \n\t"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := append([]byte(nil), tc.input...)

			got, err := ParseFeedbackDraft(tc.input)
			if !errors.Is(err, ErrInvalidDraftJSON) {
				t.Fatalf("ParseFeedbackDraft error = %v, want errors.Is ErrInvalidDraftJSON", err)
			}
			if !reflect.DeepEqual(got, FeedbackDraft{}) {
				t.Errorf("ParseFeedbackDraft on rejected input = %+v, want zero FeedbackDraft", got)
			}
			// Rejected input must be left unchanged.
			if !reflect.DeepEqual(tc.input, before) {
				t.Errorf("ParseFeedbackDraft mutated its input:\nbefore: %q\nafter:  %q", before, tc.input)
			}
		})
	}
}

func TestParseFeedbackDraftRoundTrip(t *testing.T) {
	draft := fullFeedbackDraft()
	data, err := json.Marshal(draft)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	got, err := ParseFeedbackDraft(data)
	if err != nil {
		t.Fatalf("ParseFeedbackDraft: %v", err)
	}
	if !reflect.DeepEqual(got, draft) {
		t.Errorf("round-trip mismatch:\n got: %+v\nwant: %+v", got, draft)
	}
}

func TestValidateTrimsOnlyForEmptiness(t *testing.T) {
	// A note whose content survives trimming is valid; trimming is used only
	// to detect missing values.
	in := validReviewInput()
	in.Evidence[0].Note = "  shipped  "
	if err := in.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
	if got := in.Evidence[0].Note; got != "  shipped  " {
		t.Errorf("Validate() rewrote the note to %q, want original %q", got, "  shipped  ")
	}
}
