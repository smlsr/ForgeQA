package integrity

import "strings"

// maskSource returns src with every comment blanked and, when blankStrings is
// set, the contents of every string literal blanked too. Length, line breaks
// and quote characters are kept, so offsets and line numbers match the source.
// The scanners read structure from the masked text and names from the source.
func maskSource(l lang, src string, blankStrings bool) string {
	b := []byte(src)
	n := len(b)
	blank := func(from, to int) {
		for k := from; k < to && k < n; k++ {
			if b[k] != '\n' && b[k] != '\r' {
				b[k] = ' '
			}
		}
	}
	var lastSig byte
	var lastWord string
	i := 0
	for i < n {
		c := b[i]
		switch {
		case l == langPython && c == '#', l != langPython && c == '/' && i+1 < n && b[i+1] == '/':
			j := i
			for j < n && b[j] != '\n' {
				j++
			}
			blank(i, j)
			i = j
		case l != langPython && c == '/' && i+1 < n && b[i+1] == '*':
			j := strings.Index(string(b[i+2:]), "*/")
			if j < 0 {
				blank(i, n)
				i = n
			} else {
				blank(i, i+2+j+2)
				i += 2 + j + 2
			}
		case (c == '"' || c == '\'') && (l == langPython || l == langJava) && i+2 < n && b[i+1] == c && b[i+2] == c &&
			(l == langPython || c == '"'):
			end := closeTriple(b, i+3, c)
			if blankStrings {
				blank(i+3, end)
			}
			i = min(end+3, n)
			lastSig = ')'
		case c == '"' || c == '\'':
			end := closeQuote(b, i+1, c)
			if blankStrings {
				blank(i+1, end)
			}
			i = min(end+1, n)
			lastSig = ')'
		case c == '`' && (l == langGo || l == langJS):
			end := closeBacktick(b, i+1, l == langJS)
			if blankStrings {
				blank(i+1, end)
			}
			i = min(end+1, n)
			lastSig = ')'
		case c == '/' && l == langJS && regexAllowed(lastSig, lastWord):
			end := closeRegex(b, i+1)
			if end < 0 {
				lastSig = '/'
				i++
				break
			}
			if blankStrings {
				blank(i+1, end)
			}
			i = end + 1
			lastSig = ')'
		case isIdentByte(c):
			j := i
			for j < n && isIdentByte(b[j]) {
				j++
			}
			lastWord = string(b[i:j])
			lastSig = 'a'
			i = j
		default:
			if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
				lastSig = c
			}
			i++
		}
	}
	return string(b)
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func regexAllowed(lastSig byte, lastWord string) bool {
	switch lastSig {
	case 0, '(', ',', '=', ':', '[', '!', '&', '|', '?', '{', '}', ';', '+', '-', '*', '%', '<', '>', '~', '^':
		return true
	case 'a':
		switch lastWord {
		case "return", "typeof", "case", "in", "of", "void", "delete", "throw", "await", "yield":
			return true
		}
	}
	return false
}

// closeQuote returns the index of the closing quote of a single-line string, or
// the end of the line when it is not closed.
func closeQuote(b []byte, from int, q byte) int {
	for k := from; k < len(b); k++ {
		switch b[k] {
		case '\\':
			k++
		case q:
			return k
		case '\n':
			return k
		}
	}
	return len(b)
}

func closeTriple(b []byte, from int, q byte) int {
	for k := from; k < len(b); k++ {
		if b[k] == '\\' {
			k++
			continue
		}
		if b[k] == q && k+2 < len(b) && b[k+1] == q && b[k+2] == q {
			return k
		}
	}
	return len(b)
}

func closeBacktick(b []byte, from int, escapes bool) int {
	for k := from; k < len(b); k++ {
		if escapes && b[k] == '\\' {
			k++
			continue
		}
		if b[k] == '`' {
			return k
		}
	}
	return len(b)
}

// closeRegex returns the index of the closing slash of a regular expression
// literal on one line, or -1 when the slash is a division.
func closeRegex(b []byte, from int) int {
	inClass := false
	for k := from; k < len(b); k++ {
		switch b[k] {
		case '\n':
			return -1
		case '\\':
			k++
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				return k
			}
		}
	}
	return -1
}

// matchClose returns the index of the bracket that closes the one at open, or -1.
func matchClose(masked string, open int) int {
	var opener, closer byte
	switch masked[open] {
	case '(':
		opener, closer = '(', ')'
	case '{':
		opener, closer = '{', '}'
	case '[':
		opener, closer = '[', ']'
	default:
		return -1
	}
	depth := 0
	for k := open; k < len(masked); k++ {
		switch masked[k] {
		case opener:
			depth++
		case closer:
			depth--
			if depth == 0 {
				return k
			}
		}
	}
	return -1
}
