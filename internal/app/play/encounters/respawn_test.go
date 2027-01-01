package encounters

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// respawnReady kills the first dragon and builds the spikes: two of them with a crystal, and one without its top.
func respawnReady(b *lab) (anna *entities.Player) {
	b.t.Helper()
	anna, dragon := endBegins(b)
	b.pass(1)
	endKill(b, dragon)
	for i, spike := range endSpikes {
		if y := int32(76 + 3*i); i != 4 {
			b.fill(spike.X, 64, spike.Z, spike.X, y-1, spike.Z, "obsidian")
			b.set(spike.X, y, spike.Z, "bedrock")
			b.set(spike.X+1, y+1, spike.Z, "iron_bars")
			if i > 7 {
				b.summon("end_crystal", at(float64(spike.X)+.5, float64(y+1), float64(spike.Z)+.5), "{ShowBottom:1b}")
			}
		}
	}
	b.pass(1)
	b.holding(anna, "end_crystal", 40)
	return anna
}

// respawnCall puts crystals on some sides of the podium.
func respawnCall(b *lab, sides ...geom.Face) {
	b.t.Helper()
	anna := b.people["Anna"]
	for _, e := range b.all("item") { // of an explosion, nothing can be placed over them
		if e.Logic.(*entities.Item).Stack.Item != b.data.ID(itemTypes, "minecraft:dragon_egg") {
			b.ents.Erase(e, entities.Erased)
		}
	}
	for _, side := range sides {
		on := block.Far(*b.land.fight.portal, side, 3)
		b.carry(anna, b.land, block.Far(block.Next(on, geom.Up), side, 2).Foot())
		before := len(b.all("end_crystal"))
		if b.use(anna, on, geom.Up); len(b.all("end_crystal")) != before+1 {
			b.t.Fatalf("no crystal on the side %v at %v", side, on)
		}
	}
	b.s.loseCrystals(b.land) // as the next run does first
	b.s.meetCrystals(b.land)
	b.carry(anna, b.land, at(20.5, 64, 0.5))
}

var respawnSides = []geom.Face{geom.North, geom.South, geom.West, geom.East}

// respawnOnSpikes returns how many crystals stand on spikes, and how many of all have a beam or are safe.
func respawnOnSpikes(b *lab) (stand, beams, safe int) {
	for _, e := range b.all("end_crystal") {
		if spikeUnder(under(e)) {
			stand++
		}
		if b.s.crystalBeam(e) != nil {
			beams++
		}
		if b.land.crystals.mind(e).safe {
			safe++
		}
	}
	return stand, beams, safe
}

func TestRespawn(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		anna := respawnReady(b)
		b.summon("end_crystal", at(float64(endSpikes[4].X)+.5, 90, float64(endSpikes[4].Z)+.5), "") // where the top is gone
		b.summon("end_crystal", at(60.5, 64, 60.5), "")                                             // of somebody else
		b.pass(1)
		first := b.land.fight.dragon
		f := b.land.fight
		if respawnCall(b, respawnSides[:3]...); f.stage != "" {
			b.t.Fatal("three crystals are enough")
		}
		if _, beams, _ := respawnOnSpikes(b); beams != 0 {
			b.t.Error("a beam before the respawn")
		}
		if respawnCall(b, geom.East); f.stage != respawnStart || len(f.crystals) != 4 {
			b.t.Fatalf("four crystals, and %+v", f)
		}
		podiumStands(b, false)
		if n := anna.Inventory.Get(anna.Held).Count; n != 36 {
			b.t.Errorf("%d crystals are left", n)
		}
		four := slices.Clone(f.crystals)
		b.news, b.deeds, b.ears.calls = nil, nil, nil
		var summoned *entity.Entity
		b.happened = func(f feat.Feat) { summoned = f.Entity }
		b.join("Bert", at(135, 64, 135))        // too far away
		b.carry(anna, b.land, at(0.5, 85, 0.5)) // where she hears everything
		heard := anna.Client.(*client)
		heard.blasts = nil
		b.ears.meddle = func(call string, e *entity.Entity, _ any) {
			if strings.HasPrefix(call, "Igniting") && !b.s.here(b.land, e) {
				b.t.Error("a crystal that is gone wants a fire")
			}
		}
		beam := map[geom.BlockPos]bool{}
		ticks := b.until("a dragon", 700, func() bool {
			if f.stage != "" {
				if stand, beams, safe := respawnOnSpikes(b); f.stage != respawnStart && beams < 4 || safe != stand {
					b.t.Fatalf("%d beams and %d of %d crystals safe in %s at %d", beams, safe, stand, f.stage, f.time)
				}
				if e := b.land.ents.ByUUID(four[0]); b.s.crystalBeam(e) != nil {
					beam[*b.s.crystalBeam(e)] = true
				}
				if f.stage == respawnSummons && f.time == 50 {
					if stand, beams, _ := respawnOnSpikes(b); stand != 10 || beams != 14 {
						b.t.Errorf("%d crystals on spikes and %d beams", stand, beams)
					}
				}
			}
			return len(b.all("ender_dragon")) == 1
		})
		if ticks != 604 {
			b.t.Errorf("a respawn of %d ticks", ticks)
		}
		if len(beam) != 11 || len(heard.blasts) != 4+10 {
			b.t.Errorf("beams to %v, explosions at %v", beam, heard.blasts)
		}
		for i, spike := range endSpikes { // also where the bedrock was gone
			if y := int32(76 + 3*i); b.name(spike.X, y, spike.Z) != "bedrock" || !beam[pos(spike.X, y+1, spike.Z)] || !slices.Contains(heard.blasts, pos(spike.X, y, spike.Z).Foot()) {
				b.t.Errorf("spike %d does not come back with its top at %d", i, y)
			}
		}
		if roars := b.events(b.s.known.dragonAppears); len(roars) != 8+24 || roars[0].distance != 64 {
			b.t.Errorf("%d roars", len(roars))
		}
		dragon := endDragon(b)
		if f.killed || !f.before || f.dragon != dragon.UUID || dragon.UUID == first || f.stage != "" || f.crystals != nil {
			b.t.Errorf("after the respawn: %+v", f)
		}
		if stand, beams, safe := respawnOnSpikes(b); stand != 10 || beams != 0 || safe != 0 || len(b.all("end_crystal")) != 11 {
			b.t.Errorf("%d of %d crystals on spikes, %d beams and %d safe ones", stand, len(b.all("end_crystal")), beams, safe)
		}
		if asked := b.ears.count("Exploding"); b.ears.count("Priming end_crystal") != 4 || asked != 0 || endEggs(b) != 1 { // they break nothing
			b.t.Errorf("%d explosions are asked about, %d of crystals, %d eggs", asked, b.ears.count("Priming end_crystal"), endEggs(b))
		}
		if !slices.Equal(b.deeds, []string{"Anna minecraft:summoned_entity"}) || summoned != dragon {
			b.t.Errorf("deeds %v with %v", b.deeds, summoned)
		}
		podiumStands(b, false)
		if n := b.name(endSpikes[3].X+1, 86, endSpikes[3].Z); n != "air" {
			b.t.Errorf("%s is left on a spike", n)
		}
		if w := b.s.worth(b.land, dragon); w != 500 {
			b.t.Errorf("the second dragon is worth %d", w)
		}
		b.pass(1)
		if endKill(b, dragon); endEggs(b) != 1 || endGateways(b) != 2 {
			b.t.Errorf("%d eggs and %d gateways", endEggs(b), endGateways(b))
		}
		podiumStands(b, true)
	})
}

// TestRespawnKeepsTheEgg leaves the egg on the podium, where four crystals explode. Only a dragon that lands breaks it.
func TestRespawnKeepsTheEgg(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		anna := respawnReady(b)
		egg := block.Far(*b.land.fight.portal, geom.Up, podiumHeight)
		stands := func(when string) {
			b.t.Helper()
			if n := b.name(egg.X, egg.Y, egg.Z); n != "dragon_egg" || endEggs(b) != 1 {
				b.t.Errorf("%s: %s on the podium, %d eggs", when, n, endEggs(b))
			}
		}
		respawnCall(b, respawnSides...)
		stands("four crystals")
		anna.Abilities.Invulnerable = true
		b.until("a dragon", 700, func() bool { return len(b.all("ender_dragon")) == 1 })
		stands("a new dragon")
		dragon := b.all("ender_dragon")[0]
		if b.pass(1); dragonPhase(dragon) != dragonStrafes {
			b.t.Errorf("the new dragon is in phase %d", dragonPhase(dragon))
		}
		b.until("the egg breaks", 20000, func() bool {
			if phase := dragonPhase(dragon); phase == dragonCircles || phase == dragonStrafes {
				b.s.setDragonPhase(dragon, dragonLands)
			}
			return endEggs(b) == 0
		})
	})
}

// TestSpikesComeBack has only the bedrock of every spike, and blocks of players around it. What a chest holds is not lost.
func TestSpikesComeBack(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		for i, spike := range endSpikes {
			y, wide, layer, bars := int32(76+3*i), []int32{2, 2, 2, 3, 3, 3, 4, 4, 4, 5}[i], []int{21, 21, 21, 37, 37, 37, 57, 57, 57, 89}[i], 0
			if i == 1 || i == 2 {
				bars = 73
			}
			b.set(spike.X, y, spike.Z, "bedrock")
			gone := []geom.BlockPos{block.Add(spike, 10, y+10, -10), block.Add(spike, 0, y+1, 0), block.Add(spike, -10, y-10, 0), block.Add(spike, wide, 66, wide)}
			stay := []geom.BlockPos{block.Add(spike, 11, y, 0), block.Add(spike, 0, y+11, 0), block.Add(spike, wide, 65, -wide)}
			for _, p := range append(gone, stay...) {
				b.set(p.X, p.Y, p.Z, "cobblestone")
			}
			chest := block.Add(spike, -10, y+10, 10)
			b.set(chest.X, chest.Y, chest.Z, "chest")
			b.blocks.SetEntityData(b.land.Level, chest, must(nbt.Parse(`{Items:[{Slot:0b,id:"minecraft:diamond",count:7}]}`)).(*nbt.Compound))
			b.s.restoreSpike(b.land, pos(spike.X, y, spike.Z))
			for _, p := range append(gone, chest) {
				if n := b.name(p.X, p.Y, p.Z); n != "air" {
					b.t.Errorf("height %d: %s is left at %v", y, n, p)
				}
			}
			for _, p := range stay {
				if n := b.name(p.X, p.Y, p.Z); n != "cobblestone" {
					b.t.Errorf("height %d: %s at %v", y, n, p)
				}
			}
			count := func(name string, from, to int32) (n int) {
				for x := spike.X - 7; x <= spike.X+7; x++ {
					for z := spike.Z - 7; z <= spike.Z+7; z++ {
						for y := from; y <= to; y++ {
							if b.name(x, y, z) == name {
								n++
							}
						}
					}
				}
				return n
			}
			if low, high, cage := count("obsidian", 0, 0), count("obsidian", y-1, y), count("iron_bars", y, y+10); low != layer || high != layer || cage != bars || b.name(spike.X, y, spike.Z) != "bedrock" {
				b.t.Errorf("height %d: %d and %d blocks of obsidian, %d bars", y, low, high, cage)
			}
			if side := b.land.stateAt(block.Add(spike, 2, y+1, 0)); bars > 0 && side != b.state("iron_bars[north=true,south=true]") {
				b.t.Errorf("height %d: the bars look like %d", y, side)
			}
			if stand, _, _ := respawnOnSpikes(b); stand != i+1 {
				b.t.Errorf("height %d: %d crystals", y, stand)
			}
			if n := int32(i + 1); b.lying("diamond") != 7*n || b.lying("chest") != n || b.lying("cobblestone") != 0 {
				b.t.Errorf("height %d: on the ground are %d diamonds, %d chests and %d stones", y, b.lying("diamond"), b.lying("chest"), b.lying("cobblestone"))
			}
		}
	})
}

// respawnSaved reports whether anything of a respawn would be on the disk.
func respawnSaved(b *lab) bool {
	c := endFile(b.save())
	return c.Has("respawn_stage") || c.Has("respawn_time") || c.Has("respawn_crystals")
}

// TestRespawnStops takes one of the crystals away in every stage.
func TestRespawnStops(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		r := rand.New(rand.NewPCG(8, 9))
		for i, stage := range []string{respawnStart, respawnWarns, respawnSpikes, respawnSummons, respawnEnd} {
			respawnCall(b, respawnSides...)
			f := b.land.fight
			b.until("the stage "+stage, 700, func() bool { return f.stage == stage })
			b.pass(r.IntN(int(respawnStages[stage].ticks)))
			if i%2 == 0 && stage != respawnEnd { // which would be over in the first tick
				b.restart()
			}
			f = b.land.fight
			b.until("the fight", 60, func() bool { return f.settled })
			lost := b.land.ents.ByUUID(f.crystals[r.IntN(4)])
			if lost == nil {
				b.t.Fatalf("the respawn does not go on in %s: %+v", stage, f)
			}
			lay := b.lying("torch")
			if b.hit(b.people["Anna"], lost, 1); b.s.here(b.land, lost) {
				b.t.Fatalf("nothing breaks a crystal in %s", stage)
			}
			b.pass(1)
			if _, beams, safe := respawnOnSpikes(b); f.stage != "" || !f.killed || f.crystals != nil || beams != 0 || safe != 0 || respawnSaved(b) {
				b.t.Errorf("stopped in %s: %d beams, %d safe ones, %+v", stage, beams, safe, f)
			}
			torches := 0
			for side := geom.North; side <= geom.East; side++ {
				if b.land.stateAt(block.Next(block.Add(*f.portal, 0, 2, 0), side)) == b.s.known.torches[side] {
					torches++
				}
			}
			// The podium opens while the explosion goes on, which takes the torches that are not behind the pillar, but none of the four
			// that have just fallen. In 26.1.2 it opens after that.
			stand, fell := 1, int32(4)
			if b.s.known.holdsOn {
				stand, fell = 4, 1
			}
			if n := b.lying("torch") - lay; torches != stand || n < fell || !b.s.podiumOpen(b.land) {
				b.t.Errorf("stopped in %s: %d torches, %d more lie there, the podium is open: %t", stage, torches, n, b.s.podiumOpen(b.land))
			}
			if b.pass(700); len(b.all("ender_dragon")) != 0 || endEggs(b) > 1 { // the explosion may take the egg away
				b.t.Errorf("%d dragons and %d eggs after a stop in %s", len(b.all("ender_dragon")), endEggs(b), stage)
			}
			for _, e := range b.all("end_crystal") {
				if !spikeUnder(under(e)) {
					b.ents.Erase(e, entities.Erased)
				}
			}
			b.ents.SetHealth(b.people["Anna"].Entity, 20)
			b.holding(b.people["Anna"], "end_crystal", 40)
			b.pass(1)
			b.s.raisePodium(b.land, true) // without the fires
		}
	})
}

// A command that takes one of the four crystals away stops the respawn, but the others keep their beams.
func TestRespawnStoppedByTheCommand(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		respawnCall(b, respawnSides...)
		b.pass(100)
		other := b.summon("end_crystal", at(20.5, 80, 0.5), "")
		b.pass(1)
		if b.ents.Hurt(other, b.ents.Damage("minecraft:explosion"), 5); b.s.here(b.land, other) || b.land.fight.stage == "" {
			b.t.Errorf("an explosion takes another crystal: it is there %t, stage %q", b.s.here(b.land, other), b.land.fight.stage)
		}
		b.ents.Kill(b.land.ents.ByUUID(b.land.fight.crystals[0]))
		b.pass(2)
		beams := 0
		for _, e := range b.all("end_crystal") {
			if b.s.crystalBeam(e) != nil {
				beams++
			}
		}
		if (b.land.fight.stage == "") == b.s.known.holdsOn || beams != 3 {
			b.t.Errorf("stage %q with %d beams", b.land.fight.stage, beams)
		}
	})
}

// TestRespawnWithoutBedrock takes away what tells how high the spikes were.
func TestRespawnWithoutBedrock(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		heights := []int32{85, 94, 76, 82, 100, 91, 103, 88, 97, 79}
		for i, spike := range endSpikes {
			b.fill(spike.X, 64, spike.Z, spike.X, heights[i]-1, spike.Z, "obsidian")
			if i != 1 && i != 4 {
				b.set(spike.X, heights[i], spike.Z, "bedrock")
			}
		}
		b.set(endSpikes[4].X, 99, endSpikes[4].Z, "air") // part of the obsidian is gone, too
		endBegins(b)
		if got := b.land.fight.spikes; !slices.Equal(got, heights) {
			b.t.Fatalf("the spikes are found to be %v high", got)
		}
		for _, spike := range endSpikes {
			b.fill(spike.X, 64, spike.Z, spike.X, 103, spike.Z, "air")
		}
		b.restart()
		b.until("the fight", 60, func() bool { return b.land.fight.settled })
		if got := b.land.fight.spikes; !slices.Equal(got, heights) {
			b.t.Errorf("after a restart the spikes are %v high", got)
		}
		for _, wrong := range []string{"", "Gopher.Spikes:[I;76,79,82]", "Gopher.Spikes:[I;2147483647,79,82,85,88,91,94,97,100,103]", "Gopher.Spikes:7"} {
			from := b.save()
			from.files[theEnd][fightFile] = must(nbt.Parse("{dragon_killed:1b,previously_killed:1b," + wrong + "}")).(*nbt.Compound)
			b.boot(from)
			b.until("the fight", 60, func() bool { return b.land.fight.settled })
			if got := b.land.fight.spikes; !slices.Equal(got, []int32{76, 79, 82, 85, 88, 91, 94, 97, 100, 103}) {
				b.t.Errorf("with %q the spikes are %v high", wrong, got)
			}
		}
	})
}

// TestRespawnWithFewerCrystals lets the command take the crystals away, which 26.1 only minds when none is left.
func TestRespawnWithFewerCrystals(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		respawnCall(b, respawnSides...)
		f := b.land.fight
		b.pass(5)
		four := slices.Clone(f.crystals)
		b.ents.Kill(b.land.ents.ByUUID(four[0]))
		b.ents.Kill(b.land.ents.ByUUID(four[1]))
		if b.pass(5); f.stage != "" != b.s.known.holdsOn {
			b.t.Fatalf("with two crystals the respawn is in %q", f.stage)
		}
		if !b.s.known.holdsOn {
			return
		}
		b.ents.Kill(b.land.ents.ByUUID(four[2]))
		b.until("a dragon", 700, func() bool { return len(b.all("ender_dragon")) == 1 })

		endKill(b, endDragon(b))
		b.holding(b.people["Anna"], "end_crystal", 40)
		b.pass(1)
		respawnCall(b, respawnSides...)
		b.pass(5)
		for _, id := range slices.Clone(f.crystals) {
			b.ents.Kill(b.land.ents.ByUUID(id))
		}
		if b.pass(1); f.stage != "" {
			b.t.Errorf("without any crystal the respawn is in %q", f.stage)
		}
	})
}

// respawnDone returns how many ticks of the respawn are over.
func respawnDone(b *lab) int {
	f := b.land.fight
	done := f.time
	for stage := respawnStart; stage != f.stage; stage = respawnStages[stage].next {
		done += respawnStages[stage].ticks
	}
	return int(done)
}

// TestRespawnGoesOn restarts the server, or lets the players leave, at any tick.
func TestRespawnGoesOn(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		r := rand.New(rand.NewPCG(4, 4))
		for range 2 {
			if b.people["Anna"] == nil || b.land.fight.portal == nil {
				respawnReady(b)
			}
			respawnCall(b, respawnSides...)
			done := 0
			for ticks := 0; len(b.all("ender_dragon")) == 0; ticks++ {
				if b.pass(1); ticks > 5000 {
					b.t.Fatalf("no dragon after %d ticks of the respawn", done)
				}
				now := respawnDone(b)
				if now < done || now > done+1 {
					b.t.Fatalf("after %d ticks of the respawn come %d", done, now)
				}
				switch r.IntN(100) {
				case 0:
					b.restart()
				case 1:
					b.carry(b.people["Anna"], b.in(overworld), at(0.5, 64, 0.5))
					b.pass(fightCheck)
					now = respawnDone(b)
					if b.pass(200); respawnDone(b) != now {
						b.t.Fatalf("without anybody %d ticks become %d", now, respawnDone(b))
					}
					b.carry(b.people["Anna"], b.land, at(20.5, 64, 0.5))
				case 2:
					b.inactive[geom.ChunkPos{X: 7, Z: 7}] = true
					b.pass(r.IntN(60))
					now = respawnDone(b)
					clear(b.inactive)
				}
				done = now
			}
			dragon := endDragon(b)
			b.until("the fight", 60, func() bool { return b.land.fight.settled })
			if stand, beams, _ := respawnOnSpikes(b); stand != 10 || beams != 0 || len(b.all("end_crystal")) != 10 || b.land.fight.dragon != dragon.UUID {
				b.t.Errorf("%d of %d crystals on spikes, %d beams", stand, len(b.all("end_crystal")), beams)
			}
			endKill(b, dragon)
			b.s.raisePodium(b.land, true)
			b.ents.SetHealth(b.people["Anna"].Entity, 20)
			b.pass(1)
		}
		if endEggs(b) != 1 || endGateways(b) != 3 {
			b.t.Errorf("%d eggs and %d gateways after three dragons", endEggs(b), endGateways(b))
		}
	})
}

// TestRespawnAfterACrash mixes files, beings and blocks from different ticks of a respawn.
func TestRespawnAfterACrash(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		var disks []*disk
		keep := func() { disks = append(disks, b.save()) }
		keep()
		respawnCall(b, respawnSides...)
		keep()
		for range 9 {
			b.pass(66)
			keep()
		}
		b.pass(30)
		endDragon(b)
		keep()
		b.pass(5)
		endKill(b, endDragon(b))
		b.pass(1)
		keep()
		const before, begun, half, alive, dead = 0, 1, 6, 11, 12
		for _, c := range []struct {
			file, beings int
			open         bool // the podium
		}{
			{before, half, false}, {before, alive, false}, {begun, alive, true}, {half, before, false}, {half, alive, false}, {half, dead, true},
			{alive, half, false}, {alive, before, true}, {dead, alive, false}, {dead, half, false},
		} {
			b.land.fight.portal = &geom.BlockPos{Y: b.land.fight.portal.Y}
			b.s.raisePodium(b.land, c.open)
			b.boot(&disk{files: disks[c.file].files, beings: disks[c.beings].beings, people: disks[c.beings].people})
			f := b.land.fight
			b.pass(60)
			b.until("an end", 2000, func() bool { return f.stage == "" && (f.killed || len(b.all("ender_dragon")) > 0) })
			dragons := len(b.all("ender_dragon"))
			if f.stage != "" || dragons > 1 || f.killed != (dragons == 0) || !f.before || endEggs(b) != 1 {
				b.t.Fatalf("%+v ends with %d dragons, %d eggs and %+v", c, dragons, endEggs(b), f)
			}
			podiumStands(b, f.killed)
			if _, beams, safe := respawnOnSpikes(b); beams != 0 || safe != 0 {
				b.t.Errorf("%+v leaves %d beams and %d safe crystals", c, beams, safe)
			}
		}
	})
}

func TestRespawnNeedsItsCrystals(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		f := b.land.fight
		portal := *f.portal
		up := float64(portal.Y + 1)
		stop := func() {
			if f.stage != "" {
				b.s.stopRespawn(b.land)
			}
			for _, e := range b.all("end_crystal") {
				b.ents.Erase(e, entities.Erased)
			}
			b.s.raisePodium(b.land, true)
			b.pass(1)
		}
		for _, c := range []struct {
			what   string
			places [][2]float64
			begins bool
		}{
			{"on the ring", [][2]float64{{3, 0}, {-3, 0}, {0, 3}, {0, -3}}, true},
			{"a bit farther in", [][2]float64{{2, 0}, {-2, 0}, {0, 2}, {0, -2}}, true},
			{"beside", [][2]float64{{3, 1}, {-3, 1}, {1, 3}, {-1, -3}}, true},
			{"far to the side", [][2]float64{{3, 2}, {-3, 0}, {0, 3}, {0, -3}}, false},
			{"too far out", [][2]float64{{4, 0}, {-3, 0}, {0, 3}, {0, -3}}, false},
			{"one for two sides", [][2]float64{{-1, -1}, {1, 1}}, b.s.known.shares},
			{"two on a side", [][2]float64{{3, 0}, {3, 1}, {0, 3}, {0, -3}}, false},
		} {
			stop()
			for _, at0 := range c.places {
				b.summon("end_crystal", at(at0[0]+.5, up, at0[1]+.5), "")
			}
			b.pass(1)
			if b.s.tryRespawn(b.land); (f.stage != "") != c.begins {
				b.t.Errorf("%s: begins in %q", c.what, f.stage)
			}
		}
		for what, change := range map[string]func(){
			"a dragon alive":         func() { f.killed = false },
			"land that does not run": func() { b.inactive[geom.ChunkPos{X: 7}] = true },
			"a crystal that is gone": func() { b.ents.Erase(b.all("end_crystal")[0], entities.Erased) },
		} {
			stop()
			b.until("the fight", 60, func() bool { return f.settled })
			for _, side := range respawnSides {
				b.summon("end_crystal", block.Far(block.Next(portal, geom.Up), side, 3).Foot(), "")
			}
			b.pass(1)
			change()
			if b.s.tryRespawn(b.land); f.stage != "" {
				b.t.Errorf("begins with %s", what)
			}
			f.killed = true
			clear(b.inactive)
		}
	})
}

// TestRespawnBeforeItsLand puts the last crystal up before all of the land runs, as somebody can who has just come back.
func TestRespawnBeforeItsLand(t *testing.T) {
	for _, owes := range []bool{false, true} {
		t.Run(fmt.Sprintf("owes %t", owes), func(t *testing.T) {
			eachVersionIn(t, theEnd, func(b *lab) {
				respawnReady(b)
				respawnCall(b, respawnSides[:3]...)
				b.inactive[geom.ChunkPos{X: 7}] = true
				b.restart()
				b.pass(30)
				b.land.fight.owed = owes
				b.s.raisePodium(b.land, !owes)
				respawnCall(b, respawnSides[3])
				if b.pass(100); b.land.fight.stage != "" {
					b.t.Error("a respawn in land that does not run")
				}
				clear(b.inactive)
				b.pass(fightCheck)
				if podiumStands(b, false); (endGateways(b) == 2) != owes {
					b.t.Errorf("%d gateways", endGateways(b))
				}
				b.until("a dragon", 700, func() bool { return len(b.all("ender_dragon")) == 1 })
			})
		})
	}
}

// TestRespawnSoonAfterACrystal has a chunk that does not run in the tick of the last crystal, and before anybody looks it runs again.
func TestRespawnSoonAfterACrystal(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		respawnCall(b, respawnSides[:3]...)
		b.until("the tick before a look", fightCheck, func() bool { return b.s.now%fightCheck == fightCheck-1 })
		b.inactive[geom.ChunkPos{X: 7}] = true
		respawnCall(b, respawnSides[3])
		clear(b.inactive)
		if b.pass(5); b.land.fight.stage == "" {
			b.t.Error("the last crystal is forgotten")
		}
	})
}

// TestRespawnThatNobodyWants has four crystals from before the death of the dragon, also when everybody leaves and comes back.
func TestRespawnThatNobodyWants(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		anna, dragon := endBegins(b)
		b.holding(anna, "end_crystal", 4)
		respawnCall(b, respawnSides...)
		endKill(b, dragon)
		for _, next := range []func(){
			func() {},
			func() {
				b.carry(anna, b.in(overworld), at(0.5, 64, 0.5))
				b.pass(2 * fightCheck)
				b.carry(anna, b.land, at(20.5, 64, 0.5))
			},
			b.restart,
		} {
			next()
			b.pass(2 * fightCheck)
			if f := b.land.fight; !f.settled || f.stage != "" || b.s.respawnCorners(b.land) == nil {
				b.t.Errorf("a respawn begins by itself: %+v", f)
			}
			podiumStands(b, true)
		}
	})
}

// TestRespawnOnObsidian calls the dragon back where somebody has taken the whole podium away.
func TestRespawnOnObsidian(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		y := b.land.fight.portal.Y
		b.fill(-3, y-1, -3, 3, y+3, 3, "air")
		for _, side := range respawnSides {
			on := block.Far(pos(0, y, 0), side, 3)
			b.set(on.X, on.Y, on.Z, "obsidian")
		}
		b.restart()
		b.until("the fight", 60, func() bool { return b.land.fight.settled })
		if b.name(0, y, 0) != "air" {
			b.t.Error("the podium comes back by itself")
		}
		b.holding(b.people["Anna"], "end_crystal", 4)
		respawnCall(b, respawnSides...)
		podiumStands(b, false)
		b.until("a dragon", 700, func() bool { return len(b.all("ender_dragon")) == 1 })
	})
}

// TestRespawnWaitsForItsLand takes a crystal away together with the chunk that it is in, while a dragon of somebody else flies around.
func TestRespawnWaitsForItsLand(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		respawnCall(b, respawnSides...)
		b.pass(200)
		b.s.tryRespawn(b.land) // as with one more crystal
		f := b.land.fight
		b.summon("ender_dragon", at(40, 90, 0), "{NoAI:1b,DragonPhase:0}")
		e := b.land.ents.ByUUID(f.crystals[2])
		saved, chunk := b.ents.Save(e), entity.ChunkAt(e.Body.Pos)
		b.inactive[chunk] = true
		b.unload(e)
		if b.pass(100); f.stage != respawnSpikes || !f.killed {
			b.t.Fatalf("without a part of the land: %+v", f)
		}
		podiumStands(b, false)
		if err := b.ents.Enter(must(b.ents.Load(saved)), b.land.Level); err != nil {
			b.t.Fatal(err)
		}
		clear(b.inactive)
		b.until("a dragon", 700, func() bool { return len(b.all("ender_dragon")) == 2 })
	})
}

// TestRespawnOfOldFiles reads what versions before 26.1 write.
func TestRespawnOfOldFiles(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		respawnCall(b, respawnSides...)
		b.pass(300)
		from := b.save()
		c := endFile(from)
		for _, name := range []string{"respawn_stage", "respawn_time", "respawn_crystals"} {
			if !c.Delete(name) {
				b.t.Errorf("the file has no %s", name)
			}
		}
		c.PutBool(respawnOldTag, true)
		b.boot(from)
		if f := b.land.fight; f.stage != respawnStart || f.time != 0 || f.crystals != nil {
			b.t.Errorf("read as %+v", f)
		}
		b.pass(30)
		if f := b.land.fight; len(f.crystals) != 4 {
			b.t.Errorf("the crystals are %v", f.crystals)
		}
		c = endFile(b.save())
		if on, _ := c.Bool(respawnOldTag); on || !c.Has("respawn_stage") {
			b.t.Errorf("a respawn is written as %s", nbt.Format(c))
		}
		b.until("a dragon", 700, func() bool { return len(b.all("ender_dragon")) == 1 })
		c = endFile(b.save())
		if on, there := c.Bool(respawnOldTag); on || !there || c.Has("respawn_stage") {
			b.t.Errorf("written as %s", nbt.Format(c))
		}
	})
}

func TestRespawnRefused(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		b.ears.refuse = only("Spawning ender_dragon", "Priming end_crystal")
		respawnCall(b, respawnSides...)
		b.ears.calls = nil
		asked := func() bool { return b.ears.count("Spawning ender_dragon") == 1 }
		b.until("a question", 700, asked)
		f := b.land.fight
		if f.killed || f.stage != "" || len(b.deeds) != 0 {
			b.t.Errorf("a refused dragon: %+v, %v", f, b.deeds)
		}
		podiumStands(b, false)
		b.ears.calls = nil
		if n := b.until("the next question", 1300, asked); n < fightAgain-1 || n > fightAgain {
			b.t.Errorf("asked again after %d ticks", n)
		}
		b.ears.refuse = nil
		b.until("a dragon", 1300, func() bool { return len(b.all("ender_dragon")) == 1 })
	})
}

// TestRespawnWithoutItsCrystals takes the others away when the first one is about to explode.
func TestRespawnWithoutItsCrystals(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		b.ears.meddle = func(call string, e *entity.Entity, _ any) {
			if call == "Priming end_crystal" {
				for _, other := range b.all("end_crystal") {
					if other != e {
						b.ents.Erase(other, entities.Erased)
					}
				}
			}
		}
		respawnCall(b, respawnSides...)
		b.until("a dragon", 700, func() bool { return len(b.all("ender_dragon")) == 1 })
		if n := b.ears.count("Priming end_crystal"); n != 1 || len(b.all("end_crystal")) != 0 {
			b.t.Errorf("%d crystals want to explode, %d are left", n, len(b.all("end_crystal")))
		}
	})
}
