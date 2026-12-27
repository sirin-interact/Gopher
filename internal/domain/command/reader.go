package command

import (
	"strings"
	"unicode/utf8"
)

// Reader walks over one command line.
type Reader struct {
	line string
	pos  int
}

func (r *Reader) rest() string { return r.line[r.pos:] }

func (r *Reader) more() bool { return r.pos < len(r.line) }

func (r *Reader) peek() byte {
	if r.pos < len(r.line) {
		return r.line[r.pos]
	}
	return 0
}

// next skips c when it comes next.
func (r *Reader) next(c byte) bool {
	if !r.more() || r.line[r.pos] != c {
		return false
	}
	r.pos++
	return true
}

func (r *Reader) spaces() { r.while(blank) }

func (r *Reader) while(allowed func(byte) bool) string {
	start := r.pos
	for r.more() && allowed(r.line[r.pos]) {
		r.pos++
	}
	return r.line[start:r.pos]
}

func blank(c byte) bool { return c == ' ' || c >= '\t' && c <= '\r' }

func digit(c byte) bool { return c >= '0' && c <= '9' }

func inNumber(c byte) bool { return digit(c) || c == '.' || c == '-' }

func inWord(c byte) bool {
	return digit(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '-' || c == '.' || c == '+'
}

func inKey(c byte) bool {
	return digit(c) || c >= 'a' && c <= 'z' || c == '_' || c == '-' || c == '.' || c == '/' || c == ':'
}

func notSpace(c byte) bool { return c != ' ' }

func (r *Reader) word() string { return r.while(inWord) }

// text reads a word or a quoted string.
func (r *Reader) text() (string, *Error) {
	quote := r.peek()
	if quote != '"' && quote != '\'' {
		return r.word(), nil
	}
	r.pos++
	if end := strings.IndexAny(r.rest(), string([]byte{quote, '\\'})); end >= 0 && r.line[r.pos+end] == quote {
		s := r.line[r.pos : r.pos+end]
		r.pos += end + 1
		return s, nil
	}
	var b strings.Builder
	for r.more() {
		c := r.line[r.pos]
		r.pos++
		switch c {
		case quote:
			return b.String(), nil
		case '\\':
			if e := r.peek(); e != quote && e != '\\' {
				if !r.more() {
					return "", r.fail("parsing.quote.expected.end")
				}
				_, n := utf8.DecodeRuneInString(r.rest())
				return "", r.fail("parsing.quote.escape", r.line[r.pos:r.pos+n])
			}
			c = r.line[r.pos]
			r.pos++
		}
		b.WriteByte(c)
	}
	return "", r.fail("parsing.quote.expected.end")
}

func (r *Reader) expect(c byte) *Error {
	if !r.next(c) {
		return r.fail("parsing.expected", string(c))
	}
	return nil
}
