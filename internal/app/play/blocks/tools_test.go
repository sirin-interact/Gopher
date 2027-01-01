package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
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

// raw are goods of which nothing can be roasted.
type raw struct{ goods }

func (raw) Roast(item.Stack) (cooked item.Stack, ticks int32, recipe key.Key, ok bool) { return }

// uses counts what players have used in a scene.
func uses(t *testing.T, d *registry.Data) (*scene, map[key.Key]int) {
	n := map[key.Key]int{}
	return sceneOf(t, d, "minecraft:overworld", func(e *Env) {
		e.Goods = raw{}
		e.Count = func(_ being, kind, name key.Key, _ int64) {
			if kind == feat.Used {
				n[name]++
			}
		}
	}).floor(), n
}

// Measured: up to 26.2 a shovel puts a campfire out like it makes a path, from 26.3 on like a hand opens a door, which adventurers may.
func TestShovelsPutOutCampfires(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, used := uses(t, d)
		at, p, later := p3(0, 1, 2), s.player(), d.Version.Protocol >= newTools
		for _, c := range []struct {
			side   face
			sneaks bool
			lit    bool
			counts int
		}{{geom.Up, false, false, 1}, {geom.North, false, false, 1}, {geom.Down, false, !later, 0}, {geom.Up, true, later, 1}} {
			s.put(at, "campfire[lit=true]")
			p.hold("iron_shovel", 1)
			p.sneaking = c.sneaks
			clear(used)
			p.click(at, c.side)
			if s.is(at, block.Lit) != c.lit {
				t.Errorf("clicked at the side %d, sneaking %v: burning is %v", c.side, c.sneaks, !c.lit)
			}
			if later {
				c.counts = 0
			}
			if n := used["minecraft:iron_shovel"]; n != c.counts {
				t.Errorf("clicked at the side %d, sneaking %v: %d uses count, want %d", c.side, c.sneaks, n, c.counts)
			}
		}
		s.put(at, "campfire[lit=true]")
		p.sneaking, p.fits = false, func(pos) bool { return false }
		if p.click(at, geom.Up); s.is(at, block.Lit) == later {
			t.Errorf("an adventurer puts it out: %v", later)
		}
	})
}

// Measured: a click that lets a golem out is none of the uses of the axe, and does nothing while its owner sneaks.
func TestAxesFreeGolemsLikeHandsDo(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:copper_golem_statue") == registry.None {
			t.Skip("no statues")
		}
		s, used := uses(t, d)
		at, p := p3(0, 1, 2), s.player()
		s.put(at, "copper_golem_statue")
		p.hold("iron_axe", 1)
		p.sneaking = true
		p.click(at, geom.North)
		s.expect(at, "copper_golem_statue")
		p.sneaking, p.fits = false, func(pos) bool { return false } // an adventurer may, too
		p.click(at, geom.North)
		if s.expect(at, "air"); len(s.crowd.hatched) != 1 || used["minecraft:iron_axe"] != 0 || s.worn != 1 {
			t.Errorf("%v came to life, %d uses count and the axe wore by %d", s.crowd.hatched, used["minecraft:iron_axe"], s.worn)
		}
	})
}

// Measured: plants that float go where a player looks, never to the block that it clicks. This counts as a use only since 26.4.
func TestLilyPadsNeedALook(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, name := range []string{"lily_pad", "frogspawn"} {
			if d.ID("minecraft:item", key.MC(name)) == registry.None {
				continue
			}
			s, used := uses(t, d)
			s.raw(p3(0, 0, 2), "water")
			p := s.player()
			p.stand(0.5, 1, 0.5, south, 45)
			p.hold(name, 2)
			p.click(p3(1, 0, 2), geom.West)
			p.click(p3(0, 0, 2), geom.Up)
			p.click(p3(0, -1, 2), geom.Up)
			s.expect(p3(0, 1, 2), "air")
			want := 0
			if d.Version.Data > lastOf263 {
				want = 1
			}
			if s.b.Use(p, false); used[key.MC(name)] != want {
				t.Errorf("%d uses of %s count, want %d", used[key.MC(name)], name, want)
			}
			s.expect(p3(0, 1, 2), name)
		}
	})
}

// Measured: every bottle of water makes mud, but since 26.4 those that one can throw are gone with it.
func TestThrownBottlesMakeMudToo(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, used := uses(t, d)
		if s.b.known.mud == block.Air {
			t.Skip("no mud")
		}
		at, p := p3(0, 1, 2), s.player()
		for _, name := range []string{"potion", "splash_potion", "lingering_potion"} {
			if d.ID("minecraft:item", key.MC(name)) == registry.None {
				continue
			}
			s.put(at, "dirt")
			p.hold(name, 1)
			p.click(at, geom.Down)
			s.expect(at, "dirt")
			p.click(at, geom.Up)
			s.expect(at, "mud")
			left := "1 glass_bottle"
			if name != "potion" && d.Version.Data > lastOf263 {
				left = ""
			}
			if p.holds() != left || used[key.MC(name)] != 1 {
				t.Errorf("after %s the hand holds %q, and %d uses count", name, p.holds(), used[key.MC(name)])
			}
			s.put(at, "dirt")
			p.hold(name, 1)
			p.creative, p.given = true, nil
			p.click(at, geom.Up)
			if s.expect(at, "mud"); p.holds() != "1 "+name || (len(p.given) == 0) != (d.Version.Data > lastOf263) {
				t.Errorf("in creative mode %s leaves %q and %v", name, p.holds(), p.given)
			}
			p.creative = false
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

// Measured with a shield in the off hand: axes leave blocks alone unless their owner sneaks, hoes and shovels only since 26.3.
func TestShieldsGoBeforeTools(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at, p := p3(0, 1, 2), s.player()
		later := d.Version.Protocol >= newTools
		for _, c := range []struct {
			item, block, after string
			blocked            bool
		}{
			{"iron_axe", "exposed_copper", "copper_block", true}, {"iron_axe", "oak_log", "stripped_oak_log", true},
			{"iron_axe", "waxed_copper_block", "copper_block", true}, {"iron_hoe", "dirt", "farmland", later},
			{"iron_shovel", "grass_block", "dirt_path", later}, {"honeycomb", "copper_block", "waxed_copper_block", false},
			{"shears", "kelp[age=1]", "kelp[age=25]", false},
		} {
			if d.Version.Name == "test" && c.block != "exposed_copper" {
				continue
			}
			s.put(at, "stone")
			for _, sneaks := range []bool{false, true} {
				s.raw(at, c.block)
				p.hold(c.item, 1)
				p.hands[1] = item.Stack{Item: d.ID("minecraft:item", "minecraft:shield"), Count: 1}
				p.sneaking = sneaks
				p.click(at, geom.Up)
				if want := c.after; !c.blocked || sneaks {
					s.expect(at, want)
				} else {
					s.expect(at, c.block)
				}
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

func TestNaturalHeartsGiveExperienceToSilkTouch(t *testing.T) {
	whereKnown(t, "minecraft:creaking_heart", func(t *testing.T, s *scene) {
		s.b.env.Spoils = barren{s.b.env.Spoils}
		for range 50 {
			if points := s.l.experience(s.state("creaking_heart[natural=true]"), item.Stack{}); points < 20 || points > 24 {
				t.Errorf("%d points from a natural heart", points)
			}
		}
		if points := s.l.experience(s.state("creaking_heart[natural=false]"), item.Stack{}); points != 0 {
			t.Errorf("%d points from a heart that somebody has placed", points)
		}
	})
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

// Measured with clicks on the top: since 26.4 those who use flint and steel are told its sound, and TNT makes one.
func TestWhoLightsAFireHearsIt(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		if s.b.sounds.FlintUse == registry.None {
			t.Skip("no sounds")
		}
		p, at, new := s.player(), p3(3, 1, 3), d.Version.Protocol >= hearsFlint
		for _, c := range []struct {
			tool, block string
			sound       registry.ID
			made, own   bool // whether there is a sound, and whether the player gets it
		}{
			{"flint_and_steel", "netherrack", s.b.sounds.FlintUse, true, new}, {"flint_and_steel", "candle[lit=false,waterlogged=false]", s.b.sounds.FlintUse, true, new},
			{"flint_and_steel", "tnt", s.b.sounds.FlintUse, new, new}, {"fire_charge", "netherrack", s.b.sounds.ChargeUse, true, true},
			{"fire_charge", "candle[lit=false,waterlogged=false]", s.b.sounds.ChargeUse, true, true}, {"fire_charge", "tnt", s.b.sounds.ChargeUse, new, new},
		} {
			s.put(at, c.block)
			p.hold(c.tool, 1)
			*s.news = news{}
			p.click(at, geom.Up)
			made, own := false, false
			for i, id := range s.news.sounds {
				if id == c.sound {
					made, own = true, s.news.deaf[i] != p.body.ID
					if want := map[bool]uint8{true: playerSounds, false: blockSounds}[new && id == s.b.sounds.FlintUse]; s.news.sources[i] != want {
						t.Errorf("%s at %s sounds in the category %d", c.tool, c.block, s.news.sources[i])
					}
				}
			}
			if made != c.made || own != c.own {
				t.Errorf("%s at %s: sound %v, for the player %v", c.tool, c.block, made, own)
			}
			s.put(block.Next(at, geom.Up), "air")
			s.put(at, "air")
		}
	})
}
