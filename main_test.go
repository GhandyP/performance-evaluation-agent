package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// runCLI runs the CLI with the given args and captured streams; it always
// clears GOOGLE_API_KEY so no test depends on the environment.
func runCLI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	t.Setenv("GOOGLE_API_KEY", "")
	var out, errBuf bytes.Buffer
	code = run(args, &out, &errBuf)
	return out.String(), errBuf.String(), code
}

// loadFixtureReviewFor loads one named entry from the testdata reviews
// wrapper as a ReviewInput, so tests can validate CLI output against the same
// review the CLI loaded.
func loadFixtureReviewFor(t *testing.T, name string) ReviewInput {
	t.Helper()
	data, err := os.ReadFile("testdata/reviews.json")
	if err != nil {
		t.Fatalf("read testdata/reviews.json: %v", err)
	}
	var wrapper struct {
		Reviews []struct {
			Name   string      `json:"name"`
			Review ReviewInput `json:"review"`
		} `json:"reviews"`
	}
	if err := json.Unmarshal(data, &wrapper); err != nil {
		t.Fatalf("parse testdata/reviews.json: %v", err)
	}
	for _, entry := range wrapper.Reviews {
		if entry.Name == name {
			return entry.Review
		}
	}
	t.Fatalf("fixture %q not found in testdata/reviews.json", name)
	return ReviewInput{}
}

func TestRunDemoMarkdown(t *testing.T) {
	stdout, stderr, code := runCLI(t, "--demo")
	if code != 0 {
		t.Fatalf("run(--demo) code = %d, stderr = %q, want exit 0", code, stderr)
	}
	for _, heading := range []string{"## Strengths", "## Examples"} {
		if !strings.Contains(stdout, heading) {
			t.Fatalf("stdout missing markdown heading %q:\n%s", heading, stdout)
		}
	}
}

func TestRunDemoJSONIsValidDraft(t *testing.T) {
	stdout, stderr, code := runCLI(t, "--demo", "--format", "json")
	if code != 0 {
		t.Fatalf("run(--demo --format json) code = %d, stderr = %q, want exit 0", code, stderr)
	}
	draft, err := ParseFeedbackDraft([]byte(stdout))
	if err != nil {
		t.Fatalf("ParseFeedbackDraft(stdout) error = %v\nstdout:\n%s", err, stdout)
	}
	if err := ValidateDraft(draft, loadFixtureReviewFor(t, "complete").Evidence); err != nil {
		t.Fatalf("ValidateDraft() error = %v\nstdout:\n%s", err, stdout)
	}
}

func TestRunDemoExportWithBothApprovals(t *testing.T) {
	stdout, stderr, code := runCLI(t, "--demo", "--approve-manager", "Ada", "--approve-hr", "Grace")
	if code != 0 {
		t.Fatalf("run(--demo both approvals) code = %d, stderr = %q, want exit 0", code, stderr)
	}
	if strings.Contains(stdout, "export withheld") {
		t.Fatalf("stdout withheld the export despite both approvals:\n%s", stdout)
	}
	if !strings.Contains(stdout, "## Strengths") {
		t.Fatalf("stdout missing the dry-run artifact markdown:\n%s", stdout)
	}
}

func TestRunDemoWithheldWithoutApprovals(t *testing.T) {
	stdout, _, code := runCLI(t, "--demo")
	if code != 0 {
		t.Fatalf("run(--demo) code = %d, want exit 0", code)
	}
	const want = "export withheld: manager and HR approval required"
	if !strings.Contains(stdout, want) {
		t.Fatalf("stdout missing %q:\n%s", want, stdout)
	}
}

func TestRunDemoHRWithoutManagerFails(t *testing.T) {
	stdout, stderr, code := runCLI(t, "--demo", "--approve-hr", "Grace")
	if code != 1 {
		t.Fatalf("run(--demo --approve-hr only) code = %d, want exit 1", code)
	}
	if !strings.Contains(stderr, "manager approval") {
		t.Fatalf("stderr missing manager approval explanation: %q", stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty on failure", stdout)
	}
}

func TestRunRejectsUnsupportedFormatAndUnknownFixture(t *testing.T) {
	if _, _, code := runCLI(t, "--demo", "--format", "xml"); code != 1 {
		t.Fatalf("run(--format xml) code = %d, want exit 1", code)
	}
	_, stderr, code := runCLI(t, "--fixture", "nosuchname")
	if code != 1 {
		t.Fatalf("run(--fixture nosuchname) code = %d, want exit 1", code)
	}
	if !strings.Contains(stderr, "nosuchname") {
		t.Fatalf("stderr missing fixture name: %q", stderr)
	}
}

func TestRunLiveModeRequiresAPIKey(t *testing.T) {
	_, stderr, code := runCLI(t, "--mode", "live")
	if code != 1 {
		t.Fatalf("run(--mode live without key) code = %d, want exit 1", code)
	}
	if !strings.Contains(stderr, "GOOGLE_API_KEY") {
		t.Fatalf("stderr missing GOOGLE_API_KEY: %q", stderr)
	}
}
