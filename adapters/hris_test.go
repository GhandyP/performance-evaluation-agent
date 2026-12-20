package adapters

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeTempFile writes content to a fresh file in a temp directory and
// returns its path.
func writeTempFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	return path
}

func TestLoadReviewFileHappyPath(t *testing.T) {
	path := writeTempFile(t, "review.json", `{
		"goals": [
			{"id": "G1", "title": "Improve reliability", "details": "Cut failures"},
			{"id": "G2", "title": "Grow on-call readiness"}
		],
		"evidence": [
			{"id": "E1", "source": "Jira BILL-482", "note": "Shipped the migration on time"}
		],
		"period": {"start": "2026-01-01", "end": "2026-06-30"}
	}`)

	got, err := LoadReviewFile(path)
	if err != nil {
		t.Fatalf("LoadReviewFile() error = %v", err)
	}
	want := ReviewRecord{
		Goals: []GoalRecord{
			{ID: "G1", Title: "Improve reliability", Details: "Cut failures"},
			{ID: "G2", Title: "Grow on-call readiness"},
		},
		Evidence: []EvidenceRecord{
			{ID: "E1", Source: "Jira BILL-482", Note: "Shipped the migration on time"},
		},
		Period: PeriodRecord{Start: "2026-01-01", End: "2026-06-30"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadReviewFile() = %+v, want %+v", got, want)
	}
}

func TestLoadReviewFileRejectsUnknownField(t *testing.T) {
	path := writeTempFile(t, "review.json", `{"goals": [], "evidence": [], "sensitivity": "high"}`)
	_, err := LoadReviewFile(path)
	if err == nil {
		t.Fatal("LoadReviewFile() err = nil, want unknown field rejection")
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("err = %v, want path %q in the message", err, path)
	}
}

func TestLoadReviewFileRejectsTrailingData(t *testing.T) {
	path := writeTempFile(t, "review.json", `{"goals": [], "evidence": []} trailing garbage`)
	_, err := LoadReviewFile(path)
	if err == nil {
		t.Fatal("LoadReviewFile() err = nil, want trailing data rejection")
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("err = %v, want path %q in the message", err, path)
	}
}

func TestLoadReviewFileMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist.json")
	_, err := LoadReviewFile(path)
	if err == nil {
		t.Fatal("LoadReviewFile() err = nil, want missing file error")
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("err = %v, want path %q in the message", err, path)
	}
}

func TestLoadEvidenceCSVHappyPathSkipsBlankLines(t *testing.T) {
	path := writeTempFile(t, "evidence.csv", "id,source,note\n"+
		"E1,peer,\"Led the incident review\"\n"+
		"\n"+
		"E2,,\"Shipped the migration on time\"\n")

	got, err := LoadEvidenceCSV(path)
	if err != nil {
		t.Fatalf("LoadEvidenceCSV() error = %v", err)
	}
	want := []EvidenceRecord{
		{ID: "E1", Source: "peer", Note: "Led the incident review"},
		{ID: "E2", Source: "", Note: "Shipped the migration on time"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadEvidenceCSV() = %+v, want %+v", got, want)
	}
}

func TestLoadEvidenceCSVInvalidHeader(t *testing.T) {
	path := writeTempFile(t, "evidence.csv", "id,note\nE1,\"Bad header row\"\n")
	_, err := LoadEvidenceCSV(path)
	if !errors.Is(err, ErrInvalidHeader) {
		t.Fatalf("LoadEvidenceCSV() err = %v, want ErrInvalidHeader", err)
	}
}

func TestLoadEvidenceCSVMalformedRow(t *testing.T) {
	path := writeTempFile(t, "evidence.csv", "id,source,note\nE1,peer\n")
	_, err := LoadEvidenceCSV(path)
	if !errors.Is(err, ErrMalformedRow) {
		t.Fatalf("LoadEvidenceCSV() err = %v, want ErrMalformedRow", err)
	}
}

func TestLoadEvidenceCSVMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist.csv")
	_, err := LoadEvidenceCSV(path)
	if err == nil {
		t.Fatal("LoadEvidenceCSV() err = nil, want missing file error")
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("err = %v, want path %q in the message", err, path)
	}
}
