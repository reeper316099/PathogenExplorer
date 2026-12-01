package model

// FieldDef is one profile field counted by the coverage meter.
type FieldDef struct {
	Key    string
	Label  string
	Tab    string
	Groups []Group // groups the field applies to; nil means every group
}

// CoverageFields is the written-down list of which fields apply to which group. A field that
// does not apply (e.g. Gram stain for a virus) is "not applicable" and is left out of the
// denominator, so coverage = filled / applicable.
var CoverageFields = []FieldDef{
	{Key: "scientificName", Label: "Scientific name", Tab: "overview"},
	{Key: "lineage", Label: "Lineage", Tab: "overview"},
	{Key: "commonNames", Label: "Common names", Tab: "overview"},
	{Key: "synonyms", Label: "Synonyms and former names", Tab: "overview"},
	{Key: "summary", Label: "Encyclopedia summary", Tab: "overview"},
	{Key: "genomeAssembly", Label: "Genome size and GC content", Tab: "genome"},
	{Key: "assemblyCounts", Label: "Assembly counts by level", Tab: "genome"},
	{Key: "molType", Label: "Genome type (DNA/RNA)", Tab: "genome", Groups: []Group{GroupVirus}},
	{Key: "gramStain", Label: "Gram stain", Tab: "biology", Groups: []Group{GroupBacteria}},
	{Key: "cellShape", Label: "Cell shape", Tab: "biology", Groups: []Group{GroupBacteria}},
	{Key: "motility", Label: "Motility", Tab: "biology", Groups: []Group{GroupBacteria}},
	{Key: "size", Label: "Physical size", Tab: "biology"},
	{Key: "diseases", Label: "Diseases caused", Tab: "disease"},
	{Key: "hosts", Label: "Hosts", Tab: "disease"},
	{Key: "transmission", Label: "Transmission routes", Tab: "disease"},
	{Key: "tissues", Label: "Body sites affected", Tab: "disease"},
	{Key: "regions", Label: "Geographic regions", Tab: "disease"},
	{Key: "patientInfo", Label: "Patient information page", Tab: "disease"},
	{Key: "treatmentSummary", Label: "Treatment summary", Tab: "treatment"},
	{Key: "vaccines", Label: "Vaccines", Tab: "treatment"},
}

// Applies reports whether the field counts for group g.
func (f FieldDef) Applies(g Group) bool {
	if f.Groups == nil {
		return true
	}
	for _, x := range f.Groups {
		if x == g {
			return true
		}
	}
	return false
}
