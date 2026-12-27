package console

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	prompt     = "> "
	maxLine    = 8192
	maxHistory = 500

	eraseLine     = "\r\x1b[K"
	saveCursor    = "\x1b7"
	restoreCursor = "\x1b8"
)

// editor is the line that the operator types. It scrolls sideways and so never takes more than one row.
type editor struct {
	line   []rune
	cursor int
	first  int // first visible character

	history []string
	recall  int // position in history, its length while nothing is recalled
	draft   []rune
}

func (e *editor) press(k key) {
	switch k {
	case keyLeft:
		e.cursor = e.before(e.cursor)
	case keyRight:
		e.cursor = e.behind(e.cursor)
	case keyWordLeft:
		e.cursor = e.wordStart()
	case keyWordRight:
		e.cursor = e.wordEnd()
	case keyHome:
		e.cursor = 0
	case keyEnd:
		e.cursor = len(e.line)
	case keyBackspace:
		e.cut(e.before(e.cursor), e.cursor)
	case keyDelete:
		e.cut(e.cursor, e.behind(e.cursor))
	case keyCutWord:
		e.cut(e.wordStart(), e.cursor)
	case keyCutBefore:
		e.cut(0, e.cursor)
	case keyCutAfter:
		e.cut(e.cursor, len(e.line))
	case keyUp:
		e.remember(e.recall - 1)
	case keyDown:
		e.remember(e.recall + 1)
	default:
		if k >= ' ' && len(e.line) < maxLine {
			e.line = slices.Insert(e.line, e.cursor, rune(k))
			e.cursor++
		}
	}
}

// joined reports whether the character at i is drawn together with the one before it.
func (e *editor) joined(i int) bool {
	return i > 0 && i < len(e.line) && (width(e.line[i]) == 0 || e.line[i-1] == joiner)
}

func (e *editor) before(i int) int {
	for i--; e.joined(i); i-- {
	}
	return max(i, 0)
}

func (e *editor) behind(i int) int {
	for i++; e.joined(i); i++ {
	}
	return min(i, len(e.line))
}

func (e *editor) wordStart() int {
	i := e.cursor
	for i > 0 && unicode.IsSpace(e.line[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(e.line[i-1]) {
		i--
	}
	return i
}

func (e *editor) wordEnd() int {
	i := e.cursor
	for i < len(e.line) && unicode.IsSpace(e.line[i]) {
		i++
	}
	for i < len(e.line) && !unicode.IsSpace(e.line[i]) {
		i++
	}
	return i
}

func (e *editor) cut(from, to int) {
	e.line = slices.Delete(e.line, from, to)
	e.cursor = from
}

func (e *editor) remember(i int) {
	if i < 0 || i > len(e.history) {
		return
	}
	if e.recall == len(e.history) {
		e.draft = slices.Clone(e.line)
	}
	e.recall = i
	if i == len(e.history) {
		e.line = e.draft
	} else {
		e.line = []rune(e.history[i])
	}
	e.cursor = len(e.line)
}

// take returns the finished line and starts a new one.
func (e *editor) take() string {
	line := string(e.line)
	if strings.TrimSpace(line) != "" && (len(e.history) == 0 || e.history[len(e.history)-1] != line) {
		e.history = append(e.history, line)
		if len(e.history) > maxHistory {
			e.history = slices.Delete(e.history, 0, 1)
		}
	}
	e.line, e.draft, e.cursor, e.first, e.recall = nil, nil, 0, 0, len(e.history)
	return line
}

// typed is the part that completion works on.
func (e *editor) typed() string { return string(e.line[:e.cursor]) }

// complete puts in what all candidates have in common for the last word. It returns them when that adds nothing.
func (e *editor) complete(candidates []string) []string {
	if len(candidates) == 0 {
		return nil
	}
	typed := e.typed()
	word := typed[strings.LastIndexByte(typed, ' ')+1:]
	insert := candidates[0]
	for _, c := range candidates[1:] {
		insert = commonPrefix(insert, c)
	}
	switch {
	case len(candidates) == 1:
		insert += " "
	case len(insert) <= len(word) || !strings.EqualFold(insert[:len(word)], word):
		return candidates
	}
	start := e.cursor - utf8.RuneCountInString(word)
	if len(e.line)-(e.cursor-start)+len(insert) > maxLine {
		return nil
	}
	replacement := []rune(insert)
	e.line = slices.Replace(e.line, start, e.cursor, replacement...)
	e.cursor = start + len(replacement)
	return nil
}

func commonPrefix(a, b string) string {
	n := 0
	for n < min(len(a), len(b)) && a[n] == b[n] {
		n++
	}
	for n < len(a) && !utf8.RuneStart(a[n]) {
		n--
	}
	return a[:n]
}

// draw replaces the row of the cursor. The terminal keeps the position, because terminals disagree about the width of some characters.
func (e *editor) draw(dst []byte, columns int) []byte {
	room := max(columns-len(prompt)-1, 2)
	e.first = min(e.first, e.cursor)
	used := 0
	for i := e.cursor - 1; i >= e.first; i-- {
		if used += width(e.line[i]); used > room {
			e.first = i + 1
			break
		}
	}
	for e.first < e.cursor && e.joined(e.first) {
		e.first++
	}
	dst = append(dst, eraseLine+prompt...)
	used = 0
	for i := e.first; i < len(e.line); i++ {
		if i == e.cursor {
			dst = append(dst, saveCursor...)
		}
		if used += width(e.line[i]); used > room {
			break
		}
		dst = utf8.AppendRune(dst, e.line[i])
	}
	if e.cursor < len(e.line) {
		dst = append(dst, restoreCursor...)
	}
	return dst
}
