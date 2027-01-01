package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/console"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"golang.org/x/sys/unix"
)

// TestGivingUpLeavesTheTerminalAsItWas: the shell after a server that hung shows again what is typed, and so does the script that brings it back.
func TestGivingUpLeavesTheTerminalAsItWas(t *testing.T) {
	t.Setenv("TERM", "xterm")
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	number, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err := errors.Join(err, unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0),
		unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 30, Col: 80})); err != nil {
		t.Fatal(err)
	}
	tty, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()
	echoes := func() bool {
		state, err := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS)
		if err != nil {
			t.Fatal(err)
		}
		return state.Lflag&unix.ECHO != 0 && state.Lflag&unix.ISIG != 0
	}
	if !echoes() {
		t.Fatal("a new terminal does not show what is typed")
	}
	screen := console.Open(console.Options{In: tty, Out: tty})
	defer screen.Close()
	if echoes() {
		t.Fatal("the editor is not at work")
	}
	output, err := log.Open("", screen, false)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	s := &site{terminal: &terminal{screen: screen, output: output}, log: output.Logger()}
	s.returning.Store(&comeback{script: filepath.Join(t.TempDir(), "start.sh"), onCrash: true})
	s.running.Store(true)
	s.giveUp(server.ExitCrashed)
	if !echoes() {
		t.Error("the terminal stays in the mode of the editor")
	}
}
