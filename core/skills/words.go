package skills

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const minWordRunes = 3

func isStopWord(word string) bool {
	switch word {
	case "les", "des", "une", "pour", "dans", "avec",
		"sur", "par", "que", "qui", "est", "sont",
		"son", "sa", "ses", "aux", "leur", "leurs",
		"ces", "cet", "cette", "tout", "tous", "elle",
		"ils", "nous", "vous", "pas", "plus", "mais",
		"donc", "the", "and", "for", "with", "from",
		"this", "that", "are", "was", "not", "you",
		"your", "but", "can", "have", "has", "into",
		"its", "who", "what", "when", "where", "which",
		"all", "any", "how", "also", "than", "then",
		"them", "they", "our":
		return true
	}
	return false
}

func wordSet(text string) map[string]bool {
	words := make(map[string]bool)
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, field := range fields {
		folded := foldAccents(field)
		if utf8.RuneCountInString(folded) < minWordRunes || isStopWord(folded) {
			continue
		}
		words[stemWord(folded)] = true
	}
	return words
}

func foldAccents(word string) string {
	return strings.Map(func(char rune) rune {
		if unicode.Is(unicode.Mn, char) {
			return -1
		}
		return char
	}, norm.NFD.String(word))
}

func stemWord(word string) string {
	if utf8.RuneCountInString(word) <= minWordRunes {
		return word
	}
	if strings.HasSuffix(word, "s") || strings.HasSuffix(word, "x") {
		return word[:len(word)-1]
	}
	return word
}
