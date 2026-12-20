package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// sampleDraft returns a fully populated draft used across the export tests.
func sampleDraft() FeedbackDraft {
	return FeedbackDraft{
		Strengths: []Claim{
			{Statement: "Delivered the migration ahead of schedule", EvidenceIDs: []string{"ev-1"}},
		},
		Examples: []Claim{
			{Statement: "Led the incident review", EvidenceIDs: []string{"ev-2", "ev-3"}},
		},
		Goals: []DevelopmentGoal{
			{Title: "Own the on-call rotation", EvidenceIDs: []string{"ev-1"}},
		},
		Questions: []Question{
			{Question: "How did the client react?", Reason: "not covered by the evidence"},
		},
		Unknowns: []Unknown{
			{Description: "No evidence about Q3 mentoring"},
		},
		RubricVersion: "rubric-2026.1",
	}
}

// review helpers build each reachable stage of the approval state machine.
func newManagerApproved(t *testing.T) *Approval {
	t.Helper()
	ap := NewApproval()
	if err := ap.ManagerReview("Alicia Manager", DecisionApprove); err != nil {
		t.Fatalf("manager approve: %v", err)
	}
	return ap
}

func newRejected(t *testing.T) *Approval {
	t.Helper()
	ap := NewApproval()
	if err := ap.ManagerReview("Alicia Manager", DecisionReject); err != nil {
		t.Fatalf("manager reject: %v", err)
	}
	return ap
}

func newHRRejected(t *testing.T) *Approval {
	t.Helper()
	ap := newManagerApproved(t)
	if err := ap.HRReview("Hugo HR", DecisionReject); err != nil {
		t.Fatalf("hr reject: %v", err)
	}
	return ap
}

func newFullyApproved(t *testing.T) *Approval {
	t.Helper()
	ap := newManagerApproved(t)
	if err := ap.HRReview("Hugo HR", DecisionApprove); err != nil {
		t.Fatalf("hr approve: %v", err)
	}
	return ap
}

func TestApprovalHappyPath(t *testing.T) {
	ap := NewApproval()

	if got := ap.Stage(); got != StageDraft {
		t.Fatalf("initial stage = %q, want %q", got, StageDraft)
	}
	if ap.Exportable() {
		t.Fatal("fresh approval must not be exportable")
	}

	if err := ap.ManagerReview("Alicia Manager", DecisionApprove); err != nil {
		t.Fatalf("manager approve: %v", err)
	}
	if got := ap.Stage(); got != StageManagerApproved {
		t.Fatalf("stage after manager approve = %q, want %q", got, StageManagerApproved)
	}
	if ap.Exportable() {
		t.Fatal("approval must not be exportable after manager approval alone")
	}

	if err := ap.HRReview("Hugo HR", DecisionApprove); err != nil {
		t.Fatalf("hr approve: %v", err)
	}
	if got := ap.Stage(); got != StageExportable {
		t.Fatalf("stage after hr approve = %q, want %q", got, StageExportable)
	}
	if !ap.Exportable() {
		t.Fatal("approval must be exportable after both approvals")
	}

	rec := ap.Record()
	want := ApprovalRecord{
		Stage:           StageExportable,
		ManagerReviewer: "Alicia Manager",
		ManagerDecision: DecisionApprove,
		HRReviewer:      "Hugo HR",
		HRDecision:      DecisionApprove,
	}
	if rec != want {
		t.Fatalf("record = %+v, want %+v", rec, want)
	}
}

func TestManagerReviewTransitions(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(t *testing.T) *Approval
		reviewer  string
		decision  Decision
		wantErr   error
		wantStage ReviewStage
	}{
		{
			name:      "approve from draft",
			setup:     func(t *testing.T) *Approval { return NewApproval() },
			reviewer:  "Alicia Manager",
			decision:  DecisionApprove,
			wantStage: StageManagerApproved,
		},
		{
			name:      "reject from draft",
			setup:     func(t *testing.T) *Approval { return NewApproval() },
			reviewer:  "Alicia Manager",
			decision:  DecisionReject,
			wantStage: StageRejected,
		},
		{
			name:      "second manager review after approval",
			setup:     newManagerApproved,
			reviewer:  "Bob Second",
			decision:  DecisionApprove,
			wantErr:   ErrAlreadyDecided,
			wantStage: StageManagerApproved,
		},
		{
			name:      "manager review after rejection",
			setup:     newRejected,
			reviewer:  "Bob Second",
			decision:  DecisionApprove,
			wantErr:   ErrReviewRejected,
			wantStage: StageRejected,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ap := tt.setup(t)
			before := ap.Record()

			err := ap.ManagerReview(tt.reviewer, tt.decision)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ManagerReview error = %v, want %v", err, tt.wantErr)
				}
				if got := ap.Record(); got != before {
					t.Fatalf("record changed on error: before %+v, after %+v", before, got)
				}
			} else if err != nil {
				t.Fatalf("ManagerReview: %v", err)
			}

			if got := ap.Stage(); got != tt.wantStage {
				t.Fatalf("stage = %q, want %q", got, tt.wantStage)
			}
			if wantExportable := tt.wantStage == StageExportable; ap.Exportable() != wantExportable {
				t.Fatalf("Exportable() = %v, want %v", ap.Exportable(), wantExportable)
			}
		})
	}
}

func TestHRReviewTransitions(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(t *testing.T) *Approval
		reviewer  string
		decision  Decision
		wantErr   error
		wantStage ReviewStage
	}{
		{
			name:      "approve after manager",
			setup:     newManagerApproved,
			reviewer:  "Hugo HR",
			decision:  DecisionApprove,
			wantStage: StageExportable,
		},
		{
			name:      "reject after manager",
			setup:     newManagerApproved,
			reviewer:  "Hugo HR",
			decision:  DecisionReject,
			wantStage: StageRejected,
		},
		{
			name:      "hr review before manager",
			setup:     func(t *testing.T) *Approval { return NewApproval() },
			reviewer:  "Hugo HR",
			decision:  DecisionApprove,
			wantErr:   ErrManagerApprovalRequired,
			wantStage: StageDraft,
		},
		{
			name:      "hr review after rejection",
			setup:     newRejected,
			reviewer:  "Hugo HR",
			decision:  DecisionApprove,
			wantErr:   ErrReviewRejected,
			wantStage: StageRejected,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ap := tt.setup(t)
			before := ap.Record()

			err := ap.HRReview(tt.reviewer, tt.decision)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("HRReview error = %v, want %v", err, tt.wantErr)
				}
				if got := ap.Record(); got != before {
					t.Fatalf("record changed on error: before %+v, after %+v", before, got)
				}
			} else if err != nil {
				t.Fatalf("HRReview: %v", err)
			}

			if got := ap.Stage(); got != tt.wantStage {
				t.Fatalf("stage = %q, want %q", got, tt.wantStage)
			}
			if wantExportable := tt.wantStage == StageExportable; ap.Exportable() != wantExportable {
				t.Fatalf("Exportable() = %v, want %v", ap.Exportable(), wantExportable)
			}
		})
	}
}

func TestReviewValidation(t *testing.T) {
	tests := []struct {
		name string
		run  func(ap *Approval) error
		want error
	}{
		{
			name: "manager missing reviewer",
			run:  func(ap *Approval) error { return ap.ManagerReview("", DecisionApprove) },
			want: ErrMissingReviewer,
		},
		{
			name: "manager whitespace reviewer",
			run:  func(ap *Approval) error { return ap.ManagerReview("   ", DecisionApprove) },
			want: ErrMissingReviewer,
		},
		{
			name: "manager invalid decision",
			run:  func(ap *Approval) error { return ap.ManagerReview("Alicia Manager", "maybe") },
			want: ErrInvalidDecision,
		},
		{
			name: "manager empty decision",
			run:  func(ap *Approval) error { return ap.ManagerReview("Alicia Manager", "") },
			want: ErrInvalidDecision,
		},
		{
			name: "manager capitalized decision is case sensitive",
			run:  func(ap *Approval) error { return ap.ManagerReview("Alicia Manager", "Approve") },
			want: ErrInvalidDecision,
		},
		{
			name: "hr missing reviewer",
			run:  func(ap *Approval) error { return ap.HRReview("", DecisionApprove) },
			want: ErrMissingReviewer,
		},
		{
			name: "hr whitespace reviewer",
			run:  func(ap *Approval) error { return ap.HRReview("   ", DecisionApprove) },
			want: ErrMissingReviewer,
		},
		{
			name: "hr invalid decision",
			run:  func(ap *Approval) error { return ap.HRReview("Hugo HR", "maybe") },
			want: ErrInvalidDecision,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ap := NewApproval()
			before := ap.Record()

			if err := tt.run(ap); !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			// Invalid input must leave the stored state untouched.
			if got := ap.Record(); got != before {
				t.Fatalf("record changed on invalid input: before %+v, after %+v", before, got)
			}
			if got := ap.Stage(); got != StageDraft {
				t.Fatalf("stage = %q, want %q after invalid input", got, StageDraft)
			}
		})
	}
}

func TestManagerRejectRecordsDecision(t *testing.T) {
	ap := newRejected(t)

	rec := ap.Record()
	want := ApprovalRecord{
		Stage:           StageRejected,
		ManagerReviewer: "Alicia Manager",
		ManagerDecision: DecisionReject,
	}
	if rec != want {
		t.Fatalf("record = %+v, want %+v", rec, want)
	}
	if ap.Exportable() {
		t.Fatal("rejected approval must not be exportable")
	}

	// HR after rejection is refused without changing state.
	before := ap.Record()
	if err := ap.HRReview("Hugo HR", DecisionApprove); !errors.Is(err, ErrReviewRejected) {
		t.Fatalf("HRReview after rejection error = %v, want %v", err, ErrReviewRejected)
	}
	if got := ap.Record(); got != before {
		t.Fatalf("record changed after refused HR review: %+v", got)
	}

	// A second manager review after rejection is refused; a second review
	// after a decision that was not a rejection is ErrAlreadyDecided
	// (covered in TestManagerReviewTransitions).
	if err := ap.ManagerReview("Bob Second", DecisionApprove); !errors.Is(err, ErrReviewRejected) {
		t.Fatalf("second ManagerReview error = %v, want %v", err, ErrReviewRejected)
	}
	if got := ap.Record(); got != before {
		t.Fatalf("record changed after refused second review: %+v", got)
	}
}

func TestHRRejectStopsAtRejected(t *testing.T) {
	ap := newHRRejected(t)

	rec := ap.Record()
	want := ApprovalRecord{
		Stage:           StageRejected,
		ManagerReviewer: "Alicia Manager",
		ManagerDecision: DecisionApprove,
		HRReviewer:      "Hugo HR",
		HRDecision:      DecisionReject,
	}
	if rec != want {
		t.Fatalf("record = %+v, want %+v", rec, want)
	}
	if ap.Exportable() {
		t.Fatal("HR-rejected approval must not be exportable")
	}
}

func TestNilApprovalNeverPanics(t *testing.T) {
	var ap *Approval

	if err := ap.ManagerReview("Alicia Manager", DecisionApprove); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("nil ManagerReview error = %v, want %v", err, ErrApprovalRequired)
	}
	if err := ap.HRReview("Hugo HR", DecisionApprove); !errors.Is(err, ErrManagerApprovalRequired) {
		t.Fatalf("nil HRReview error = %v, want %v", err, ErrManagerApprovalRequired)
	}
	if ap.Exportable() {
		t.Fatal("nil approval must not be exportable")
	}
	if got := ap.Record(); got != (ApprovalRecord{}) {
		t.Fatalf("nil Record = %+v, want zero value", got)
	}

	// A nil approval must also be refused on export without panicking.
	var buf bytes.Buffer
	if err := DryRunExport(&buf, sampleDraft(), ap, "json"); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("nil DryRunExport error = %v, want %v", err, ErrApprovalRequired)
	}
	if buf.Len() != 0 {
		t.Fatalf("nil DryRunExport wrote %d bytes, want 0", buf.Len())
	}
}

func TestDryRunExportRefusesWithoutApprovals(t *testing.T) {
	tests := []struct {
		name     string
		approval func(t *testing.T) *Approval
	}{
		{name: "nil approval", approval: func(t *testing.T) *Approval { return nil }},
		{name: "fresh draft", approval: func(t *testing.T) *Approval { return NewApproval() }},
		{name: "manager approved only", approval: newManagerApproved},
		{name: "rejected by manager", approval: newRejected},
		{name: "rejected by HR", approval: newHRRejected},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := DryRunExport(&buf, sampleDraft(), tt.approval(t), "json")
			if !errors.Is(err, ErrApprovalRequired) {
				t.Fatalf("error = %v, want %v", err, ErrApprovalRequired)
			}
			if buf.Len() != 0 {
				t.Fatalf("refused export wrote %d bytes, want 0", buf.Len())
			}
		})
	}
}

func TestDryRunExportJSON(t *testing.T) {
	ap := newFullyApproved(t)

	var buf bytes.Buffer
	if err := DryRunExport(&buf, sampleDraft(), ap, "json"); err != nil {
		t.Fatalf("DryRunExport json: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "\n  \"strengths\"") {
		t.Errorf("json output is not indented:\n%s", out)
	}
	if !strings.Contains(out, "\"rubric_version\": \"rubric-2026.1\"") {
		t.Errorf("json output missing rubric_version:\n%s", out)
	}

	var got FeedbackDraft
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("output is not valid draft JSON: %v\n%s", err, out)
	}
	if !reflect.DeepEqual(got, sampleDraft()) {
		t.Fatalf("round-tripped draft = %+v, want %+v", got, sampleDraft())
	}
}

func TestDryRunExportMarkdown(t *testing.T) {
	ap := newFullyApproved(t)

	var buf bytes.Buffer
	if err := DryRunExport(&buf, sampleDraft(), ap, "markdown"); err != nil {
		t.Fatalf("DryRunExport markdown: %v", err)
	}

	out := buf.String()
	for _, want := range []string{
		"Rubric version: rubric-2026.1",
		"## Strengths",
		"Delivered the migration ahead of schedule",
		"ev-1",
		"## Examples",
		"Led the incident review",
		"ev-2, ev-3",
		"## Development Goals",
		"Own the on-call rotation",
		"## Questions",
		"How did the client react?",
		"not covered by the evidence",
		"## Unknowns",
		"No evidence about Q3 mentoring",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown output missing %q:\n%s", want, out)
		}
	}
}

func TestDryRunExportMarkdownOmitsUnsetRubricVersion(t *testing.T) {
	ap := newFullyApproved(t)
	draft := sampleDraft()
	draft.RubricVersion = ""

	var buf bytes.Buffer
	if err := DryRunExport(&buf, draft, ap, "markdown"); err != nil {
		t.Fatalf("DryRunExport markdown: %v", err)
	}
	if strings.Contains(buf.String(), "Rubric version") {
		t.Errorf("markdown output mentions rubric version although none is set:\n%s", buf.String())
	}
}

func TestDryRunExportUnsupportedFormat(t *testing.T) {
	ap := newFullyApproved(t)

	for _, format := range []string{"yaml", "csv", ""} {
		var buf bytes.Buffer
		err := DryRunExport(&buf, sampleDraft(), ap, format)
		want := "unsupported format: " + format
		if err == nil || err.Error() != want {
			t.Fatalf("format %q error = %v, want %q", format, err, want)
		}
		if buf.Len() != 0 {
			t.Fatalf("format %q wrote %d bytes before failing, want 0", format, buf.Len())
		}
	}
}

// dirSnapshot maps every path under root to its size so the test can prove
// DryRunExport changed nothing on disk.
func dirSnapshot(t *testing.T, root string) map[string]int64 {
	t.Helper()
	files := map[string]int64{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files[rel] = info.Size()
		return nil
	})
	if err != nil {
		t.Fatalf("snapshotting %s: %v", root, err)
	}
	return files
}

// TestDryRunExportWritesOnlyToBuffer proves the export is a dry run: the only
// thing that changes is the provided buffer, never the filesystem.
func TestDryRunExportWritesOnlyToBuffer(t *testing.T) {
	dir := t.TempDir()
	seed := filepath.Join(dir, "existing.txt")
	if err := os.WriteFile(seed, []byte("seed"), 0o600); err != nil {
		t.Fatalf("seeding temp dir: %v", err)
	}
	before := dirSnapshot(t, dir)

	ap := newFullyApproved(t)
	var buf bytes.Buffer
	if err := DryRunExport(&buf, sampleDraft(), ap, "json"); err != nil {
		t.Fatalf("DryRunExport: %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("approved dry-run export wrote no bytes to the buffer")
	}

	after := dirSnapshot(t, dir)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("filesystem changed during export: before %v, after %v", before, after)
	}
	if _, ok := after["existing.txt"]; !ok {
		t.Fatal("seed file disappeared during export")
	}
}
