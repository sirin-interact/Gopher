// Command roma runs Java programs.
package main

import (
	"os"

	"github.com/sirin-interact/gopher/roma/launch"
)

func main() { os.Exit(launch.Run(os.Args[1:], os.Stdout, os.Stderr)) }
