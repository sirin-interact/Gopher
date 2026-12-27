package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/platform/buildinfo"
)

const (
	exitOK     = 0
	exitFailed = 1
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// untilInterrupted ends when the system or the operator tells the process to stop. Windows reports a closed console as SIGTERM.
func untilInterrupted() (context.Context, context.CancelFunc) {
	signal.Ignore(syscall.SIGPIPE) // a panel that goes away must not take the server with it
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}

func run(args []string, out, problems io.Writer) int {
	line, err := cli.Parse(args)
	if err != nil {
		fmt.Fprintf(problems, "gopher: %v\nUse gopher --help to see all options.\n", err)
		return exitFailed
	}
	if line.Minecraft != "" {
		if err := checkVersion(line.Minecraft); err != nil {
			fmt.Fprintf(problems, "gopher: %v\n", err)
			return exitFailed
		}
	}
	switch line.Action {
	case cli.Help:
		fmt.Fprint(out, cli.Usage())
	case cli.Version:
		fmt.Fprintf(out, "gopher %s (Minecraft %s)\n", buildinfo.String(), supported())
	case cli.Provision:
		return prepare(line, problems)
	default:
		return start(line)
	}
	return exitOK
}
