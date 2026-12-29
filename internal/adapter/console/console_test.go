package console

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const childVariable = "GOPHER_CONSOLE_TEST"

func TestMain(m *testing.M) {
	if os.Getenv(childVariable) != "" {
		child()
		return
	}
	os.Exit(m.Run())
}

// child is a server that only echoes. The tests run it in a real terminal.
func child() {
	interrupted := make(chan struct{})
	o := Options{In: os.Stdin, Out: os.Stdout, NoEditor: os.Getenv(childVariable) == "plain", Interrupt: func() { close(interrupted) }}
	c := Open(o)
	c.Complete(func(string) []string { return []string{"가나다"} })
	fmt.Fprintf(c, "ready colour=%v\n", c.Colour())
	for {
		select {
		case line := <-c.Lines():
			fmt.Fprintf(c, "got %q\n", line)
			if line == "again" {
				_ = c.Close()
				c.Release()
				c = Open(o)
				fmt.Fprintln(c, "ready again")
			}
			if line == "stop" {
				_ = c.Close()
				fmt.Println("closed")
				return
			}
		case <-interrupted:
			fmt.Fprintln(c, "interrupted")
			_ = c.Close()
			os.Exit(3)
		}
	}
}

func readAll(t *testing.T, c *Console) []string {
	t.Helper()
	var got []string
	timeout := time.After(20 * time.Second)
	for {
		select {
		case line, ok := <-c.Lines():
			if !ok {
				return got
			}
			got = append(got, line)
		case <-timeout:
			t.Fatalf("the input does not end after %q", got)
		}
	}
}

func openPipe(t *testing.T, o Options) (*Console, *os.File, *bytes.Buffer) {
	t.Helper()
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	screen, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	var shown bytes.Buffer
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		_, _ = io.Copy(&shown, screen)
	}()
	o.In, o.Out = in, out
	c := Open(o)
	t.Cleanup(func() {
		for _, f := range []*os.File{keys, in, out} {
			_ = f.Close()
		}
		<-copied
		_ = screen.Close()
	})
	return c, keys, &shown
}

func TestPipe(t *testing.T) {
	c, in, _ := openPipe(t, Options{})
	if c.Colour() {
		t.Error("colours in a pipe")
	}
	long := strings.Repeat("x", longestLine+100)
	go func() {
		_, _ = io.WriteString(in, "say hi\r\n\n"+long+"\nsay 한글\nbad \xff\nstop")
		_ = in.Close()
	}()
	got := readAll(t, c)
	if len(got) != 6 || got[0] != "say hi" || got[1] != "" || len(got[2]) > longestLine || got[3] != "say 한글" || got[4] != "bad \ufffd" || got[5] != "stop" {
		t.Errorf("got %.80q", got)
	}
	if _, err := io.WriteString(c, "still running\n"); err != nil {
		t.Error(err)
	}
	if err := c.Close(); err != nil {
		t.Error(err)
	}
	if err := c.Close(); err != nil {
		t.Error(err)
	}
}

func TestByteOrderMark(t *testing.T) {
	c, in, _ := openPipe(t, Options{})
	in.WriteString("\uFEFFlist\n\uFEFFstop")
	in.Close()
	if got := readAll(t, c); !slices.Equal(got, []string{"list", "stop"}) {
		t.Errorf("read %q", got)
	}
}

func TestColourCanBeForced(t *testing.T) {
	on := true
	if c, _, _ := openPipe(t, Options{Colour: &on}); !c.Colour() {
		t.Error("no colours")
	}
}

func TestNoInput(t *testing.T) {
	c, in, _ := openPipe(t, Options{NoInput: true})
	_, _ = io.WriteString(in, "stop\n")
	if got := readAll(t, c); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

type blocked struct{ released chan struct{} }

func (b blocked) Write(p []byte) (int, error) {
	<-b.released
	return len(p), nil
}

func TestCloseDoesNotWaitForAPanel(t *testing.T) {
	out := blocked{make(chan struct{})}
	defer close(out.released)
	c := newConsole(out, nil)
	go func() { _, _ = c.Write([]byte("line\n")) }()
	time.Sleep(20 * time.Millisecond)
	start := time.Now()
	if err := c.Close(); err != nil || time.Since(start) > time.Second {
		t.Errorf("got %v after %v", err, time.Since(start))
	}
}

func TestCloseRestoresATerminalThatTakesNoOutput(t *testing.T) {
	out := blocked{make(chan struct{})}
	defer close(out.released)
	c := newConsole(out, nil)
	c.columns = func() int { return usualColumns }
	c.editor = &editor{}
	restored := false
	c.restore = append(c.restore, func() { restored = true })
	go func() { _, _ = c.Write([]byte("line\n")) }()
	time.Sleep(20 * time.Millisecond)
	if err := c.Close(); err == nil || !restored {
		t.Errorf("got %v, restored: %v", err, restored)
	}
}

func TestTheEndOfTheFileIsAKeyInATerminal(t *testing.T) {
	c := newConsole(io.Discard, nil)
	in := &chunks{parts: []string{"one\n", "", "two\n"}}
	go c.readLines(in, true)
	if a, b := <-c.Lines(), <-c.Lines(); a != "one" || b != "two" {
		t.Errorf("got %q and %q", a, b)
	}
	_ = c.Close()
	readAll(t, c)
}

// chunks ends the file for each empty part and after the last one.
type chunks struct{ parts []string }

func (c *chunks) Read(p []byte) (int, error) {
	if len(c.parts) == 0 {
		return 0, io.EOF
	}
	n := copy(p, c.parts[0])
	c.parts = c.parts[1:]
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

// session is a child in a terminal of the operating system.
type session struct {
	t      *testing.T
	in     io.Writer
	output chan string
	seen   string
	wait   func() int
}

func (s *session) expect(text string) {
	s.t.Helper()
	timeout := time.After(30 * time.Second)
	for !strings.Contains(s.seen, text) {
		select {
		case part, ok := <-s.output:
			if !ok {
				s.t.Fatalf("the terminal closed before %q, output %q", text, s.seen)
			}
			s.seen += part
		case <-timeout:
			s.t.Fatalf("no %q in %q", text, s.seen)
		}
	}
	_, s.seen, _ = strings.Cut(s.seen, text)
}

func (s *session) enter(text string) {
	s.t.Helper()
	if _, err := io.WriteString(s.in, text); err != nil {
		s.t.Fatal(err)
	}
}

func (s *session) stream(r io.Reader) {
	s.output = make(chan string, 1000)
	go func() {
		defer close(s.output)
		b := make([]byte, 4096)
		for {
			n, err := r.Read(b)
			s.output <- string(b[:n])
			if err != nil {
				return
			}
		}
	}()
}

func TestTerminal(t *testing.T) {
	s := start(t, "editor", 100)
	s.expect("ready colour=true")
	s.enter("say 한글" + left + "x" + end + "!\r")
	s.expect(`got "say 한x글!"`)
	s.enter("\t")
	s.expect("가나다")
	s.enter("\r")
	s.expect(`got "가나다 "`)
	s.enter("\x1a\x04" + up + up + "\r") // neither Ctrl+Z nor Ctrl+D ends the input
	s.expect(`got "say 한x글!"`)
	s.enter("stop\r")
	s.expect("closed")
	if code := s.wait(); code != 0 {
		t.Errorf("exit code %d", code)
	}
}

// TestRelease has a second console read what comes after the first one, as the server does that follows a restart.
func TestRelease(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the next program replaces the process here")
	}
	for _, mode := range []string{"editor", "plain"} {
		s := start(t, mode, 100)
		s.expect("ready")
		s.enter("again\r")
		s.expect("ready again")
		s.enter("list\r")
		s.expect(`got "list"`)
		s.enter("stop\r")
		s.expect("closed")
		if code := s.wait(); code != 0 {
			t.Errorf("exit code %d", code)
		}
	}
	c, keys, _ := openPipe(t, Options{})
	begun := time.Now()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c.Release()
	if took := time.Since(begun); took >= closeTimeout {
		t.Errorf("a pipe is still being read after %v", took)
	}
	if _, err := keys.WriteString("list\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := bufio.NewReader(c.in).ReadString('\n'); err != nil || got != "list\n" {
		t.Errorf("the next one reads %q, %v", got, err)
	}
}

func TestInterruptInTheEditor(t *testing.T) {
	s := start(t, "editor", 100)
	s.expect("ready")
	s.enter("half a line\x03")
	s.expect("interrupted")
	if code := s.wait(); code != 3 {
		t.Errorf("exit code %d", code)
	}
}

func TestPlainTerminal(t *testing.T) {
	s := start(t, "plain", 100)
	s.expect("ready colour=true")
	s.enter("say 한글\r")
	s.expect(`got "say 한글"`)
	s.enter("stop\r")
	s.expect("closed")
	if code := s.wait(); code != 0 {
		t.Errorf("exit code %d", code)
	}
}

func TestTerminalWithoutSize(t *testing.T) {
	if !canHaveNoSize {
		t.Skip("terminals always have a size here")
	}
	s := start(t, "editor", 0)
	s.expect("ready colour=true\r\n")
	s.enter("stop\r")
	s.expect("closed")
	if strings.Contains(s.seen, prompt) || s.wait() != 0 {
		t.Errorf("got %q", s.seen)
	}
}
