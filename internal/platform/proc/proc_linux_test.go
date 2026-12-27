package proc

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestOOMScore(t *testing.T) {
	c := self("sleeper")
	c.OOMScore = 500
	p, err := Start(c)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Kill()
	if err := p.Degraded(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/oom_score_adj", p.PID()))
	if err != nil || strings.TrimSpace(string(b)) != "500" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestReapLeavesOwnChildrenAlone(t *testing.T) {
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		t.Skip(err)
	}
	defer unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 0, 0, 0, 0)
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() {
		reap(ctx)
		close(stopped)
	}()
	defer func() {
		cancel()
		<-stopped
	}()

	r, w := io.Pipe()
	p, err := Start(Command{Path: "/bin/sh", Args: []string{"-c", "sleep 0.3 & echo $!; exit 5"}, Stdout: w})
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	if e := wait(t, p); e.Code != 5 {
		t.Fatal("exit status was lost:", e)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(fmt.Sprintf("/proc/%d", orphan)); os.IsNotExist(err) {
			return
		}
		if time.Now().After(end) {
			t.Fatal("orphan was not collected")
		}
	}
}
