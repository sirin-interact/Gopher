package game

import (
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestBorderStopsMoreThanPlayers(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		r.join("Alice")
		r.must("worldborder center 8 8")
		r.must("worldborder set 10") // blocks from 4 to 13
		farthest := func(kind key.Key) (x float64) {
			r.do(func() {
				for e := range r.main().level.Ents.(*entity.Index).All() {
					if r.data.Entities[e.Type].Key == kind {
						x = e.Body.Pos.X
					}
				}
			})
			return x
		}
		r.must(`summon pig 9 8 8 {NoGravity:1b,Motion:[3.0,0.0,0.0]}`)
		r.must(`summon tnt 9 8 6 {fuse:32000,NoGravity:1b,Motion:[3.0,0.0,0.0]}`)
		r.until("the pig at the border", func() bool { return math.Abs(farthest("minecraft:pig")-13.55) < 1e-3 })
		r.until("the tnt at the border", func() bool { return math.Abs(farthest("minecraft:tnt")-13.51) < 1e-3 })
		for _, x := range []string{"13", "14"} {
			r.must("setblock " + x + " 4 8 chest")
			r.must("setblock " + x + ` 5 8 hopper{Items:[{Slot:0b,id:"stone",count:1}]}`)
		}
		full := func(x string) bool { return strings.Contains(r.run("data get block "+x+" 4 8 Items"), "stone") }
		r.until("the hopper inside", func() bool { return full("13") })
		if full("14") {
			t.Error("a hopper outside works")
		}
		r.must("worldborder set 30")
		r.until("the hopper that was outside", func() bool { return full("14") })
	})
}
