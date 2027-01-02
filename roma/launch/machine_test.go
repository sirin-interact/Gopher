package launch

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/roma/vm"
)

// console is an output that somebody waits for.
type console struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (c *console) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.b.Write(p)
}

func (c *console) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.b.String()
}

// compiled compiles a program of testdata/end, once for all tests.
var compiled = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "roma-end")
	if err != nil {
		return "", err
	}
	out, err := exec.Command(filepath.Join(os.Getenv("ROMA_JAVA_HOME"), "bin", "javac"), "-nowarn", "-d", dir, "../testdata/end/Hang.java").CombinedOutput()
	if err != nil {
		return "", &exec.Error{Name: string(out), Err: err}
	}
	return dir, nil
})

func startHang(t *testing.T, options []string, names ...string) (*Machine, *console) {
	t.Helper()
	if os.Getenv("ROMA_JAVA_HOME") == "" || os.Getenv("ROMA_JDK") == "" {
		t.Skip("ROMA_JAVA_HOME and ROMA_JDK are not set")
	}
	dir, err := compiled()
	if err != nil {
		t.Fatal(err)
	}
	out := &console{}
	x, err := Start(Config{Args: append(append(append([]string{}, options...), "-Xmx256m", "-cp", dir, "Hang"), names...), Stdout: out, Stderr: out})
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(30 * time.Second); !strings.Contains(out.String(), "ready"); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			x.VM.Dump(out)
			t.Fatalf("the program does not start: %s", out)
		}
	}
	return x, out
}

func await(t *testing.T, x *Machine, out *console) {
	t.Helper()
	select {
	case <-x.Done():
	case <-time.After(20 * time.Second):
		var b bytes.Buffer
		pprof.Lookup("goroutine").WriteTo(&b, 2)
		t.Fatalf("the VM does not end\n%s", b.String())
	}
	if l := x.Left(); l.Threads != 0 {
		var b bytes.Buffer
		pprof.Lookup("goroutine").WriteTo(&b, 2)
		t.Fatalf("%d threads are left\n%s", l.Threads, b.String())
	}
	if s := out.String(); strings.Contains(s, "unexpected") {
		t.Error(s)
	}
}

// settled waits until no more goroutines and files are there than before.
func settled(t *testing.T, goroutines, files int) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		runtime.GC()
		g, f := runtime.NumGoroutine(), openFiles()
		if g <= goroutines && f <= files {
			return
		}
		if time.Now().After(end) {
			var b bytes.Buffer
			pprof.Lookup("goroutine").WriteTo(&b, 1)
			t.Fatalf("%d goroutines instead of %d, %d files instead of %d\n%s", g, goroutines, f, files, b.String())
		}
	}
}

func openFiles() int {
	l, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return 0
	}
	return len(l)
}

var states = strings.Fields("main loop spin recursion garbage catch finally sleep park wait timedwait deadlock holder blocked accept nioaccept read nioread select pipe process processout queue pool virtual gc init")

func TestKillInEveryState(t *testing.T) {
	startHang(t, nil, "return") // what stays once in the process is there now
	time.Sleep(200 * time.Millisecond)
	for _, options := range [][]string{nil, {"-Xroma:int"}, {"-Xroma:eager"}} {
		for _, s := range states {
			t.Run(strings.Join(append(options, s), ","), func(t *testing.T) {
				g, f := runtime.NumGoroutine(), openFiles()
				names := []string{s}
				if s == "blocked" {
					names = append(names, "holder")
				}
				x, out := startHang(t, options, names...)
				begin := time.Now()
				x.Kill()
				await(t, x, out)
				if d := time.Since(begin); d > 2*time.Second {
					t.Errorf("it took %v", d)
				}
				if code, err := x.Exit(); code != 137 || err == nil {
					t.Error(code, err)
				}
				settled(t, g, f)
			})
		}
	}
}

func TestKillAllAtOnce(t *testing.T) {
	startHang(t, nil, "return")
	time.Sleep(200 * time.Millisecond)
	rounds := 30
	if testing.Short() {
		rounds = 3
	}
	g, f := runtime.NumGoroutine(), openFiles()
	for range rounds {
		x, out := startHang(t, nil, states[1:]...)
		x.Kill()
		await(t, x, out)
	}
	settled(t, g, f)
}

func TestExitAndReturn(t *testing.T) {
	startHang(t, nil, "return")
	time.Sleep(200 * time.Millisecond)
	for name, want := range map[string]int{"exit": 7, "return": 0} {
		g, f := runtime.NumGoroutine(), openFiles()
		names := []string{name}
		if name == "exit" {
			names = append(names, "loop", "sleep", "select")
		}
		x, out := startHang(t, nil, names...)
		await(t, x, out)
		if code, err := x.Exit(); code != want || err != nil {
			t.Error(name, code, err)
		}
		settled(t, g, f)
	}
}

// A mistake in a native method ends its VM and nothing else. The method is called for the first time long after the program is ready.
func TestPanicInNative(t *testing.T) {
	startHang(t, nil, "return")
	time.Sleep(200 * time.Millisecond)
	g, f := runtime.NumGoroutine(), openFiles()
	other, out := startHang(t, nil, "holder", "blocked", "loop", "sleep")
	for cause, native := range map[string]vm.Native{
		"a mistake":          func(*vm.Thread, vm.Args) uint64 { panic("a mistake") },
		"nil pointer":        func(*vm.Thread, vm.Args) uint64 { var p *int; return uint64(*p) },
		"index out of range": func(t *vm.Thread, _ vm.Args) uint64 { return uint64([]int{1}[t.Number]) },
		"has ended":          func(*vm.Thread, vm.Args) uint64 { runtime.Goexit(); return 0 },
	} {
		x, text := startHang(t, nil, "late", "sleep", "select", "deadlock")
		x.VM.Register("java/lang/Runtime.totalMemory()J", native)
		await(t, x, text)
		code, err := x.Exit()
		if e, ok := err.(*vm.Failure); !ok || code != 134 || !strings.Contains(e.Error(), cause) {
			t.Error(cause, code, err)
		}
	}
	select {
	case <-other.Done():
		t.Error("the other VM has ended as well")
	default:
	}
	other.Kill()
	await(t, other, out)
	settled(t, g, f)
}
