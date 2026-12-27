package console

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// screen is a small terminal with its own idea of character widths.
type screen struct {
	t             testing.TB
	columns       int
	rows          [][]string // the second cell of a wide character is empty
	row, column   int
	saved         int
	savedRow      int
	unread        []byte
	mustNotScroll bool
}

func newScreen(t testing.TB, columns int) *screen {
	return &screen{t: t, columns: columns, rows: [][]string{nil}}
}

func cells(r rune) int {
	switch {
	case r >= 0x1160 && r <= 0x11ff, r >= 0x300 && r <= 0x36f, r == 0x200d, r == 0xfe0f:
		return 0
	case r >= 0x1100 && r < 0x1160, r >= 0x3000 && r <= 0x9fff, r >= 0xac00 && r <= 0xd7a3, r >= 0x1f300 && r <= 0x1f64f:
		return 2
	}
	return 1
}

func (s *screen) Write(p []byte) (int, error) {
	s.unread = append(s.unread, p...)
	for len(s.unread) > 0 {
		r, size := utf8.DecodeRune(s.unread)
		switch {
		case r == '\r':
			s.column = 0
		case r == '\n':
			s.row++
			if s.row == len(s.rows) {
				s.rows = append(s.rows, nil)
			}
		case r == '\x1b':
			size = s.escape(string(s.unread))
		case r < ' ':
			s.t.Fatalf("unexpected control character %#x", r)
		default:
			s.put(r)
		}
		s.unread = s.unread[size:]
	}
	return len(p), nil
}

func (s *screen) escape(seq string) int {
	switch seq[1] {
	case '7':
		s.saved, s.savedRow = s.column, s.row
		return 2
	case '8':
		if s.savedRow != s.row {
			s.t.Fatal("the cursor returns to another row")
		}
		s.column = s.saved
		return 2
	}
	end := strings.IndexAny(seq, "KmJH")
	switch seq[end] {
	case 'K':
		s.rows[s.row] = s.rows[s.row][:min(s.column, len(s.rows[s.row]))]
	case 'J':
		s.rows, s.row, s.column = [][]string{nil}, 0, 0
	}
	return end + 1
}

func (s *screen) put(r rune) {
	n := cells(r)
	if s.column+n > s.columns {
		s.t.Fatalf("%q does not fit into the row", r)
	}
	row := s.rows[s.row]
	for len(row) < s.column+n {
		row = append(row, " ")
	}
	if n == 0 {
		at := max(s.column-1, 0)
		for at > 0 && row[at] == "" {
			at--
		}
		row[at] += string(r)
	} else {
		row[s.column] = string(r)
		if n == 2 {
			row[s.column+1] = ""
		}
	}
	s.rows[s.row] = row
	s.column += n
}

func (s *screen) text(row int) string { return strings.Join(s.rows[row], "") }

func (s *screen) all() string {
	var b strings.Builder
	for i := range s.rows {
		b.WriteString(strconv.Quote(s.text(i)) + " ")
	}
	return b.String()
}
