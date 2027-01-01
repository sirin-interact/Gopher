package main

import (
	"context"
	"encoding/json"
	"time"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// sample is what all bots together have seen so far.
type sample struct {
	At     int64 // in milliseconds since 1970
	Bots   int   // that play now
	Joined int
	client.Stats
	There, Wanted int            // chunks around the bots now, and how many there are in a full picture
	Done          map[string]int // by action
	Ground, View  []float64      // milliseconds that the leaps since the last sample took
}

// sampleEvery writes a line with a sample at once, after each interval and at the end.
func (s *swarm) sampleEvery(ctx context.Context, interval time.Duration, r *report) error {
	t := time.NewTicker(interval)
	defer t.Stop()
	for e := json.NewEncoder(s.samples); ; {
		if err := e.Encode(s.sample(r)); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return e.Encode(s.sample(r))
		case <-t.C:
		}
	}
}

func (s *swarm) sample(r *report) sample {
	now := sample{At: time.Now().UnixMilli(), Done: map[string]int{}}
	r.locked(func() {
		now.Stats, now.Joined = r.total, len(r.joins)
		for name, t := range r.actions {
			now.Done[name] = t.done
		}
		now.Ground, now.View = milliseconds(r.grounds[r.told:]), milliseconds(r.views[r.told:])
		r.told = len(r.views)
	})
	for _, v := range s.bots.Range {
		b := v.(*client.Bot)
		there, all := b.Around(sight)
		now.Bots, now.There, now.Wanted = now.Bots+1, now.There+there, now.Wanted+all
		now.Stats = sum(now.Stats, b.Stats())
	}
	return now
}

func sum(a, b client.Stats) client.Stats {
	return client.Stats{
		Packets: a.Packets + b.Packets, Bytes: a.Bytes + b.Bytes, Chunks: a.Chunks + b.Chunks, EntityMoves: a.EntityMoves + b.EntityMoves, EntityWay: a.EntityWay + b.EntityWay,
		Hits: a.Hits + b.Hits, Blocks: a.Blocks + b.Blocks, Walked: a.Walked + b.Walked, Corrections: a.Corrections + b.Corrections, Spawns: a.Spawns + b.Spawns,
	}
}

func milliseconds(list []time.Duration) []float64 {
	all := make([]float64, len(list))
	for i, d := range list {
		all[i] = float64(d) / float64(time.Millisecond)
	}
	return all
}
