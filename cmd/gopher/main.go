package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/platform/buildinfo"
	_ "golang.org/x/crypto/x509roots/fallback" // for small systems and containers without certificates
)

const (
	exitOK     = 0
	exitFailed = 1
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// stopSignals tell the process to stop. Those that it was started to ignore stay ignored, as with nohup.
// Windows reports a closed console as SIGTERM.
func stopSignals() []os.Signal {
	return slices.DeleteFunc([]os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}, signal.Ignored)
}

// untilInterrupted ends when the system or the operator tells the process to stop.
func untilInterrupted() (context.Context, context.CancelFunc) {
	signal.Ignore(syscall.SIGPIPE) // a panel that goes away must not take the server with it
	return signal.NotifyContext(context.Background(), stopSignals()...)
}

func run(args []string, out, problems io.Writer) int {
	line, err := cli.Parse(args)
	if err == nil {
		err = versionOfPanel(&line)
	}
	if err != nil {
		fmt.Fprintf(problems, "gopher: %v\nUse gopher --help to see all options.\n", err)
		return exitFailed
	}
	switch line.Action {
	case cli.Help:
		fmt.Fprint(out, cli.Usage())
	case cli.Version:
		fmt.Fprintf(out, "gopher %s (Minecraft %s)\n", buildinfo.String(), supported())
	case cli.Provision:
		return prepare(line, problems)
	case cli.Update:
		return renew(line, out, problems)
	default:
		code, again := start(line)
		if again && code == exitOK {
			return startAgain(args, problems)
		}
		return code
	}
	return exitOK
}
