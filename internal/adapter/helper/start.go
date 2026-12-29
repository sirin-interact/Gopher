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
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/mem"
	"github.com/sirin-interact/gopher/internal/platform/proc"
)

//go:generate go run ../provision/compile ../../../bridge/helper/src/main/java gen

//go:embed gen/classes
var classes embed.FS

const (
	mainClass = "gopher.helper.Main"

	envDoor  = "GOPHER_DOOR"  // port on the loopback interface
	envToken = "GOPHER_TOKEN" // hex, sent first

	tokenSize  = 16
	startLimit = 2 * time.Minute
	greetLimit = 10 * time.Second
	oomScore   = 1000 // it can be started again at any time

	// noFinalFields is the major version from which on Java wants to be told that final fields are changed.
	noFinalFields = 26
)

// start returns at once. The session gets ready, or ends, later.
func (h *Helper) start() *session {
	s := newSession(h.farewell)
	s.tail.to = h.o.Output
	var ctx context.Context
	ctx, s.abort = context.WithCancelCause(context.Background())
	before := h.leaving
	h.leaving = nil
	go func() {
		defer close(s.ready)
		defer s.abort(nil)
		if before != nil {
			<-before.ended // both use the same files
		}
		ctx, cancel := context.WithTimeoutCause(ctx, startLimit, fmt.Errorf("no sign of life within %v", startLimit))
		defer cancel()
		if err := h.launch(ctx, s); err != nil {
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
	jar, err := writeJar(dir)
	if err != nil {
		return fmt.Errorf("write the helper: %w", err)
	}
	args, err := h.arguments(r, dir, jar)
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
	env, native := mem.Native(environment(os.Environ()))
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
	return nil
}

func (h *Helper) arguments(r Runtime, dir, jar string) ([]string, error) {
	// Windows limits the length of a command line, and Java cannot decode every character of absolute paths there.
	entries := make([]string, 0, len(r.ClassPath)+1)
	for _, path := range append([]string{jar}, r.ClassPath...) {
		if short, err := filepath.Rel(dir, path); err == nil {
			path = short
		}
		if strings.ContainsRune(path, os.PathListSeparator) {
			return nil, fmt.Errorf("the path %s contains %q, which Java cannot handle", path, os.PathListSeparator)
		}
		entries = append(entries, path)
	}
	args := []string{
		"-Xmx" + strconv.FormatInt(h.o.Heap()>>20, 10) + "m",
		"-Dmax.bg.threads=" + strconv.Itoa(h.o.Threads),
		"-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8", "-Djava.awt.headless=true",
		"-XX:+ExitOnOutOfMemoryError",
	}
	if h.o.Small {
		args = append(args, "-XX:+UseSerialGC", "-XX:CICompilerCount=2") // the least there is, each compiler takes up to 100 MiB
	} else {
		args = append(args, "-XX:+UseG1GC", "-XX:ConcGCThreads=1", "-XX:ParallelGCThreads="+strconv.Itoa(h.o.Threads))
	}
	if r.Major >= noFinalFields {
		args = append(args, "--enable-final-field-mutation=ALL-UNNAMED")
	}
	return append(args, "-cp", strings.Join(entries, string(os.PathListSeparator)), mainClass), nil
}

// environment drops what changes the options of every JVM, and has Java on Linux find files with any name.
func environment(all []string) []string {
	kept := slices.DeleteFunc(slices.Clone(all), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains([]string{"JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS", "CLASSPATH", "LC_ALL"}, strings.ToUpper(name))
	})
	return append(kept, "LC_ALL=C.UTF-8")
}

// writeJar puts our classes into a file whose name changes with its content.
func writeJar(dir string) (string, error) {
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
	if err = errors.Join(err, w.Close()); err != nil {
		return "", err
	}
	sum := sha256.Sum256(content.Bytes())
	name := filepath.Join(dir, fmt.Sprintf("helper-%x.jar", sum[:6]))
	if old, err := os.ReadFile(name); err == nil && bytes.Equal(old, content.Bytes()) {
		return name, nil
	}
	old, _ := filepath.Glob(filepath.Join(dir, "helper-*.jar"))
	for _, path := range old {
		_ = os.Remove(path)
	}
	return name, os.WriteFile(name, content.Bytes(), 0o644)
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
