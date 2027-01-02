package proc

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

const siblings = 16 // children that the "parent" starts at once

func TestMain(m *testing.M) {
	switch os.Getenv("PROC_TEST_ROLE") {
	case "":
		os.Exit(m.Run())
	case "echo":
		fmt.Println(strings.Join(os.Args[1:], "|"))
		fmt.Fprintln(os.Stderr, "to stderr")
		os.Exit(7)
	case "reader":
		io.Copy(io.Discard, os.Stdin)
		os.Exit(3)
	case "ready":
		fmt.Println("ready")
		fallthrough
	case "sleeper":
		time.Sleep(time.Hour)
	case "leaver":
		c := exec.Command(os.Args[0])
		c.Env, c.Stdout = append(os.Environ(), "PROC_TEST_ROLE=sleeper"), os.Stdout
		if err := c.Start(); err != nil {
			panic(err)
		}
		fmt.Println(c.Process.Pid)
		os.Exit(9)
	case "parent":
		for range siblings {
			go func() {
				p, err := Start(self("sleeper"))
				if err != nil {
					panic(err)
				}
				fmt.Println(p.PID())
			}()
		}
		time.Sleep(time.Hour)
	}
}

func self(role string, args ...string) Command {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return Command{Path: exe, Args: args, Env: append(os.Environ(), "PROC_TEST_ROLE="+role)}
}

func wait(t *testing.T, p *Process) Exit {
	t.Helper()
	select {
	case <-p.Done():
	case <-time.After(30 * time.Second):
		p.Kill()
		t.Fatal("child did not end")
	}
	return p.Exit()
}

func TestOutputAndExitCode(t *testing.T) {
	c := self("echo", "a b", "한글", `quo"te`)
	var out, errs bytes.Buffer
	c.Stdout, c.Stderr = &out, &errs
	p, err := Start(c)
	if err != nil {
		t.Fatal(err)
	}
	if e := wait(t, p); e.Code != 7 || e.Killed || e.OutOfMemory() || e.String() != "exit code 7" {
		t.Fatalf("%+v %s", e, e)
	}
	if got := strings.TrimSpace(out.String()); got != `a b|한글|quo"te` {
		t.Fatalf("%q", got)
	}
	if strings.TrimSpace(errs.String()) != "to stderr" {
		t.Fatalf("%q", errs.String())
	}
	if err := p.Degraded(); err != nil {
		t.Log("degraded:", err)
	}
}

func TestInputStaysOpenUntilClosed(t *testing.T) {
	p, err := Start(self("reader"))
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.Done():
		t.Fatal("child saw the end of its input:", p.Exit())
	case <-time.After(300 * time.Millisecond):
	}
	if err := p.CloseInput(); err != nil {
		t.Fatal(err)
	}
	if e := wait(t, p); e.Code != 3 {
		t.Fatal(e)
	}
	if err := p.CloseInput(); err != nil {
		t.Fatal("close after the end:", err)
	}
}

func TestKill(t *testing.T) {
	p, err := Start(self("sleeper"))
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := p.Kill(); err != nil {
			t.Fatal(err)
		}
	}
	if e := wait(t, p); !e.Killed || e.String() != "killed" || e.OutOfMemory() {
		t.Fatalf("%+v", e)
	}
	if err := p.Kill(); err != nil {
		t.Fatal("kill after the end:", err)
	}
}

// TestEndBeforeTheKill: why a child has ended by itself is not lost when somebody wants to end it at the same moment.
func TestEndBeforeTheKill(t *testing.T) {
	p, err := Start(self("echo"))
	if err != nil {
		t.Fatal(err)
	}
	p.killed.Store(true) // as Kill does before the system tells it that it is too late
	if e := wait(t, p); e.Killed || e.String() != "exit code 7" {
		t.Fatalf("%+v", e)
	}
}

// TestKillAfterTheEnd kills a child that has ended while its own child still holds the output open.
func TestKillAfterTheEnd(t *testing.T) {
	r, w := io.Pipe()
	c := self("leaver")
	c.Stdout = w
	p, err := Start(c)
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	go io.Copy(io.Discard, r)
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	if grandchild, err := os.FindProcess(pid); err == nil {
		defer grandchild.Kill()
	}
	for alive(p.PID()) {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if err := p.Kill(); err != nil {
		t.Fatal(err)
	}
	if e := wait(t, p); e.Killed || e.Code != 9 {
		t.Fatalf("%+v", e)
	}
}

func TestMissingProgram(t *testing.T) {
	if _, err := Start(Command{Path: "no-such-program"}); err == nil || !strings.Contains(err.Error(), "no-such-program") {
		t.Fatal(err)
	}
}

func TestChildDiesWithItsParent(t *testing.T) {
	c := self("parent")
	r, w := io.Pipe()
	c.Stdout = w
	parent, err := Start(c)
	if err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewReader(r)
	var children [siblings]int
	for i := range children {
		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if children[i], err = strconv.Atoi(strings.TrimSpace(line)); err != nil {
			t.Fatal(err)
		}
		if !alive(children[i]) {
			t.Fatal("grandchild is not running")
		}
	}
	go io.Copy(io.Discard, r)
	parent.Kill()
	start := time.Now()
	for _, child := range children {
		for alive(child) {
			if time.Since(start) > 10*time.Second {
				t.Fatal("grandchild outlived its parent")
			}
			time.Sleep(time.Millisecond)
		}
	}
	t.Log("ended after", time.Since(start))
	<-parent.Done()
}

// TestAsked tells a shutdown from a crash, of which 134 is that of Java, and from the memory killer.
func TestAsked(t *testing.T) {
	for code, want := range map[int]bool{0: false, 1: false, 129: true, 130: true, 134: false, 137: false, 143: true} {
		if got := (Exit{Code: code}).Asked(); got != want {
			t.Errorf("%d: got %v", code, got)
		}
	}
	if (Exit{Code: 143, Killed: true}).Asked() {
		t.Error("nobody else has asked for an end by Kill")
	}
}

func TestOutOfMemory(t *testing.T) {
	if e := (Exit{Code: 137, Signal: "killed"}); !e.OutOfMemory() || !strings.Contains(e.String(), "memory") {
		t.Fatal(e)
	}
}
