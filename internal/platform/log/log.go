// Package log writes the console and logs/latest.log in the format that Paper has and that panels parse.
package log

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Level uint8

const (
	Info Level = iota
	Warn
	Error
)

var levelNames = [...]string{"INFO", "WARN", "ERROR"}

func (l Level) String() string { return levelNames[min(l, Error)] }

const closeTimeout = 2 * time.Second

// Logger writes lines on behalf of one thread and, if named, one plugin. The zero Logger discards everything.
type Logger struct {
	out          *Output
	thread, name string
}

// Thread returns a Logger whose lines name another thread. Only the log file shows it.
func (l Logger) Thread(name string) Logger {
	l.thread = string(appendClean(nil, name))
	return l
}

// Named returns a Logger that puts the name of a plugin before every message.
func (l Logger) Named(plugin string) Logger {
	l.name = string(appendClean(nil, plugin))
	return l
}

func (l Logger) Infof(format string, args ...any)  { l.printf(Info, format, args) }
func (l Logger) Warnf(format string, args ...any)  { l.printf(Warn, format, args) }
func (l Logger) Errorf(format string, args ...any) { l.printf(Error, format, args) }

func (l Logger) printf(level Level, format string, args []any) {
	if l.out != nil {
		l.Log(level, fmt.Sprintf(format, args...))
	}
}

// Log writes message, which may have several lines, without interpreting it. It never waits for the console or the disk.
func (l Logger) Log(level Level, message string) {
	if l.out == nil {
		return
	}
	e := entries.Get().(*entry)
	e.time, e.level, e.thread, e.name = l.out.now(), min(level, Error), l.thread, l.name
	e.text = appendClean(e.text[:0], message)
	l.out.console.add(e)
	if l.out.file != nil {
		l.out.file.add(e)
	}
	entries.Put(e)
}

var entries = sync.Pool{New: func() any { return new(entry) }}

// Output is the console and the log file.
type Output struct {
	console *sink
	file    *sink
	archive *archive
	now     func() time.Time
}

// Open starts logging to console and to latest.log in dir, or only to the console when dir is empty.
// A latest.log from an earlier run is compressed in the background.
func Open(dir string, console io.Writer, colour bool) (*Output, error) {
	return open(dir, console, colour, time.Now)
}

func open(dir string, console io.Writer, colour bool, now func() time.Time) (*Output, error) {
	o := &Output{now: now}
	format := appendConsole
	if colour {
		format = appendColoured
	}
	write := func(lines []byte) { _, _ = console.Write(lines) } // nobody is left to tell about a broken console
	if dir == "" {
		o.console = newSink(format, write)
		return o, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("log: %w", err)
	}
	o.archive = &archive{dir: dir}
	latest := &latestFile{archive: o.archive, path: filepath.Join(dir, "latest.log"), now: now}
	kept := latest.rotateLeftover()
	if err := latest.open(); err != nil {
		return nil, fmt.Errorf("log: %w", err)
	}
	o.console = newSink(format, write)
	latest.warn = o.Logger().consoleOnly
	if kept != nil {
		latest.warn("Cannot archive the old logs/latest.log, so it is continued: %v", kept)
	}
	o.file = newSink(appendFile, latest.write)
	o.file.stopped = latest.close
	o.archive.compressLeftovers()
	return o, nil
}

func (l Logger) consoleOnly(format string, args ...any) {
	e := &entry{time: l.out.now(), level: Warn, thread: l.thread}
	e.text = appendClean(nil, fmt.Sprintf(format, args...))
	l.out.console.add(e)
}

// Logger returns the Logger of the server itself.
func (o *Output) Logger() Logger { return Logger{out: o, thread: "Server thread"} }

// Flush waits until everything logged so far is written and reports whether that worked in time.
func (o *Output) Flush(timeout time.Duration) bool {
	deadline := time.After(timeout)
	for _, s := range []*sink{o.console, o.file} {
		if s == nil {
			continue
		}
		select {
		case <-s.flush():
		case <-deadline:
			return false
		}
	}
	return true
}

// Close writes what is left, but gives up after two seconds when the console or the disk hangs. Later lines are discarded.
func (o *Output) Close() {
	deadline := time.After(closeTimeout)
	waits := []<-chan struct{}{o.console.close()}
	if o.file != nil {
		waits = append(waits, o.file.close(), o.archive.idle())
	}
	for _, done := range waits {
		select {
		case <-done:
		case <-deadline:
			return
		}
	}
}
