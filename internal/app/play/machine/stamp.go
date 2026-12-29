package machine

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// UsualStamp is the time that stands before what a command says.
const UsualStamp = "HH:mm:ss"

// Stamp reads a pattern as Java writes them, such as "dd.MM. HH:mm". It fails when the pattern has a letter with an unknown meaning.
func Stamp(pattern string) (func(time.Time) string, error) {
	var parts []func(time.Time) string
	plain := func(s string) { parts = append(parts, func(time.Time) string { return s }) }
	for rest := pattern; rest != ""; {
		c := rest[0]
		switch {
		case c == '\'':
			if strings.HasPrefix(rest, "''") {
				plain("'")
				rest = rest[2:]
				continue
			}
			said := ""
			for rest = "'" + rest[1:]; strings.HasPrefix(rest, "'"); { // two of them stand for one
				word, after, closed := strings.Cut(rest[1:], "'")
				if !closed {
					return nil, fmt.Errorf("%q has no end of its quote", pattern)
				}
				if said += word; strings.HasPrefix(after, "'") {
					said += "'"
				}
				rest = after
			}
			plain(said)
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			n := len(rest) - len(strings.TrimLeft(rest, string(c)))
			part := stampPart(c, n)
			if part == nil {
				return nil, fmt.Errorf("%q has the unknown letter %c", pattern, c)
			}
			parts, rest = append(parts, part), rest[n:]
		case strings.IndexByte("[]{}#", c) >= 0:
			return nil, fmt.Errorf("%q has a %c that is not in quotes", pattern, c)
		default:
			plain(rest[:1])
			rest = rest[1:]
		}
	}
	return func(t time.Time) string {
		var b strings.Builder
		for _, part := range parts {
			b.WriteString(part(t))
		}
		return b.String()
	}, nil
}

func stampPart(letter byte, n int) func(time.Time) string {
	number := func(of func(time.Time) int) func(time.Time) string {
		return func(t time.Time) string { return fmt.Sprintf("%0*d", n, of(t)) }
	}
	layout := func(short, long string) func(time.Time) string {
		if n >= 4 {
			short = long
		}
		return func(t time.Time) string { return t.Format(short) }
	}
	switch letter {
	case 'y', 'u':
		if n == 2 {
			return number(func(t time.Time) int { return t.Year() % 100 })
		}
		return number(time.Time.Year)
	case 'M', 'L':
		if n >= 3 {
			return layout("Jan", "January")
		}
		return number(func(t time.Time) int { return int(t.Month()) })
	case 'E':
		return layout("Mon", "Monday")
	case 'D':
		return number(time.Time.YearDay)
	case 'd':
		return number(time.Time.Day)
	case 'H':
		return number(time.Time.Hour)
	case 'k':
		return number(func(t time.Time) int { return (t.Hour()+23)%24 + 1 })
	case 'K':
		return number(func(t time.Time) int { return t.Hour() % 12 })
	case 'h':
		return number(func(t time.Time) int { return (t.Hour()+11)%12 + 1 })
	case 'm':
		return number(time.Time.Minute)
	case 's':
		return number(time.Time.Second)
	case 'S':
		return func(t time.Time) string { return (fmt.Sprintf("%09d", t.Nanosecond()) + strings.Repeat("0", n))[:n] }
	case 'n':
		return number(time.Time.Nanosecond)
	case 'a':
		return layout("PM", "PM")
	case 'z':
		return layout("MST", "MST")
	case 'Z', 'x':
		return layout("-0700", "-0700")
	case 'X':
		return layout("Z0700", "Z0700")
	case 'e':
		return func(t time.Time) string { return strconv.Itoa(int(t.Weekday()) + 1) }
	}
	return nil
}
