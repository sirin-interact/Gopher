package pluginhost

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
)

func TestMain(m *testing.M) {
	if role := os.Getenv("BRIDGE_TEST_VICTIM"); role != "" {
		victim(role)
	}
	code := m.Run()
	if peerClasses != "" {
		os.RemoveAll(filepath.Dir(peerClasses))
	}
	os.Exit(code)
}

// findJDK looks for a JDK 25 or newer, because the peer needs one to be compiled and run.
func findJDK() string {
	homes := []string{os.Getenv("GOPHER_JDK"), os.Getenv("JAVA_HOME")}
	for _, pattern := range []string{`C:\Program Files\Java\*`, `C:\Program Files\Eclipse Adoptium\*`, "/usr/lib/jvm/*", "/opt/java/*"} {
		found, _ := filepath.Glob(pattern)
		homes = append(homes, found...)
	}
	for _, home := range homes {
		if home == "" {
			continue
		}
		java := filepath.Join(home, "bin", "java"+exeSuffix())
		if v := javaVersion(java); len(v) > 0 && v[0] >= 25 {
			return home
		}
	}
	return ""
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

var (
	peerClasses string
	compilePeer = sync.OnceValues(func() (java string, err error) {
		home := findJDK()
		if home == "" {
			return "", nil
		}
		var sources []string
		for _, files := range []string{"testdata/java/gopher/peer/*", "../../../bridge/host/src/gen/java/gopher/gen/*", "../../../bridge/host/src/main/java/gopher/link/Shared*"} {
			found, _ := filepath.Glob(files + ".java")
			sources = append(sources, found...)
		}
		out, err := os.MkdirTemp("", "bridge-peer-")
		if err != nil {
			return "", err
		}
		peerClasses = filepath.Join(out, "classes")
		args := append([]string{"--release", "25", "-Xlint:all", "-Werror", "-d", peerClasses}, sources...)
		if msg, err := exec.Command(filepath.Join(home, "bin", "javac"+exeSuffix()), args...).CombinedOutput(); err != nil {
			return "", fmt.Errorf("javac: %w\n%s", err, msg)
		}
		// Load the generated event classes from one jar, like the real host.
		// Opening hundreds of files on the first event can trip the watchdog.
		jar := filepath.Join(out, "peer.jar")
		if msg, err := exec.Command(filepath.Join(home, "bin", "jar"+exeSuffix()), "--create", "--file", jar, "-C", peerClasses, ".").CombinedOutput(); err != nil {
			return "", fmt.Errorf("jar: %w\n%s", err, msg)
		}
		peerClasses = jar
		return filepath.Join(home, "bin", "java"+exeSuffix()), nil
	})
)

// buffer is a bytes.Buffer for several goroutines.
type buffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func (b *buffer) contains(s string) bool { return strings.Contains(b.String(), s) }

// jvm is a host with the Java peer behind it. The test goroutine plays the tick goroutine.
type jvm struct {
	*Host
	t    testing.TB
	loop *queue
	game Game
	log  *buffer
	out  *buffer
	boot port.Boot
}

func peerOptions(t testing.TB, core plugapi.Core) (*jvm, Options) {
	t.Helper()
	java, err := compilePeer()
	if err != nil {
		t.Fatal(err)
	}
	if java == "" {
		t.Skip("no JDK 25 found")
	}
	j := &jvm{t: t, loop: newQueue(), log: &buffer{}, out: &buffer{}}
	j.game = Game{Core: core, Loop: j.loop}
	j.boot = port.Boot{Dir: t.TempDir(), Version: "26.4.1", Flags: []string{"-Xmx256m", "-XX:+UseSerialGC", "-XX:TieredStopAtLevel=4"}}
	return j, Options{
		Java: java, ClassPath: peerClasses, Main: "gopher.peer.Peer", Output: j.out,
		Log: slog.New(slog.NewTextHandler(j.log, nil)),
	}
}

func (j *jvm) create(o Options) {
	j.Host = New(o)
	j.Attach(j.game)
}

func startJVM(t testing.TB, core plugapi.Core) *jvm {
	t.Helper()
	j, o := peerOptions(t, core)
	j.create(o)
	if err := j.Load(t.Context(), j.boot); err != nil {
		t.Fatalf("%v\n%s", err, j.out)
	}
	t.Cleanup(j.stop)
	return j
}

func (j *jvm) stop() {
	if s := j.current.Load(); s != nil {
		s.close()
		j.current.Store(nil)
		if err := s.mem.Close(); err != nil {
			j.t.Error(err)
		}
	}
	if j.shelved != nil {
		if err := j.shelved.Close(); err != nil {
			j.t.Error(err)
		}
	}
	if j.t.Failed() {
		j.t.Logf("log:\n%s\noutput:\n%s", j.log, j.out)
	}
}

// ask runs a command line of the peer.
func (j *jvm) ask(format string, args ...any) string {
	j.t.Helper()
	line := fmt.Sprintf(format, args...)
	list, err := j.API().Complete(0, line)
	if err != nil || len(list) != 1 {
		j.t.Fatalf("%s: %v %v", line, list, err)
	}
	return list[0]
}

func (j *jvm) want(kinds ...uint16) {
	for _, k := range kinds {
		j.ask("want %d on", k)
	}
}

// queue is the part of the tick engine the bridge uses.
type queue struct {
	mu   sync.Mutex
	list []func()
	wake chan struct{}
	full bool
}

func newQueue() *queue { return &queue{wake: make(chan struct{}, 1)} }

func (q *queue) TryReenter(f func()) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.full {
		return false
	}
	q.list = append(q.list, f)
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return true
}

func (q *queue) Pending() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.list) > 0
}

func (q *queue) Serve() {
	q.mu.Lock()
	list := slices.Clone(q.list)
	q.list = q.list[:0]
	q.mu.Unlock()
	for _, f := range list {
		f()
	}
}

func (q *queue) Signal() <-chan struct{} { return q.wake }

// idle serves plugin threads the way the engine does between ticks, until done reports true.
func (j *jvm) idle(limit time.Duration, done func() bool) {
	j.t.Helper()
	end := time.Now().Add(limit)
	for !done() {
		if time.Now().After(end) {
			j.t.Fatalf("nothing happened within %v", limit)
		}
		select {
		case <-j.loop.Signal():
		case <-time.After(time.Millisecond):
		}
		j.loop.Serve()
	}
}
