package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Decision is a reviewer's verdict on a review stage.
type Decision string

const (
	DecisionApprove Decision = "approve"
	DecisionReject  Decision = "reject"
)

// ReviewStage is the current position in the two-phase approval gate.
type ReviewStage string

const (
	StageDraft           ReviewStage = "draft"
	StageManagerApproved ReviewStage = "manager_approved"
	StageExportable      ReviewStage = "exportable"
	StageRejected        ReviewStage = "rejected"
)

// Sentinel errors for the approval state machine and the dry-run export.
var (
	ErrManagerApprovalRequired = errors.New("manager approval is required before HR review")
	ErrApprovalRequired        = errors.New("manager and HR approval are required before export")
	ErrAlreadyDecided          = errors.New("reviewer decision already recorded")
	ErrReviewRejected          = errors.New("review rejected")
	ErrMissingReviewer         = errors.New("reviewer name is required")
	ErrInvalidDecision         = errors.New("decision must be approve or reject")
)

// ApprovalRecord is the observable state of an approval gate: the stage plus
// who decided what. It is a value copy; mutating it does not affect the gate.
type ApprovalRecord struct {
	Stage           ReviewStage
	ManagerReviewer string
	ManagerDecision Decision
	HRReviewer      string
	HRDecision      Decision
}

// Approval is the two-phase manager+HR gate guarding export. It must be used
// through its methods; a nil *Approval refuses every action instead of
// panicking.
type Approval struct {
	record ApprovalRecord
}

// NewApproval returns a gate in the StageDraft state with no decisions
// recorded.
func NewApproval() *Approval {
	return &Approval{record: ApprovalRecord{Stage: StageDraft}}
}

// Stage reports the current review stage.
func (a *Approval) Stage() ReviewStage {
	if a == nil {
		return ""
	}
	return a.record.Stage
}

// Exportable reports whether both reviewers approved. Only then may a dry-run
// export proceed.
func (a *Approval) Exportable() bool {
	return a != nil && a.record.Stage == StageExportable
}

// Record returns a copy of the recorded decisions and current stage. A nil
// gate returns the zero record.
func (a *Approval) Record() ApprovalRecord {
	if a == nil {
		return ApprovalRecord{}
	}
	return a.record
}

// ManagerReview records the manager's decision. A rejection stops the review
// with StageRejected; an approval moves the gate to StageManagerApproved.
func (a *Approval) ManagerReview(reviewer string, d Decision) error {
	if a == nil {
		return ErrApprovalRequired
	}
	if strings.TrimSpace(reviewer) == "" {
		return ErrMissingReviewer
	}
	if !validDecision(d) {
		return ErrInvalidDecision
	}
	switch a.record.Stage {
	case StageRejected:
		return ErrReviewRejected
	case StageDraft:
		// open for the manager decision
	default:
		return ErrAlreadyDecided
	}

	a.record.ManagerReviewer = reviewer
	a.record.ManagerDecision = d
	if d == DecisionReject {
		a.record.Stage = StageRejected
		return nil
	}
	a.record.Stage = StageManagerApproved
	return nil
}

// HRReview records the HR decision. It requires a prior manager approval; a
// rejection stops the review with StageRejected, an approval makes the draft
// exportable.
func (a *Approval) HRReview(reviewer string, d Decision) error {
	if a == nil {
		return ErrManagerApprovalRequired
	}
	if strings.TrimSpace(reviewer) == "" {
		return ErrMissingReviewer
	}
	if !validDecision(d) {
		return ErrInvalidDecision
	}
	switch a.record.Stage {
	case StageRejected:
		return ErrReviewRejected
	case StageManagerApproved:
		// open for the HR decision
	default:
		return ErrManagerApprovalRequired
	}

	a.record.HRReviewer = reviewer
	a.record.HRDecision = d
	if d == DecisionReject {
		a.record.Stage = StageRejected
		return nil
	}
	a.record.Stage = StageExportable
	return nil
}

// validDecision reports whether d is exactly one of the two allowed
// decisions. Decisions are case sensitive.
func validDecision(d Decision) bool {
	return d == DecisionApprove || d == DecisionReject
}

// DryRunExport renders an approved draft without publishing anything: it
// writes only to the provided io.Writer, never to a file path or the network.
// It refuses with ErrApprovalRequired when the gate has not recorded both
// approvals, and leaves w untouched in every refusal path.
func DryRunExport(w io.Writer, draft FeedbackDraft, ap *Approval, format string) error {
	if !ap.Exportable() {
		return ErrApprovalRequired
	}

	switch format {
	case "json":
		return renderJSON(w, draft)
	case "markdown":
		return renderMarkdown(w, draft)
	default:
		return fmt.Errorf("unsupported format: %s", format)
	}
}

// renderJSON writes the draft as indented JSON.
func renderJSON(w io.Writer, draft FeedbackDraft) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(draft)
}

// renderMarkdown writes the draft as human-readable review sections. A
// section with no entries is skipped; the rubric version is included only
// when the draft carries one.
func renderMarkdown(w io.Writer, draft FeedbackDraft) error {
	var b strings.Builder

	if draft.RubricVersion != "" {
		fmt.Fprintf(&b, "Rubric version: %s\n\n", draft.RubricVersion)
	}

	writeClaims := func(heading string, claims []Claim) {
		if len(claims) == 0 {
			return
		}
		fmt.Fprintf(&b, "%s\n\n", heading)
		for _, c := range claims {
			fmt.Fprintf(&b, "- %s (evidence: %s)\n", c.Statement, strings.Join(c.EvidenceIDs, ", "))
		}
		b.WriteString("\n")
	}
	writeClaims("## Strengths", draft.Strengths)
	writeClaims("## Examples", draft.Examples)

	if len(draft.Goals) > 0 {
		b.WriteString("## Development Goals\n\n")
		for _, g := range draft.Goals {
			if len(g.EvidenceIDs) > 0 {
				fmt.Fprintf(&b, "- %s (evidence: %s)\n", g.Title, strings.Join(g.EvidenceIDs, ", "))
			} else {
				fmt.Fprintf(&b, "- %s\n", g.Title)
			}
		}
		b.WriteString("\n")
	}

	if len(draft.Questions) > 0 {
		b.WriteString("## Questions\n\n")
		for _, q := range draft.Questions {
			if q.Reason != "" {
				fmt.Fprintf(&b, "- %s (reason: %s)\n", q.Question, q.Reason)
			} else {
				fmt.Fprintf(&b, "- %s\n", q.Question)
			}
		}
		b.WriteString("\n")
	}

	if len(draft.Unknowns) > 0 {
		b.WriteString("## Unknowns\n\n")
		for _, u := range draft.Unknowns {
			fmt.Fprintf(&b, "- %s\n", u.Description)
		}
		b.WriteString("\n")
	}

	_, err := io.WriteString(w, b.String())
	return err
}
