package container

import (
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestJukebox(t *testing.T) {
	p := newTest(t)
	j := NewJukebox(p.c)
	if begins, ends := j.Tick(); begins != registry.None || ends || j.Signal() != 0 {
		t.Error("an empty jukebox plays")
	}
	from := inventory.New(p.c, 2)
	from.Set(0, p.of("stone", 1))
	from.Set(1, p.of("music_disc_13", 1))
	for range 3 {
		inventory.MoveOne(inventory.Slots(nil, from), j.Reach(geom.Up), nil)
	}
	if from.Get(0).Empty() || !from.Get(1).Empty() || !j.HasRecord() {
		t.Fatalf("the jukebox took %+v", j.Slots.Get(0))
	}
	if begins, _ := j.Tick(); begins != 0 || !j.Playing() || j.Signal() != 1 {
		t.Errorf("song %d begins, signal %d", begins, j.Signal())
	}
	saved := compound("Other", "x")
	for n := 1; ; n++ {
		if begins, ends := j.Tick(); begins != registry.None {
			t.Fatal("the song begins again")
		} else if ends {
			if n != 51 {
				t.Errorf("the song ends after %d ticks", n)
			}
			break
		}
		if n == 10 {
			j.Write(saved)
		}
	}
	if j.Playing() || !j.HasRecord() || j.Signal() != 1 {
		t.Error("the record is gone after its song")
	}
	over := compound()
	if j.Write(over); over.Len() != 1 || strings.Contains(nbt.Format(over), "Slot") {
		t.Errorf("after the song %s is saved", nbt.Format(over))
	}
	silent := NewJukebox(p.c)
	silent.Read(over)
	for range 3 {
		if silent.Playing() || !silent.HasRecord() {
			t.Fatal("a song that is over begins again")
		}
		silent.Tick()
	}
	again := NewJukebox(p.c)
	again.Read(saved)
	if begins, _ := again.Tick(); begins != registry.None || !again.Playing() || again.ticks != 11 {
		t.Errorf("a saved song goes on at %d", again.ticks)
	}
	long := compound()
	again.Write(long)
	late := NewJukebox(p.c)
	late.Read(long.Put(playedTicks, int64(math.MaxInt64)))
	if _, ends := late.Tick(); !ends || late.Playing() {
		t.Errorf("a song that is long over goes on at %d", late.ticks)
	}
	again.Slots.Take(0, 1)
	if _, ends := again.Tick(); !ends || again.Playing() {
		t.Error("a song without a record")
	}
	if again.Write(saved); saved.Len() != 1 {
		t.Errorf("an empty jukebox saves %s", nbt.Format(saved))
	}
}

// A chunk can be saved after a hopper has put a record in and before its song begins.
func TestWaitingSongBeginsAfterLoading(t *testing.T) {
	p := newTest(t)
	reload := func(j *Jukebox) *Jukebox {
		saved, next := compound(), NewJukebox(p.c)
		j.Write(saved)
		next.Read(saved)
		return next
	}
	j := NewJukebox(p.c)
	j.Slots.Set(0, p.of("music_disc_13", 1))
	j = reload(reload(j))
	if j.Playing() || !j.Reach(geom.Down)[0].Locked() {
		t.Error("the record does not wait for its song")
	}
	if begins, _ := j.Tick(); begins != 0 || !j.Playing() {
		t.Errorf("song %d begins after loading", begins)
	}
	j = reload(j)
	if begins, _ := j.Tick(); begins != registry.None || !j.Playing() {
		t.Error("a song that has just begun begins again")
	}
}
