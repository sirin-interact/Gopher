package game

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestLocksOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		at.Z += 2
		opens := func() (n int) {
			a.push(in.UseOn{Pos: at, Face: geom.North, Cursor: [3]float32{0.5, 0.5, 0}})
			a.settle()
			for _, m := range a.read() {
				if m, ok := m.(*out.OpenScreen); ok {
					n++
					a.push(in.CloseContainer{Container: m.Container})
				}
			}
			a.got = nil
			a.settle()
			return n
		}
		for _, what := range []string{"chest", "barrel", "white_shulker_box", "beacon"} {
			r.must("clear Alice")
			r.must(fmt.Sprintf(`setblock %d %d %d minecraft:%s{lock:{items:"minecraft:tripwire_hook"}}`, at.X, at.Y, at.Z, what))
			if opens() != 0 {
				t.Errorf("a locked %s opens without a key", what)
			}
			r.must("give Alice minecraft:tripwire_hook")
			if opens() != 1 {
				t.Errorf("a locked %s does not open with its key", what)
			}
		}
	})
}
