package main

import (
	"fmt"
	"io"
	"os"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/platform/buildinfo"
)

const minecraft = "26.4.1"

const (
	exitOK     = 0
	exitFailed = 1
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, problems io.Writer) int {
	line, err := cli.Parse(args)
	if err != nil {
		fmt.Fprintf(problems, "gopher: %v\nUse gopher --help to see all options.\n", err)
		return exitFailed
	}
	switch line.Action {
	case cli.Help:
		fmt.Fprint(out, cli.Usage())
	case cli.Version:
		fmt.Fprintf(out, "gopher %s (Minecraft %s)\n", buildinfo.String(), minecraft)
	case cli.Provision:
		fmt.Fprintln(problems, "gopher: this build cannot prepare game data yet")
		return exitFailed
	default:
		return start(line)
	}
	return exitOK
}
