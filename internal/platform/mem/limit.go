// Package mem finds out how much memory the server may use and divides it.
package mem

import (
	"errors"
	"fmt"
)

const (
	mib = 1 << 20
	gib = 1 << 30

	physical  = "physical memory"
	available = "available memory"
)

// Limit is the memory that all processes of this server may use together.
type Limit struct {
	Bytes  int64
	Source string
}

var errUnknown = errors.New("mem: the system does not say how much memory it has")

// Detect returns the smallest limit that applies: container, job, or else the memory that is free right now.
func Detect() (Limit, error) {
	limit, err := detect()
	if err == nil && limit.Bytes <= 0 {
		err = errUnknown
	}
	return limit, err
}

func (l Limit) String() string { return fmt.Sprintf("%s (%s)", format(l.Bytes), l.Source) }

func (l *Limit) lower(bytes int64, source string) {
	if bytes > 0 && (l.Bytes == 0 || bytes < l.Bytes) {
		l.Bytes, l.Source = bytes, source
	}
}

func format(bytes int64) string {
	if bytes >= gib {
		return fmt.Sprintf("%.1fG", float64(bytes)/gib)
	}
	return fmt.Sprintf("%dM", bytes/mib)
}
