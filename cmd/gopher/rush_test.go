package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestRush: many players come and go while a plugin and the server talk to them at the same time, and while some handlers for their
// packets are slow, fail or hang. Nothing gets lost or changes places, and nobody waits for a handler of somebody else.
func TestRush(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) { testRush(t, version) })
	}
}

func testRush(t *testing.T, version string) {
	const players, visits, steps = 50, 3, 100
	e := snooping(t, version, "", "max-players=100\n")
	e.command("snoop rush")
	e.says("The rush begins")
	kinds := []string{"Slow", "Failing", "Quick", "Listening", "Talking"}
	var jobs sync.WaitGroup
	for i := range players {
		name := fmt.Sprint(kinds[i%len(kinds)], i)
		if i == 0 {
			name = "Hanging"
		}
		jobs.Go(func() {
			for range visits {
				if err := e.visits(name, steps); err != nil {
					t.Errorf("%s: %v", name, err)
					return
				}
			}
		})
	}
	jobs.Wait()
	e.command("list")
	e.says("players online")
	if complaint := regexp.MustCompile(`(?:WARN|ERROR)\]: .*(?:\[SnoopPlugin\]|A network thread|A packet).*`).FindString(e.output()); complaint != "" {
		t.Error(complaint)
	}
	e.command("stop")
	e.wantEnd(exitOK)
}

var step = []byte("step ")

// visits listens to the plugin until it has counted this far, talks back and leaves without a word.
func (e *insider) visits(name string, steps int) error {
	names := e.kit.data.Packets["play.clientbound"]
	var next atomic.Int64
	wrong := make(chan string, 1)
	b, err := e.dial(client.Options{Name: name, Lenient: true, View: 3, Record: func(state string, clientbound bool, content []byte) {
		r := wire.NewReader(content)
		if id := int(r.VarInt()); state != "play" || !clientbound || id < 0 || id >= len(names) || names[id] != "system_chat" {
			return
		}
		_, number, ok := bytes.Cut(content, step)
		if !ok {
			return
		}
		end := 0
		for end < len(number) && number[end] >= '0' && number[end] <= '9' {
			end++
		}
		if got, _ := strconv.ParseInt(string(number[:end]), 10, 64); got != next.Load() {
			select {
			case wrong <- fmt.Sprintf("step %d came instead of %d", got, next.Load()):
			default:
			}
		}
		next.Add(1)
	}})
	if err != nil {
		return err
	}
	defer b.Close()
	limit := time.After(patience)
	for said := 0; next.Load() < int64(steps); said++ {
		if err := b.Message("snoop:step", strconv.AppendInt(nil, int64(said), 10)); err != nil {
			return err
		}
		select {
		case <-time.After(10 * time.Millisecond):
		case <-b.Done():
			return b.Err()
		case <-limit:
			return fmt.Errorf("only %d steps came", next.Load())
		}
	}
	select {
	case w := <-wrong:
		return fmt.Errorf("%s", w)
	default:
		return nil
	}
}

// TestHangingHandler: a handler that never returns takes a network thread away for good, so the plugins have to start again.
func TestHangingHandler(t *testing.T) {
	e := snooping(t, newest(), "", "", "GOPHER_WATCHDOG=6s")
	e.alice, e.toAlice = e.enter("Alice")
	e.command("snoop hang Alice")
	e.says("The handler hangs from now on")
	e.says("A plugin that looks at packets has not returned for")
	e.expect(regexp.MustCompile(`A plugin that looks at packets has not returned for \d+ seconds\. Ending the plugin host`), patience)
	e.expect(regexp.MustCompile(`The plugins are back after .*`), startLimit)
	e.bob, e.toBob = e.enter("Bob")
	e.command("snoop hang Bob")
	e.says("The handler hangs from now on")
	e.command("stop")
	e.wantEnd(exitOK)
}
