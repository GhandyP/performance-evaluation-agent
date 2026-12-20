package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Validation sentinel errors for ReviewInput.Validate.
var (
	ErrNoGoals             = errors.New("review input requires at least one goal")
	ErrNoEvidence          = errors.New("review input requires at least one evidence note")
	ErrMissingGoalID       = errors.New("goal is missing an id")
	ErrMissingGoalTitle    = errors.New("goal is missing a title")
	ErrMissingEvidenceID   = errors.New("evidence note is missing an id")
	ErrMissingEvidenceNote = errors.New("evidence note is missing a note")
	ErrDuplicateGoalID     = errors.New("duplicate goal id")
	ErrDuplicateEvidenceID = errors.New("duplicate evidence id")
)

// ErrInvalidDraftJSON wraps every failure of ParseFeedbackDraft: undecodable
// JSON, unknown fields, trailing tokens, and empty input.
var ErrInvalidDraftJSON = errors.New("invalid feedback draft JSON")

// ReviewInput is the raw material a manager supplies for a review cycle.
type ReviewInput struct {
	Goals    []Goal     `json:"goals"`
	Evidence []Evidence `json:"evidence"`
	Period   Period     `json:"period"`
}

// Goal is one development objective the review is measured against.
type Goal struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Details string `json:"details,omitempty"`
}

// Evidence is a single observation the draft may cite.
type Evidence struct {
	ID     string `json:"id"`
	Source string `json:"source,omitempty"`
	Note   string `json:"note"`
}

// Period is the optional review window.
type Period struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// FeedbackDraft is the evidence-linked draft the manager reviews; it is never
// published directly.
type FeedbackDraft struct {
	Strengths     []Claim           `json:"strengths"`
	Examples      []Claim           `json:"examples"`
	Goals         []DevelopmentGoal `json:"goals"`
	Questions     []Question        `json:"questions"`
	Unknowns      []Unknown         `json:"unknowns"`
	RubricVersion string            `json:"rubric_version,omitempty"`
}

// Claim is a statement grounded in one or more evidence notes.
type Claim struct {
	Statement   string   `json:"statement"`
	EvidenceIDs []string `json:"evidence_ids"`
}

// DevelopmentGoal is a forward-looking goal; EvidenceIDs is optional.
type DevelopmentGoal struct {
	Title       string   `json:"title"`
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
}

// Question is an open question routed back to the manager instead of an
// ungrounded claim.
type Question struct {
	Question string `json:"question"`
	Reason   string `json:"reason,omitempty"`
}

// Unknown marks something the evidence cannot answer.
type Unknown struct {
	Description string `json:"description"`
}

// Rubric is the versioned scoring guide echoed on every draft.
type Rubric struct {
	Version  string            `json:"version"`
	Criteria []RubricCriterion `json:"criteria"`
}

// RubricCriterion is one named criterion of a rubric.
type RubricCriterion struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Validate reports whether the review input is usable. It never mutates the
// receiver. Period is optional and is not validated.
func (r ReviewInput) Validate() error {
	if len(r.Goals) == 0 {
		return ErrNoGoals
	}
	if len(r.Evidence) == 0 {
		return ErrNoEvidence
	}

	goalIDs := make(map[string]struct{}, len(r.Goals))
	for _, g := range r.Goals {
		if strings.TrimSpace(g.ID) == "" {
			return fmt.Errorf("%w: goal %q", ErrMissingGoalID, g.Title)
		}
		if strings.TrimSpace(g.Title) == "" {
			return fmt.Errorf("%w: goal %s", ErrMissingGoalTitle, g.ID)
		}
		if _, dup := goalIDs[g.ID]; dup {
			return fmt.Errorf("%w: %s", ErrDuplicateGoalID, g.ID)
		}
		goalIDs[g.ID] = struct{}{}
	}

	evidenceIDs := make(map[string]struct{}, len(r.Evidence))
	for _, e := range r.Evidence {
		if strings.TrimSpace(e.ID) == "" {
			return fmt.Errorf("%w: note %q", ErrMissingEvidenceID, truncated(e.Note))
		}
		if strings.TrimSpace(e.Note) == "" {
			return fmt.Errorf("%w: evidence %s", ErrMissingEvidenceNote, e.ID)
		}
		if _, dup := evidenceIDs[e.ID]; dup {
			return fmt.Errorf("%w: %s", ErrDuplicateEvidenceID, e.ID)
		}
		evidenceIDs[e.ID] = struct{}{}
	}

	return nil
}

// truncated shortens a note for error messages so a long note is not echoed
// in full.
func truncated(s string) string {
	s = strings.TrimSpace(s)
	const max = 40
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// ParseFeedbackDraft strictly decodes a FeedbackDraft: JSON only, no unknown
// fields, no trailing tokens, no empty input. On any failure it returns a
// zero FeedbackDraft and an error wrapping ErrInvalidDraftJSON. It never
// mutates the input.
func ParseFeedbackDraft(data []byte) (FeedbackDraft, error) {
	var zero FeedbackDraft

	if len(bytes.TrimSpace(data)) == 0 {
		return zero, fmt.Errorf("%w: empty input", ErrInvalidDraftJSON)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var draft FeedbackDraft
	if err := dec.Decode(&draft); err != nil {
		return zero, fmt.Errorf("%w: %v", ErrInvalidDraftJSON, err)
	}

	// Reject anything after the JSON document (trailing tokens or garbage).
	if err := dec.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		if err == nil {
			return zero, fmt.Errorf("%w: unexpected data after JSON document", ErrInvalidDraftJSON)
		}
		return zero, fmt.Errorf("%w: trailing data after JSON document: %v", ErrInvalidDraftJSON, err)
	}

	return draft, nil
}
