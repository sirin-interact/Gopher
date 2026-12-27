// Command conformance shows recorded packets to the vanilla client. A Java program decodes them with Mojang's own codecs and feeds
// registries and tags into the client's own loader. The jars of the game come from the operator and are never part of this project.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/sirin-interact/gopher/tools/bots/capture"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "conformance:", err)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, arguments []string, output io.Writer) error {
	flags := flag.NewFlagSet("conformance", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.Usage = func() {
		fmt.Fprintln(output, "usage: conformance [options] <capture>...")
		flags.PrintDefaults()
	}
	var g game
	flags.StringVar(&g.version, "version", "26.4.1", "version of the game")
	flags.StringVar(&g.server, "server", "", "official server.jar of that version, as downloaded from Mojang")
	flags.StringVar(&g.mappings, "mappings", "", "Mojang's server mappings, needed for 1.21.11 only")
	flags.StringVar(&g.client, "client", "", "client.jar of that version, for 1.21.11 with official names")
	flags.StringVar(&g.cache, "cache", "", "directory that keeps the unpacked server between runs; default: a temporary one")
	flags.StringVar(&g.java, "java", "", "JDK 25 or later; default: search")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if g.server == "" || g.client == "" || flags.NArg() == 0 {
		flags.Usage()
		return errors.New("-server, -client and at least one capture are required")
	}
	counts := make([]int, flags.NArg())
	for i, path := range flags.Args() {
		_, packets, err := capture.Read(path)
		if err != nil {
			return err
		}
		if counts[i] = len(packets); counts[i] == 0 {
			return fmt.Errorf("%s holds no packets", path)
		}
	}
	p, err := newProbe(ctx, g)
	if err != nil {
		return err
	}
	defer p.close()
	var problems []error
	for i, path := range flags.Args() {
		results, err := p.check(ctx, path)
		if err != nil {
			return errors.Join(append(problems, err)...)
		}
		if err := summarize(output, path, results); err != nil {
			problems = append(problems, err)
		}
		if len(results) != counts[i] {
			problems = append(problems, fmt.Errorf("%s: the client saw %d of %d packets", path, len(results), counts[i]))
		}
	}
	return errors.Join(problems...)
}
