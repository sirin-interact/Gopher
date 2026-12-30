package log

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const clockLayout = "15:04:05"

type entry struct {
	time         time.Time
	level        Level
	thread, name string
	text         []byte
	shown        []byte // the same with colours, empty when it has none
}

func appendConsole(dst []byte, e *entry) []byte {
	return append(appendConsoleText(dst, e), '\n')
}

func appendConsoleText(dst []byte, e *entry) []byte {
	dst = append(dst, '[')
	dst = e.time.AppendFormat(dst, clockLayout)
	dst = append(dst, ' ')
	dst = append(dst, e.level.String()...)
	dst = append(dst, "]: "...)
	return appendMessage(dst, e)
}

const (
	yellow = "\x1b[33m"
	red    = "\x1b[31m"
	reset  = "\x1b[0m"
)

// appendColoured colours whole lines when something is wrong. Everything else has the colours of whoever has written it.
func appendColoured(dst []byte, e *entry) []byte {
	if e.level == Info {
		if len(e.shown) > 0 {
			coloured := *e
			coloured.text = e.shown
			e = &coloured
		}
		return appendConsole(dst, e)
	}
	colour := yellow
	if e.level == Error {
		colour = red
	}
	start := len(dst)
	dst = appendConsoleText(append(dst, colour...), e)
	if bytes.IndexByte(dst[start:], '\n') >= 0 {
		lines := bytes.ReplaceAll(dst[start:], []byte{'\n'}, []byte(reset+"\n"+colour))
		dst = append(dst[:start], lines...)
	}
	return append(append(dst, reset...), '\n')
}

func appendFile(dst []byte, e *entry) []byte {
	dst = append(dst, '[')
	dst = e.time.AppendFormat(dst, clockLayout)
	dst = append(dst, "] ["...)
	dst = append(dst, e.thread...)
	dst = append(dst, '/')
	dst = append(dst, e.level.String()...)
	dst = append(dst, "]: "...)
	return append(appendMessage(dst, e), '\n')
}

func appendMessage(dst []byte, e *entry) []byte {
	if e.name != "" {
		dst = append(dst, '[')
		dst = append(dst, e.name...)
		dst = append(dst, "] "...)
	}
	return append(dst, e.text...)
}

// appendClean leaves out colour codes and everything else that would control a terminal. Players decide parts of many messages.
func appendClean(dst []byte, s string) []byte {
	plain := 0
	for plain < len(s) && (s[plain] >= ' ' && s[plain] < 0x7f || s[plain] == '\n' || s[plain] == '\t') {
		plain++
	}
	dst = append(dst, s[:plain]...)
	for i := plain; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\x1b':
			i += escapeLength(s[i:])
			continue
		case r == '§' && i+size < len(s) && strings.IndexByte("0123456789abcdefklmnorxABCDEFKLMNORX", s[i+size]) >= 0:
			size++
		case r == '\n' || r == '\t' || r >= ' ' && r < 0x7f || r > 0x9f:
			dst = utf8.AppendRune(dst, r)
		}
		i += size
	}
	return dst
}

// setApart marks the lines inside of a message that begin like messages of their own, so that no name of a thing passes for news of the server.
func setApart(text []byte) []byte {
	var marked []byte
	done := 0
	for at := 0; ; {
		next := bytes.IndexByte(text[at:], '\n') + 1
		if next == 0 {
			break
		}
		if at += next; beginsWithTime(text[at:]) {
			marked = append(append(marked, text[done:at]...), "> "...)
			done = at
		}
	}
	if done == 0 {
		return text
	}
	return append(marked, text[done:]...)
}

// blanks look like nothing although they count as letters and symbols.
const blanks = "\u115f\u1160\u2800\u3164\uffa0"

// beginsWithTime reads one line of a message without control characters. Colours and what nobody sees do not count.
func beginsWithTime(line []byte) bool {
	const form = "[00:00"
	for found := 0; len(line) > 0 && line[0] != '\n'; {
		if line[0] == '\x1b' {
			end := bytes.IndexByte(line, 'm')
			if end < 0 {
				return false
			}
			line = line[end+1:]
			continue
		}
		r, size := utf8.DecodeRune(line)
		line = line[size:]
		switch {
		case r == rune(form[found]) || form[found] == '0' && r >= '0' && r <= '9':
			if found++; found == len(form) {
				return true
			}
		case unicode.IsGraphic(r) && !unicode.IsSpace(r) && !unicode.IsMark(r) && !strings.ContainsRune(blanks, r):
			return false
		}
	}
	return false
}

// colourCodes are the terminal codes of the letters behind a section sign.
var colourCodes = map[byte]string{
	'0': "30", '1': "34", '2': "32", '3': "36", '4': "31", '5': "35", '6': "33", '7': "37",
	'8': "90", '9': "94", 'a': "92", 'b': "96", 'c': "91", 'd': "95", 'e': "93", 'f': "97",
	'l': "1", 'm': "9", 'n': "4", 'o': "3",
}

const longestCode = 24

// hasColours is quick, because few messages have any.
func hasColours(s string) bool { return strings.Contains(s, "§") || strings.Contains(s, "\x1b[") }

// appendShown is appendClean for a terminal: colours stay, and every line ends without one.
func appendShown(dst []byte, s string) []byte {
	var space [8 * longestCode]byte
	active := space[:0] // the codes that count at the moment
	set := func(code string, fresh bool) {
		if fresh {
			active = active[:0]
			dst = append(dst, reset...)
		}
		if code == "" || len(active)+len(code) > len(space) {
			return
		}
		active = append(active, code...)
		dst = append(dst, code...)
	}
	plain := 0
	flush := func(end int) {
		for part := s[plain:end]; part != ""; {
			line, rest, more := strings.Cut(part, "\n")
			dst = appendClean(dst, line)
			if more {
				if len(active) > 0 {
					dst = append(dst, reset...)
				}
				dst = append(append(dst, '\n'), active...)
			}
			part = rest
		}
	}
	for i := 0; i < len(s); {
		size, code, fresh := colourAt(s[i:])
		if size == 0 {
			i++
			continue
		}
		flush(i)
		set(code, fresh)
		i += size
		plain = i
	}
	flush(len(s))
	if len(active) > 0 {
		dst = append(dst, reset...)
	}
	return dst
}

// colourAt reads a colour at the start of s. A fresh one ends those before it. The size is 0 when there is none.
func colourAt(s string) (size int, code string, fresh bool) {
	const sign = "§"
	switch {
	case strings.HasPrefix(s, "\x1b["):
		end := 2
		for end < len(s) && end < longestCode && (s[end] >= '0' && s[end] <= ';') {
			end++
		}
		if end == len(s) || s[end] != 'm' {
			return 0, "", false
		}
		if code = s[:end+1]; code == "\x1b[m" || code == reset {
			return end + 1, "", true
		}
		return end + 1, code, false
	case !strings.HasPrefix(s, sign) || len(s) == len(sign):
		return 0, "", false
	}
	letter := s[len(sign)]
	if letter >= 'A' && letter <= 'Z' {
		letter += 'a' - 'A'
	}
	size = len(sign) + 1
	if letter == 'x' {
		if digits, ok := hexColour(s[size:]); ok {
			return size + 6*(len(sign)+1), fmt.Sprintf("\x1b[38;2;%d;%d;%dm", digits>>16, digits>>8&0xff, digits&0xff), true
		}
		return size, "", false
	}
	if letter == 'r' {
		return size, "", true
	}
	if letter == 'k' {
		return size, "", false
	}
	if code = colourCodes[letter]; code == "" {
		return 0, "", false
	}
	return size, "\x1b[" + code + "m", letter <= 'f'
}

// hexColour reads six digits with a section sign in front of each.
func hexColour(s string) (colour uint32, ok bool) {
	const sign = "§"
	for range 6 {
		rest, found := strings.CutPrefix(s, sign)
		if !found || rest == "" {
			return 0, false
		}
		digit, err := strconv.ParseUint(rest[:1], 16, 8)
		if err != nil {
			return 0, false
		}
		colour, s = colour<<4|uint32(digit), rest[1:]
	}
	return colour, true
}

// escapeLength returns the length of the terminal sequence at the start of s.
func escapeLength(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			if s[i] < ' ' || s[i] > 0x7e {
				return i
			}
			if s[i] >= '@' {
				return i + 1
			}
		}
		return len(s)
	case ']':
		for i := 2; i < len(s) && s[i] != '\n'; i++ {
			if s[i] == '\a' {
				return i + 1
			}
			if s[i] == '\x1b' {
				if strings.HasPrefix(s[i:], "\x1b\\") {
					return i + 2
				}
				break
			}
		}
	}
	return 2
}
