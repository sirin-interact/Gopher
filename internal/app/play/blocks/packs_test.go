package blocks

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// eachVersion runs f with the version made by hand, and with the real packs when GOPHER_PACK_DIR names their folder.
func eachVersion(t *testing.T, f func(t *testing.T, d *registry.Data)) {
	t.Run("test", func(t *testing.T) { f(t, blocktest.New()) })
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		return
	}
	for _, v := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		t.Run(v, func(t *testing.T) { f(t, readPack(t, filepath.Join(dir, v))) })
	}
}

func readPack(t testing.TB, path string) *registry.Data {
	t.Helper()
	d, err := versionpack.Load(versionpack.Options{Pack: path + ".gvp", Bundle: path + ".gvpd"})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

var chosen *registry.Data

// usualVersion is the version of all tests that play in one only: the one made by hand, or the one GOPHER_BLOCKS_VERSION
// names in the folder of packs. Behaviour that works by hand-made facts alone shows up like this.
func usualVersion(t testing.TB) *registry.Data {
	name := os.Getenv("GOPHER_BLOCKS_VERSION")
	if name == "" {
		return blocktest.New()
	}
	if chosen == nil {
		chosen = readPack(t, filepath.Join(os.Getenv("GOPHER_PACK_DIR"), name))
	}
	return chosen
}

// notes keeps warnings.
type notes struct {
	testing.TB
	list []string
}

func (n *notes) Warnf(format string, args ...any) {
	n.list = append(n.list, fmt.Sprintf(format, args...))
}
func (n *notes) Errorf(format string, args ...any) { n.TB.Errorf(format, args...) }

func TestUnknownClassesAreNamedOnce(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		n := &notes{TB: t}
		sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Log = n })
		classes := map[string]bool{}
		for _, line := range n.list {
			class := strings.Fields(line)[3]
			if classes[class] {
				t.Errorf("%s is named twice", class)
			}
			classes[class] = true
		}
		without := slices.DeleteFunc(classNames(d), func(name string) bool { return !classes[name] })
		allowed := []string{"StrangeBlock"}
		for _, name := range without {
			if !slices.Contains(allowed, name) {
				t.Errorf("%s has no behaviour", name)
			}
		}
		t.Logf("%d classes without behaviour: %v", len(without), without)
	})
}

func classNames(d *registry.Data) (names []string) {
	for i := range d.Blocks {
		if !slices.Contains(names, d.Blocks[i].Class) {
			names = append(names, d.Blocks[i].Class)
		}
	}
	return names
}

// Every state is put into the world with everything that follows, ticked, saved and broken again.
func TestEveryStateLivesAndBreaks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		s.sky.rain = true
		spots := []pos{p3(0, 1, 0), p3(8, 1, 8), p3(-8, 1, 8), p3(8, 1, -8)}
		for from := registry.State(0); int(from) < len(d.States); from += registry.State(len(spots)) {
			for i, p := range spots {
				if n := from + registry.State(i); int(n) < len(d.States) {
					s.l.set(p, n, notify)
				}
			}
			s.run(1)
			for _, p := range spots {
				now := s.l.get(p)
				e := s.l.entity(p)
				if has := d.BlockOf(now).Entity != registry.None; has != (e != nil) {
					t.Fatalf("%s: block entity %v", s.text(p), e)
				}
				if e != nil && s.b.Saved(s.l.Level, p) == nil {
					t.Fatalf("%s cannot be saved", s.text(p))
				}
				if k := s.l.kind(now); k.random != nil {
					k.random(s.l, p, now)
				}
				s.l.destroy(p, true)
				if s.l.get(p) != block.Air {
					s.l.set(p, block.Air, notify)
				}
				if s.l.get(p) != block.Air || s.l.entity(p) != nil {
					t.Fatalf("%s is left of %s", s.text(p), d.AppendState(nil, now))
				}
			}
			if from%4096 < 4 {
				s.fill(p3(-20, 1, -20), p3(20, 12, 20), "air")
				s.fill(p3(-20, 0, -20), p3(20, 0, 20), "stone")
				for e := range s.crowd.store.All() {
					s.crowd.store.Remove(e.ID, entity.Discarded)
				}
			}
		}
	})
}

// Every item with a block can be put down somewhere by a player, and its block can be broken by hand.
func TestEveryBlockCanBePlacedAndBroken(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld")
		p := s.player()
		at := p3(0, 2, 0)
		grounds := []string{"stone", "dirt", "sand", "farmland", "soul_sand", "end_stone", "water", "crimson_nylium"}
		// Everything fits on the ground, in water, below a ceiling, at a wall or beside water.
		tries := []struct {
			ceiling, wall, inside string
			click                 pos
			side                  geom.Face
			yaw, pitch            float32
		}{
			{"air", "air", "air", p3(0, 1, 0), geom.Up, south, 45},
			{"air", "air", "water", p3(0, 1, 0), geom.Up, south, 45},
			{"stone", "air", "air", p3(0, 3, 0), geom.Down, south, -60},
			{"air", "jungle_log", "air", p3(0, 2, 1), geom.North, south, 0},
		}
		if d.ID("minecraft:block", "minecraft:jungle_log") == registry.None {
			tries[3].wall = "oak_log"
		}
		placeSomewhere := func(id registry.ID) bool {
			for _, try := range tries {
				for _, ground := range grounds {
					s.fill(p3(-3, 0, -3), p3(3, 6, 3), "air")
					s.fill(p3(-3, 0, -3), p3(3, 0, 3), "stone")
					s.fill(p3(-3, 1, -3), p3(3, 1, 3), ground)
					s.raw(p3(-1, 1, 0), "water")
					s.raw(p3(0, 3, 0), try.ceiling)
					s.raw(p3(0, 2, 1), try.wall)
					if try.inside != "air" {
						s.raw(at, try.inside)
						s.raw(p3(0, 3, 0), try.inside)
					}
					p.stand(0.5, 1.5, -1.5, try.yaw, try.pitch)
					p.hands[0] = item.Stack{Item: id, Count: 1}
					before := s.l.get(at)
					if class := d.Blocks[d.Items[id].Block].Class; class == "LilyPadBlock" || class == "FrogspawnBlock" {
						p.body.Body.Rot.Pitch = 29
						s.b.Use(p, false)
					} else {
						p.click(try.click, try.side)
					}
					if s.l.get(at) != before {
						return true
					}
				}
			}
			return false
		}
		placed := 0
		for i := range d.Items {
			if id := d.Items[i].Block; id <= 0 || d.Blocks[id].Class == "LiquidBlock" {
				continue
			}
			if !placeSomewhere(registry.ID(i)) {
				t.Errorf("%s cannot be placed", d.Items[i].Key)
				continue
			}
			placed++
			s.run(1)
			now := s.l.get(at)
			if hardness := s.b.table.Info(now).Hardness; hardness >= 0 && !s.b.table.Any(now, registry.Air) && !s.b.breakBy(p, at) {
				t.Errorf("%s cannot be broken", s.text(at))
			}
		}
		t.Logf("%d blocks were placed and broken", placed)
	})
}

func TestStatesAreSavedWhole(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		b := sceneOf(t, d, "minecraft:overworld").b
		for s := range registry.State(len(d.States)) {
			c := nbt.NewCompound().Put("state", b.table.Data.SaveState(s))
			if back := readState(b.table, c, "state"); back != s {
				t.Fatalf("%s comes back as %s", d.AppendState(nil, s), d.AppendState(nil, back))
			}
		}
	})
}

// What the rules look up by name has to exist, at least in the newest version.
func TestNamesExist(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		newer := map[string]key.Key{"IceCrack": "minecraft:brittle_ice", "GeyserErupts": "minecraft:potent_sulfur", "BucketEmptyCube": "minecraft:potent_sulfur", "MushroomBounces": "minecraft:shelf_mushroom"}
		for field, name := range soundNames {
			if with, ok := newer[field]; ok && d.ID("minecraft:block", with) == registry.None {
				continue
			}
			if d.ID("minecraft:sound_event", key.MC(name)) == registry.None {
				t.Errorf("no sound %s for %s", name, field)
			}
		}
		b := sceneOf(t, d, "minecraft:overworld").b
		groups := reflect.ValueOf(b.tags)
		for i := range groups.NumField() {
			empty := true
			for _, word := range groups.Field(i).Interface().(block.Set) {
				empty = empty && word == 0
			}
			if empty && groups.Type().Field(i).Name != "HoldsSpawn" { // which names fluids only
				t.Errorf("no block belongs to %s", groups.Type().Field(i).Name)
			}
		}
	})
}

// readyVersion is the newest real version, for blocks that the version made by hand does not have.
func readyVersion(t *testing.T) *registry.Data {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	return readPack(t, filepath.Join(dir, "26.4.1"))
}

func TestFacesOfRealBlocksAgreeWithTheirBoxes(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		table, err := block.New(d)
		if err != nil {
			t.Fatal(err)
		}
		blocktest.CheckFaces(t, table, rand.New(rand.NewPCG(5, 6)), 300000)
	})
}
