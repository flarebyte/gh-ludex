package commands

import (
	"strings"
	"unicode"
)

// estimateCapturedTokens counts word runs and non-space punctuation or symbols.
// A persistence marker separates saved fragments and contributes no tokens.
func estimateCapturedTokens(text string) int {
	var total int
	for {
		fragment, rest, omitted := strings.Cut(text, persistedOutputMarker)
		inWord := false
		for _, r := range fragment {
			word := unicode.IsLetter(r) || unicode.IsNumber(r) || (inWord && unicode.IsMark(r))
			if !unicode.IsSpace(r) && (!word || !inWord) {
				total++
			}
			inWord = word
		}
		if !omitted {
			return total
		}
		text = rest
	}
}
