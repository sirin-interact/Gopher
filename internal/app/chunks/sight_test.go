package chunks

import (
	"runtime"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestFullServerShowsLess has four players who want to see 1,156 chunks together on a server that has memory for 700. They see less, each of them as much as the others, and when there is more memory they
// see everything again. One of them walks all the time, and never stands where there is no land.
func TestFullServerShowsLess(t *testing.T) {
	const wants = 8
	places := []geom.ChunkPos{at(0, 0), at(200, 0), at(0, 200), at(200, 200)}
	most, steps := int32(0), 0
	f := open(t, func(f *fixture) { f.narrow = func(v int32) { most = v; steps++ } })
	l, lv := f.level(0), f.levels[0]
	v := f.Viewers(func(*tick.Level) int { return 0 })
	room := 700
	reads := make(chan struct{}, 32) // in one tick
	f.disk.set(func() { f.disk.gate = reads })
	defer close(reads)
	turn := func() {
		sees := int32(wants)
		if most > 0 {
			sees = min(sees, most)
		}
		for i, p := range places {
			v.View(uint32(i), l, p, sees, 0, true)
		}
		f.used.Store(int64((len(lv.loaded) + f.delivered()) * 100 / room)) // what has been read takes memory before it is in the world
		for len(reads) < cap(reads) {
			reads <- struct{}{}
		}
		f.tick()
		for busy := true; busy && len(reads) > 0; runtime.Gosched() { // the workers get on with every tick, also on a PC that has other work
			f.loads.mu.Lock()
			busy = f.loads.running > 0
			f.loads.mu.Unlock()
		}
	}
	alone := 0
	for n := range 6000 {
		if n > 600 && n%40 == 0 {
			places[0].X++
		}
		if turn(); n > 600 && !f.in(places[0]) {
			alone++
		}
		if len(lv.loaded) > room {
			t.Fatalf("%d chunks are loaded in tick %d, with memory for %d", len(lv.loaded), n, room)
		}
	}
	if most < leastSight || most >= wants {
		t.Errorf("everybody sees %d chunks far on a full server, want less than %d", most, wants)
	}
	if alone > 0 {
		t.Errorf("who walks stands without land for %d ticks", alone)
	}
	for _, p := range places[1:] {
		if !f.allIn(p, most) {
			t.Errorf("the player at %v does not see all %d chunks", p, most)
		}
	}
	if steps > 24 {
		t.Errorf("the view has changed %d times in five minutes", steps)
	}
	if f.log.count("nobody sees more than") == 0 {
		t.Error("the owner does not hear of it")
	}
	room = 3000
	for range 60000 {
		if turn(); most == 0 && f.allIn(places[1], wants) {
			return
		}
	}
	t.Errorf("there is room again, and everybody still sees no more than %d chunks", most)
}

// TestFullServerWithoutViews does nothing but wait, when nobody is there whose view could be shorter.
func TestFullServerWithoutViews(t *testing.T) {
	steps := 0
	f := open(t, func(f *fixture) { f.narrow = func(int32) { steps++ } })
	f.used.Store(99)
	f.Ticket(f.level(0), at(0, 0), 3, -1)
	f.ticks(1000)
	if steps > 0 || strings.Contains(f.sight.String(), "far") {
		t.Errorf("the view of nobody has changed %d times", steps)
	}
}

// TestFullServerTakesSomebodyIn has no memory for views, and somebody joins. He gets the chunks around him that everybody keeps and nothing else, and nobody gets any when there is really none left.
func TestFullServerTakesSomebodyIn(t *testing.T) {
	f := open(t)
	l := f.level(0)
	v := f.Viewers(func(*tick.Level) int { return 0 })
	f.until("nothing is under way", func() bool { // a job that has begun already takes one more
		f.loads.mu.Lock()
		defer f.loads.mu.Unlock()
		return f.loads.running == 0
	})
	f.used.Store(92)
	f.tick()
	plugin := f.Ticket(l, at(500, 0), 1, -1)
	v.View(1, l, at(100, 0), 6, 0, true)
	f.until("he stands on land", func() bool { return f.allIn(at(100, 0), leastSight) })
	f.until("the spawn has gone", func() bool { return !f.in(at(1000, 1000)) })
	f.ticks(300)
	if n := len(f.levels[0].loaded); n != (2*leastSight+1)*(2*leastSight+1) {
		t.Errorf("%d chunks are loaded for somebody who joins a full server, want %d", n, (2*leastSight+1)*(2*leastSight+1))
	}
	f.used.Store(98)
	f.tick()
	v.View(2, l, at(300, 0), 6, 0, true)
	f.ticks(300)
	if f.in(at(300, 0)) {
		t.Error("somebody gets land although there is no memory at all")
	}
	if _, err := f.Load(t.Context(), l, at(301, 0), true); err != nil {
		t.Errorf("what the tick waits for: %v", err)
	}
	f.used.Store(50)
	f.until("everybody has everything", func() bool { return f.allIn(at(100, 0), 6) && f.allIn(at(300, 0), 6) && f.allIn(at(500, 0), 1) })
	plugin.Release()
}
