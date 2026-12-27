//go:build unix

package main

import (
	"os"
	"os/exec"
	"syscall"
)

var signalNames = []string{"SIGINT", "SIGTERM"}

func apart(*exec.Cmd) {}

func send(p *os.Process, name string) error {
	if name == "SIGINT" {
		return p.Signal(syscall.SIGINT)
	}
	return p.Signal(syscall.SIGTERM)
}
