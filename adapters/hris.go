// Package adapters imports review goals and evidence from local fixture
// files and exposes dry-run-only rendering helpers. Nothing here writes to a
// system of record: there is no network client and no file-writing path.
package adapters

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// GoalRecord is one development objective imported from a JSON review file.
type GoalRecord struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Details string `json:"details,omitempty"`
}

// EvidenceRecord is one observation imported from JSON or CSV.
type EvidenceRecord struct {
	ID     string `json:"id"`
	Source string `json:"source,omitempty"`
	Note   string `json:"note"`
}

// PeriodRecord is the review window.
type PeriodRecord struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// ReviewRecord is a review as stored on disk before conversion to the
// domain contract.
type ReviewRecord struct {
	Goals    []GoalRecord     `json:"goals"`
	Evidence []EvidenceRecord `json:"evidence"`
	Period   PeriodRecord     `json:"period"`
}

// Errors for LoadEvidenceCSV. Both wrap with the file path and, for rows,
// the line number.
var (
	ErrInvalidHeader = errors.New("csv header must be id,source,note")
	ErrMalformedRow  = errors.New("csv row must have 3 columns")
)

// LoadReviewFile reads a single ReviewInput-shaped JSON object from path.
// Decoding is strict: unknown fields and trailing data are rejected, and
// every error carries the file path. It never mutates the file.
func LoadReviewFile(path string) (ReviewRecord, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ReviewRecord{}, fmt.Errorf("read review file %s: %w", path, err)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var rec ReviewRecord
	if err := dec.Decode(&rec); err != nil {
		return ReviewRecord{}, fmt.Errorf("parse review file %s: %w", path, err)
	}

	// Reject anything after the JSON document (trailing tokens or garbage).
	if err := dec.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		if err == nil {
			return ReviewRecord{}, fmt.Errorf("parse review file %s: unexpected data after JSON document", path)
		}
		return ReviewRecord{}, fmt.Errorf("parse review file %s: trailing data after JSON document: %v", path, err)
	}

	return rec, nil
}

// LoadEvidenceCSV reads evidence rows from a CSV file whose first row is the
// exact header id,source,note. Blank lines are skipped; a row with any other
// column count fails with ErrMalformedRow. Every error carries the file path.
// It never mutates the file.
func LoadEvidenceCSV(path string) ([]EvidenceRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open evidence csv %s: %w", path, err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	// Allow rows of any length so short or long rows surface as
	// ErrMalformedRow instead of a csv.ParseError.
	r.FieldsPerRecord = -1

	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse evidence csv %s: %w", path, err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("parse evidence csv %s: %w", path, ErrInvalidHeader)
	}

	if header := records[0]; len(header) != 3 || header[0] != "id" || header[1] != "source" || header[2] != "note" {
		return nil, fmt.Errorf("parse evidence csv %s: %w", path, ErrInvalidHeader)
	}

	out := make([]EvidenceRecord, 0, len(records)-1)
	for i, row := range records[1:] {
		if len(row) != 3 {
			return nil, fmt.Errorf("parse evidence csv %s: line %d: %w", path, i+2, ErrMalformedRow)
		}
		out = append(out, EvidenceRecord{ID: row[0], Source: row[1], Note: row[2]})
	}
	return out, nil
}
