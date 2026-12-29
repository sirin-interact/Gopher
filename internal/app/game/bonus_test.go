package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// around counts the blocks of a type in the chunk of the spawn.
func (r *rig) around(name key.Key) (n int, last geom.BlockPos) {
	r.do(func() {
		at, l := r.levels.info.Spawn, r.main().level
		for i := range int32(256 * 16) {
			p := geom.BlockPos{X: at.X&^15 + i&15, Y: at.Y - 8 + i>>8, Z: at.Z&^15 + i>>4&15}
			if s, _ := l.Blocks.Get(p); r.data.BlockOf(s).Key == name {
				n, last = n+1, p
			}
		}
	})
	return n, last
}

func TestBonusChest(t *testing.T) {
	for _, on := range []bool{true, false} {
		r := start(t, newDisk(testData()), func(o *Options) { o.BonusChest = on })
		if n, _ := r.around("minecraft:chest"); (n == 1) != on {
			t.Errorf("%t: %d chests", on, n)
		}
	}
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.do(func() { r.putBonusChest(r.levels.info.Spawn) })
		n, at := r.around("minecraft:chest")
		if n != 1 {
			t.Fatalf("%d chests", n)
		}
		if said := r.run(fmt.Sprintf("data get block %d %d %d", at.X, at.Y, at.Z)); !strings.Contains(said, bonusLoot) {
			t.Error(said)
		}
		if n, _ := r.around("minecraft:torch"); n < 2 {
			t.Errorf("%d torches", n)
		}
	})
}
