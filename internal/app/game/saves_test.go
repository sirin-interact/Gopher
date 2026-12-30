package game

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// herdIn counts everybody of some that a chunk has in its file, riders included.
func herdIn(c *nbt.Compound, seen map[entity.UUID]int) {
	id, _ := c.Get("UUID")
	var uuid entity.UUID
	for i, n := range id.([]int32) {
		uuid[4*i], uuid[4*i+1], uuid[4*i+2], uuid[4*i+3] = byte(n>>24), byte(n>>16), byte(n>>8), byte(n)
	}
	seen[uuid]++
	list, _ := c.List("Passengers")
	for i := range list.Len() {
		herdIn(list.Items[i].(*nbt.Compound), seen)
	}
}

// TestFilesHaveEverybodyOnce sends animals from chunk to chunk while the chunks are saved one after the other, and lets a player ride some of
// them. After a crash at any time all of them are there once.
func TestFilesHaveEverybodyOnce(t *testing.T) {
	const interval, soon = 200, 12
	d := newDisk(testData())
	d.haste = 50
	r := start(t, d, func(o *Options) {
		o.Sessions.Autosave = interval
		o.World = func(key.Key, string) World {
			w := usualWorld()
			w.AutoSave = interval
			return w
		}
	})
	r.neverSleeps()
	who := r.join("Alice").person()
	r.do(func() { r.chunks.Ticket(r.main().level, geom.ChunkPos{}, 5, 4) }) // wherever Alice rides
	dice := rand.New(rand.NewPCG(1, 2))
	at := func() geom.Vec3 {
		return geom.Vec3{X: float64(dice.IntN(5)*16-32) + 8, Y: 4, Z: float64(dice.IntN(5)*16-32) + 8}
	}
	var herd []*entity.Entity
	for range 12 {
		herd = append(herd, r.put("minecraft:cow", at()))
	}
	r.do(func() {
		for i := 0; i < 6; i += 2 {
			if !r.entities.Seat(herd[i], herd[i+1]) {
				t.Fatal("a cow does not carry another one")
			}
		}
	})
	filed := func() map[entity.UUID]int {
		seen := map[entity.UUID]int{}
		d.chunks.mu.Lock()
		defer d.chunks.mu.Unlock()
		for _, list := range d.chunks.mobs {
			for _, c := range list {
				herdIn(c, seen)
			}
		}
		if c, _ := r.sessions.Saved(t.Context(), idOf("Alice")); c != nil {
			if rides, ok := c.Compound("RootVehicle"); ok {
				cow, _ := rides.Compound("Entity")
				herdIn(cow, seen)
			}
		}
		return seen
	}
	r.until("all cows in the files", func() bool { return len(filed()) == len(herd) })
	wrong, now, moves := map[entity.UUID]uint64{}, uint64(0), 0
	for moves < 150 && !t.Failed() {
		r.do(func() {
			if r.now == now {
				return
			}
			now = r.now
			seen := filed()
			for _, e := range herd {
				switch since, known := wrong[e.UUID]; {
				case seen[e.UUID] == 1:
					delete(wrong, e.UUID)
				case !known:
					wrong[e.UUID] = now
				case now-since > soon:
					t.Errorf("after %d moves a cow is %d times in the files for %d ticks", moves, seen[e.UUID], now-since)
				}
			}
			if now%10 == 0 {
				e := herd[dice.IntN(len(herd))]
				if e.Vehicle != 0 && dice.IntN(4) > 0 {
					e = herd[slices.Index(herd, e)+1]
				}
				if moves++; moves%4 > 0 {
					r.entities.Move(e, entities.Place{Level: r.main().level, Pos: at()})
				} else if who.body.Vehicle != 0 {
					r.entities.Dismount(who.body.Entity)
				} else if !r.entities.Seat(who.body.Entity, e) {
					t.Error("Alice cannot ride")
				}
			}
		})
	}
}
