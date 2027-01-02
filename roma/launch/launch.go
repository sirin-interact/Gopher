// Package launch starts a VM from a command line like that of java.
package launch

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/roma/native"
	"github.com/sirin-interact/gopher/roma/vm"
)

// Command is what a command line asks for.
type Command struct {
	Profile string // a file for a profile of the VM itself, whose summary goes to the same name with .txt
	Report  string
	Heap    string
	vm.Options
	Main    string
	mode    uint64
	Args    []string
	Version bool
	Trace   bool
	Stack   int64
}

// What Main is, in the numbers of the launcher of the library.
const (
	modeClass = iota + 1
	modeJar
	modeModule // module/class
	modeSource // the same, and the first argument is a file to compile
)

func isFile(name string) bool {
	s, err := os.Stat(name)
	return err == nil && s.Mode().IsRegular()
}

// Parse reads the arguments of java. Options that only tune HotSpot are accepted and have no effect.
func Parse(args []string) (*Command, error) {
	c := &Command{}
	c.ClassPath = os.Getenv("CLASSPATH")
	counts := map[string]int{}
	property := func(k, v string) { c.Properties = append(c.Properties, [2]string{k, v}) }
	numbered := func(k, v string) { // as the library reads options that may come more than once
		property(fmt.Sprintf("%s.%d", k, counts[k]), v)
		counts[k]++
	}
	args, err := expand(args, 0)
	if err != nil {
		return nil, err
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			if c.Main, c.Args = a, args[i+1:]; strings.HasSuffix(a, ".java") && isFile(a) {
				c.mode, c.Main, c.Args = modeSource, "jdk.compiler/com.sun.tools.javac.launcher.SourceLauncher", args[i:]
			}
			break
		}
		name, value, has := strings.Cut(a, "=")
		next := func() (string, error) {
			if has && strings.HasPrefix(name, "--") {
				return value, nil
			}
			if i++; i >= len(args) {
				return "", fmt.Errorf("%s needs a value", a)
			}
			return args[i], nil
		}
		var v string
		switch {
		case a == "-cp" || a == "-classpath" || name == "--class-path":
			if c.ClassPath, err = next(); err != nil {
				return nil, err
			}
		case a == "-jar":
			if v, err = next(); err != nil {
				return nil, err
			}
			c.ClassPath, c.Main, c.mode, c.Args = v, v, modeJar, args[i+1:]
			i = len(args)
		case a == "-m" || name == "--module":
			if v, err = next(); err != nil {
				return nil, err
			}
			c.Main, c.mode, c.Args = v, modeModule, args[i+1:]
			i = len(args)
		case name == "--add-opens", name == "--add-exports", name == "--add-reads":
			if v, err = next(); err != nil {
				return nil, err
			}
			numbered("jdk.module."+map[string]string{"--add-opens": "addopens", "--add-exports": "addexports", "--add-reads": "addreads"}[name], v)
		case name == "--add-modules":
			if v, err = next(); err != nil {
				return nil, err
			}
			numbered("jdk.module.addmods", v)
		case name == "--enable-native-access":
			if v, err = next(); err != nil {
				return nil, err
			}
			numbered("jdk.module.enable.native.access", v)
		case name == "--sun-misc-unsafe-memory-access":
			if v, err = next(); err != nil {
				return nil, err
			}
			property("sun.misc.unsafe.memory.access", v)
		case a == "-p" || name == "--module-path" || name == "--upgrade-module-path" || name == "--limit-modules":
			if v, err = next(); err != nil {
				return nil, err
			}
			k := "jdk.module.path"
			switch name {
			case "--upgrade-module-path":
				k = "jdk.module.upgrade.path"
			case "--limit-modules":
				k = "jdk.module.limitmods"
			}
			property(k, v)
		case a == "--enable-preview":
			property("jdk.internal.preview", "true")
		case a == "-version" || a == "--version":
			c.Version = true
		case strings.HasPrefix(a, "-D"):
			k, v, _ := strings.Cut(a[2:], "=")
			property(k, v)
		case strings.HasPrefix(a, "-Xroma:"):
			switch k, v, _ := strings.Cut(a[7:], "="); k {
			case "modules":
				c.Modules = v
			case "trace":
				c.Trace = true
			case "int":
				c.Interpret = true
			case "eager":
				c.Eager = true
			case "profile": // where Go spends time, for pprof
				c.Profile = v
			case "heap": // what the VM itself has in the heap of Go at the end, for pprof
				c.Heap = v
			case "count": // to a file, or to the end of the output
				c.Count, c.Report = true, v
			case "cache":
				c.CodeCache = v
			case "gc":
				c.Stress = v == "stress"
			case "gclog":
				f, err := os.Create(v)
				if err != nil {
					return nil, err
				}
				c.Collected = func(l string) { io.WriteString(f, l) }
			default:
				return nil, fmt.Errorf("unknown option %s", a)
			}
		case strings.HasPrefix(a, "-Xmx"):
			if c.MaxHeap, err = size(a[4:]); err != nil {
				return nil, fmt.Errorf("invalid maximum heap size: %s", a)
			}
		case strings.HasPrefix(a, "-Xss"):
			if c.Stack, err = size(a[4:]); err != nil {
				return nil, fmt.Errorf("invalid thread stack size: %s", a)
			}
		case strings.HasPrefix(a, "-XX:ActiveProcessorCount="):
			if c.Processors, err = strconv.Atoi(a[25:]); err != nil || c.Processors < 1 {
				return nil, fmt.Errorf("invalid number: %s", a)
			}
		case strings.HasPrefix(a, "-XX:MaxDirectMemorySize="):
			n, err := size(a[24:])
			if err != nil {
				return nil, fmt.Errorf("invalid size: %s", a)
			}
			property("sun.nio.MaxDirectMemorySize", fmt.Sprint(n))
		case strings.HasPrefix(a, "-X"), strings.HasPrefix(a, "-ea"), strings.HasPrefix(a, "-da"), strings.HasPrefix(a, "-esa"), strings.HasPrefix(a, "-dsa"),
			a == "-server", a == "-client", strings.HasPrefix(a, "-enable"), strings.HasPrefix(a, "-disable"), strings.HasPrefix(a, "-verbose"):
		case strings.HasPrefix(a, "-javaagent:"):
			return nil, fmt.Errorf("agents are not supported: %s", a)
		default:
			return nil, fmt.Errorf("unrecognized option: %s", a)
		}
	}
	if c.mode == modeModule || c.mode == modeSource {
		main, class, ok := strings.Cut(c.Main, "/")
		if property("jdk.module.main", main); ok {
			property("jdk.module.main.class", strings.ReplaceAll(class, ".", "/"))
		}
	} else if c.ClassPath == "" {
		c.ClassPath = "."
	}
	return c, nil
}

// expand replaces @file by the arguments in it.
func expand(args []string, depth int) ([]string, error) {
	var out []string
	for i, a := range args {
		if !strings.HasPrefix(a, "@") || len(a) < 2 || depth > 0 {
			out = append(out, a)
			if !strings.HasPrefix(a, "-") && (i == 0 || !takesValue(args[i-1])) {
				return append(out, args[i+1:]...), nil // what follows is for the program
			}
			continue
		}
		if a[1] == '@' {
			out = append(out, a[1:])
			continue
		}
		b, err := os.ReadFile(a[1:])
		if err != nil {
			return nil, err
		}
		for _, l := range strings.Split(string(b), "\n") {
			l, _, _ = strings.Cut(l, "#")
			out = append(out, fields(l)...)
		}
	}
	return out, nil
}

func takesValue(a string) bool {
	return a == "-cp" || a == "-classpath" || a == "-jar" || a == "-m" || a == "-p" || strings.HasPrefix(a, "--") && !strings.Contains(a, "=")
}

// fields splits a line at spaces outside of quotes.
func fields(s string) (out []string) {
	var b strings.Builder
	quote, any := rune(0), false
	for _, c := range s {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				b.WriteRune(c)
			}
		case c == '"' || c == '\'':
			quote, any = c, true
		case c == ' ' || c == '\t' || c == '\r':
			if any || b.Len() > 0 {
				out = append(out, b.String())
			}
			b.Reset()
			any = false
		default:
			b.WriteRune(c)
		}
	}
	if any || b.Len() > 0 {
		out = append(out, b.String())
	}
	return out
}

func size(s string) (int64, error) {
	if s == "" {
		return 0, errors.New("no size")
	}
	shift := 0
	switch s[len(s)-1] | 0x20 {
	case 'k':
		shift = 10
	case 'm':
		shift = 20
	case 'g':
		shift = 30
	case 't':
		shift = 40
	}
	if shift > 0 {
		s = s[:len(s)-1]
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 || n > 1<<60>>shift {
		return 0, errors.New("no size")
	}
	return n << shift, nil
}

// Run does what the program java does with these arguments, and returns its exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	// For a VM that another program starts. Files with a * in their names get the number of the process.
	extra := strings.Fields(strings.ReplaceAll(os.Getenv("ROMA_OPTIONS"), "*", strconv.Itoa(os.Getpid())))
	c, err := Parse(append(extra, args...))
	if err != nil {
		fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	if c.Version {
		fmt.Fprintln(stderr, "roma version \"25.0.5.1\"")
		return 0
	}
	if c.Main == "" {
		fmt.Fprintln(stderr, "Error: no class to run")
		return 1
	}
	if err := c.findLibrary(); err != nil {
		fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	c.Stdout, c.Stderr = stdout, stderr
	if os.Getenv("GOGC") == "" { // it has much garbage while the program starts, and little afterwards
		debug.SetGCPercent(100)
		time.AfterFunc(30*time.Second, func() {
			debug.SetGCPercent(25)
			debug.FreeOSMemory()
		})
	}
	exit := make(chan int, 1)
	c.Exit = func(code int) {
		select {
		case exit <- code:
		default:
		}
	}
	if p := os.Getenv("ROMA_CODE"); p != "" { // the machine code, to look up addresses from a crash
		if f, err := os.Create(fmt.Sprintf("%s.%d", p, os.Getpid())); err == nil {
			c.CodeMap = func(line string) { f.WriteString(line) }
		}
	}
	m, err := vm.New(c.Options)
	if err != nil {
		fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	if c.Trace {
		m.Trace = func(s string) { fmt.Fprintln(stderr, "#", s) }
	}
	if p := os.Getenv("ROMA_TRACE"); p != "" && !c.Trace { // one file for each process, for programs that others start
		if f, err := os.Create(fmt.Sprintf("%s.%d", p, os.Getpid())); err == nil {
			var mu sync.Mutex
			m.Trace = func(s string) {
				mu.Lock()
				defer mu.Unlock()
				fmt.Fprintln(f, s)
			}
		}
	}
	if p := os.Getenv("ROMA_CRASH"); p != "" { // where the VM writes what it did when it fails itself
		if f, err := os.Create(fmt.Sprintf("%s.%d", p, os.Getpid())); err == nil {
			debug.SetCrashOutput(f, debug.CrashOptions{})
			f.Close()
		}
	}
	native.Register(m)
	native.DumpOnQuit(m, stdout)
	stop := func() {}
	if c.Profile != "" {
		if stop, err = profile(m, c.Profile); err != nil {
			fmt.Fprintln(stderr, "Error:", err)
			return 1
		}
	}
	go func() {
		code := 134 // as of a process that has aborted
		if !m.Main().Run(func() { code = c.main(m) }) {
			if f, ok := m.Reason().(*vm.Failure); ok {
				fmt.Fprintf(stderr, "%v\n%s", f, f.Stack)
			}
		}
		c.Exit(code)
	}()
	code := <-exit
	stop()
	if f, err := os.Create(c.Heap); c.Heap != "" && err == nil {
		runtime.GC()
		pprof.WriteHeapProfile(f)
		f.Close()
	}
	if c.Count {
		out := stderr
		if c.Report != "" {
			if f, err := os.Create(c.Report); err == nil {
				defer f.Close()
				out = f
			}
		}
		fmt.Fprintln(out, "collections:", m.Cycles())
		var g runtime.MemStats
		runtime.ReadMemStats(&g)
		fmt.Fprintf(out, "Go: %d KiB alive, %d KiB of spans, %d KiB released, %d KiB of stacks, %d KiB for its own use; %d collections\n", g.HeapAlloc>>10, g.HeapSys>>10, g.HeapReleased>>10, g.StackSys>>10, (g.GCSys+g.MSpanSys+g.MCacheSys+g.BuckHashSys+g.OtherSys)>>10, g.NumGC)
		x := m.Heap.Stats()
		fmt.Fprintf(out, "Java heap: %+v\n", x)
		io.WriteString(out, memory(m))
		n := m.Counts()
		for i, k := range slices.SortedFunc(maps.Keys(n), func(a, b string) int { return n[b] - n[a] }) {
			if i == 100 {
				break
			}
			fmt.Fprintf(out, "%9d %s\n", n[k], k)
		}
	}
	return code
}

// findLibrary looks for the class library: where the command says, in ROMA_JDK, or beside the program.
func (c *Command) findLibrary() error {
	if c.Modules == "" {
		var homes []string
		if h := os.Getenv("ROMA_JDK"); h != "" {
			homes = append(homes, h)
		}
		var programs []string
		if filepath.Base(os.Args[0]) != os.Args[0] { // the name by which it was started, which may be a link
			programs = append(programs, os.Args[0])
		}
		if p, err := os.Executable(); err == nil {
			programs = append(programs, p)
		}
		for _, p := range programs {
			home := filepath.Dir(filepath.Dir(p))
			if b, err := os.ReadFile(filepath.Join(home, "lib", "jdk")); err == nil { // the name of another home
				homes = append(homes, strings.TrimSpace(string(b)))
			}
			homes = append(homes, filepath.Dir(p), home)
		}
		for _, h := range homes {
			if p := filepath.Join(h, "lib", "modules"); exists(p) {
				c.Modules = p
				break
			}
		}
		if c.Modules == "" {
			return errors.New("the class library is missing: no lib/modules was found")
		}
	}
	c.JavaHome = filepath.Dir(filepath.Dir(c.Modules))
	if a, err := filepath.Abs(c.JavaHome); err == nil {
		c.JavaHome = a
	}
	return nil
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// main boots the library and runs the class. It is the main thread of Java.
func (c *Command) main(m *vm.VM) int {
	t := m.Main()
	if err := Boot(m); err != nil {
		fmt.Fprintln(c.Stderr, "Error: the class library does not start:", err)
		return 1
	}
	helper := t.LoadClass(m.Boot, "sun/launcher/LauncherHelper")
	if helper == nil {
		return c.uncaught(t)
	}
	k := vm.Ref(t.Call(helper, "checkAndLoadMain", "(ZILjava/lang/String;)Ljava/lang/Class;", 1, max(c.mode, modeClass), uint64(t.NewString(c.Main))))
	if t.Exception() != 0 {
		return c.uncaught(t)
	}
	if k == 0 {
		return 1
	}
	class := m.OfMirror(k)
	args := t.NewArray(m.ArrayOf(m.Well.String), len(c.Args))
	if args == 0 {
		return c.uncaught(t)
	}
	t.Hold(args)
	for i, a := range c.Args {
		m.SetElem(args, i, t.NewString(a))
	}
	code := 0
	startMain(t, class, helper, args)
	if t.Exception() != 0 {
		code = c.uncaught(t)
	}
	m.WaitForThreads()
	if s := t.LoadClass(m.Boot, "java/lang/Shutdown"); s != nil {
		t.Call(s, "shutdown", "()V")
	}
	t.Catch()
	return code
}

// startMain calls one of the four forms of main, as the library has found it: static or not, with arguments or without.
func startMain(t *vm.Thread, class, helper *vm.Class, args vm.Ref) {
	is := func(name string) bool {
		f := helper.FindField(name, "Z")
		return f != nil && t.VM.Byte(vm.Ref(helper.Statics), f.Offset) != 0
	}
	desc, l := "([Ljava/lang/String;)V", []uint64{uint64(args)}
	if is("noArgMain") {
		desc, l = "()V", nil
	}
	if is("isStaticMain") || helper.FindField("isStaticMain", "Z") == nil {
		t.Call(class, "main", desc, l...)
		return
	}
	o := t.Construct(class, "()V")
	if o == 0 {
		return
	}
	t.Hold(o)
	t.CallVirtual(o, "main", desc, l...)
}

// uncaught lets the main thread treat its exception as Java does.
func (c *Command) uncaught(t *vm.Thread) int {
	e := t.Catch()
	t.Hold(e)
	if t.Object != 0 {
		t.CallVirtual(t.Object, "dispatchUncaughtException", "(Ljava/lang/Throwable;)V", uint64(e))
		if t.Catch() == 0 {
			return 1
		}
	}
	fmt.Fprintln(c.Stderr, "Exception in thread \"main\"", Describe(t, e))
	return 1
}

// Describe is the class and the message of an exception, without running Java code.
func Describe(t *vm.Thread, e vm.Ref) string {
	s := t.VM.ClassOf(e).External()
	if r := t.VM.Ref(e, t.VM.Well.ThrowableMessage); r != 0 {
		s += ": " + t.VM.Text(r)
	}
	if r := t.VM.Ref(e, t.VM.Well.ThrowableCause); r != 0 && r != e {
		s += "; caused by " + Describe(t, r)
	}
	return s
}

// Boot runs the initialisation of the library. Natives are registered.
func Boot(m *vm.VM) error {
	t := m.Main()
	step := func(what string) error {
		if e := t.Catch(); e != 0 {
			return fmt.Errorf("%s: %s", what, Describe(t, e))
		}
		return nil
	}
	if err := native.AttachMain(t); err != nil {
		return err
	}
	if err := native.SetConstants(t); err != nil {
		return err
	}
	// The library expects that the VM has initialised these before.
	for _, n := range []string{"java/lang/Module", "java/lang/reflect/Method", "java/lang/ref/Finalizer"} {
		if c := t.LoadClass(m.Boot, n); c == nil || !t.Init(c) {
			return step(n)
		}
	}
	system := t.LoadClass(m.Boot, "java/lang/System")
	if system == nil {
		return step("System")
	}
	t.Call(system, "initPhase1", "()V")
	if err := step("phase 1"); err != nil {
		return err
	}
	if !t.Ready() {
		return step("errors")
	}
	native.SetHandles(t)
	if r := int32(t.Call(system, "initPhase2", "(ZZ)I", 1, 1)); t.Exception() != 0 || r != 0 {
		if err := step("phase 2"); err != nil {
			return err
		}
		return fmt.Errorf("phase 2 gives %d", r)
	}
	t.Call(system, "initPhase3", "()V")
	return step("phase 3")
}
