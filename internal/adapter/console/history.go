package console

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// largestHistory is the size at which the file begins again with the lines that still count.
const largestHistory = 1 << 20

// history is a file with the lines that were typed, in the form that Paper gives it: the time in milliseconds, a colon and the line.
type history struct{ path string }

// load returns the last lines. A file that cannot be read counts as empty.
func (h history) load() []string {
	if h.path == "" {
		return nil
	}
	f, err := os.Open(h.path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var lines []string
	size := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 8*maxLine)
	for scanner.Scan() {
		size += len(scanner.Bytes()) + 1
		line := scanner.Text()
		if at, rest, found := strings.Cut(line, ":"); found {
			if _, err := strconv.ParseInt(at, 10, 64); err == nil {
				line = rest
			}
		}
		line = strings.Map(printable, strings.ToValidUTF8(unescaped.Replace(line), ""))
		if len(line) > 0 && len(line) <= maxLine && (len(lines) == 0 || lines[len(lines)-1] != line) {
			lines = append(lines, line)
		}
		if len(lines) >= 2*maxHistory {
			lines = append(lines[:0], lines[maxHistory:]...)
		}
	}
	lines = lines[max(0, len(lines)-maxHistory):]
	if size > largestHistory {
		h.begin(lines)
	}
	return lines
}

var (
	escaped   = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`)
	unescaped = strings.NewReplacer(`\\`, `\`, `\n`, " ", `\r`, " ")
)

// begin replaces the file. Losing old lines is no reason to disturb the operator.
func (h history) begin(lines []string) {
	var b []byte
	for _, line := range lines {
		b = appendRemembered(b, line)
	}
	_ = os.WriteFile(h.path, b, 0o600)
}

func (h history) add(line string) {
	if h.path == "" {
		return
	}
	f, err := os.OpenFile(h.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600) // it may have passwords
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(appendRemembered(nil, line))
}

func appendRemembered(b []byte, line string) []byte {
	b = append(strconv.AppendInt(b, time.Now().UnixMilli(), 10), ':')
	return append(append(b, escaped.Replace(line)...), '\n')
}
