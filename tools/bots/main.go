// Command bots joins a server with many players that walk, watch each other, chat, dig, place and click. It fails when the
// server sends any of them something that a vanilla client could not read or would not expect, or leaves out what they wait for.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/session"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "bots:", err)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, arguments []string, output io.Writer) (err error) {
	flags := flag.NewFlagSet("bots", flag.ContinueOnError)
	flags.SetOutput(output)
	var (
		s        = swarm{limit: 30 * time.Second}
		pack     = flags.String("pack", "", "version pack of the server, a .gvp `file` with the .gvpd file beside it")
		accounts = flags.String("accounts", "", "serve a session service for these bots on this `address`; the server must ask it instead of Mojang")
		record   = flags.String("record", "", "write everything the first bot sends and receives to this `file`")
		do       = flags.String("do", strings.Join(namesOf(usualActions()), ","), "what the bots do, separated by commas; they can also "+strings.Join(namesOf(rareActions()), ", "))
		samples  = flags.String("samples", "", "write what all bots have seen so far to this `file` every second, as lines of JSON")
		length   = flags.Duration("time", time.Minute, "how long to play after the last bot has joined")
	)
	flags.StringVar(&s.address, "addr", "127.0.0.1:25565", "address of the server")
	flags.IntVar(&s.count, "count", 1, "number of bots")
	flags.Float64Var(&s.rate, "rate", 20, "logins per second")
	flags.Float64Var(&s.radius, "radius", 48, "how far the bots walk from where they start")
	flags.Float64Var(&s.far, "far", 10000, "blocks between the places where bots leap to, and between the lines along which they explore")
	flags.Float64Var(&s.speed, "speed", 20, "blocks per second of bots that explore")
	flags.BoolVar(&s.lenient, "lenient", false, "accept what real clients put up with, such as chunks outside of a batch, which Paper sends")
	flags.StringVar(&s.prefix, "name", "Bot", "start of the player names")
	view := flags.Int("view", 10, "view distance in chunks")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if *pack == "" || s.count < 1 || s.rate <= 0 || *view < 2 || *view > 32 {
		flags.Usage()
		return errors.New("-pack is required, -count and -rate must be positive, and -view goes from 2 to 32")
	}
	s.view, s.length = int8(*view), *length
	s.limit += time.Duration(s.radius / 2 * float64(time.Second)) // enough to walk from one side to the other
	if s.actions, err = findActions(*do); err != nil {
		return err
	}
	if s.data, err = load(*pack); err != nil {
		return err
	}
	if s.game, err = client.NewGame(s.data); err != nil {
		return err
	}
	if *accounts != "" {
		service, err := session.Start(*accounts)
		if err != nil {
			return err
		}
		defer service.Close()
		s.account = service.Account
	}
	if *record != "" {
		w, err := capture.Create(*record, s.data.Version.Protocol)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, w.Close()) }()
		s.record = w.Record
	}
	if *samples != "" {
		f, err := os.Create(*samples)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, f.Close()) }()
		s.samples = f
	}
	r := s.run(ctx)
	r.print(output)
	return r.err()
}

func load(pack string) (*registry.Data, error) {
	base, ok := strings.CutSuffix(pack, ".gvp")
	if !ok {
		return nil, fmt.Errorf("%s is not a .gvp file", pack)
	}
	return versionpack.Load(versionpack.Options{Pack: pack, Bundle: base + ".gvpd"})
}
