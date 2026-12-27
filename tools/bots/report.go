package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// report collects what the bots experience.
type report struct {
	mu         sync.Mutex
	count      int
	joins      []time.Duration
	answers    []time.Duration
	begin, end time.Time
	total      client.Stats
	losses     map[string]int
	actions    map[string]*tally
}

type tally struct {
	done, refused, failed int
	reason                error // of the first failure
}

func newReport(count int) *report {
	return &report{count: count, losses: map[string]int{}, actions: map[string]*tally{}}
}

func (r *report) locked(f func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f()
}

func (r *report) started() { r.locked(func() { r.begin = time.Now() }) }
func (r *report) stopped() { r.locked(func() { r.end = time.Now() }) }

func (r *report) joinedAfter(d time.Duration) { r.locked(func() { r.joins = append(r.joins, d) }) }

func (r *report) answeredAfter(d time.Duration) {
	r.locked(func() { r.answers = append(r.answers, d) })
}

// lost notes that a bot was thrown out or gave up.
func (r *report) lost(err error) { r.locked(func() { r.losses[err.Error()]++ }) }

func (r *report) did(action string, err error) {
	r.locked(func() {
		t := r.actions[action]
		if t == nil {
			t = &tally{}
			r.actions[action] = t
		}
		switch {
		case err == nil:
			t.done++
		case errors.Is(err, client.ErrRefused), errors.Is(err, client.ErrInterrupted):
			t.refused++
		default:
			if t.failed++; t.reason == nil {
				t.reason = err
			}
		}
	})
}

func (r *report) add(s client.Stats) {
	r.locked(func() {
		r.total.Packets += s.Packets
		r.total.Bytes += s.Bytes
		r.total.Chunks += s.Chunks
		r.total.EntityMoves += s.EntityMoves
		r.total.Corrections += s.Corrections
	})
}

func (r *report) print(to io.Writer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := tabwriter.NewWriter(to, 0, 0, 2, ' ', 0)
	defer w.Flush()
	played := max(r.end.Sub(r.begin), time.Millisecond)
	fmt.Fprintf(w, "bots\t%d joined of %d, played for %v\n", len(r.joins), r.count, played.Round(time.Second))
	fmt.Fprintf(w, "login\t%s\n", spread(r.joins))
	fmt.Fprintf(w, "round trip\t%s\n", spread(r.answers))
	if n := float64(len(r.joins)); n > 0 {
		perBot := n * played.Seconds()
		fmt.Fprintf(w, "received\t%.1f KB/s and %.0f packets/s for each bot, %d chunks and %d entity moves in all\n",
			float64(r.total.Bytes)/1000/perBot, float64(r.total.Packets)/perBot, r.total.Chunks, r.total.EntityMoves)
	}
	fmt.Fprintf(w, "corrected\t%d positions\n", r.total.Corrections)
	for _, name := range slices.Sorted(maps.Keys(r.actions)) {
		t := r.actions[name]
		fmt.Fprintf(w, "%s\t%d done, %d refused, %d failed", name, t.done, t.refused, t.failed)
		if t.reason != nil {
			fmt.Fprintf(w, ", the first one: %v", t.reason)
		}
		fmt.Fprintln(w)
	}
	for _, reason := range slices.Sorted(maps.Keys(r.losses)) {
		fmt.Fprintf(w, "lost\t%d: %s\n", r.losses[reason], reason)
	}
}

func spread(d []time.Duration) string {
	if len(d) == 0 {
		return "nothing measured"
	}
	d = slices.Sorted(slices.Values(d))
	at := func(part float64) time.Duration { return d[int(part*float64(len(d)-1))].Round(10 * time.Microsecond) }
	return fmt.Sprintf("p50 %v, p99 %v, max %v", at(0.5), at(0.99), at(1))
}

// err is not nil when a bot was lost or an action failed.
func (r *report) err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var problems []error
	lost := 0
	for _, n := range r.losses {
		lost += n
	}
	if lost > 0 {
		problems = append(problems, fmt.Errorf("lost %d of %d bots", lost, r.count))
	}
	for name, t := range r.actions {
		if t.failed > 0 {
			problems = append(problems, fmt.Errorf("%d of %d attempts to %s failed", t.failed, t.done+t.refused+t.failed, name))
		}
	}
	return errors.Join(problems...)
}
