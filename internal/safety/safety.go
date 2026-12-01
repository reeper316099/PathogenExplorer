// Package safety holds the text filters that keep treatment content safe. The rules are
// deliberately blunt: it is better to drop a harmless sentence (and show a link-out instead)
// than to ever show a dose, a duration or a schedule.
//
//   - TreatmentSentenceOK: a treatment summary sentence may contain NO digits, NO number words,
//     and NONE of the dose/duration/frequency/route-of-administration words below.
//   - ParagraphOK: any other displayed paragraph from a health source is dropped if it talks about
//     treatment (medicine, antibiotic, treated, …) AND contains a number or a dose/duration word.
//     This catches regimens hiding in "overview" text.
package safety

import (
	"strings"
	"unicode"
)

// numberWords are spelled-out quantities that can express a dose or duration.
var numberWords = []string{
	"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve",
	"fourteen", "twenty", "thirty", "hundred", "once", "twice", "single", "double", "half", "several",
}

// regimenWords signal doses, durations, schedules or administration details.
var regimenWords = []string{
	"dose", "doses", "dosage", "dosing", "mg", "mcg", "milligram", "milligrams", "microgram", "ml", "iu",
	"tablet", "tablets", "capsule", "capsules", "pill", "pills", "injection", "injections", "infusion",
	"intravenous", "iv", "oral", "orally", "daily", "weekly", "monthly", "hourly", "nightly",
	"day", "days", "week", "weeks", "month", "months", "year", "years", "hour", "hours",
	"regimen", "regimens", "schedule", "course", "courses", "every", "times", "per",
	"kg", "body weight", "taper", "prophylaxis",
}

// treatmentWords mark a paragraph as being about treatment.
var treatmentWords = []string{
	"treat", "treated", "treating", "treatment", "treatments", "medicine", "medicines", "medication",
	"medications", "drug", "drugs", "antibiotic", "antibiotics", "antiviral", "antivirals",
	"antifungal", "antifungals", "antiparasitic", "therapy", "cure", "cured", "prescribe", "prescribed",
}

// words splits text into lower-case word tokens (letters and digits), keeping "body weight"
// matchable by also returning the joined text.
func words(s string) (tokens []string, joined string) {
	lower := strings.ToLower(s)
	tokens = strings.FieldsFunc(lower, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return tokens, " " + strings.Join(tokens, " ") + " "
}

// hasAny reports whether any listed word or phrase appears as a whole word.
func hasAny(joined string, list []string) bool {
	for _, w := range list {
		if strings.Contains(joined, " "+w+" ") {
			return true
		}
	}
	return false
}

// hasDigit reports whether s contains any digit in any script.
func hasDigit(s string) bool {
	for _, r := range s {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// TreatmentSentenceOK is the strict test for a sentence shown as a treatment summary.
func TreatmentSentenceOK(sentence string) bool {
	s := strings.TrimSpace(sentence)
	if s == "" || len(s) > 300 || hasDigit(s) {
		return false
	}
	_, joined := words(s)
	return !hasAny(joined, numberWords) && !hasAny(joined, regimenWords)
}

// ParagraphOK is the looser test for non-treatment paragraphs from health sources: numbers are
// fine ("60 million people"), but not in a paragraph that is about treatment.
func ParagraphOK(p string) bool {
	_, joined := words(p)
	if !hasAny(joined, treatmentWords) {
		return true
	}
	return !hasDigit(p) && !hasAny(joined, numberWords) && !hasAny(joined, regimenWords)
}

// FirstSentence returns the text up to and including the first sentence-ending period that is
// followed by a space or the end (so "E. coli" or "U.S." inside a sentence is a weak point; the
// strict filter above still applies to whatever comes back).
func FirstSentence(p string) string {
	p = strings.TrimSpace(p)
	for i := 0; i < len(p); i++ {
		if p[i] == '.' || p[i] == '!' || p[i] == '?' {
			if i == len(p)-1 {
				return p
			}
			if p[i+1] == ' ' && i >= 3 && p[i-2] != ' ' && p[i-2] != '.' { // skip "E. coli" / "U.S."
				return p[:i+1]
			}
		}
	}
	return p
}
