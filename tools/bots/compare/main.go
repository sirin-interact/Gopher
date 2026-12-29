// Command compare plays the same scenes on two servers and tells what players would notice to be different. Each server needs a flat
// world of the game, and the operators Actor0, Actor1 and so on.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "compare:", err)
		}
		os.Exit(1)
	}
}

// result is what one server has shown, by scene.
type result map[string][]note

func run(ctx context.Context, arguments []string, output io.Writer) error {
	flags := flag.NewFlagSet("compare", flag.ContinueOnError)
	flags.SetOutput(output)
	pack := flags.String("pack", "", "version pack of the servers, a .gvp `file` with the .gvpd file beside it")
	only := flags.String("scenes", "", "play only the scenes whose names match this `pattern`")
	lanes := flags.Int("players", 4, "`number` of scenes that are played at the same time")
	trace := flags.Bool("trace", false, "print every packet that the scenes see")
	keep := flags.String("keep", "", "write what the first server shows to this `file`, or take it from there when only one address is given")
	flags.Usage = func() {
		fmt.Fprintln(output, "usage: compare [flags] model-address other-address")
		flags.PrintDefaults()
	}
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	base, ok := strings.CutSuffix(*pack, ".gvp")
	match, err := regexp.Compile(*only)
	if !ok || err != nil || flags.NArg() == 0 || flags.NArg() > 2 || *lanes < 1 {
		flags.Usage()
		return errors.Join(errors.New("needs a pack and the addresses of two servers"), err)
	}
	data, err := versionpack.Load(versionpack.Options{Pack: *pack, Bundle: base + ".gvpd"})
	if err != nil {
		return err
	}
	game, err := client.NewGame(data)
	if err != nil {
		return err
	}
	results := make([]result, flags.NArg())
	problems := make([]error, flags.NArg())
	var all sync.WaitGroup
	for i, address := range flags.Args() {
		all.Go(func() {
			t := theater{enter: func(lane int) (*stage, error) { return open(ctx, data, game, address, lane) }, seen: result{}}
			if *trace {
				t.output = output
			}
			problems[i] = t.perform(match, *lanes)
			results[i] = t.seen
		})
	}
	all.Wait()
	if err := errors.Join(problems...); err != nil {
		return err
	}
	if *keep != "" && len(results) == 2 {
		b, err := json.MarshalIndent(results[0], "", "\t")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*keep, b, 0o644); err != nil {
			return err
		}
	}
	if len(results) == 1 {
		if *keep == "" {
			return nil
		}
		b, err := os.ReadFile(*keep)
		if err != nil {
			return err
		}
		var model result
		if err := json.Unmarshal(b, &model); err != nil {
			return fmt.Errorf("%s: %w", *keep, err)
		}
		results = []result{model, results[0]}
	}
	differ := 0
	for _, c := range scenes {
		if notes, played := results[1][c.name]; played {
			lines := differences(results[0][c.name], notes)
			if len(lines) == 0 {
				fmt.Fprintf(output, "same    %s (%d)\n", c.name, len(notes))
				continue
			}
			differ++
			fmt.Fprintf(output, "differs %s\n  ! %s\n", c.name, strings.Join(lines, "\n  ! "))
		}
	}
	if differ > 0 {
		return fmt.Errorf("%d scenes differ", differ)
	}
	return nil
}

// theater plays the scenes on one server.
type theater struct {
	enter  func(lane int) (*stage, error)
	output io.Writer // of the packets, nil for none

	mu   sync.Mutex
	next int
	seen result
}

func (t *theater) perform(match *regexp.Regexp, lanes int) error {
	problems := make([]error, lanes)
	var all sync.WaitGroup
	for lane := range lanes {
		all.Go(func() { problems[lane] = t.act(match, lane) })
	}
	all.Wait()
	return errors.Join(problems...)
}

// take returns the next scene for a player.
func (t *theater) take(match *regexp.Regexp) (scene, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.next < len(scenes) {
		c := scenes[t.next]
		if t.next++; match.MatchString(c.name) {
			return c, true
		}
	}
	return scene{}, false
}

func (t *theater) act(match *regexp.Regexp, lane int) (err error) {
	var s *stage
	defer func() {
		if s != nil {
			s.Close()
		}
	}()
	for {
		c, more := t.take(match)
		if !more {
			return nil
		}
		if s == nil || s.Err() != nil {
			if s, err = t.enter(lane); err != nil {
				return err
			}
			if lane == 0 {
				s.do(rules...)
			}
		}
		notes, err := s.play(c.play)
		if err != nil {
			if s.ctx.Err() != nil {
				return err
			}
			notes = append(notes, note{Name: "failure", Text: err.Error()})
		}
		t.mu.Lock()
		t.seen[c.name] = notes
		if t.output != nil {
			fmt.Fprintf(t.output, "== %s on %s\n", c.name, s.address)
			for _, e := range s.seen() {
				fmt.Fprintf(t.output, "%5.0f %s\n", e.tick(), e)
			}
			for _, n := range notes {
				fmt.Fprintf(t.output, "      -> %s\n", n)
			}
		}
		t.mu.Unlock()
	}
}

func (n note) String() string {
	if n.Text != "" {
		return n.Name + ": " + n.Text
	}
	return fmt.Sprintf("%s: %.4g", n.Name, n.Value)
}

// differences compares the notes of a scene by name.
func differences(model, other []note) (lines []string) {
	left := map[string]note{}
	for _, n := range other {
		left[n.Name] = n
	}
	for _, m := range model {
		n, ok := left[m.Name]
		delete(left, m.Name)
		switch {
		case !ok:
			lines = append(lines, m.String()+", missing on the other")
		case m.Text != n.Text:
			lines = append(lines, fmt.Sprintf("%s: %q, on the other %q", m.Name, m.Text, n.Text))
		case math.IsNaN(m.Value) != math.IsNaN(n.Value), math.Abs(m.Value-n.Value) > m.Give+1e-6:
			lines = append(lines, fmt.Sprintf("%s: %.4g, on the other %.4g", m.Name, m.Value, n.Value))
		}
	}
	for _, n := range other {
		if _, extra := left[n.Name]; extra {
			lines = append(lines, n.String()+", only on the other")
		}
	}
	return lines
}
