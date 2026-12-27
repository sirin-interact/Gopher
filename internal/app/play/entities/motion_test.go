package entities

import (
	"bufio"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// closeEnough is how far a position may be from the recorded one.
const closeEnough = 1e-6

func TestReferenceMotion(t *testing.T) {
	t.Run("small version", func(t *testing.T) { compareMotion(t, entitytest.New()) })
	t.Run("version pack", func(t *testing.T) { compareMotion(t, loadPack(t, "26.4.1")) })
}

func loadPack(t *testing.T, version string) *registry.Data {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	d, err := versionpack.Load(versionpack.Options{Pack: filepath.Join(dir, version+".gvp"), Bundle: filepath.Join(dir, version+".gvpd")})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestEveryVersion(t *testing.T) {
	for _, version := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		t.Run(version, func(t *testing.T) {
			b := newLabWith(t, loadPack(t, version), nil)
			b.blocks.Fill(-8, 63, -8, 8, 63, 8, "stone")
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			p.Inventory.Set(inventorySlots[Chest], b.stack("diamond_chestplate", 1))
			b.drop("stone", 5, 1, 64, 1)
			b.pass(2)
			equal(t, "stones", p.Inventory.Get(0).Count, 5)
			near(t, "armor", p.Value(b.known.armor), 8)
			near(t, "speed", p.Value(b.known.speed), 0.1)
			b.Hurt(p.Entity, b.Damage("minecraft:mob_attack"), 10)
			near(t, "health", float64(p.Health), 20-10*(1-(8-10/2.5)/25))
			b.blocks.Put(0, 64, 0, "lava")
			health := p.Health
			b.pass(hurtPause)
			if p.Health >= health || !p.Flag(b.known.flags, flagBurning) {
				t.Errorf("lava leaves %v of %v health", p.Health, health)
			}
			netherite := b.drop("netherite_ingot", 1, 0.5, 64.5, 0.5)
			netherite.Logic.(*Item).Delay = NeverPicked
			b.pass(20)
			equal(t, "netherite in lava", alive(netherite), true)
			b.Kill(p.Entity)
			if _, ok := b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 6, Y: 64, Z: 6}}); !ok {
				t.Error("no respawn")
			}
			if saved := b.SavePlayer(p); b.LoadPlayer(b.NewPlayer(p.UUID, "Anna", &testInventory{s: b.Entities}, Survival), saved).Level != b.level {
				t.Error("the saved player has no level")
			}
		})
	}
}

func compareMotion(t *testing.T, d *registry.Data) {
	f, err := os.Open("testdata/motion.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b := newLabWith(t, d, nil)
	var scene, line string
	var e *entity.Entity
	now, failed, compared := 0, false, 0
	number := func(s string) float64 {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		return v
	}
	vec := func(w []string) geom.Vec3 { return geom.Vec3{X: number(w[0]), Y: number(w[1]), Z: number(w[2])} }
	for in := bufio.NewScanner(f); in.Scan(); {
		line = in.Text()
		w := strings.Fields(line)
		if len(w) == 0 || w[0] == "#" {
			continue
		}
		if e != nil && w[0] != "=" {
			if alive(e) {
				b.exit(e, entity.Discarded)
			}
			e = nil
		}
		switch w[0] {
		case "scene":
			scene = strings.Join(w[1:], " ")
			b.blocks = entitytest.NewBlocks(d, 8)
			b.level.Blocks = b.blocks
			b.rooms[0].space.Blocks = b.blocks
		case "fill":
			at := func(i int) int32 { return int32(number(w[i])) }
			b.blocks.Fill(at(1), at(2), at(3), at(4), at(5), at(6), w[7])
		case "set":
			b.blocks.Put(int32(number(w[1])), int32(number(w[2])), int32(number(w[3])), w[4])
		case "item", "orb":
			b.last = entity.ID(number(w[1])) - 1
			if w[0] == "item" {
				e = b.newItem(vec(w[2:]), vec(w[5:]), b.stack("netherite_ingot", 1), 0)
			} else {
				e = b.newOrb(vec(w[2:]), 3)
				e.Body.Vel = vec(w[5:])
			}
			e.Body.Rot.Yaw, e.Next = 0, e.Body
			b.enter(e, b.level)
			now, failed = 0, false
		case "=":
			for want := int(number(w[1])); now < want; now++ {
				b.pass(1)
			}
			if failed {
				continue
			}
			compared++
			if gone := len(w) > 9; gone || !alive(e) {
				if gone == alive(e) {
					t.Errorf("%s, entity %d, tick %d: gone %v, want %v", scene, e.ID, now, !alive(e), gone)
				}
				continue
			}
			pos, vel := vec(w[2:]), vec(w[5:])
			if distance(e.Body.Pos, pos) > closeEnough || distance(e.Body.Vel, vel) > closeEnough || strconv.FormatBool(e.Body.OnGround) != w[8] {
				failed = true
				t.Errorf("%s, entity %d, tick %d: at %v with %v ground %v\n want %v with %v ground %s", scene, e.ID, now, e.Body.Pos, e.Body.Vel, e.Body.OnGround, pos, vel, w[8])
			}
		}
	}
	if compared < 400 {
		t.Errorf("only %d positions compared", compared)
	}
}

func distance(a, b geom.Vec3) float64 {
	return max(math.Abs(a.X-b.X), math.Abs(a.Y-b.Y), math.Abs(a.Z-b.Z))
}
