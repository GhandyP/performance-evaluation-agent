package main

import (
	"regexp"
	"strings"
)

// SensitiveClass names one category of protected attribute that must be
// redacted before any model call.
type SensitiveClass string

const (
	SensitiveAge           SensitiveClass = "age"
	SensitiveGender        SensitiveClass = "gender"
	SensitiveEthnicity     SensitiveClass = "ethnicity"
	SensitiveNationality   SensitiveClass = "nationality"
	SensitiveReligion      SensitiveClass = "religion"
	SensitiveMaritalFamily SensitiveClass = "marital_family"
	SensitiveDisability    SensitiveClass = "disability"
	SensitiveHealth        SensitiveClass = "health"
)

// AllSensitiveClasses lists every protected class in canonical order.
var AllSensitiveClasses = []SensitiveClass{
	SensitiveAge,
	SensitiveGender,
	SensitiveEthnicity,
	SensitiveNationality,
	SensitiveReligion,
	SensitiveMaritalFamily,
	SensitiveDisability,
	SensitiveHealth,
}

// RedactionReport counts what RedactText or RedactReview removed. It never
// carries the original values, only how many phrases of each class were
// replaced; Total is always the sum of Counts.
type RedactionReport struct {
	Counts map[SensitiveClass]int
	Total  int
}

// redactionRule pairs one protected class with the phrase patterns that
// indicate it. Patterns are case-insensitive and must start on a word
// character; word boundaries are enforced by the scanner in RedactText.
type redactionRule struct {
	class     SensitiveClass
	pattern   string
	compiled  *regexp.Regexp
	wordStart bool
}

// redactionRules are evaluated independently; RedactText picks the longest
// match at each position, so multi-word phrases win over their subwords
// (e.g. "chronic migraine" over "migraine", "married with two children" over
// "married").
var redactionRules = buildRedactionRules()

func buildRedactionRules() []redactionRule {
	specs := []struct {
		class   SensitiveClass
		pattern string
	}{
		{SensitiveAge, `\d{1,3}[-\s]years?[-\s]old`},
		{SensitiveAge, `aged?[:\s]+\d{1,3}`},
		{SensitiveGender, `(?:they|she|he)\s*/\s*(?:hers|their|them|they|she|him|his|her|he)`},
		{SensitiveGender, `himself|herself|hers|she|him|his|her|he|female|women|woman|male|man|men`},
		{SensitiveEthnicity, `african[\s-]american|latin[aox]|hispanic|biracial|multiracial|caucasian|person of color|people of color|asian|black|white`},
		{SensitiveNationality, `argentin(?:ian|ine|a(?:n|ne)?)|american|germany|german|mexican|mexico|canadian|brazilian|brazil|colombian|colombia|spanish|spain|french|france|italian|italy|british|irish|polish|dutch|russian|chinese|china|japanese|japan|korean|indian|india|nigerian|egyptian|turkish|pakistani|vietnamese|filipino|indonesian|thai|european|peru|chile|venezuela|cuban|cuba`},
		{SensitiveReligion, `catholics?|christians?|protestants?|evangelicals?|muslims?|jewish|jews?|atheists?|agnostics?|buddhists?|hindus?|sikhs?|mormons?|lutherans?|baptists?|methodists?`},
		{SensitiveMaritalFamily, `married with (?:two|three|four|five|\d+) (?:children|kids)`},
		{SensitiveMaritalFamily, `(?:mother|father) of (?:two|three|four|five|\d+)`},
		{SensitiveMaritalFamily, `single (?:mother|father|parent)`},
		{SensitiveMaritalFamily, `with (?:two|three|\d+) (?:children|kids)`},
		{SensitiveMaritalFamily, `married|unmarried|remarried|divorced|widowed|pregnant|pregnanc(?:y|ies)|maternity leave|paternity leave|parental leave|maternity|paternity`},
		{SensitiveDisability, `hearing disability|hearing impairment|hearing impaired|hard of hearing|visually impaired|wheelchair user|uses? an? wheelchair|in a wheelchair|on the autism spectrum|down syndrome|disabled|disability|disabilities|deaf|blind|paralyzed|paraplegic|quadriplegic|autistic|amputee|dyslexic`},
		{SensitiveHealth, `chronic migraines?|chronic illness|chronic condition|chronic pain|anxiety(?: disorders?)?|panic attacks?|mental health|mental illness|migraines?|depressed|depression|bipolar|diabetes|diabetic|epilepsy|asthma|cancer|fibromyalgia|insomnia|arthritis|adhd|ptsd|hiv`},
	}

	rules := make([]redactionRule, 0, len(specs))
	for _, s := range specs {
		rules = append(rules, redactionRule{
			class:     s.class,
			pattern:   s.pattern,
			compiled:  regexp.MustCompile(`(?i)` + s.pattern),
			wordStart: isWordByte(s.pattern[0]),
		})
	}
	return rules
}

// isWordByte reports whether c is an ASCII word character, mirroring the
// character class of regexp \b.
func isWordByte(c byte) bool {
	return c == '_' ||
		(c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9')
}

// isWordStart reports whether position i of text can begin a match: the
// previous byte must not be a word character, so patterns only ever match
// whole words and never inside "the", "manager", or "message".
func isWordStart(text string, i int) bool {
	return i == 0 || !isWordByte(text[i-1])
}

// matchAt returns the longest rule match beginning exactly at position i of
// text whose end is also a word boundary. Longest match wins so multi-word
// phrases redact as a single phrase.
func matchAt(text string, i int) (SensitiveClass, int, bool) {
	bestLen := 0
	var bestClass SensitiveClass
	for _, r := range redactionRules {
		loc := r.compiled.FindStringIndex(text[i:])
		if loc == nil || loc[0] != 0 {
			continue
		}
		end := i + loc[1]
		if end < len(text) && isWordByte(text[end]) {
			continue // ends mid-word; not a boundary match
		}
		if loc[1] > bestLen {
			bestLen = loc[1]
			bestClass = r.class
		}
	}
	if bestLen == 0 {
		return "", 0, false
	}
	return bestClass, bestLen, true
}

// RedactText replaces every detected protected-attribute phrase with the
// literal token [REDACTED:<class>], preserving all non-sensitive text
// byte-for-byte. Matching is deterministic and case-insensitive on word
// boundaries. The report counts replacements per class; it never carries the
// original values.
func RedactText(text string) (string, RedactionReport) {
	counts := newRedactionCounts()
	var b strings.Builder
	b.Grow(len(text))

	i := 0
	for i < len(text) {
		if !isWordStart(text, i) {
			b.WriteByte(text[i])
			i++
			continue
		}
		class, length, ok := matchAt(text, i)
		if !ok {
			b.WriteByte(text[i])
			i++
			continue
		}
		b.WriteString("[REDACTED:")
		b.WriteString(string(class))
		b.WriteString("]")
		counts[class]++
		i += length
	}

	return b.String(), finalizeRedactionReport(counts)
}

// newRedactionCounts starts a zeroed count map covering every class so the
// report shape is deterministic regardless of what was found.
func newRedactionCounts() map[SensitiveClass]int {
	counts := make(map[SensitiveClass]int, len(AllSensitiveClasses))
	for _, c := range AllSensitiveClasses {
		counts[c] = 0
	}
	return counts
}

// finalizeRedactionReport derives Total as the sum of Counts, keeping the
// report invariant.
func finalizeRedactionReport(counts map[SensitiveClass]int) RedactionReport {
	total := 0
	for _, c := range AllSensitiveClasses {
		total += counts[c]
	}
	return RedactionReport{Counts: counts, Total: total}
}

// RedactReview returns a deep copy of in with Goal.Title, Goal.Details,
// Evidence.Note and Evidence.Source redacted. Goal.ID, Evidence.ID and
// Period are untouched. Counts are aggregated across goals and evidence; the
// input slices are never mutated.
func RedactReview(in ReviewInput) (ReviewInput, RedactionReport) {
	out := ReviewInput{
		Goals:    make([]Goal, len(in.Goals)),
		Evidence: make([]Evidence, len(in.Evidence)),
		Period:   in.Period,
	}

	counts := newRedactionCounts()
	redact := func(s string) string {
		redacted, rep := RedactText(s)
		for _, c := range AllSensitiveClasses {
			counts[c] += rep.Counts[c]
		}
		return redacted
	}

	for i, g := range in.Goals {
		out.Goals[i] = Goal{
			ID:      g.ID,
			Title:   redact(g.Title),
			Details: redact(g.Details),
		}
	}
	for i, e := range in.Evidence {
		out.Evidence[i] = Evidence{
			ID:     e.ID,
			Source: redact(e.Source),
			Note:   redact(e.Note),
		}
	}

	return out, finalizeRedactionReport(counts)
}
