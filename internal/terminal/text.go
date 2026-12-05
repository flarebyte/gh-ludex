// Package terminal formats untrusted report text for terminal display.
package terminal

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

func Text(text string) string {
	quoted := strconv.QuoteToASCII(text)
	return quoted[1 : len(quoted)-1]
}

func ShortLabel(text string, width int) string {
	escaped := Text(text)
	if len(escaped) <= width {
		return escaped
	}
	var label strings.Builder
	for len(text) != 0 {
		unit, rest := escapedUnit(text)
		if label.Len()+len(unit)+3 > width {
			break
		}
		label.WriteString(unit)
		text = rest
	}
	return label.String() + "..."
}

func WriteWrapped(writer io.Writer, prefix, text string) {
	const lineWidth = 78
	fmt.Fprint(writer, prefix)
	column := len(prefix)
	for len(text) != 0 {
		unit, rest := escapedUnit(text)
		if column+len(unit) > lineWidth {
			fmt.Fprint(writer, "\n", strings.Repeat(" ", len(prefix)))
			column = len(prefix)
		}
		fmt.Fprint(writer, unit)
		column += len(unit)
		text = rest
	}
	fmt.Fprintln(writer)
}

func escapedUnit(text string) (string, string) {
	_, size := utf8.DecodeRuneInString(text)
	return Text(text[:size]), text[size:]
}
