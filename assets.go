package main

import _ "embed"

// seedJSON is the bundled curated seed list (names, taxon IDs, list membership, citations).
// Embedded here because go:embed cannot reach files above the embedding package's directory.
//
//go:embed data/seed-pathogens.json
var seedJSON []byte
