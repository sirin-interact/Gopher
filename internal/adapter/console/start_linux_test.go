package console

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

const canHaveNoSize = true

func start(t *testing.T, mode string, columns int) *session {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	check(err)
	number, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	check(err)
	check(unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0))
	rows := uint16(30)
	if columns == 0 {
		rows = 0
	}
	check(unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: rows, Col: uint16(columns)}))
	terminal, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	check(err)
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), childVariable+"="+mode, "TERM=xterm")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	check(cmd.Start())
	check(terminal.Close())
	s := &session{t: t, in: master}
	s.stream(master)
	s.wait = func() int {
		_ = cmd.Wait()
		return cmd.ProcessState.ExitCode()
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = master.Close()
		for range s.output {
		}
	})
	return s
}

func TestResize(t *testing.T) {
	s := start(t, "editor", 100)
	s.expect("ready")
	s.enter(strings.Repeat("a", 60) + "b")
	s.expect("ab")
	if err := unix.IoctlSetWinsize(int(s.in.(*os.File).Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 30, Col: 20}); err != nil {
		t.Fatal(err)
	}
	s.enter("c")
	s.expect(eraseLine + prompt + strings.Repeat("a", 15) + "bc")
	s.enter("\r")
	s.expect("abc\"")
}
