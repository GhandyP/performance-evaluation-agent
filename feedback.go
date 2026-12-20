package main

import (
	"errors"
	"fmt"
	"strings"
)

// Draft validation sentinel errors for ValidateDraft.
var (
	ErrUnsupportedClaim = errors.New("claim must reference existing evidence")
	ErrEmptyStatement   = errors.New("claim statement is empty")
	ErrEmptyQuestion    = errors.New("question text is empty")
	ErrEmptyUnknown     = errors.New("unknown description is empty")
	ErrEmptyGoalTitle   = errors.New("development goal title is empty")
)

// defaultRubricVersion is the version echoed on every prompt and draft.
const defaultRubricVersion = "2026-12-01"

// defaultRubricCriteria is the shared backing list; DefaultRubric always
// returns a copy so callers cannot mutate it.
var defaultRubricCriteria = []RubricCriterion{
	{
		Name:        "outcome_delivery",
		Description: "Did the engineer deliver the committed outcomes for the period on time and at the agreed quality, as shown in the evidence notes?",
	},
	{
		Name:        "collaboration",
		Description: "How effectively did the engineer work with teammates, unblock others, and hand off work, as reported in peer or team evidence?",
	},
	{
		Name:        "goal_progress",
		Description: "How much measurable progress did the engineer make on each stated development goal, and what remains open?",
	},
}

// DefaultRubric returns the versioned scoring guide echoed on every draft.
// Each call returns a fresh copy; the returned value is deterministic and
// callers cannot mutate the backing criteria.
func DefaultRubric() Rubric {
	criteria := make([]RubricCriterion, len(defaultRubricCriteria))
	copy(criteria, defaultRubricCriteria)
	return Rubric{Version: defaultRubricVersion, Criteria: criteria}
}

// BuildPrompt validates the review input, redacts protected attributes, and
// renders the drafting prompt for the model. On any validation failure it
// returns an empty prompt, a zero report, and a wrapped error. The prompt is
// deterministic: it contains the rubric, the redacted goals and evidence, the
// evidence-linking rules, and the required JSON output shape of FeedbackDraft.
func BuildPrompt(review ReviewInput, rubric Rubric) (string, RedactionReport, error) {
	if err := review.Validate(); err != nil {
		return "", RedactionReport{}, fmt.Errorf("build prompt: %w", err)
	}

	redacted, report := RedactReview(review)

	var b strings.Builder
	b.WriteString("You draft evidence-linked performance feedback for a manager. ")
	b.WriteString("The manager stays responsible for every judgment; you only assemble observations from the evidence below.\n\n")

	b.WriteString("Writing rules:\n")
	b.WriteString("- Separate observations from interpretations: state what the evidence shows before any inference, and label inferences as interpretations.\n")
	fmt.Fprintf(&b, "- Score only against the rubric below (version %s).\n", rubric.Version)
	b.WriteString("- Every strength and every example must be a claim that cites at least one existing evidence id in evidence_ids; a claim that cites no existing evidence id is forbidden.\n")
	b.WriteString("- Ungrounded statements must not appear as strengths or examples: route them to questions (open questions for the manager) or unknowns (what the evidence cannot answer).\n")
	b.WriteString("- Anything missing from the input, such as a goal or an evidence note you expected, must be listed under unknowns.\n")
	b.WriteString("- Protected attributes (age, gender, ethnicity, nationality, religion, marital or family status, disability, health) must never be mentioned in the draft; the input below is already redacted, keep it that way.\n\n")

	fmt.Fprintf(&b, "Rubric version: %s\n", rubric.Version)
	b.WriteString("Criteria:\n")
	for _, c := range rubric.Criteria {
		fmt.Fprintf(&b, "- %s: %s\n", c.Name, c.Description)
	}

	if redacted.Period.Start != "" || redacted.Period.End != "" {
		fmt.Fprintf(&b, "\nReview period: %s to %s\n", redacted.Period.Start, redacted.Period.End)
	}

	b.WriteString("\nDevelopment goals:\n")
	for _, g := range redacted.Goals {
		if g.Details != "" {
			fmt.Fprintf(&b, "- %s | %s | %s\n", g.ID, g.Title, g.Details)
		} else {
			fmt.Fprintf(&b, "- %s | %s\n", g.ID, g.Title)
		}
	}

	b.WriteString("\nEvidence notes:\n")
	for _, e := range redacted.Evidence {
		if e.Source != "" {
			fmt.Fprintf(&b, "- %s | source: %s | %s\n", e.ID, e.Source, e.Note)
		} else {
			fmt.Fprintf(&b, "- %s | %s\n", e.ID, e.Note)
		}
	}

	fmt.Fprintf(&b, "\nRequired output: reply with a single JSON object and nothing else, with exactly these keys and no unknown fields:\n"+
		`{"strengths":[{"statement":"...","evidence_ids":["<evidence id>"]}],
"examples":[{"statement":"...","evidence_ids":["<evidence id>"]}],
"goals":[{"title":"...","evidence_ids":["<evidence id>"]}],
"questions":[{"question":"...","reason":"..."}],
"unknowns":[{"description":"..."}],
"rubric_version":"%s"}

Each claim object has exactly the keys statement and evidence_ids; evidence_ids lists ids from the evidence notes above. Set rubric_version to %s. Use an empty list for any key with no entries.`, rubric.Version, rubric.Version)

	return b.String(), report, nil
}

// ValidateDraft checks a FeedbackDraft against the evidence set. Every
// Strengths and Examples claim needs a non-empty statement and at least one
// evidence id that exists in evidence; development goals need a non-empty
// title and may reference only existing evidence ids; questions and unknowns
// need non-empty text. Empty slices are allowed. It never mutates the draft.
func ValidateDraft(draft FeedbackDraft, evidence []Evidence) error {
	ids := make(map[string]struct{}, len(evidence))
	for _, e := range evidence {
		ids[e.ID] = struct{}{}
	}

	for i, c := range draft.Strengths {
		if err := validateClaim("strength", i, c, ids); err != nil {
			return err
		}
	}
	for i, c := range draft.Examples {
		if err := validateClaim("example", i, c, ids); err != nil {
			return err
		}
	}
	for i, g := range draft.Goals {
		if strings.TrimSpace(g.Title) == "" {
			return fmt.Errorf("%w: goals[%d]", ErrEmptyGoalTitle, i)
		}
		for _, id := range g.EvidenceIDs {
			if _, ok := ids[id]; !ok {
				return fmt.Errorf("%w: goals[%d] references unknown evidence id %q", ErrUnsupportedClaim, i, id)
			}
		}
	}
	for i, q := range draft.Questions {
		if strings.TrimSpace(q.Question) == "" {
			return fmt.Errorf("%w: questions[%d]", ErrEmptyQuestion, i)
		}
	}
	for i, u := range draft.Unknowns {
		if strings.TrimSpace(u.Description) == "" {
			return fmt.Errorf("%w: unknowns[%d]", ErrEmptyUnknown, i)
		}
	}
	return nil
}

// validateClaim enforces the evidence-link rules for one Strengths or
// Examples claim.
func validateClaim(kind string, i int, c Claim, ids map[string]struct{}) error {
	if strings.TrimSpace(c.Statement) == "" {
		return fmt.Errorf("%w: %ss[%d]", ErrEmptyStatement, kind, i)
	}
	if len(c.EvidenceIDs) == 0 {
		return fmt.Errorf("%w: %ss[%d] %q cites no evidence ids", ErrUnsupportedClaim, kind, i, truncated(c.Statement))
	}
	for _, id := range c.EvidenceIDs {
		if _, ok := ids[id]; !ok {
			return fmt.Errorf("%w: %ss[%d] cites unknown evidence id %q", ErrUnsupportedClaim, kind, i, id)
		}
	}
	return nil
}
