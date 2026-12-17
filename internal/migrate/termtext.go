package migrate

import (
	"strconv"
	"unicode"
)

// terminalText is s as it may be printed: quoted (its control characters
// escaped) when it holds any, so a repository's value never drives the
// user's terminal with a control sequence.
func terminalText(s string) string {
	for _, r := range s {
		if !unicode.IsPrint(r) && r != ' ' {
			return strconv.Quote(s)
		}
	}
	return s
}
