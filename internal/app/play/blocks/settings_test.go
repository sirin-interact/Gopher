package blocks

import (
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// decided changes some of the usual settings.
func decided(change func(*Settings)) func(*tick.Level) Settings {
	return func(*tick.Level) Settings {
		set := Usual()
		change(&set)
		return set
	}
}

func TestSettingsOfHoppers(t *testing.T) {
	line := func(change func(*Settings)) (s *scene, first, second int) {
		s = newScene(t, func(e *Env) { e.Settings = decided(change) }).floor()
		s.put(p3(0, 3, 0), "chest")
		s.put(p3(0, 2, 0), "hopper[facing=down]")
		s.put(p3(0, 1, 0), "chest")
		s.stock(p3(0, 3, 0), 0, "stone", 40)
		first = s.until(200, "the first items", func() bool { return s.count(p3(0, 1, 0)) > 0 })
		n := s.count(p3(0, 1, 0))
		second = s.until(200, "the next items", func() bool { return s.count(p3(0, 1, 0)) > n })
		return s, int(n), second
	}
	if _, n, pause := line(func(*Settings) {}); n != 1 || pause != 8 {
		t.Errorf("a hopper moves %d items every %d ticks", n, pause)
	}
	if _, n, pause := line(func(set *Settings) { set.HopperPause, set.HopperAmount = 20, 16 }); n != 16 || pause != 20 {
		t.Errorf("a hopper moves %d items every %d ticks, want 16 every 20", n, pause)
	}
	s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.HopperCheck = 50 }) }).floor()
	s.put(p3(0, 2, 0), "hopper[facing=down]")
	s.put(p3(0, 1, 0), "chest")
	s.run(2)
	s.stock(p3(0, 2, 0), 0, "stone", 1)
	if wait := s.until(200, "the item", func() bool { return s.count(p3(0, 1, 0)) > 0 }); wait < 40 {
		t.Errorf("a hopper looks again after %d ticks, want about 50", wait)
	}
}

func TestSettingsOfPlants(t *testing.T) {
	ripe := func(growth map[key.Key]int) (n int) {
		s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.Growth = growth }) })
		s.random = true
		s.rules["minecraft:random_tick_speed"] = 30
		s.fill(p3(-12, 0, -12), p3(12, 0, 12), "dirt")
		s.fill(p3(-4, 0, -4), p3(4, 0, 4), "farmland[moisture=7]")
		s.raw(p3(0, 0, 0), "water")
		s.fill(p3(-4, 1, -4), p3(-4, 1, 4), "wheat")
		s.run(1200)
		for z := int32(-4); z <= 4; z++ {
			if p := p3(-4, 1, z); s.name(p) == "wheat" {
				n += s.b.table.Get(s.l.get(p), block.Age)
			}
		}
		return n
	}
	none, usual, fast := ripe(map[key.Key]int{"minecraft:wheat": 0}), ripe(nil), ripe(map[key.Key]int{"minecraft:wheat": 400})
	if none != 0 || usual == 0 || fast < 2*usual {
		t.Errorf("wheat is %d, %d and %d steps old with a growth of 0, 100 and 400 percent", none, usual, fast)
	}

	s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.Cane = 5 }) })
	s.random = true
	s.rules["minecraft:random_tick_speed"] = 300
	s.fill(p3(-3, 0, -3), p3(3, 0, 3), "dirt")
	s.raw(p3(1, 0, 0), "water")
	s.put(p3(0, 1, 0), "sugar_cane")
	s.until(60000, "a high plant", func() bool { return s.name(p3(0, 5, 0)) == "sugar_cane" })
	s.run(3000)
	s.expect(p3(0, 6, 0), "air")
}

func TestFrostCanBeSwitchedOff(t *testing.T) {
	s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.NoFrost = true }) }).floor()
	s.sky.rain, s.random = true, true
	s.rules["minecraft:random_tick_speed"] = 100
	s.snowy()
	s.put(p3(5, 0, 5), "water")
	s.run(2000)
	s.expect(p3(5, 0, 5), "water")
	s.expect(p3(2, 1, 2), "air")
}

func TestWorldsStandStill(t *testing.T) {
	s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.Still, set.StillEntities = true, true }) }).floor()
	s.random = true
	s.rules["minecraft:random_tick_speed"] = 100
	s.put(p3(0, 0, 0), "farmland")
	s.put(p3(0, 1, 0), "wheat")
	s.put(p3(5, 2, 0), "hopper[facing=down]")
	s.put(p3(5, 1, 0), "chest")
	s.stock(p3(5, 2, 0), 0, "stone", 1)
	s.run(200)
	s.expect(p3(0, 1, 0), "wheat[age=0]")
	if n := s.count(p3(5, 1, 0)); n != 0 {
		t.Errorf("a hopper has moved %d items", n)
	}
}

func TestSettingsOfBodies(t *testing.T) {
	high := 6
	s := newScene(t, func(e *Env) {
		e.Settings = decided(func(set *Settings) { set.TNTCeiling, set.FallCeiling, set.AnchoredTNT = &high, &high, true })
	}).floor()
	s.put(p3(0, 12, 0), "sand")
	s.put(p3(0, 4, 8), "sand")
	s.put(p3(8, 12, 0), "redstone_block")
	s.put(p3(8, 11, 0), "tnt")
	s.run(20)
	if s.crowd.dropped["sand"] != 1 || len(s.l.bodies) != 0 {
		t.Errorf("dropped %v, %d bodies are left", s.crowd.dropped, len(s.l.bodies))
	}
	s.expect(p3(0, 1, 8), "sand")

	s.raw(p3(-8, 1, -8), "water[level=2]")
	s.raw(p3(-7, 1, -8), "water[level=4]")
	s.l.prime(p3(-8, 1, -8), nil, 40)
	s.run(30)
	for _, e := range s.l.bodies {
		if at := e.Body.Pos; at.X > -7.3 {
			t.Errorf("water has carried TNT to %v", at)
		}
	}
}

func TestExplosionsWithoutKnockback(t *testing.T) {
	for _, off := range []bool{false, true} {
		s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.NoKnockback = off }) }).floor()
		p := s.player()
		p.stand(3.5, 1, 0.5, south, 0)
		s.l.explode(&explosion{at: geom.Vec3{X: 0.5, Y: 1.5, Z: 0.5}, power: 3})
		if stays := p.Body().Body.Vel == (geom.Vec3{}); stays != off {
			t.Errorf("without knockback %t: speed %v", off, p.Body().Body.Vel)
		}
	}
}

func TestSpawnersTakeTurns(t *testing.T) {
	for every, want := range map[int32]int{1: 3, 5: 3, 0: 0} {
		s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.CageEvery = every }) }).floor()
		s.rules["minecraft:spawner_blocks_work"] = 1
		s.put(p3(0, 1, 0), "spawner")
		s.b.SetEntityData(s.l.Level, p3(0, 1, 0), nbt.NewCompound().Put("SpawnData", caged("minecraft:zombie")).Put("Delay", int16(20)).Put("SpawnCount", int16(3)))
		s.run(18)
		if n := len(s.crowd.hatched); n != 0 {
			t.Errorf("%d zombies after 18 ticks, with a turn every %d ticks", n, every)
		}
		s.run(10)
		if n := len(s.crowd.hatched); n != want {
			t.Errorf("%d zombies after 28 ticks, want %d with a turn every %d ticks", n, want, every)
		}
	}
}

// TestFrozenBlocks: plugins show their own blocks as states of these ones, which nothing around may change.
func TestFrozenBlocks(t *testing.T) {
	custom := map[string]string{
		"NoteBlock": "note_block[instrument=bass,note=7]", "TripWireBlock": "tripwire[east=true,attached=true]",
		"ChorusPlantBlock": "chorus_plant[up=true,north=true]",
	}
	for class, text := range custom {
		for _, on := range []bool{false, true} {
			s := newScene(t, func(e *Env) {
				if on {
					e.Frozen = []string{class}
				}
			}).floor()
			at := p3(0, 2, 0)
			s.put(p3(0, 1, 0), "stone")
			s.raw(at, text)
			before := s.l.get(at)
			for _, beside := range []pos{p3(0, 3, 0), p3(1, 2, 0), p3(0, 2, 1)} {
				s.put(beside, s.name(at))
			}
			s.put(p3(0, 1, 0), "redstone_block")
			s.run(20)
			if same := s.l.get(at) == before; same != on {
				t.Errorf("%s, frozen %t: %s became %s", class, on, text, s.text(at))
			}
		}
	}
}

func TestChestsGetNewLoot(t *testing.T) {
	for _, on := range []bool{false, true} {
		s := newScene(t, func(e *Env) {
			e.Settings = decided(func(set *Settings) { set.Refills = loot.Refills{On: on, Most: -1, Again: true} })
		}).floor()
		at := p3(0, 1, 2)
		s.put(at, "chest")
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("LootTable", "test:loot"))
		p := s.player()
		p.stand(0.5, 1, 0.5, south, 0)
		look := func() int32 {
			p.click(at, geom.North)
			n := s.count(at)
			s.l.peek(at).Inventory.Set(0, item.Stack{})
			time.Sleep(2 * time.Millisecond)
			return n
		}
		first := look()
		p.spectator = true
		if n := look(); n != 0 {
			t.Errorf("refills %t: a spectator finds %d new items", on, n)
		}
		p.spectator = false
		if second := look(); first != 1 || (second == 1) != on {
			t.Errorf("refills %t: %d and %d items", on, first, second)
		}
		saved := s.b.EntityData(s.l.Level, at)
		if table, _ := saved.String("LootTable"); (table != "") != on || !saved.Has("Items") {
			t.Errorf("refills %t: saved %s", on, nbt.Format(saved))
		}
	}
}

func TestWaterOverLava(t *testing.T) {
	flows := func(ticks int32) int {
		s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.OverLava = ticks }) }).floor()
		s.fill(p3(0, 0, 0), p3(1, 0, 0), "lava")
		s.fill(p3(-1, 1, -1), p3(2, 1, 1), "stone")
		s.fill(p3(0, 1, 0), p3(1, 1, 0), "air")
		s.put(p3(0, 1, 0), "water")
		return s.until(200, "water", func() bool { return s.name(p3(1, 1, 0)) == "water" })
	}
	if usual, slow := flows(5), flows(40); usual > 6 || slow < 39 {
		t.Errorf("water needs %d and %d ticks over lava", usual, slow)
	}
}

func TestFrostStays(t *testing.T) {
	melts := func(change func(*Settings)) (ticks int) {
		s := newScene(t, func(e *Env) { e.Settings = decided(change) }).floor()
		for i := range int32(27) {
			s.raw(p3(i%3, 1+i/3%3, i/9), "frosted_ice")
		}
		placedFrost(s.l, p3(1, 2, 1), s.l.get(p3(1, 2, 1)), block.Air, false) // the others wait for nothing and stay
		for ; ticks < 3000 && s.name(p3(1, 2, 1)) == "frosted_ice"; ticks++ {
			s.run(1)
		}
		return ticks
	}
	if got := melts(func(set *Settings) { set.LastingFrost = true }); got != 3000 {
		t.Errorf("ice that stays melts after %d ticks", got)
	}
	if usual, slow := melts(func(*Settings) {}), melts(func(set *Settings) { set.FrostLeast, set.FrostMost = 400, 401 }); usual == 3000 || slow < usual+300 {
		t.Errorf("ice melts after %d and %d ticks", usual, slow)
	}
}

func TestCatsMayLeaveChestsAlone(t *testing.T) {
	for _, heedless := range []bool{false, true} {
		s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.HeedlessLids = heedless }) }).floor()
		s.put(p3(2, 1, 2), "chest")
		s.crowd.cats = map[pos]bool{p3(2, 1, 2): true}
		if got := s.l.lidBlocked(p3(2, 1, 2)); got == heedless {
			t.Errorf("a cat keeps a chest shut: %v", got)
		}
		s.put(p3(2, 2, 2), "stone")
		if !s.l.lidBlocked(p3(2, 1, 2)) {
			t.Error("a chest opens below a stone")
		}
	}
}

func TestPatientBees(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:beehive") == registry.None {
			t.Skip("no hives")
		}
		for _, patient := range []bool{false, true} {
			s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Settings = decided(func(set *Settings) { set.PatientBees = patient }) }).floor()
			at := p3(2, 3, 2)
			s.put(at, "beehive[facing=north]")
			s.enter(at, false, 20)
			s.crowd.walled = true
			s.run(30)
			s.crowd.doors, s.crowd.walled = nil, false
			wait := s.until(1000, "a bee", func() bool { return len(s.crowd.doors) > 0 })
			if patient && (wait < 250 || wait > hiveAgain) || !patient && wait > 1 {
				t.Errorf("patient %v: it is out after %d ticks", patient, wait)
			}
		}
	})
}

func TestSettingsOfFarmland(t *testing.T) {
	left := func(change func(*Settings)) (dry, wet string) {
		s := newScene(t, func(e *Env) { e.Settings = decided(change) }).floor()
		s.random = true
		s.rules["minecraft:random_tick_speed"] = 200
		s.put(p3(0, 0, 0), "farmland[moisture=0]")
		s.put(p3(8, 0, 8), "farmland[moisture=7]")
		s.run(600)
		return s.name(p3(0, 0, 0)), s.name(p3(8, 0, 8))
	}
	if dry, wet := left(func(*Settings) {}); dry != "dirt" || wet != "dirt" {
		t.Errorf("without water farmland becomes %s and %s", dry, wet)
	}
	if dry, wet := left(func(set *Settings) { set.DryFarm = 0 }); dry != "farmland" || wet != "farmland" {
		t.Errorf("where dry farmland rests, there is %s and %s", dry, wet)
	}
	if dry, wet := left(func(set *Settings) { set.WetFarm = 0 }); dry != "dirt" || wet != "farmland" {
		t.Errorf("where wet farmland rests, there is %s and %s", dry, wet)
	}
}

func TestSettingsOfFire(t *testing.T) {
	for _, delay := range []int32{5, 200} {
		s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.FireDelay = delay }) }).floor()
		s.put(p3(0, 1, 0), "fire")
		if n := s.until(3000, "the end of the fire", func() bool { return s.name(p3(0, 1, 0)) != "fire" }); n < int(delay) || n > 12*(int(delay)+10) {
			t.Errorf("a fire with a delay of %d is out after %d ticks", delay, n)
		}
	}
}

func TestSettingsOfPortals(t *testing.T) {
	for reach, there := range map[int32]bool{16: true, 4: false} {
		s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.PortalReach = reach }) })
		s.fill(p3(7, 20, -4), p3(14, 20, 4), "stone")
		at, ok := s.b.MakePortal(s.l.Level, p3(0, 21, 0), 0, s.b.PortalReach(s.l.Level), nil)
		if !ok || (at.Y == 21 && at.X >= 7) != there {
			t.Errorf("with a reach of %d the portal is at %v, %v", reach, at, ok)
		}
	}
}

// earshot notes how far events are heard.
type earshot struct {
	*news
	event registry.LevelEvent
	far   float64
}

func (e *earshot) Nearby(l *tick.Level, at geom.Vec3, far float64, but entity.ID, m out.Message) {
	if x, ok := m.(*out.WorldEvent); ok && x.Code == e.event {
		e.far = far
	}
	e.news.Nearby(l, at, far, but, m)
}

func TestHowFarPortalsAreHeard(t *testing.T) {
	ear := &earshot{news: &news{}}
	s := newScene(t, func(e *Env) {
		e.Audience, e.Settings = ear, decided(func(set *Settings) { set.PortalHeard = 300 })
	}).floor()
	ear.event = s.b.data.LevelEvents["SOUND_END_PORTAL_SPAWN"]
	p := s.player()
	p.creative = true
	p.hold("ender_eye", 1)
	p.stand(1.5, 1, 1.5, 0, 0)
	for i := range int32(3) {
		s.put(p3(i, 1, -1), "end_portal_frame[facing=south,eye=true]")
		s.put(p3(i, 1, 3), "end_portal_frame[facing=north,eye=true]")
		s.put(p3(-1, 1, i), "end_portal_frame[facing=east,eye=true]")
		s.put(p3(3, 1, i), "end_portal_frame[facing=west,eye=true]")
	}
	s.put(p3(3, 1, 2), "end_portal_frame[facing=west]")
	if p.click(p3(3, 1, 2), geom.Up); ear.far != 300 {
		t.Errorf("the portal is heard %v blocks away", ear.far)
	}
}
