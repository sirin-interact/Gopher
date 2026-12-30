package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestPlacesFarAwayAreFreed(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		r, _ = r.again(overworld, nil)
		a, _ := r.comes("Alice")
		a.confirm()
		bed := geom.BlockPos{X: 484, Y: 4, Z: 4}
		loaded := func() (yes bool) {
			r.do(func() { yes = r.main().level.Blocks.Column(bed.Chunk()) != nil })
			return yes
		}
		taken := func() (n uint8) {
			r.do(func() { p, _ := r.entities.Places(r.main().level).At(bed); n = p.Taken })
			return n
		}
		owed := func() (n int) {
			r.do(func() { n = len(r.entities.Places(r.main().level).Owed()) })
			return n
		}
		r.must("forceload add 484 4")
		r.until("the chunk", loaded)
		r.must("setblock 484 4 4 minecraft:red_bed[facing=north,part=head]")
		r.must(`summon minecraft:villager 4.5 4 1.5 {NoAI:1b,PersistenceRequired:1b,Brain:{memories:{"minecraft:home":{value:{dimension:"minecraft:overworld",pos:[I;484,4,4]}}}}}`)
		r.until("the ticket", func() bool { return taken() == 1 })
		r.must("forceload remove 484 4")
		r.until("the chunk has gone", func() bool { return !loaded() })
		r.must("kill @e[type=minecraft:villager]")
		r.until("nothing is owed", func() bool { return owed() == 0 })
		r.until("the chunk has gone again", func() bool { return !loaded() })
		r.must("forceload add 484 4")
		r.until("the chunk", loaded)
		if n := taken(); n != 0 {
			t.Errorf("%d tickets", n)
		}
	})
}
