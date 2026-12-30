package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestNotesCanBeHeard(t *testing.T) {
	s := newScene(t).floor()
	p, at := s.player(), p3(0, 1, 2)
	s.put(at, "note_block")
	s.news.sounds = nil
	p.click(at, geom.North)
	s.run(1)
	if harp := s.b.soundNamed("minecraft:block.note_block.harp"); len(s.news.sounds) != 1 || s.news.sounds[0] != harp {
		t.Errorf("sounds %v, want %d", s.news.sounds, harp)
	}
	s.put(p3(0, 2, 2), "stone")
	s.news.sounds = nil
	p.click(at, geom.North)
	if s.run(1); len(s.news.sounds) != 0 {
		t.Error("a covered note block sounds")
	}
}

func TestHeadsGoOnTopOfNoteBlocks(t *testing.T) {
	whereKnown(t, "minecraft:dragon_head", func(t *testing.T, s *scene) {
		p, at := s.player(), p3(0, 1, 2)
		s.put(at, "note_block")
		p.hold("dragon_head", 5)
		p.click(at, geom.Up)
		s.expect(at, "note_block[note=0]")
		s.expect(p3(0, 2, 2), "dragon_head[rotation=0]")
		p.click(at, geom.Up)
		s.expect(at, "note_block[note=0]")
		s.put(p3(0, 1, 1), "stone") // no room for another one
		p.click(at, geom.North)
		s.expect(at, "note_block[note=1]")
		p.hold("stone", 1)
		s.put(p3(0, 2, 2), "air")
		p.click(at, geom.Up)
		s.expect(at, "note_block[note=2]")
		s.expect(p3(0, 2, 2), "air")
	})
}

func TestTrampledFarmlandLiftsWhoStandsThere(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 2)
	s.put(at, "farmland")
	cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1.9375, Z: 2.5})
	s.b.Land(s.l.Level, at, cow, 5)
	s.expect(at, "dirt")
	if cow.Body.Pos.Y != 2 {
		t.Errorf("the cow stands at %v", cow.Body.Pos.Y)
	}
}

func TestShovelsPutOutCampfires(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at := p3(0, 1, 2)
		s.put(at, "campfire[lit=true]")
		p := s.player()
		p.hold("iron_shovel", 1)
		if s.l.apply(at, &Click{By: p, Side: geom.Up, Stack: p.Held(false)}); s.is(at, block.Lit) {
			t.Error("the campfire burns on")
		}
	})
}

// As seen on the official server: only axes, and honeycomb on a statue without wax, do something else.
func TestStatuesChangeTheirPose(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at, p := p3(0, 1, 2), s.player()
		for _, c := range []struct {
			item, statue, after string
			poses               bool
		}{
			{"iron_hoe", "copper_golem_statue", "copper_golem_statue[copper_golem_pose=sitting]", true},
			{"iron_shovel", "waxed_copper_golem_statue", "waxed_copper_golem_statue[copper_golem_pose=sitting]", true},
			{"shears", "copper_golem_statue[copper_golem_pose=star]", "copper_golem_statue[copper_golem_pose=standing]", true},
			{"stick", "exposed_copper_golem_statue", "exposed_copper_golem_statue[copper_golem_pose=sitting]", true},
			{"honeycomb", "waxed_copper_golem_statue", "waxed_copper_golem_statue[copper_golem_pose=sitting]", true},
			{"honeycomb", "copper_golem_statue", "waxed_copper_golem_statue[copper_golem_pose=standing]", false},
			{"iron_axe", "waxed_copper_golem_statue", "copper_golem_statue[copper_golem_pose=standing]", false},
			{"iron_axe", "copper_golem_statue", "air", false},
		} {
			s.put(at, "air")
			s.put(at, c.statue)
			p.hold(c.item, 1)
			*s.news, s.crowd.hatched = news{}, nil
			p.click(at, geom.North)
			s.expect(at, c.after)
			if sounds := slices.Contains(s.news.sounds, s.b.sounds.StatuePoses); sounds != c.poses {
				t.Errorf("%s on a %s sounds like %v", c.item, c.statue, s.news.sounds)
			} else if c.poses && slices.Contains(s.news.except, p.body.ID) {
				t.Errorf("who uses %s on a statue does not hear it", c.item)
			}
			if revived := len(s.crowd.hatched) > 0; revived != (c.after == "air") {
				t.Errorf("%s on a %s: %v come to life", c.item, c.statue, s.crowd.hatched)
			}
		}
	})
}

// The game of the player plays these itself, so the official server sends them to everybody else.
func TestWhoUsesAToolHearsItOnce(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at, p := p3(0, 1, 2), s.player()
		s.put(p3(0, 4, 2), "stone")
		s.put(p3(0, 3, 2), "weeping_vines_plant")
		for _, c := range []struct{ item, block, after string }{
			{"iron_axe", "oak_log", "stripped_oak_log"}, {"iron_axe", "waxed_copper_block", "copper_block"}, {"iron_axe", "exposed_copper", "copper_block"},
			{"honeycomb", "copper_block", "waxed_copper_block"}, {"iron_hoe", "dirt", "farmland"}, {"iron_shovel", "dirt", "dirt_path"},
			{"shears", "weeping_vines[age=1]", "weeping_vines[age=25]"},
		} {
			to := at
			if c.item == "shears" {
				to = p3(0, 2, 2)
			}
			s.put(to, c.block)
			p.hold(c.item, 1)
			*s.news = news{}
			p.click(to, geom.Up)
			s.expect(to, c.after)
			for i, e := range s.news.except {
				if e != p.body.ID {
					t.Errorf("%s on %s: the player gets message %d of %d, too", c.item, c.block, i+1, len(s.news.except))
				}
			}
			if len(s.news.sounds) == 0 && len(s.news.happens) == 0 {
				t.Errorf("%s on %s is quiet", c.item, c.block)
			}
			s.put(to, "air")
		}
	})
}

func TestFishSwimOutOfBuckets(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		p, at := s.player(), p3(0, 1, 1)
		p.stand(0.5, 1, 0.5, 0, 60)
		p.hold("axolotl_bucket", 1)
		if !s.b.Use(p, false) || s.name(at) != "water" || p.holds() != "1 bucket" || s.crowd.poured != 1 {
			t.Errorf("%s is there, the hand holds %s, and %d swim", s.text(at), p.holds(), s.crowd.poured)
		}
		cage := p3(3, 1, 2)
		s.put(cage, "spawner")
		p.hold("cod_bucket", 1)
		if useCageWith(s.l, cage, s.l.get(cage), &Click{By: p, Stack: p.Held(false)}) != passed {
			t.Error("a bucket changes a spawner")
		}
	})
}

func TestShearsWearOffOnGrass(t *testing.T) {
	s := newScene(t).floor()
	p, at := s.player(), p3(0, 1, 2)
	for tool, points := range map[string]int32{"shears": 1, "diamond_pickaxe": 0} {
		p.hold(tool, 1)
		s.put(at, "short_grass")
		s.worn = 0
		s.b.breakBy(p, at)
		if s.worn != points {
			t.Errorf("%s wear off by %d, want %d", tool, s.worn, points)
		}
	}
}

func TestSpawnersHoldExperienceForEveryTool(t *testing.T) {
	s := newScene(t, func(e *Env) { e.Spoils = barren{e.Spoils} }).floor()
	p, at := s.player(), p3(0, 1, 2)
	p.hold("diamond_pickaxe", 1)
	s.put(at, "redstone_ore")
	if s.b.breakBy(p, at); s.crowd.points != 0 {
		t.Errorf("%d points from ore", s.crowd.points)
	}
	s.put(at, "spawner")
	if s.b.breakBy(p, at); s.crowd.points < 15 || s.crowd.points > 43 {
		t.Errorf("%d points from a spawner", s.crowd.points)
	}
}

// barren is a tool with silk touch.
type barren struct{ Spoils }

func (barren) Experience(item.Stack, int32) int32 { return 0 }
func (barren) Enchanted(item.Stack, key.Key) bool { return true }

// Clients move the blocks of a piston themselves, so they have to know the piston.
func TestNewPistonIsShownBeforeItMoves(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "piston[facing=east]")
	s.put(p3(1, 1, 0), "stone")
	s.run(1)
	s.l.world.ClearChanges()
	s.news.shown = nil
	s.put(p3(-1, 1, 0), "redstone_block")
	if s.run(1); len(s.news.events) != 1 || len(s.news.shown) != 0 {
		t.Errorf("%d events, blocks %v", len(s.news.events), s.news.shown)
	}
	s.put(p3(0, 1, 5), "piston[facing=east]")
	s.put(p3(-1, 1, 5), "redstone_block")
	s.run(1)
	if len(s.news.events) != 2 || len(s.news.shown) != 1 || s.news.shown[0].Pos != p3(0, 1, 5) || s.b.table.Is(s.news.shown[0].State, block.Extended) {
		t.Errorf("%d events, blocks %v", len(s.news.events), s.news.shown)
	}
}
