package testfix

// TestCase is one organism in the Phase 1 test set.
type TestCase struct {
	Label          string
	ID             string
	Name           string // NCBI current scientific name as verified 2026-11-30
	Group          string
	ExpectNoRecord bool // deleted / never-assigned ID
}

// TestSet is the diverse organism set from the plan (verified live in Phase 1).
var TestSet = []TestCase{
	{"E. coli", "562", "Escherichia coli", "bacteria", false},
	{"S. aureus", "1280", "Staphylococcus aureus", "bacteria", false},
	{"M. tuberculosis", "1773", "Mycobacterium tuberculosis", "bacteria", false},
	{"C. difficile", "1496", "Clostridioides difficile", "bacteria", false},
	{"SARS-CoV-2", "2697049", "Severe acute respiratory syndrome coronavirus 2", "virus", false},
	{"Influenza A", "11320", "Influenza A virus", "virus", false},
	{"HIV-1", "11676", "Human immunodeficiency virus 1", "virus", false},
	{"HSV-1", "10298", "Human alphaherpesvirus 1", "virus", false},
	{"Norovirus", "142786", "Norovirus", "virus", false},
	{"C. albicans", "5476", "Candida albicans", "fungus", false},
	{"A. fumigatus", "746128", "Aspergillus fumigatus", "fungus", false},
	{"C. auris", "498019", "Candidozyma auris", "fungus", false},
	{"P. falciparum", "5833", "Plasmodium falciparum", "protozoan", false},
	{"T. gondii", "5811", "Toxoplasma gondii", "protozoan", false},
	{"A. lumbricoides", "6252", "Ascaris lumbricoides", "helminth", false},
	{"T. solium", "6204", "Taenia solium", "helminth", false},
	{"B. subtilis", "1423", "Bacillus subtilis", "bacteria", false},
	{"D. fragilis", "43352", "Dientamoeba fragilis", "protozoan", false},
	{"merged 469598", "469598", "Escherichia coli", "bacteria", false},
	{"deleted 3", "3", "", "", true},
}

// TestQueries exercise the resolver.
var TestQueries = []string{
	"Candida auris", "Clostridium difficile", "yeast", "strep", "e. coli", "Escherichia coli",
	"staphylococus aureus", "toxoplasma", "469598", "3", "plasmodium falciparum",
}
