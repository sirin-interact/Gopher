package game

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// sleeper summons a villager that remembers a bed.
func (r *rig) sleeper(bed geom.BlockPos) {
	r.must(fmt.Sprintf(`summon minecraft:villager 4.5 4 1.5 {NoAI:1b,PersistenceRequired:1b,Brain:{memories:{"minecraft:home":{value:{dimension:"minecraft:overworld",pos:[I;%d,%d,%d]}}}}}`, bed.X, bed.Y, bed.Z))
}

func (r *rig) hasChunk(p geom.ChunkPos) (yes bool) {
	r.do(func() { yes = r.main().level.Blocks.Column(p) != nil })
	return yes
}

func (r *rig) owesPlaces() (yes bool) {
	r.do(func() { yes = len(r.entities.Places(r.main().level).Owed()) > 0 })
	return yes
}

func TestPlacesFarAwayAreFreed(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		r, _ = r.again(overworld, nil)
		a, _ := r.comes("Alice")
		a.confirm()
		bed := geom.BlockPos{X: 484, Y: 4, Z: 4}
		loaded := func() bool { return r.hasChunk(bed.Chunk()) }
		taken := func() (n uint8) {
			r.do(func() { p, _ := r.entities.Places(r.main().level).At(bed); n = p.Taken })
			return n
		}
		r.must("forceload add 484 4")
		r.until("the chunk", loaded)
		r.must("setblock 484 4 4 minecraft:red_bed[facing=north,part=head]")
		r.sleeper(bed)
		r.until("the ticket", func() bool { return taken() == 1 })
		for _, dies := range []bool{false, true} {
			r.must("forceload remove 484 4")
			r.until("the chunk has gone", func() bool { return !loaded() })
			want := uint8(1)
			if dies {
				want = 0
				r.must("kill @e[type=minecraft:villager]")
				r.until("nothing is owed", func() bool { return !r.owesPlaces() })
				r.until("the chunk has gone again", func() bool { return !loaded() })
			}
			r.must("forceload add 484 4")
			r.until("the chunk", loaded)
			if n := taken(); n != want {
				t.Errorf("%d tickets when its owner is dead: %v", n, dies)
			}
		}
	})
}

// TestFreedPlacesMakeNoLand frees beds where nobody has ever been.
func TestFreedPlacesMakeNoLand(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		r, _ = r.again(overworld, nil)
		a, _ := r.comes("Alice")
		a.confirm()
		for _, x := range []int32{100004, 40000004} {
			bed := geom.BlockPos{X: x, Y: 4, Z: 4}
			r.do(func() { r.entities.Places(r.main().level).Release(bed, ^places.Kinds(0)) })
			r.until("nothing is owed", func() bool { return !r.owesPlaces() })
			if r.hasChunk(bed.Chunk()) {
				t.Errorf("the land around %v was made", bed)
			}
		}
	})
}
