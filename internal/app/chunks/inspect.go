package chunks

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Wait is how often and how long the whole server stood still, because somebody needed a chunk at once that was not there.
type Wait struct {
	For            string // the plugin or the part of the server
	Count          int
	Total, Longest time.Duration
	World          key.Key // of the last one, which may be gone
	At             geom.ChunkPos
}

// mostWaits keeps the list short, whoever waits.
const mostWaits = 100

// waited remembers a wait. Those before the server is ready do not count.
func (s *Service) waited(l *tick.Level, at geom.ChunkPos, since time.Duration) {
	if s.arrival != nil {
		return
	}
	who := ""
	if s.opt.Blame != nil {
		who = s.opt.Blame()
	}
	i := slices.IndexFunc(s.waits, func(w Wait) bool { return w.For == who })
	if i < 0 {
		if len(s.waits) == mostWaits {
			return
		}
		i, s.waits = len(s.waits), append(s.waits, Wait{For: who})
	}
	w, took := &s.waits[i], s.opt.Clock()-since
	w.Count, w.Total, w.Longest, w.World, w.At = w.Count+1, w.Total+took, max(w.Longest, took), l.Dim.Key, at
}

// Waits returns the longest ones first.
func (s *Service) Waits() []Wait {
	return slices.SortedFunc(slices.Values(s.waits), func(a, b Wait) int { return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.For, b.For)) })
}

// Relight computes all light of the loaded chunks in a square again, with the next tick. It returns how many those are.
func (s *Service) Relight(l *tick.Level, at geom.ChunkPos, radius int32) (n int) {
	lv := s.of(l)
	around(at, radius, func(p geom.ChunkPos, _ int) {
		if c := lv.chunks[p]; c != nil && c.state == loaded && c.column.Status == world.Full {
			c.column.Unlit()
			n++
		}
	})
	return n
}

var stateNames = map[state]string{vacant: "absent", loading: "loading", loaded: "loaded", leaving: "leaving", failed: "failed"}

// Describe writes a line about each chunk that the server deals with.
func (s *Service) Describe(w io.Writer) error {
	var b strings.Builder
	for _, lv := range s.open {
		fmt.Fprintf(&b, "%s: %d chunks, %d of them loaded\n", lv.Dim.Key, len(lv.chunks), len(lv.loaded))
		all := make([]*chunk, 0, len(lv.chunks))
		for _, c := range lv.chunks {
			all = append(all, c)
		}
		slices.SortFunc(all, func(a, b *chunk) int { return cmp.Or(cmp.Compare(a.pos.X, b.pos.X), cmp.Compare(a.pos.Z, b.pos.Z)) })
		for _, c := range all {
			fmt.Fprintf(&b, "  %d %d %s", c.pos.X, c.pos.Z, stateNames[c.state])
			if c.active {
				b.WriteString(", ticks")
			} else if c.works {
				b.WriteString(", its blocks tick")
			}
			fmt.Fprintf(&b, ", wanted by %d", c.loads)
			if col := c.column; c.state == loaded && col != nil {
				fmt.Fprintf(&b, ", %d block entities, %d block ticks, %d fluid ticks, inhabited for %d ticks", len(col.Entities), len(col.BlockTicks), len(col.FluidTicks), col.Inhabited)
				if col.NeedsLight() {
					b.WriteString(", waits for light")
				}
			}
			b.WriteByte('\n')
		}
	}
	fmt.Fprintf(&b, "%d chunks are being loaded\n", s.loading)
	_, err := io.WriteString(w, b.String())
	return err
}
