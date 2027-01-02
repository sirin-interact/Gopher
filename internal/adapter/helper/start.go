package helper

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/mem"
	"github.com/sirin-interact/gopher/internal/platform/proc"
)

//go:generate go run ../provision/compile ../../../bridge/helper/src/main/java gen

//go:embed gen/classes
var classes embed.FS

const (
	mainClass  = "gopher.helper.Main"
	jarPattern = "helper-*.jar"

	envDoor  = "GOPHER_DOOR"  // port on the loopback interface
	envToken = "GOPHER_TOKEN" // hex, sent first

	tokenSize  = 16
	startLimit = 2 * time.Minute
	greetLimit = 10 * time.Second
	oomScore   = 1000 // it can be started again at any time
	firstHeap  = 128  // MiB

	// noFinalFields is the major version from which on Java wants to be told that final fields are changed.
	noFinalFields = 26
	warnsOnly     = 27 // the last one that is known to do no more than warn about it otherwise
)

// start returns at once. The session gets ready, or ends, later.
func (h *Helper) start() *session {
	s := newSession(h.farewell)
	s.tail.to = h.o.Output
	s.lacks = h.lacks
	var ctx context.Context
	ctx, s.abort = context.WithCancelCause(context.Background())
	before, work := h.leaving, h.rehearsal
	h.leaving = nil
	if work != nil {
		work.stop()
	}
	go func() {
		defer close(s.ready)
		defer s.abort(nil)
		if before != nil {
			<-before.ended // both use the same files
		}
		if work != nil {
			<-work.done
		}
		ctx, cancel := context.WithTimeoutCause(ctx, startLimit, fmt.Errorf("no sign of life within %v", startLimit))
		defer cancel()
		err := h.launch(ctx, s)
		if err != nil && !errors.Is(context.Cause(ctx), ErrClosed) && h.blameStart(s, err) {
			err = h.launch(ctx, s)
		}
		if err != nil {
			if err = cmp.Or(context.Cause(ctx), err); !errors.Is(err, ErrClosed) {
				err = port.Unavailable{Reason: err}
			}
			s.fail(err)
			return
		}
		go h.report(s)
		go s.read()
		go s.write(h.news)
		go s.watch(h.o.Silence)
	}()
	return s
}

func (h *Helper) launch(ctx context.Context, s *session) error {
	r, err := h.o.Runtime(ctx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(h.o.Dir, 0o755); err != nil {
		return err
	}
	dir, err := filepath.Abs(h.o.Dir)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dir, "logs")); err != nil { // the game starts a new file each time
		h.o.Log.Warn("Cannot remove the last logs of the helper", "error", err)
	}
	a, jar := h.fixed, ""
	if a == nil {
		a = h.findArchive(r)
		s.archive = a
	}
	var flags []string
	if a == nil {
		if jar, err = writeJar(dir); err != nil {
			return fmt.Errorf("write the helper: %w", err)
		}
	} else if jar, r.ClassPath = a.classPath[0], a.classPath[1:]; a.file != "" {
		flags = append(flags, archiveFlag+shortest(dir, a.file))
	}
	if h.flags != nil {
		flags = append(flags, h.flags(dir)...)
	}
	args, err := h.arguments(r, dir, jar, flags...)
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer l.Close()
	var token [tokenSize]byte
	rand.Read(token[:])
	env, native := mem.Native(proc.JavaEnvironment(os.Environ()))
	if s.lacks > 0 {
		native = append(native, "-Dgopher.land.percent="+strconv.Itoa(100-s.lacks*100/(mostLacks+1)))
	}
	s.child, err = proc.Start(proc.Command{
		Path:     r.Java,
		Args:     append(native, args...),
		Env:      append(env, envDoor+"="+strconv.Itoa(l.Addr().(*net.TCPAddr).Port), envToken+"="+hex.EncodeToString(token[:])),
		Dir:      dir,
		Stdout:   s.tail,
		Stderr:   s.tail,
		OOMScore: oomScore,
	})
	if err != nil {
		return err
	}
	h.o.Running(true)
	careless := errors.Join(s.child.Degraded(), yield(s.child.PID()))
	c, err := accept(ctx, l, token, s.child)
	if err != nil {
		_ = s.child.Kill()
		s.child.Exit()
		h.o.Running(false)
		if last := s.tail.last(); last != "" {
			err = fmt.Errorf("%w: %s", err, last)
		}
		return err
	}
	if careless != nil { // a child that has ended refuses everything
		h.o.Log.Warn("The helper runs with less care than usual", "error", careless)
	}
	s.conn = c.(*net.TCPConn)
	h.hearRefusal(s)
	return nil
}

// shortest is for Windows, which limits the length of a command line, and where Java cannot decode every character of absolute paths.
func shortest(dir, path string) string {
	if short, err := filepath.Rel(dir, path); err == nil {
		return short
	}
	return path
}

func (h *Helper) arguments(r Runtime, dir, jar string, more ...string) ([]string, error) {
	entries := make([]string, 0, len(r.ClassPath)+1)
	for _, path := range append([]string{jar}, r.ClassPath...) {
		path = shortest(dir, path)
		if strings.ContainsRune(path, os.PathListSeparator) {
			return nil, fmt.Errorf("the path %s contains %q, which Java cannot handle", path, os.PathListSeparator)
		}
		entries = append(entries, path)
	}
	heap := h.o.Heap() >> 20
	args := []string{
		"-Xmx" + strconv.FormatInt(heap, 10) + "m",
		"-Xms" + strconv.FormatInt(min(heap, firstHeap), 10) + "m", // otherwise it takes a part of all memory of the machine at once
		"-Dmax.bg.threads=" + strconv.Itoa(h.o.Threads),
		"-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8", "-Djava.awt.headless=true",
		"-XX:+ExitOnOutOfMemoryError",
	}
	if h.o.Small {
		args = append(args, "-XX:+UseSerialGC", "-XX:CICompilerCount=2") // the least there is, each compiler takes up to 100 MiB
	} else {
		args = append(args, "-XX:+UseG1GC", "-XX:ConcGCThreads=1", "-XX:ParallelGCThreads="+strconv.Itoa(h.o.Threads))
	}
	switch {
	case r.Major > warnsOnly:
		args = append(args, "--enable-final-field-mutation=ALL-UNNAMED")
	case r.Major >= noFinalFields: // the other flag takes half of the archive away in Java 26, and all of it in 27
		args = append(args, "--illegal-final-field-mutation=allow")
	}
	return append(append(args, more...), "-cp", strings.Join(entries, string(os.PathListSeparator)), mainClass), nil
}

// helperJar holds our classes.
var helperJar = sync.OnceValues(func() ([]byte, error) {
	var content bytes.Buffer
	w := zip.NewWriter(&content)
	err := fs.WalkDir(classes, "gen/classes", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		class, err := classes.ReadFile(path)
		if err != nil {
			return err
		}
		f, err := w.Create(strings.TrimPrefix(path, "gen/classes/"))
		if err == nil {
			_, err = f.Write(class)
		}
		return err
	})
	err = errors.Join(err, w.Close())
	return content.Bytes(), err
})

// writeJar puts our classes into a file whose name changes with its content.
func writeJar(dir string) (string, error) {
	content, err := helperJar()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(content)
	name := filepath.Join(dir, fmt.Sprintf("helper-%x.jar", sum[:6]))
	if old, err := os.ReadFile(name); err == nil && bytes.Equal(old, content) {
		return name, nil
	}
	old, _ := filepath.Glob(filepath.Join(dir, jarPattern))
	for _, path := range old {
		_ = os.Remove(path)
	}
	return name, os.WriteFile(name, content, 0o644)
}

// accept waits for the JVM. Anybody on this machine may be able to connect, so it has to show the token.
func accept(ctx context.Context, l net.Listener, token [tokenSize]byte, child *proc.Process) (net.Conn, error) {
	ready := make(chan net.Conn)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				if greet(c, token) != nil {
					_ = c.Close()
					return
				}
				select {
				case ready <- c:
				case <-done:
					_ = c.Close()
				}
			}()
		}
	}()
	select {
	case c := <-ready:
		return c, nil
	case <-child.Done():
		return nil, fmt.Errorf("Java ended at once with %s", child.Exit())
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

func greet(c net.Conn, token [tokenSize]byte) error {
	var got [tokenSize]byte
	if err := c.SetReadDeadline(time.Now().Add(greetLimit)); err != nil {
		return err
	}
	if _, err := io.ReadFull(c, got[:]); err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(got[:], token[:]) != 1 {
		return errors.New("wrong token")
	}
	return c.SetReadDeadline(time.Time{})
}
