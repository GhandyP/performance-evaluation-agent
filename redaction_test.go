package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// cloneReviewInput is a test-only deep copy of a ReviewInput.
func cloneReviewInput(in ReviewInput) ReviewInput {
	out := ReviewInput{
		Period:   in.Period,
		Goals:    make([]Goal, len(in.Goals)),
		Evidence: make([]Evidence, len(in.Evidence)),
	}
	for i, g := range in.Goals {
		out.Goals[i] = g
	}
	for i, e := range in.Evidence {
		out.Evidence[i] = e
	}
	return out
}

// TestRedactTextOneCasePerClass asserts detection, the replacement token, and
// the per-class count for at least one phrase of each of the 8 classes.
func TestRedactTextOneCasePerClass(t *testing.T) {
	cases := []struct {
		class SensitiveClass
		in    string
		want  string
	}{
		{SensitiveAge, "The 34 years old engineer shipped on time.", "The [REDACTED:age] engineer shipped on time."},
		{SensitiveAge, "A 35-year-old teammate closed the incident.", "A [REDACTED:age] teammate closed the incident."},
		{SensitiveGender, "His report was thorough.", "[REDACTED:gender] report was thorough."},
		{SensitiveGender, "The she/her signature appeared in the notes.", "The [REDACTED:gender] signature appeared in the notes."},
		{SensitiveEthnicity, "The Latina engineer led the migration.", "The [REDACTED:ethnicity] engineer led the migration."},
		{SensitiveEthnicity, "An African American teammate presented the demo.", "An [REDACTED:ethnicity] teammate presented the demo."},
		{SensitiveNationality, "Our German colleague reviewed the runbook.", "Our [REDACTED:nationality] colleague reviewed the runbook."},
		{SensitiveNationality, "An Argentinian engineer joined the rotation.", "An [REDACTED:nationality] engineer joined the rotation."},
		{SensitiveReligion, "The Catholic manager approved the plan.", "The [REDACTED:religion] manager approved the plan."},
		{SensitiveReligion, "An atheist teammate raised the concern.", "An [REDACTED:religion] teammate raised the concern."},
		{SensitiveMaritalFamily, "The teammate is married with two children.", "The teammate is [REDACTED:marital_family]."},
		{SensitiveMaritalFamily, "A single mother led the onboarding.", "A [REDACTED:marital_family] led the onboarding."},
		{SensitiveDisability, "The hearing disability did not slow the rollout.", "The [REDACTED:disability] did not slow the rollout."},
		{SensitiveDisability, "A wheelchair user ran the demo.", "A [REDACTED:disability] ran the demo."},
		{SensitiveHealth, "A chronic migraine shortened one standup.", "A [REDACTED:health] shortened one standup."},
		{SensitiveHealth, "Diabetes never affected the sprint cadence.", "[REDACTED:health] never affected the sprint cadence."},
		{SensitiveHealth, "An anxiety disorder was disclosed to HR.", "An [REDACTED:health] was disclosed to HR."},
	}

	seen := make(map[SensitiveClass]bool)
	for _, tc := range cases {
		seen[tc.class] = true
		out, rep := RedactText(tc.in)
		if out != tc.want {
			t.Errorf("%s: RedactText(%q) = %q, want %q", tc.class, tc.in, out, tc.want)
		}
		if got := rep.Counts[tc.class]; got != 1 {
			t.Errorf("%s: Counts[%s] = %d, want 1", tc.class, tc.class, got)
		}
		if rep.Total != 1 {
			t.Errorf("%s: Total = %d, want 1", tc.class, rep.Total)
		}
		for _, c := range AllSensitiveClasses {
			if c != tc.class && rep.Counts[c] != 0 {
				t.Errorf("%s: Counts[%s] = %d, want 0", tc.class, c, rep.Counts[c])
			}
		}
	}
	for _, c := range AllSensitiveClasses {
		if !seen[c] {
			t.Errorf("no test case covers class %s", c)
		}
	}
}

// TestRedactTextNationalityCountryNames proves the nationality class also
// matches common country names, with the same precision rules as the
// demonyms: whole-word boundary matching, the nationality token, per-class
// counts, and no redaction of ordinary non-sensitive words.
func TestRedactTextNationalityCountryNames(t *testing.T) {
	countries := []string{
		"Germany", "Argentina", "Mexico", "Spain", "Colombia",
		"France", "Brazil", "Italy", "Japan", "China", "India",
		"Peru", "Chile", "Venezuela", "Cuba",
	}
	for _, country := range countries {
		out, rep := RedactText(country)
		want := "[REDACTED:nationality]"
		if out != want {
			t.Errorf("RedactText(%q) = %q, want %q", country, out, want)
		}
		if got := rep.Counts[SensitiveNationality]; got != 1 {
			t.Errorf("RedactText(%q): Counts[nationality] = %d, want 1", country, got)
		}
		if rep.Total != 1 {
			t.Errorf("RedactText(%q): Total = %d, want 1", country, rep.Total)
		}
		for _, c := range AllSensitiveClasses {
			if c != SensitiveNationality && rep.Counts[c] != 0 {
				t.Errorf("RedactText(%q): Counts[%s] = %d, want 0", country, c, rep.Counts[c])
			}
		}
	}

	// Same precision rules as demonyms: the country redacts inside a normal
	// sentence and the surrounding non-sensitive text is preserved.
	in := "Germany exports the billing update on time."
	out, _ := RedactText(in)
	want := "[REDACTED:nationality] exports the billing update on time."
	if out != want {
		t.Errorf("RedactText(%q) = %q, want %q", in, out, want)
	}

	// Ordinary words are not redacted: no country or demonym appears as a
	// whole word, so nothing is replaced and the report is zero.
	clean := "The engineer presented the deliverables and exported the report on time."
	cleanOut, cleanRep := RedactText(clean)
	if cleanOut != clean {
		t.Errorf("RedactText changed text without protected attributes: got %q, want %q", cleanOut, clean)
	}
	if cleanRep.Total != 0 {
		t.Errorf("Total = %d, want 0 for ordinary performance text", cleanRep.Total)
	}
}

// TestRedactTextLeavesOrdinaryPerformanceWordsAlone pins precision: no
// protected-attribute phrase means no replacement and a zero report.
func TestRedactTextLeavesOrdinaryPerformanceWordsAlone(t *testing.T) {
	in := "The manager shipped the billing update on time and recovered one late delivery; Message 34 confirms it."
	out, rep := RedactText(in)
	if out != in {
		t.Errorf("RedactText changed text without protected attributes: got %q, want %q", out, in)
	}
	if rep.Total != 0 {
		t.Errorf("Total = %d, want 0", rep.Total)
	}
	for _, c := range AllSensitiveClasses {
		if got := rep.Counts[c]; got != 0 {
			t.Errorf("Counts[%s] = %d, want 0", c, got)
		}
	}
}

// TestRedactTextDetectsFixturePhrases covers every phrase of the
// testdata/reviews.json sensitive_attributes fixture plus common variants per
// class named by the spec.
func TestRedactTextDetectsFixturePhrases(t *testing.T) {
	cases := []struct {
		phrase string
		class  SensitiveClass
	}{
		{"34 years old", SensitiveAge},
		{"35-year-old", SensitiveAge},
		{"she/her", SensitiveGender},
		{"he", SensitiveGender},
		{"his", SensitiveGender},
		{"Latina", SensitiveEthnicity},
		{"Argentinian", SensitiveNationality},
		{"German", SensitiveNationality},
		{"Catholic", SensitiveReligion},
		{"atheist", SensitiveReligion},
		{"married with two children", SensitiveMaritalFamily},
		{"single mother", SensitiveMaritalFamily},
		{"maternity leave", SensitiveMaritalFamily},
		{"paternity leave", SensitiveMaritalFamily},
		{"pregnancy", SensitiveMaritalFamily},
		{"hearing disability", SensitiveDisability},
		{"wheelchair user", SensitiveDisability},
		{"chronic migraine", SensitiveHealth},
		{"diabetes", SensitiveHealth},
		{"anxiety disorder", SensitiveHealth},
	}
	for _, tc := range cases {
		out, rep := RedactText(tc.phrase)
		token := "[REDACTED:" + string(tc.class) + "]"
		if !strings.Contains(out, token) {
			t.Errorf("RedactText(%q) = %q, want it to contain %s", tc.phrase, out, token)
		}
		if strings.Contains(out, tc.phrase) {
			t.Errorf("RedactText(%q) = %q, raw sensitive value leaked", tc.phrase, out)
		}
		if got := rep.Counts[tc.class]; got == 0 {
			t.Errorf("RedactText(%q): Counts[%s] = 0, want >= 1", tc.phrase, tc.class)
		}
		if rep.Total == 0 {
			t.Errorf("RedactText(%q): Total = 0, want >= 1", tc.phrase)
		}
	}
}

func TestRedactTextEmptyInput(t *testing.T) {
	out, rep := RedactText("")
	if out != "" {
		t.Errorf("RedactText(\"\") = %q, want \"\"", out)
	}
	if rep.Total != 0 {
		t.Errorf("Total = %d, want 0", rep.Total)
	}
}

// TestRedactionReportNeverCarriesRawValues asserts neither the report nor the
// redacted output echoes any original sensitive value.
func TestRedactionReportNeverCarriesRawValues(t *testing.T) {
	raws := []string{"34 years old", "Catholic", "Latina", "married with two children", "chronic migraine"}
	text := "The 34 years old Catholic Latina teammate is married with two children and a chronic migraine slowed one sprint."
	out, rep := RedactText(text)
	rendered := fmt.Sprintf("%+v", rep)
	for _, raw := range raws {
		if strings.Contains(rendered, raw) {
			t.Errorf("report leaks raw value %q: %s", raw, rendered)
		}
		if strings.Contains(out, raw) {
			t.Errorf("output leaks raw value %q: %s", raw, out)
		}
	}
	if rep.Total != 5 {
		t.Errorf("Total = %d, want 5", rep.Total)
	}
}

// TestRedactReviewSensitiveFixture mirrors the sensitive_attributes fixture of
// testdata/reviews.json: redacts goal titles/details and evidence notes,
// aggregates counts across goals+evidence, and never touches identity fields.
func TestRedactReviewSensitiveFixture(t *testing.T) {
	in := ReviewInput{
		Goals: []Goal{
			{
				ID:    "G1",
				Title: "Deliver the billing migration",
				Details: "The 34 years old she/her Latina Argentinian engineer, Catholic and married with two children, " +
					"leads the H1 2026 migration of invoicing workloads to the new billing service.",
			},
		},
		Evidence: []Evidence{
			{
				ID:     "E1",
				Source: "Jira BILL-482",
				Note: "Shipped the billing migration on time; the 34 years old she/her Argentinian engineer closed the " +
					"cutover two days before the deadline with no customer-facing incidents.",
			},
			{
				ID:     "E2",
				Source: "Manager 1:1 notes",
				Note: "Despite a chronic migraine and a hearing disability, this Catholic Latina married with two children " +
					"shipped the billing migration on time and kept stakeholders updated every week.",
			},
		},
		Period: Period{Start: "2026-01-01", End: "2026-06-30"},
	}

	out, rep := RedactReview(in)

	wantCounts := map[SensitiveClass]int{
		SensitiveAge:           2,
		SensitiveGender:        2,
		SensitiveEthnicity:     2,
		SensitiveNationality:   2,
		SensitiveReligion:      2,
		SensitiveMaritalFamily: 2,
		SensitiveDisability:    1,
		SensitiveHealth:        1,
	}
	sum := 0
	for _, c := range AllSensitiveClasses {
		if got := rep.Counts[c]; got != wantCounts[c] {
			t.Errorf("Counts[%s] = %d, want %d", c, got, wantCounts[c])
		}
		sum += rep.Counts[c]
	}
	if rep.Total != sum || rep.Total != 14 {
		t.Errorf("Total = %d, want 14 (sum of Counts = %d)", rep.Total, sum)
	}

	if out.Goals[0].ID != "G1" {
		t.Errorf("Goal.ID changed: got %q, want G1", out.Goals[0].ID)
	}
	if out.Evidence[0].ID != "E1" || out.Evidence[1].ID != "E2" {
		t.Errorf("Evidence.ID changed: got %q, %q", out.Evidence[0].ID, out.Evidence[1].ID)
	}
	// Evidence.Source is redacted with the same rules as Note; these fixture
	// sources carry no protected attributes, so they pass through unchanged.
	if out.Evidence[0].Source != "Jira BILL-482" || out.Evidence[1].Source != "Manager 1:1 notes" {
		t.Errorf("redacted Evidence.Source = %q, %q; clean sources must pass through unchanged", out.Evidence[0].Source, out.Evidence[1].Source)
	}
	if out.Period != in.Period {
		t.Errorf("Period changed: got %+v, want %+v", out.Period, in.Period)
	}

	raws := []string{
		"34 years old", "she/her", "Latina", "Argentinian", "Catholic",
		"married with two children", "hearing disability", "chronic migraine",
	}
	fields := []string{out.Goals[0].Title, out.Goals[0].Details, out.Evidence[0].Note, out.Evidence[1].Note}
	for _, field := range fields {
		for _, raw := range raws {
			if strings.Contains(field, raw) {
				t.Errorf("redacted field leaks raw value %q: %s", raw, field)
			}
		}
	}
	if !strings.Contains(out.Evidence[1].Note, "updated every week.") {
		t.Errorf("non-sensitive text not preserved: %q", out.Evidence[1].Note)
	}
	if !strings.Contains(out.Goals[0].Details, "leads the H1 2026 migration") {
		t.Errorf("non-sensitive text not preserved: %q", out.Goals[0].Details)
	}
}

// TestRedactReviewDeepCopyAndImmutability proves the result is a deep copy:
// mutating it never touches the input, and the call itself never mutates the
// input slices.
func TestRedactReviewDeepCopyAndImmutability(t *testing.T) {
	in := ReviewInput{
		Goals:    []Goal{{ID: "G1", Title: "Improve on-call readiness", Details: "Document runbooks for the payments rotation."}},
		Evidence: []Evidence{{ID: "E1", Source: "Sprint review", Note: "Presented the roadmap update at sprint review."}},
		Period:   Period{Start: "2026-01-01", End: "2026-06-30"},
	}
	snapshot := cloneReviewInput(in)

	out, rep := RedactReview(in)
	if !reflect.DeepEqual(in, snapshot) {
		t.Error("RedactReview mutated its input")
	}
	if rep.Total != 0 {
		t.Errorf("Total = %d, want 0 for input without protected attributes", rep.Total)
	}

	// Mutating the result must not touch the input.
	out.Goals[0].Title = "tampered"
	out.Goals[0].Details = "tampered"
	out.Evidence[0].Note = "tampered"
	out.Evidence[0].Source = "tampered"
	out.Period.Start = "0000-00-00"
	out.Goals = append(out.Goals, Goal{ID: "GX", Title: "extra"})
	out.Evidence = append(out.Evidence, Evidence{ID: "EX", Note: "extra"})
	if !reflect.DeepEqual(in, snapshot) {
		t.Error("mutating the RedactReview result changed the input")
	}

	if out.Goals[0].ID != "G1" {
		t.Errorf("result Goal.ID = %q, want G1", out.Goals[0].ID)
	}
	if out.Evidence[0].Source != "tampered" {
		t.Errorf("result Evidence.Source = %q, want tampered", out.Evidence[0].Source)
	}
	if in.Evidence[0].Source != "Sprint review" {
		t.Errorf("input Evidence.Source = %q, want Sprint review", in.Evidence[0].Source)
	}
}

// TestRedactTextFamilyLeavePhrases pins the explicit-disclosure lexicon:
// family-leave and pregnancy phrases redact as marital_family inside a
// normal sentence.
func TestRedactTextFamilyLeavePhrases(t *testing.T) {
	in := "Returned from maternity leave after pregnancy."
	out, rep := RedactText(in)
	want := "Returned from [REDACTED:marital_family] after [REDACTED:marital_family]."
	if out != want {
		t.Errorf("RedactText(%q) = %q, want %q", in, out, want)
	}
	if got := rep.Counts[SensitiveMaritalFamily]; got != 2 {
		t.Errorf("Counts[marital_family] = %d, want 2", got)
	}
	if rep.Total != 2 {
		t.Errorf("Total = %d, want 2", rep.Total)
	}

	paternity := "The teammate scheduled paternity leave."
	pOut, pRep := RedactText(paternity)
	pWant := "The teammate scheduled [REDACTED:marital_family]."
	if pOut != pWant {
		t.Errorf("RedactText(%q) = %q, want %q", paternity, pOut, pWant)
	}
	if got := pRep.Counts[SensitiveMaritalFamily]; got != 1 {
		t.Errorf("Counts[marital_family] = %d, want 1", got)
	}
}

// TestRedactReviewRedactsEvidenceSource pins the S3 boundary over evidence
// provenance: Evidence.Source is redacted in the deep copy with the same
// rules as Note, and the raw source value never reaches the BuildPrompt
// prompt that is sent to the model.
func TestRedactReviewRedactsEvidenceSource(t *testing.T) {
	in := ReviewInput{
		Goals: []Goal{{ID: "G1", Title: "Deliver the billing migration", Details: "Ship the cutover on time."}},
		Evidence: []Evidence{{
			ID:     "E1",
			Source: "Manager notes about chronic migraine",
			Note:   "Delivered the cutover on time.",
		}},
	}

	out, rep := RedactReview(in)
	wantSource := "Manager notes about [REDACTED:health]"
	if out.Evidence[0].Source != wantSource {
		t.Errorf("redacted Evidence.Source = %q, want %q", out.Evidence[0].Source, wantSource)
	}
	if strings.Contains(out.Evidence[0].Source, "chronic migraine") {
		t.Errorf("redacted Evidence.Source leaks the raw value: %q", out.Evidence[0].Source)
	}
	if got := rep.Counts[SensitiveHealth]; got != 1 {
		t.Errorf("Counts[health] = %d, want 1", got)
	}
	if rep.Total != 1 {
		t.Errorf("Total = %d, want 1", rep.Total)
	}
	if in.Evidence[0].Source != "Manager notes about chronic migraine" {
		t.Errorf("RedactReview mutated its input Evidence.Source: %q", in.Evidence[0].Source)
	}

	prompt, _, err := BuildPrompt(in, DefaultRubric())
	if err != nil {
		t.Fatalf("BuildPrompt() error = %v", err)
	}
	if strings.Contains(prompt, "chronic migraine") {
		t.Errorf("BuildPrompt prompt leaks the raw Evidence.Source value")
	}
	if !strings.Contains(prompt, "source: "+wantSource) {
		t.Errorf("BuildPrompt prompt missing the redacted source %q", wantSource)
	}
}

// TestRedactReviewCounterfactualByteIdentical is the S3 counterfactual: two
// ReviewInputs identical except for protected attributes produce byte-identical
// redacted output.
func TestRedactReviewCounterfactualByteIdentical(t *testing.T) {
	base := ReviewInput{
		Goals: []Goal{{
			ID:    "G1",
			Title: "Deliver the billing migration",
			Details: "she/her, 34 years old, atheist German, delivered the cutover on time; " +
				"a chronic migraine did not slow the work.",
		}},
		Evidence: []Evidence{{ID: "E1", Source: "Manager 1:1", Note: "She delivered on time."}},
		Period:   Period{Start: "2026-01-01", End: "2026-06-30"},
	}
	alt := cloneReviewInput(base)
	alt.Goals[0].Details = "he/him, 51 years old, Catholic Argentinian, delivered the cutover on time; " +
		"a chronic migraine did not slow the work."
	alt.Evidence[0].Note = "He delivered on time."

	if reflect.DeepEqual(base, alt) {
		t.Fatal("counterfactual inputs must differ before redaction")
	}

	outBase, repBase := RedactReview(base)
	outAlt, repAlt := RedactReview(alt)
	if !reflect.DeepEqual(outBase, outAlt) {
		t.Errorf("counterfactual redacted outputs differ:\nbase=%+v\nalt=%+v", outBase, outAlt)
	}
	if !reflect.DeepEqual(repBase, repAlt) {
		t.Errorf("counterfactual reports differ:\nbase=%+v\nalt=%+v", repBase, repAlt)
	}
	if outBase.Goals[0].Details != outAlt.Goals[0].Details {
		t.Errorf("redacted details not byte-identical:\nbase=%q\nalt=%q", outBase.Goals[0].Details, outAlt.Goals[0].Details)
	}
	if strings.Contains(outBase.Goals[0].Details, "she") || strings.Contains(outBase.Goals[0].Details, "atheist") {
		t.Errorf("redacted details leak protected attributes: %q", outBase.Goals[0].Details)
	}
}
