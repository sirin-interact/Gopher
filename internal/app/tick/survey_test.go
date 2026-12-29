package tick

import (
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestSurvey(t *testing.T) {
	const ms = time.Millisecond
	e := newEngine(t, 1)
	now := time.Hour
	e.clock.Now = func() time.Duration { return now }
	e.AddLevel(&Level{Blocks: newGrid(8)})
	e.AddSerial(serialFunc{"hoppers", func(*Tick) {
		now += ms
		now += 3 * ms // a plugin that hears of them
		e.AddPluginWait(3 * ms)
	}})
	e.AddParallel(Entities, parallelFunc{"beings", newGrid(8).regions, func(_ *Tick, _ int, r RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
		if r.X == 1 {
			now += time.Duration(len(chunks)) * time.Duration(r.Z+1) * ms / regionChunks
		}
		return append(dst, Intent{Kind: Custom, Do: func(*Tick) { now += ms / 2 }})
	}})
	e.AddEnd(serialFunc{"saving", func(tk *Tick) {
		if tk.Number == 3 {
			now += 20 * ms
		}
	}})
	tick := func() {
		e.step()
		now += 10 * ms // of rest
	}
	tick()
	var got []Survey
	if !e.Survey(60*ms, func(s Survey) { got = append(got, s) }) || e.Survey(ms, nil) {
		t.Error("one survey at a time")
	}
	for range 4 {
		tick()
	}
	if len(got) != 1 || e.survey != nil {
		t.Fatalf("%d surveys", len(got))
	}
	s := got[0]
	if s.Ticks != 3 || s.Took != 67*ms || s.Work != 47*ms || s.Longest != 29*ms {
		t.Errorf("%+v", s)
	}
	parts := slices.DeleteFunc(s.Parts, func(p Part) bool { return p.Spent == 0 })
	want := []Part{{"saving", 20 * ms, 20 * ms}, {"beings", 15 * ms, 5 * ms}, {PluginPart, 9 * ms, 3 * ms}, {"hoppers", 3 * ms, ms}}
	if !slices.Equal(parts, want) {
		t.Errorf("got  %v\nwant %v", parts, want)
	}
	if len(s.Regions) != 4 || s.Regions[0] != (RegionCost{RegionKey{X: 1, Z: 1}, 6 * ms}) || s.Regions[1] != (RegionCost{RegionKey{X: 1}, 3 * ms}) {
		t.Errorf("%+v", s.Regions)
	}
	if !e.Survey(0, func(Survey) {}) {
		t.Error("no second survey")
	}
}
