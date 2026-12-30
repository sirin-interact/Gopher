package log

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	dayLayout  = "2006-01-02"
	keptPerDay = 1000
)

// latestFile is latest.log. Only the goroutine of its sink uses it.
type latestFile struct {
	archive *archive
	path    string
	now     func() time.Time
	warn    func(format string, args ...any)
	file    *os.File
	day     string
	broken  bool
	guest   bool // another server writes to the same file
}

var errShared = errors.New("another server in this folder writes to it")

// rotateLeftover archives the file of an earlier run under the day it was last written.
func (l *latestFile) rotateLeftover() error {
	info, err := os.Stat(l.path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.Size() == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	if f, err := os.OpenFile(l.path, os.O_RDWR, 0); err == nil {
		mine := hold(f)
		f.Close()
		if !mine {
			return errShared
		}
	}
	return l.archive.take(l.path, info.ModTime().Format(dayLayout))
}

func (l *latestFile) open() (err error) {
	l.day = l.now().Format(dayLayout)
	if l.file, err = os.OpenFile(l.path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o644); err != nil {
		return err
	}
	l.guest = !hold(l.file)
	if err = endLine(l.file); err != nil {
		l.close()
	}
	return err
}

// endLine completes a line that a full disk or a crash cut off. It leaves alone what cannot be read back, such as a pipe.
func endLine(f *os.File) error {
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil || size == 0 {
		return nil
	}
	var last [1]byte
	if _, err := f.ReadAt(last[:], size-1); err != nil || last[0] == '\n' {
		return nil
	}
	_, err = f.Write([]byte{'\n'})
	return err
}

func (l *latestFile) write(lines []byte) {
	if day := l.now().Format(dayLayout); l.day != "" && day != l.day {
		l.rotate()
	}
	var err error
	if l.file == nil {
		err = l.open()
	}
	if err == nil {
		if _, err = l.file.Write(lines); err != nil {
			l.close() // the next attempt opens it again
		}
	}
	if err != nil && !l.broken {
		l.warn("Cannot write the log file: %v", err)
	}
	l.broken = err != nil
}

func (l *latestFile) rotate() {
	day := l.day
	l.close()
	if l.guest { // the other server does it
		return
	}
	if err := l.archive.take(l.path, day); err != nil && !errors.Is(err, fs.ErrNotExist) {
		l.warn("Cannot archive the log of %s: %v", day, err)
	}
	l.archive.compressLeftovers()
}

func (l *latestFile) close() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

// archive holds the finished files, <day>-<number>.log.gz. They wait as .log until they are compressed.
type archive struct {
	dir     string
	mu      sync.Mutex
	running bool
	again   bool
	ended   chan struct{}
}

type archived struct {
	name   string
	number int
	packed bool
}

func (a *archive) list(day string) ([]archived, error) {
	entries, err := os.ReadDir(a.dir)
	if err != nil {
		return nil, err
	}
	var found []archived
	for _, e := range entries {
		base, packed := strings.CutSuffix(e.Name(), ".gz")
		base, isLog := strings.CutSuffix(base, ".log")
		if !isLog || len(base) < len(dayLayout)+2 || base[len(dayLayout)] != '-' {
			continue
		}
		date := base[:len(dayLayout)]
		if _, err := time.Parse(dayLayout, date); err != nil || day != "" && day != date {
			continue
		}
		if n, err := strconv.Atoi(base[len(dayLayout)+1:]); err == nil && n > 0 {
			found = append(found, archived{e.Name(), n, packed})
		}
	}
	return found, nil
}

// take moves path into the archive and removes the oldest files of that day when there are too many.
func (a *archive) take(path, day string) error {
	files, err := a.list(day)
	if err != nil {
		return err
	}
	number := 1
	for _, f := range files {
		number = max(number, f.number+1)
	}
	if err := os.Rename(path, filepath.Join(a.dir, fmt.Sprintf("%s-%d.log", day, number))); err != nil {
		return err
	}
	for _, f := range files {
		if f.number <= number-keptPerDay {
			_ = os.Remove(filepath.Join(a.dir, f.name))
		}
	}
	return nil
}

// compressLeftovers works in the background and also picks up what an earlier run did not finish.
func (a *archive) compressLeftovers() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running {
		a.again = true
		return
	}
	a.running = true
	a.ended = make(chan struct{})
	go func() {
		defer close(a.ended)
		for more := true; more; {
			files, _ := a.list("")
			for _, f := range files {
				if !f.packed {
					_ = compress(filepath.Join(a.dir, f.name)) // tried again at the next start
				}
			}
			a.mu.Lock()
			more = a.again
			a.running, a.again = more, false
			a.mu.Unlock()
		}
	}()
}

func (a *archive) idle() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ended
}

func compress(path string) (err error) {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	temporary := path + ".gz.tmp"
	out, err := os.Create(temporary)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(out)
	_, err = io.Copy(z, in)
	if err = errors.Join(err, z.Close(), out.Close()); err != nil {
		return errors.Join(err, os.Remove(temporary))
	}
	if err = errors.Join(os.Chtimes(temporary, info.ModTime(), info.ModTime()), os.Rename(temporary, path+".gz")); err != nil {
		return err
	}
	in.Close()
	return os.Remove(path)
}
