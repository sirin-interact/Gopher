package pluginhost

import (
	"bytes"
	"strings"
	"sync"
	"unicode/utf8"
)

// Severity of a line in the log of the host.
type Severity uint8

const (
	Debug Severity = iota
	Info
	Warning
	Failure
)

// Entry is one message of the host. Those of the Java machine itself have no thread and no tag.
type Entry struct {
	Severity          Severity
	Thread, Tag, Text string
}

// Journal takes the output of a host started with JournalFlag apart and passes every message on.
type Journal struct {
	write func(Entry)

	mu      sync.Mutex
	pending []byte
}

// JournalFlag makes the host mark where its messages begin and end.
const JournalFlag = "-Dgopher.log.framed=true"

func NewJournal(write func(Entry)) *Journal { return &Journal{write: write} }

// Marks around a message and between its parts: level, thread, tag and text.
const (
	entryStart     = 0x02
	entryEnd       = 0x03
	entrySeparator = 0x1F
	entryParts     = 4

	longestEntry = 1 << 20
)

func (j *Journal) Write(p []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.pending = append(j.pending, p...)
	rest := j.pending
	for len(rest) > 0 {
		n := j.next(rest)
		if n == 0 {
			break
		}
		rest = rest[n:]
	}
	j.pending = append(j.pending[:0], rest...)
	if cap(j.pending) > longestEntry && len(j.pending) == 0 {
		j.pending = nil
	}
	return len(p), nil
}

// next passes on what stands at the start of b and returns its length, or 0 when the end is still missing.
func (j *Journal) next(b []byte) int {
	mark, start := byte(entryEnd), 1
	if b[0] != entryStart {
		mark, start = '\n', 0
	}
	end := bytes.IndexByte(b, mark)
	// Neither a plain line nor an entry has an end of its own when the host was killed or prints an entry in between.
	if next := bytes.IndexByte(b[1:], entryStart) + 1; next > 0 && (end < 0 || next < end) {
		if start == 0 {
			j.plain(b[:next])
		} else {
			j.entry(b[1:next])
		}
		return next
	}
	switch {
	case end >= 0:
	case len(b) < longestEntry:
		return 0
	default:
		j.plain(b)
		return len(b)
	}
	if start == 0 {
		j.plain(b[:end])
		return end + 1
	}
	j.entry(b[1:end])
	if end+1 < len(b) && b[end+1] == '\n' {
		end++
	}
	return end + 1
}

func (j *Journal) entry(b []byte) {
	parts := strings.SplitN(string(b), string(rune(entrySeparator)), entryParts)
	if len(parts) < entryParts {
		j.plain(b)
	} else {
		j.write(Entry{severityOf(parts[0]), parts[1], parts[2], parts[3]})
	}
}

func severityOf(letter string) Severity {
	switch letter {
	case "D":
		return Debug
	case "W":
		return Warning
	case "E":
		return Failure
	}
	return Info
}

// plain is what the Java machine prints before the host is ready, or when it ends in an unusual way.
func (j *Journal) plain(line []byte) {
	if line = bytes.TrimSpace(line); len(line) == 0 {
		return
	}
	e := Entry{Severity: Info, Text: string(line)}
	if !utf8.Valid(line) {
		e.Text = strings.ToValidUTF8(e.Text, "\ufffd")
	}
	if strings.Contains(e.Text, "warning:") || strings.HasPrefix(e.Text, "WARNING:") {
		e.Severity = Warning
	}
	j.write(e)
}
