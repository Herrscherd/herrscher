package state

import (
	"strings"
	"unicode"
)

const abbrevVowels = "aeiouy"

// DerivedAbbrev builds the abbreviation shown for a project without one: the initials of its first two words, or for a single word its first letter and the first consonant that follows a vowel.
func DerivedAbbrev(name string) Abbrev {
	words := strings.FieldsFunc(name, isNotASCIILetter)
	switch {
	case len(words) == 0:
		return Abbrev{}
	case len(words) > 1:
		return Abbrev{text: strings.ToUpper(words[0][:1] + words[1][:1])}
	default:
		return Abbrev{text: strings.ToUpper(singleWordAbbrev(strings.ToLower(words[0])))}
	}
}

// ShownAbbrev returns the abbreviation the project was given, or the derived one when none was set.
func (p Project) ShownAbbrev() Abbrev {
	if p.Abbrev.String() != "" {
		return p.Abbrev
	}
	return DerivedAbbrev(p.Name)
}

func singleWordAbbrev(word string) string {
	for index := 1; index < len(word); index++ {
		if isAbbrevVowel(word[index-1]) && !isAbbrevVowel(word[index]) {
			return word[:1] + word[index:index+1]
		}
	}
	if len(word) > 1 {
		return word[:2]
	}
	return word
}

func isAbbrevVowel(letter byte) bool {
	return strings.IndexByte(abbrevVowels, letter) >= 0
}

func isNotASCIILetter(r rune) bool {
	return r > unicode.MaxASCII || !unicode.IsLetter(r)
}
