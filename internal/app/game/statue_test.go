package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestStatuesComeBackToLifeInEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		at.Z += 2
		axe := func(statue string) string {
			t.Helper()
			r.must(fmt.Sprintf("setblock %d %d %d minecraft:%s", at.X, at.Y, at.Z, statue))
			a.push(in.UseOn{Pos: at, Face: geom.North, Cursor: [3]float32{0.5, 0.5, 0}})
			a.settle()
			return string(r.data.BlockOf(r.block(at)).Key)
		}
		r.must("item replace entity Alice weapon.mainhand with minecraft:iron_axe")
		if left := axe("waxed_copper_golem_statue"); left != "minecraft:copper_golem_statue" || r.beings("copper_golem") != 0 {
			t.Errorf("scraping the wax off leaves %s", left)
		}
		if left := axe(`copper_golem_statue{components:{"minecraft:custom_name":"Rusty"}}`); left != "minecraft:air" || r.beings("copper_golem") != 1 {
			t.Fatalf("the axe leaves %s and %d golems", left, r.beings("copper_golem"))
		}
		if said := r.run("data get entity @e[type=copper_golem,limit=1] CustomName"); !strings.Contains(said, "Rusty") {
			t.Errorf("the golem has forgotten its name: %s", said)
		}
	})
}
