package runners

import (
	"errors"
	"strings"
)

// ErrUnterminatedQuote is returned by Split for a command with an open quote.
var ErrUnterminatedQuote = errors.New("runners: unterminated quote in command")

// Split breaks a manifest command into argv the way a POSIX shell would for a
// simple command: whitespace separates words, single and double quotes group,
// a backslash escapes the next character outside single quotes. It never
// expands variables or runs anything.
func Split(cmd string) ([]string, error) {
	var (
		out   []string
		cur   strings.Builder
		inTok bool
		quote rune
		esc   bool
	)
	flush := func() {
		if inTok {
			out = append(out, cur.String())
			cur.Reset()
			inTok = false
		}
	}
	for _, r := range cmd {
		switch {
		case esc:
			cur.WriteRune(r)
			esc = false
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case quote == '"':
			switch r {
			case '"':
				quote = 0
			case '\\':
				esc = true
			default:
				cur.WriteRune(r)
			}
		case r == '\\':
			esc, inTok = true, true
		case r == '\'' || r == '"':
			quote, inTok = r, true
		case r == ' ' || r == '\t' || r == '\n':
			flush()
		default:
			cur.WriteRune(r)
			inTok = true
		}
	}
	if quote != 0 || esc {
		return nil, ErrUnterminatedQuote
	}
	flush()
	return out, nil
}
