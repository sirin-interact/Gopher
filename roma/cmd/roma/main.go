// Command roma runs Java programs.
package main

import (
	"os"

	"github.com/sirin-interact/gopher/roma/launch"
	_ "github.com/sirin-interact/gopher/roma/lib/sqlite" // for System.load
)

func main() { os.Exit(launch.Run(os.Args[1:], os.Stdout, os.Stderr)) }
