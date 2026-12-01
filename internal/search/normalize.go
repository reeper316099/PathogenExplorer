// Package search is the local, from-scratch name search: normalization, a bounded edit distance,
// and a tiered, deterministic ranking with a human-readable "why this order" explanation.
package search

import (
	"strings"
	"unicode"
)

// foldTable maps accented and special Latin letters to plain ASCII. Written out by hand (instead
// of using a Unicode normalization library) so the rule is visible and testable; it covers the
// Latin-1 Supplement and Latin Extended-A letters that appear in organism and place names.
var foldTable = map[rune]string{
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'ç': "c", 'ć': "c", 'ĉ': "c", 'ċ': "c", 'č': "c",
	'ď': "d", 'đ': "d", 'ð': "d",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ĕ': "e", 'ė': "e", 'ę': "e", 'ě': "e",
	'ĝ': "g", 'ğ': "g", 'ġ': "g", 'ģ': "g",
	'ĥ': "h", 'ħ': "h",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ĩ': "i", 'ī': "i", 'ĭ': "i", 'į': "i", 'ı': "i",
	'ĵ': "j", 'ķ': "k",
	'ĺ': "l", 'ļ': "l", 'ľ': "l", 'ŀ': "l", 'ł': "l",
	'ñ': "n", 'ń': "n", 'ņ': "n", 'ň': "n",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ø': "o", 'ō': "o", 'ŏ': "o", 'ő': "o",
	'ŕ': "r", 'ŗ': "r", 'ř': "r",
	'ś': "s", 'ŝ': "s", 'ş': "s", 'š': "s", 'ß': "ss",
	'ţ': "t", 'ť': "t", 'ŧ': "t",
	'ù': "u", 'ú': "u", 'û': "u", 'ü': "u", 'ũ': "u", 'ū': "u", 'ŭ': "u", 'ů': "u", 'ű': "u", 'ų': "u",
	'ŵ': "w", 'ý': "y", 'ÿ': "y", 'ŷ': "y", 'ź': "z", 'ż': "z", 'ž': "z",
	'æ': "ae", 'œ': "oe", 'þ': "th",
}

// Normalize makes two spellings of a name comparable: lower case, accents removed, quotes and
// apostrophes dropped ("baker's yeast" → "bakers yeast"), other punctuation turned into spaces
// ("E. coli" → "e coli"), and runs of spaces collapsed. It is idempotent: Normalize(Normalize(s))
// == Normalize(s), which a property test checks.
func Normalize(s string) string {
	var b strings.Builder
	space := true // suppress leading spaces
	for _, r := range strings.ToLower(s) {
		if f, ok := foldTable[r]; ok {
			b.WriteString(f)
			space = false
			continue
		}
		switch {
		case r == '\'' || r == '"' || r == '’' || r == '‘' || r == '“' || r == '”':
			continue
		case unicode.Is(unicode.Mn, r):
			continue // combining accent in decomposed text ("e" + "◌́"): drop it, keep the letter
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			space = false
		default:
			if !space {
				b.WriteByte(' ')
				space = true
			}
		}
	}
	return strings.TrimRight(b.String(), " ")
}

// Abbreviate turns a binomial "Escherichia coli" into the common short form "e coli"
// (already normalized). Names that are not exactly two words return "".
func Abbreviate(normalized string) string {
	parts := strings.Fields(normalized)
	if len(parts) != 2 || len(parts[0]) < 2 {
		return ""
	}
	r := []rune(parts[0])
	return string(r[0]) + " " + parts[1]
}
