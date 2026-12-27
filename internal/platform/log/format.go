package log

import (
	"bytes"
	"strings"
	"time"
	"unicode/utf8"
)

const clockLayout = "15:04:05"

type entry struct {
	time         time.Time
	level        Level
	thread, name string
	text         []byte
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

// appendColoured colours whole lines only, because panels search for texts inside them.
func appendColoured(dst []byte, e *entry) []byte {
	if e.level == Info {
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
