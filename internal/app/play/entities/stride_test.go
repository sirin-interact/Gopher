package entities

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestReferenceStrides compares walking, swimming, climbing and jumping mobs with recorded ones.
func TestReferenceStrides(t *testing.T) {
	t.Run("small version", func(t *testing.T) { compareStrides(t, entitytest.New()) })
	t.Run("version pack", func(t *testing.T) { compareStrides(t, loadPack(t, "26.4.1")) })
}

// The recorded beings use tables for angles, which are a little off.
const strideError = 2e-4

func TestReferenceFlights(t *testing.T) {
	t.Run("small version", func(t *testing.T) { compareFlights(t, entitytest.New()) })
	t.Run("version pack", func(t *testing.T) { compareFlights(t, loadPack(t, "26.4.1")) })
}

func compareFlights(t *testing.T, d *registry.Data) {
	b := newLabWith(t, d, nil)
	compared := b.replay("testdata/flights.txt", closeEnough, func(w []string, at, speed geom.Vec3) *entity.Entity {
		e := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(w[1])), At: at})
		e.Body.Vel, e.Body.Rot = speed, geom.Rot{}
		e.Next = e.Body
		return e
	}, func(*entity.Entity) {})
	if compared < 160 {
		t.Errorf("only %d positions compared", compared)
	}
}

func compareStrides(t *testing.T, d *registry.Data) {
	b := newLabWith(t, d, nil)
	var want steering
	compared := b.replay("testdata/strides.txt", strideError, func(w []string, at, speed geom.Vec3) *entity.Entity {
		e := b.newMob(b.Types.ID(key.MC(w[1])), at)
		e.Body.Vel, e.Body.Rot, e.Body.HeadYaw = speed, geom.Rot{}, 0
		m := e.Logic.(*Mob)
		m.kind = &species{costs: path.Plain, gills: true, flutters: w[1] == "chicken"}
		if w[1] == "spider" {
			m.kind.act = clings
		}
		b.enter(e, b.level)
		number := func(i int) float64 { v, _ := strconv.ParseFloat(w[i], 64); return v }
		want = steering{to: geom.Vec3{X: number(9), Y: number(10), Z: number(11)}, pace: number(12), on: number(12) > 0}
		return e
	}, func(e *entity.Entity) {
		if m := e.Logic.(*Mob); want.on {
			want.hopping = m.mind.want.hopping
			m.mind.want = want
		}
	})
	if compared < 170 {
		t.Errorf("only %d positions compared", compared)
	}
}

func TestReferenceVehicles(t *testing.T) {
	t.Run("small version", func(t *testing.T) { compareVehicles(t, entitytest.New()) })
	t.Run("version pack", func(t *testing.T) { compareVehicles(t, loadPack(t, "26.4.1")) })
}

func compareVehicles(t *testing.T, d *registry.Data) {
	b := newLabWith(t, d, nil)
	compared := b.replay("testdata/vehicles.txt", closeEnough, func(w []string, at, speed geom.Vec3) *entity.Entity {
		e := b.Types.New(b.NewID(), b.newUUID(), b.Types.ID(key.MC(w[1])))
		e.Body.Pos, e.Body.Vel = at, speed
		e.Next = e.Body
		b.loadVessel(e, nil)
		b.enter(e, b.level)
		return e
	}, func(*entity.Entity) {})
	if compared < 285 {
		t.Errorf("only %d positions compared", compared)
	}
}

// replay runs recorded scenes and compares every entity with what the file says. It returns the number of compared positions.
func (b *lab) replay(file string, tolerance float64, start func(w []string, at, speed geom.Vec3) *entity.Entity, before func(*entity.Entity)) (compared int) {
	t, d := b.t, b.data
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var scene, line string
	var e *entity.Entity
	now, failed := 0, false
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
		case "go", "fly":
			e, now, failed = start(w, vec(w[3:]), vec(w[6:])), 0, false
		case "=":
			for ; now < int(number(w[1])); now++ {
				before(e)
				b.pass(1)
			}
			if failed {
				continue
			}
			compared++
			if gone := len(w) > 11; gone || !alive(e) {
				if gone == alive(e) {
					t.Errorf("%s: tick %d: gone %v, want %v", scene, now, !alive(e), gone)
				}
				continue
			}
			pos, vel := vec(w[2:]), vec(w[5:])
			off := max(math.Sqrt(between(pos, e.Body.Pos)), math.Sqrt(between(vel, e.Body.Vel)))
			turned := max(math.Abs(float64(between180(float32(number(w[9]))-e.Body.Rot.Yaw))), math.Abs(number(w[10])-float64(e.Body.Rot.Pitch)))
			if off > tolerance || turned > 0.01 || strconv.FormatBool(e.Body.OnGround) != w[8] {
				failed = true
				t.Errorf("%s: tick %d: off by %.2g, at %v with %v ground %v, looks to %v, want %s", scene, now, off, e.Body.Pos, e.Body.Vel, e.Body.OnGround, e.Body.Rot, line)
			}
		}
	}
	return compared
}

// TestWhoLeavesTheWater: whoever swims against the shore leaps out, after 26.3 only in a tick in which it jumps.
func TestWhoLeavesTheWater(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.blocks.Fill(0, 60, 0, 4, 63, 0, "water")
		for _, jumps := range []bool{true, false} {
			e, m := b.put("cow", 4.54, 63.4, 0.5)
			m.Dull = true
			b.pass(2)
			th := b.shoreThought(e)
			th.b.Pos, th.b.Vel, th.b.Rot.Yaw = geom.Vec3{X: 4.54, Y: 63.5, Z: 0.5}, geom.Vec3{}, -90
			d := drift{}
			equal(t, "moves", th.stride(gait{ahead: 1, pace: 0.2, jump: jumps}, &d), true)
			equal(t, "is at the shore", m.ground.X, true)
			equal(t, fmt.Sprintf("leaps out, jumps: %t", jumps), th.b.Vel.Y == hopOut, jumps || b.data.Version.Data <= version263)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestLaddersGoOnInTrapdoors counts the ticks in which a zombie sinks by nearly a block.
func TestLaddersGoOnInTrapdoors(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-1, 64, -1, 1, 72, 1, "stone")
		b.blocks.Fill(0, 64, 0, 0, 72, 0, "air")
		for above, want := range map[string]int{
			"oak_trapdoor[facing=north,half=bottom,open=true]": 8, "iron_trapdoor[facing=north,half=top,open=true]": 8,
			"oak_trapdoor[facing=south,half=bottom,open=true]": 6, "air": 6,
		} {
			b.blocks.Fill(0, 64, 0, 0, 67, 0, "ladder[facing=north]")
			b.blocks.Put(0, 68, 0, above)
			e, _ := b.put("zombie", 0.5, 68.9, 0.5)
			equal(t, above, b.until("it is at the ladder", 20, func() bool { return e.Body.Pos.Y <= 68 }), want)
			b.exit(e, entity.Discarded)
		}
		b.blocks.Put(0, 67, 0, "oak_trapdoor[facing=north,half=bottom,open=true]")
		b.blocks.Put(0, 68, 0, "oak_trapdoor[facing=north,half=bottom,open=true]")
		e, _ := b.put("zombie", 0.5, 68.9, 0.5)
		equal(t, "above another trapdoor", b.until("it is at the lower one", 20, func() bool { return e.Body.Pos.Y <= 68 }), 6)
	})
}
