package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestTradersKeepTheirTime(t *testing.T) {
	d := newDisk(testData())
	runs := func(want string) {
		t.Helper()
		start(t, d, nil).stop(server.ExitOK)
		if _, err := d.levels.Open(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := nbt.Format(d.saved(traderData)); got != want {
			t.Errorf("saved is %s, want %s", got, want)
		}
	}
	runs("{spawn_chance:25,spawn_delay:24000}")
	d.put(traderData, nbt.NewCompound().Put("spawn_chance", int32(75)).Put("spawn_delay", int32(3600)))
	if err := d.levels.Close(); err != nil {
		t.Fatal(err)
	}
	runs("{spawn_chance:75,spawn_delay:3600}")
}

func TestNobodyAppearsWhereTheWorldBegins(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	r.do(func() {
		home := r.main().level
		spawns{r.Game}.SetWorldSpawn(home, geom.BlockPos{X: 3, Y: 11, Z: 4}, geom.Rot{})
		start := r.wild().Start
		if at, ok := start(home); !ok || at != (geom.BlockPos{X: 3, Y: 11, Z: 4}) {
			t.Errorf("got %v, %v", at, ok)
		}
		if _, ok := start(r.landNamed(theNether).level); ok {
			t.Error("nobody begins in the Nether")
		}
	})
}

func TestPiglinsStayWhereAPortalLetsThemOut(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	r.do(func() {
		l := r.main().level
		if !(others{r.Game}).Hatch(l, "minecraft:zombie", geom.Vec3{X: 8.5, Y: 4, Z: 8.5}, blocks.ByPortal) {
			t.Fatal("nobody comes")
		}
		for e := range l.Ents.(*entity.Index).All() {
			if x := r.portals.by[e.ID]; x == nil || x.rests != r.thisTick()+coolThings {
				t.Errorf("it rests %+v", x)
			}
		}
	})
}
