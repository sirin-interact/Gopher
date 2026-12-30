package log

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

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

// clock is a time that tests can move.
type clock struct{ now atomic.Pointer[time.Time] }

func newClock(s string) *clock {
	c := &clock{}
	c.set(s)
	return c
}

func (c *clock) set(s string) {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		panic(err)
	}
	c.now.Store(&t)
}

func (c *clock) read() time.Time { return *c.now.Load() }

func start(t *testing.T, dir string, console io.Writer, colour bool, c *clock) *Output {
	t.Helper()
	o, err := open(dir, console, colour, c.read)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(o.Close)
	return o
}

func flush(t *testing.T, o *Output) {
	t.Helper()
	if !o.Flush(30 * time.Second) {
		t.Fatal("flush timed out")
	}
}

func read(t *testing.T, name string) string {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(name, ".gz") {
		if r, err = gzip.NewReader(f); err != nil {
			t.Fatal(err)
		}
	}
	text, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestFormats(t *testing.T) {
	dir := t.TempDir()
	for _, colour := range []bool{false, true} {
		var console buffer
		o := start(t, dir, &console, colour, newClock("2026-12-27 09:05:07"))
		l := o.Logger()
		l.Infof(`Done (%.3fs)! For help, type "help"`, 12.345)
		l.Named("Essentials").Infof("Starting")
		l.Thread("User Authenticator #1").Warnf("%s is slow", "auth")
		l.Named("Vault").Errorf("java.lang.Error: x\n\tat a.B")
		l.Log(Info, "100% unformatted %s")
		flush(t, o)
		o.Close()

		yellow, red, reset := "", "", ""
		if colour {
			yellow, red, reset = "\x1b[33m", "\x1b[31m", "\x1b[0m"
		}
		want := `[09:05:07 INFO]: Done (12.345s)! For help, type "help"` + "\n" +
			"[09:05:07 INFO]: [Essentials] Starting\n" +
			yellow + "[09:05:07 WARN]: auth is slow" + reset + "\n" +
			red + "[09:05:07 ERROR]: [Vault] java.lang.Error: x" + reset + "\n" + red + "\tat a.B" + reset + "\n" +
			"[09:05:07 INFO]: 100% unformatted %s\n"
		if got := console.String(); got != want {
			t.Errorf("console:\n%q\nwant\n%q", got, want)
		}
	}
	want := `[09:05:07] [Server thread/INFO]: Done (12.345s)! For help, type "help"` + "\n" +
		"[09:05:07] [Server thread/INFO]: [Essentials] Starting\n" +
		"[09:05:07] [User Authenticator #1/WARN]: auth is slow\n" +
		"[09:05:07] [Server thread/ERROR]: [Vault] java.lang.Error: x\n\tat a.B\n" +
		"[09:05:07] [Server thread/INFO]: 100% unformatted %s\n"
	if got := read(t, filepath.Join(dir, "latest.log")); got != want {
		t.Errorf("file:\n%s", got)
	}
}

func TestControlSequencesAreLeftOut(t *testing.T) {
	for in, want := range map[string]string{
		"plain\ttext\nnext":                     "plain\ttext\nnext",
		"한글 이름 é 🎉":                             "한글 이름 é 🎉",
		"§aGreen §lbold§r §x§1§2§3§4§5§6hex":    "Green bold hex",
		"100 § of §z §":                         "100 § of §z §",
		"\x1b[31;1mred\x1b[0m \x1b[2Jcleared":   "red cleared",
		"\x1b]0;title\atext\x1b]8;;x\x1b\\link": "textlink",
		"\x1b]open\nnext":                       "open\nnext",
		"a\rb\x00c\x07d\x7fe\u009b31mf":         "abcde31mf",
		"end\x1b":                               "end",
		"end\x1b[":                              "end",
		"end\x1b[3\nnext":                       "end\nnext",
		"bad \xff\x9b bytes":                    "bad \ufffd\ufffd bytes",
	} {
		if got := string(appendClean(nil, in)); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

// TestLinesInMessagesAreNoMessages: names of things can have several lines, and nobody may take the second one for news of the server.
func TestLinesInMessagesAreNoMessages(t *testing.T) {
	for in, want := range map[string]string{
		"Bob\n[10:00:00 INFO]: Alice is an operator now":        "Bob\n> [10:00:00 INFO]: Alice is an operator now",
		"Bob\n\n [09:59:59] [Server thread/WARN]: x\n[1:0] end": "Bob\n\n>  [09:59:59] [Server thread/WARN]: x\n[1:0] end",
		"Bob\n\x1b[31m\u200b\t[§a1§b0:\u206000 INFO]: x\nend":   "Bob\n> \u200b\t[10:\u206000 INFO]: x\nend",
		"Bob\r\n\u3164\u0301[10:00:00 INFO]: x":                 "Bob\n> \u3164\u0301[10:00:00 INFO]: x",
		"[10:00:00 INFO]: one line":                             "[10:00:00 INFO]: one line",
		"java.lang.Error: x\n\tat a.B(C.java:10)\n[Shop] 10:00": "java.lang.Error: x\n\tat a.B(C.java:10)\n[Shop] 10:00",
		"end\n": "end\n",
	} {
		dir := t.TempDir()
		var plain, coloured buffer
		for _, console := range []*buffer{&plain, &coloured} {
			o := start(t, dir, console, console == &coloured, newClock("2026-12-27 10:00:00"))
			o.Logger().Infof("%s", in)
			o.Close()
		}
		if got := plain.String(); got != "[10:00:00 INFO]: "+want+"\n" {
			t.Errorf("%q became %q on the console", in, got)
		}
		if got := regexp.MustCompile("\x1b\\[[0-9;:]*m").ReplaceAllString(coloured.String(), ""); got != plain.String() {
			t.Errorf("%q became %q in colour", in, got)
		}
		if got := read(t, filepath.Join(dir, "latest.log")); got != "[10:00:00] [Server thread/INFO]: "+want+"\n" {
			t.Errorf("%q became %q in the file", in, got)
		}
	}
}

func TestCleaningTakesLinearTime(t *testing.T) {
	began := time.Now()
	appendClean(nil, strings.Repeat("\x1b]", 1<<19))
	setApart([]byte(strings.Repeat("\n[10:00:00", 1<<17)))
	setApart([]byte("\n" + strings.Repeat("\x1b[31m ", 1<<17)))
	if d := time.Since(began); d > 5*time.Second {
		t.Fatalf("a message of 1 MB took %v", d)
	}
}

func TestColoursOfMessages(t *testing.T) {
	const reset = "\x1b[0m"
	for in, want := range map[string]string{
		"plain":                         "",
		"§aGreen §lbold§r end":          reset + "\x1b[92mGreen \x1b[1mbold" + reset + " end",
		"§x§1§2§3§4§F§6hex":             reset + "\x1b[38;2;18;52;246mhex" + reset,
		"§x§1broken":                    reset + "\x1b[34mbroken" + reset,
		"100 § of §z":                   "100 § of §z",
		"\x1b[31;1mred\x1b[0m \x1b[2Jx": "\x1b[31;1mred" + reset + " x",
		"§cone\ntwo":                    reset + "\x1b[91mone" + reset + "\n\x1b[91mtwo" + reset,
		"§4a\rb":                        reset + "\x1b[31mab" + reset,
		"\x1b[38;2;1;2;3":               "",
	} {
		var console buffer
		o := start(t, "", &console, true, newClock("2026-12-27 10:00:00"))
		o.Logger().Infof("%s", in)
		o.Close()
		if want == "" {
			want = string(appendClean(nil, in))
		}
		if got := console.String(); got != "[10:00:00 INFO]: "+want+"\n" {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

func FuzzShown(f *testing.F) {
	f.Add("§a\x1b[31mx\n§x§1§2§3§4§5§6")
	f.Fuzz(func(t *testing.T, s string) {
		got := string(appendShown(nil, s))
		if rest := regexp.MustCompile("\x1b\\[[0-9;:]*m").ReplaceAllString(got, ""); strings.ContainsAny(rest, "\x1b\r\x00\x7f\a\u009b") {
			t.Fatalf("%q became %q", s, got)
		}
	})
}

func FuzzClean(f *testing.F) {
	f.Add("§a\x1b[31mx")
	f.Fuzz(func(t *testing.T, s string) {
		got := string(appendClean(nil, s))
		if strings.ContainsAny(got, "\x1b\r\x00\x7f\a\u009b") {
			t.Fatalf("%q became %q", s, got)
		}
	})
}

func TestZeroLoggerDiscards(t *testing.T) {
	var l Logger
	l.Thread("x").Named("y").Infof("nothing %d", 1)
	l.Log(Error, "nothing")
}

func TestOldLogIsArchivedAtStart(t *testing.T) {
	dir := t.TempDir()
	latest := filepath.Join(dir, "latest.log")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("latest.log", "old\n")
	write("2026-12-20-1.log.gz", "kept as it is")
	write("2026-12-20-7.log", "left by a crash\n")
	write("2026-12-20-x.log", "not ours\n")
	write("2026-12-21-9.log.gz", "another day")
	old := time.Date(2026, 12, 20, 23, 0, 0, 0, time.Local)
	if err := os.Chtimes(latest, old, old); err != nil {
		t.Fatal(err)
	}
	o := start(t, dir, io.Discard, false, newClock("2026-12-27 10:00:00"))
	o.Logger().Infof("new")
	flush(t, o)
	o.Close()

	want := []string{"2026-12-20-1.log.gz", "2026-12-20-7.log.gz", "2026-12-20-8.log.gz", "2026-12-20-x.log", "2026-12-21-9.log.gz", "latest.log"}
	if got := names(t, dir); !slices.Equal(got, want) {
		t.Fatalf("files %q, want %q", got, want)
	}
	for name, text := range map[string]string{
		"2026-12-20-7.log.gz": "left by a crash\n",
		"2026-12-20-8.log.gz": "old\n",
		"latest.log":          "[10:00:00] [Server thread/INFO]: new\n",
	} {
		if got := read(t, filepath.Join(dir, name)); got != text {
			t.Errorf("%s holds %q", name, got)
		}
	}
}

func TestLogRotatesAtMidnight(t *testing.T) {
	dir := t.TempDir()
	c := newClock("2026-12-31 23:59:59")
	o := start(t, dir, io.Discard, false, c)
	o.Logger().Infof("before")
	flush(t, o)
	c.set("2027-01-01 00:00:00")
	o.Logger().Infof("after")
	flush(t, o)
	o.Close()
	if got := read(t, filepath.Join(dir, "2026-12-31-1.log.gz")); got != "[23:59:59] [Server thread/INFO]: before\n" {
		t.Errorf("archive holds %q", got)
	}
	if got := read(t, filepath.Join(dir, "latest.log")); got != "[00:00:00] [Server thread/INFO]: after\n" {
		t.Errorf("latest.log holds %q", got)
	}
}

func TestSecondServerLeavesTheLogOfTheFirstInPlace(t *testing.T) {
	dir := t.TempDir()
	c := newClock("2026-12-31 23:59:58")
	first := start(t, dir, io.Discard, false, c)
	first.Logger().Infof("one")
	flush(t, first)
	second := start(t, dir, io.Discard, false, c)
	second.Logger().Infof("two")
	flush(t, second)
	first.Logger().Infof("three")
	flush(t, first)
	if got, want := read(t, filepath.Join(dir, "latest.log")), "[23:59:58] [Server thread/INFO]: one\n[23:59:58] [Server thread/INFO]: two\n[23:59:58] [Server thread/INFO]: three\n"; got != want {
		t.Errorf("latest.log holds %q, want %q", got, want)
	}
	second.Close()
	first.Close()
	third := start(t, dir, io.Discard, false, c)
	third.Logger().Infof("four")
	flush(t, third)
	third.Close()
	if got := read(t, filepath.Join(dir, "latest.log")); got != "[23:59:58] [Server thread/INFO]: four\n" {
		t.Errorf("after both have ended latest.log holds %q", got)
	}
}

func TestOldestArchivesOfADayAreRemoved(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []int{1, 2, 3, 500, keptPerDay + 1} {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("2026-12-27-%d.log.gz", n)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	latest := filepath.Join(dir, "latest.log")
	if err := os.WriteFile(latest, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &archive{dir: dir}
	if err := a.take(latest, "2026-12-27"); err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-12-27-1001.log.gz", "2026-12-27-1002.log", "2026-12-27-3.log.gz", "2026-12-27-500.log.gz"}
	if got := names(t, dir); !slices.Equal(got, want) {
		t.Fatalf("files %q, want %q", got, want)
	}
}

func TestUnusableDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "logs")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(file, io.Discard, false); err == nil {
		t.Fatal("no error")
	}
}

func TestConsoleOnly(t *testing.T) {
	var console buffer
	o := start(t, "", &console, false, newClock("2026-12-27 10:00:00"))
	o.Logger().Infof("hello")
	o.Close()
	if got := console.String(); got != "[10:00:00 INFO]: hello\n" {
		t.Fatalf("%q", got)
	}
}

type stuckConsole struct {
	entered chan struct{}
	leave   chan struct{}
	once    sync.Once
	buffer
}

func (s *stuckConsole) Write(p []byte) (int, error) {
	s.once.Do(func() { close(s.entered) })
	<-s.leave
	return s.buffer.Write(p)
}

func TestStuckConsoleBlocksNobody(t *testing.T) {
	dir := t.TempDir()
	console := &stuckConsole{entered: make(chan struct{}), leave: make(chan struct{})}
	o := start(t, dir, console, false, newClock("2026-12-27 10:00:00"))
	l := o.Logger()
	l.Infof("first")
	<-console.entered
	line := strings.Repeat("x", 1000)
	const lines = 10_000
	for range lines {
		l.Log(Info, line)
	}
	if o.Flush(10 * time.Millisecond) {
		t.Fatal("flush claims the console is up to date")
	}
	close(console.leave)
	flush(t, o)

	if n := strings.Count(read(t, filepath.Join(dir, "latest.log")), line); n > lines || n == 0 {
		t.Fatalf("%d of %d lines in the file", n, lines)
	}
	shown := strings.Count(console.String(), line)
	missing := 0
	if m := regexp.MustCompile(`(\d+) log messages are missing`).FindStringSubmatch(console.String()); m != nil {
		missing, _ = strconv.Atoi(m[1])
	}
	if shown+missing != lines || len(console.String()) > 2*maxPending {
		t.Fatalf("%d lines shown and %d reported missing of %d", shown, missing, lines)
	}
}

func TestCloseGivesUpOnAStuckConsole(t *testing.T) {
	console := &stuckConsole{entered: make(chan struct{}), leave: make(chan struct{})}
	defer close(console.leave)
	o, err := Open("", console, false)
	if err != nil {
		t.Fatal(err)
	}
	o.Logger().Infof("x")
	began := time.Now()
	o.Close()
	if d := time.Since(began); d > closeTimeout+5*time.Second {
		t.Fatalf("close took %v", d)
	}
}

func TestWriteErrorIsReportedOnce(t *testing.T) {
	var warnings []string
	l := &latestFile{
		path: filepath.Join(t.TempDir(), "missing", "latest.log"),
		now:  time.Now,
		warn: func(format string, args ...any) { warnings = append(warnings, fmt.Sprintf(format, args...)) },
	}
	for range 3 {
		l.write([]byte("x\n"))
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "Cannot write the log file") {
		t.Fatalf("%q", warnings)
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		t.Fatal(err)
	}
	l.write([]byte("back\n"))
	l.close()
	if got := read(t, l.path); got != "back\n" || l.broken {
		t.Fatalf("%q", got)
	}
}

func TestWritingContinuesAfterAFailure(t *testing.T) {
	c := newClock("2026-12-27 23:59:00")
	dir := t.TempDir()
	l := &latestFile{archive: &archive{dir: dir}, path: filepath.Join(dir, "latest.log"), now: c.read, warn: func(string, ...any) {}}
	l.write([]byte("one\ntw")) // as a full disk leaves it
	l.file.Close()
	l.write([]byte("lost\n"))
	l.write([]byte("three\n"))
	if got := read(t, l.path); got != "one\ntw\nthree\n" {
		t.Fatalf("%q", got)
	}
	l.file.Close()
	l.write([]byte("lost\n"))
	c.set("2026-12-28 00:01:00")
	l.write([]byte("four\n"))
	l.close()
	<-l.archive.idle()
	if got := read(t, l.path); got != "four\n" {
		t.Fatalf("latest.log holds %q", got)
	}
	if got := read(t, filepath.Join(dir, "2026-12-27-1.log.gz")); got != "one\ntw\nthree\n" {
		t.Fatalf("the archive holds %q", got)
	}
}

func TestInterruptedCompressionIsRepeated(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "2026-12-01-1.log")
	for name, text := range map[string]string{plain: "all of it", plain + ".gz.tmp": "half"} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := &archive{dir: dir}
	a.compressLeftovers()
	<-a.idle()
	if got := names(t, dir); !slices.Equal(got, []string{"2026-12-01-1.log.gz"}) {
		t.Fatalf("files %q", got)
	}
	if got := read(t, plain+".gz"); got != "all of it" {
		t.Fatalf("%q", got)
	}
	if err := compress(plain); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestLinesOfOneGoroutineStayInOrder(t *testing.T) {
	var console buffer
	o := start(t, t.TempDir(), &console, false, newClock("2026-12-27 10:00:00"))
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Go(func() {
			for i := range 2000 {
				o.Logger().Infof("%d %d", g, i)
			}
		})
	}
	wg.Wait()
	flush(t, o)
	var next [4]int
	for line := range strings.Lines(console.String()) {
		var g, i int
		if _, err := fmt.Sscanf(line, "[10:00:00 INFO]: %d %d", &g, &i); err != nil {
			t.Fatal(err)
		}
		if i != next[g] {
			t.Fatalf("goroutine %d: line %d came after %d", g, i, next[g])
		}
		next[g]++
	}
	if next != [4]int{2000, 2000, 2000, 2000} {
		t.Fatal(next)
	}
}

func TestLogDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector empties pools at random")
	}
	o := start(t, t.TempDir(), io.Discard, true, newClock("2026-12-27 10:00:00"))
	l := o.Logger().Named("Plugin")
	for range 2000 {
		l.Log(Warn, "a message with ünicode")
	}
	flush(t, o)
	if n := testing.AllocsPerRun(2000, func() { l.Log(Warn, "a message with ünicode") }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func BenchmarkLog(b *testing.B) {
	o, err := Open(b.TempDir(), io.Discard, true)
	if err != nil {
		b.Fatal(err)
	}
	defer o.Close()
	l := o.Logger()
	b.ReportAllocs()
	for b.Loop() {
		l.Log(Info, "Player moved too quickly! 12.0,0.0,3.5")
	}
}

func TestSomebodyDecidesAboutLines(t *testing.T) {
	var console buffer
	o := start(t, "", &console, false, newClock("2026-12-27 10:00:00"))
	l := o.Logger()
	var asked []Line
	o.Ask(func(line Line) bool { asked = append(asked, line); return true })
	l.Infof("one §asecret")
	l.Named("Vault").Warnf("two")
	l.Heard().Infof("from a plugin")
	l.Infof("three")
	if want := []Line{{0, Info, "Server thread", "", "one §asecret"}, {1, Warn, "Server thread", "Vault", "two"}, {2, Info, "Server thread", "", "three"}}; !slices.Equal(asked, want) {
		t.Fatalf("%+v", asked)
	}
	o.Answer(0, false)
	o.Answer(1, true)
	o.Answer(2, true)
	l.Infof("four")
	o.Ask(nil)
	o.Answer(3, false) // too late
	l.Infof("five")
	flush(t, o)
	want := "[10:00:00 INFO]: from a plugin\n[10:00:00 WARN]: [Vault] two\n[10:00:00 INFO]: three\n[10:00:00 INFO]: four\n[10:00:00 INFO]: five\n"
	if got := console.String(); got != want || len(asked) != 4 {
		t.Fatalf("%q after %d questions", got, len(asked))
	}
}

func TestNobodyWaitsForeverForAnAnswer(t *testing.T) {
	var console buffer
	o := start(t, "", &console, false, newClock("2026-12-27 10:00:00"))
	o.gate.wait = 20 * time.Millisecond
	l := o.Logger()
	asked := make(chan uint64, 100)
	o.Ask(func(line Line) bool { asked <- line.Number; return true })
	l.Infof("one")
	for deadline := time.Now().Add(30 * time.Second); !strings.Contains(console.String(), "one"); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the line never comes")
		}
	}
	l.Infof("two")
	if len(asked) != 1 {
		t.Fatal("asked somebody who does not answer")
	}
	o.Answer(0, false)
	l.Infof("three")
	if len(asked) != 2 {
		t.Fatal("did not ask again after an answer")
	}
	if !o.Flush(30 * time.Second) {
		t.Fatal("flush timed out")
	}
	if got := console.String(); got != "[10:00:00 INFO]: one\n[10:00:00 INFO]: two\n[10:00:00 INFO]: three\n" {
		t.Fatalf("%q", got)
	}
}

// TestSlowAnswers: somebody who needs a while for every line must not keep the later ones back for the sum of all that.
func TestSlowAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var console buffer
		o := start(t, "", &console, false, newClock("2026-12-27 10:00:00"))
		l := o.Logger()
		asked := make(chan uint64, 1000)
		o.Ask(func(line Line) bool { asked <- line.Number; return true })
		go func() {
			for number := range asked {
				time.Sleep(time.Second)
				o.Answer(number, true)
			}
		}()
		for range 100 {
			l.Infof("start")
		}
		l.Infof("Done")
		time.Sleep(patience + time.Second/2) // in the middle of an answer
		if !strings.Contains(console.String(), "Done") {
			t.Error("the last line is still held back")
		}
		questions := len(asked)
		l.Infof("one more")
		synctest.Wait()
		if len(asked) != questions || !strings.Contains(console.String(), "one more") {
			t.Error("asked again before the old questions had an answer")
		}
		time.Sleep(2 * time.Minute)
		l.Infof("last")
		synctest.Wait()
		if strings.Contains(console.String(), "last") {
			t.Error("did not ask again after all answers")
		}
		time.Sleep(2 * time.Second)
		if !strings.Contains(console.String(), "last") {
			t.Error("the answer did not count")
		}
		close(asked)
	})
}
