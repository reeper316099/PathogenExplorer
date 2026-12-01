package safety

import "testing"

func TestTreatmentSentenceOK(t *testing.T) {
	allowed := []string{
		"The treatment for both inactive TB infection and TB disease is antibiotics.",
		"Most people with toxoplasmosis do not need treatment.",
	}
	blocked := []string{
		"For active TB disease, you usually need to take medicines for four, six, or nine months.",
		"Take 500 mg of the medicine.",
		"Treatment lasts 6 weeks.",
		"Take one tablet daily.",
		"The usual course is two weeks of oral therapy.",
		"Doctors give an injection every week.",
		"The regimen depends on the strain.",
		"Take it twice.",
		"Treatment lasts ٣ weeks.", // Arabic-Indic digit
		"",
	}
	for _, s := range allowed {
		if !TreatmentSentenceOK(s) {
			t.Errorf("should allow: %q", s)
		}
	}
	for _, s := range blocked {
		if TreatmentSentenceOK(s) {
			t.Errorf("should block: %q", s)
		}
	}
}

func TestParagraphOK(t *testing.T) {
	if !ParagraphOK("More than 60 million people in the U.S. have the parasite.") {
		t.Error("numbers in a non-treatment paragraph are fine")
	}
	if ParagraphOK("Treatment with antibiotics lasts 6 to 9 months.") {
		t.Error("treatment paragraph with a duration must be dropped")
	}
	if ParagraphOK("Doctors treat it with medicine taken daily.") {
		t.Error("treatment paragraph with a frequency word must be dropped")
	}
	if !ParagraphOK("Most people recover without treatment.") {
		t.Error("treatment mention without numbers or dose words is fine")
	}
}

func TestFirstSentence(t *testing.T) {
	cases := map[string]string{
		"TB disease is caused by germs. They spread.":        "TB disease is caused by germs.",
		"Infection with E. coli is common. Second sentence.": "Infection with E. coli is common.",
		"Seen in the U.S. and Canada. More.":                 "Seen in the U.S. and Canada.",
		"No period at all":                                   "No period at all",
	}
	for in, want := range cases {
		if got := FirstSentence(in); got != want {
			t.Errorf("FirstSentence(%q) = %q, want %q", in, got, want)
		}
	}
}
