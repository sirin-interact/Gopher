package encounters

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// lively puts a villager who owns a bed and perhaps a bell, and does what it wants.
func (b *lab) lively(at geom.Vec3, age int, bed geom.BlockPos, bell bool) *entity.Entity {
	b.t.Helper()
	place := func(name string, p geom.BlockPos) string {
		return fmt.Sprintf(`"minecraft:%s":{value:{dimension:"%s",pos:[I;%d,%d,%d]}}`, name, b.land.Dim.Key, p.X, p.Y, p.Z)
	}
	memories := place("home", bed)
	if bell {
		memories += "," + place("meeting_point", geom.BlockPos{Y: 64})
	}
	return b.summon("villager", at, fmt.Sprintf("{Age:%d,Invulnerable:1b,PersistenceRequired:1b,Brain:{memories:{%s}}}", age, memories))
}

// TestBellsReachVillagers has one villager 31 blocks away from a bell and one 33 blocks away, each with a bed of its own.
func TestBellsReachVillagers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(0, 64, 0, "bell[attachment=floor,facing=north]")
		var all []*entity.Entity
		for i, x := range [...]int32{43, -45} {
			b.set(x, 64, 0, "red_bed[facing=north,part=head]")
			b.set(x, 64, 1, "red_bed[facing=north,part=foot]")
			all = append(all, b.lively(at([...]float64{31.4, -32.4}[i], 64, 0.5), 0, pos(x, 64, 0), false))
		}
		p := b.join("Anna", at(0.5, 64, 2.5))
		hidden := func(i int) bool { return apart(all[i].Body.Pos, at([...]float64{43.5, -44.5}[i], 64, 0.5)) < 3 }
		b.use(p, pos(0, 64, 0), geom.South)
		n := b.until("the closer one is at its bed", 100, func() bool { return hidden(0) })
		if hidden(1) {
			b.t.Error("the one farther away runs to its bed as well")
		}
		for range bellAlarms - n - 1 {
			if b.pass(1); !hidden(0) {
				b.t.Fatal("it leaves its bed too soon")
			}
		}
	})
}

// TestVillagersInARaid follows a grown-up and a child from the start of a raid to its end.
func TestVillagersInARaid(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p, r := raidHere(b, 1)
		b.pass(2)
		one, child := b.lively(at(8.5, 64, -5.5), 0, pos(1, 64, 0), true), b.lively(at(-8.5, 64, -5.5), -24000, pos(1, 64, 0), true)
		more := []*entity.Entity{b.lively(at(8.5, 64, 5.5), 0, pos(1, 64, 0), true), b.lively(at(-8.5, 64, 5.5), 0, pos(1, 64, 0), true), b.lively(at(0.5, 64, 8.5), 0, pos(1, 64, 0), true)}
		rings, ring := 0, b.data.ID("minecraft:sound_event", "minecraft:block.bell.use")
		count := func() int {
			for _, n := range b.news {
				if m, ok := n.message.(*out.Sound); ok && m.ID == ring {
					rings++
				}
			}
			b.news = nil
			return rings
		}
		hidden := func() bool {
			bed := at(1.5, 64, 0.5)
			return apart(one.Body.Pos, bed) < 3 && apart(child.Body.Pos, bed) < 3
		}
		b.until("somebody rings the bell twice", raidPause, func() bool { return count() > 1 })
		raidWaits(b, 1)
		for _, e := range append(more, raidMembers(b.land)[1:]...) {
			b.ents.Erase(e, entities.Erased)
		}
		if err := b.ents.Rewrite(r.alive[0], b.ents.Save(r.alive[0]).PutBool("NoAI", true)); err != nil { // or they would run from it
			b.t.Fatal(err)
		}
		still := 0
		b.until("both hide", 300, func() bool {
			if still++; !hidden() {
				still = 0
			}
			return still > raidLook
		})
		count()
		before := rings
		for range 200 {
			if b.pass(1); !hidden() {
				b.t.Fatal("somebody leaves the bed while the raiders are there")
			}
		}
		if count() > before {
			b.t.Error("somebody rings the bell while the raiders are there")
		}
		r.groups = 1
		raidKills(b, p, raidMembers(b.land))
		b.until("victory", 2*raidCalm, func() bool { return r.status == raidWon })
		b.news = nil
		b.until("somebody cheers", raidCheers, func() bool { return len(b.sounds("entity.villager.celebrate")) > 0 })
		b.until("somebody leaves the bed", raidCheers, func() bool { return !hidden() })
		b.until("the end of the raid", raidCheers, func() bool { return len(b.land.raids.list) == 0 })
		b.pass(raidLook + 2)
		b.news = nil
		if b.pass(400); len(b.sounds("entity.villager.celebrate")) > 0 || b.shown("VILLAGER_SWEAT") > 0 {
			b.t.Error("the villagers go on after the end of the raid")
		}
	})
}
