package game

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	groupSize   = 20
	groupRadius = 32.0
	groupsApart = 304.0
)

// member is a player of a group: most of them walk from one place to the next, some look around, and some hit the air.
type member struct {
	roamer
	who          *person
	middle, goal geom.Vec3
	does, rest   int
	keys         uint8
}

func (m *member) act(t *testing.T, dice *rand.Rand) {
	const forward, pace = 1, 0.2158
	move, keys := in.Move{OnGround: true}, uint8(0)
	switch {
	case m.rest > 0:
		m.rest--
	case m.does < 12:
		dx, dz := m.goal.X-m.pos.X, m.goal.Z-m.pos.Z
		if far := math.Hypot(dx, dz); far < pace {
			angle, out := dice.Float64()*2*math.Pi, groupRadius*math.Sqrt(dice.Float64())
			m.goal, m.rest = geom.Vec3{X: m.middle.X + math.Cos(angle)*out, Z: m.middle.Z + math.Sin(angle)*out}, dice.IntN(40)
		} else {
			keys, m.pos = forward, geom.Vec3{X: m.pos.X + dx/far*pace, Y: m.pos.Y, Z: m.pos.Z + dz/far*pace}
			move.HasPos, move.HasRot, move.Pos, move.Rot = true, true, m.pos, geom.Rot{Yaw: float32(math.Atan2(-dx, dz) * 180 / math.Pi)}
		}
	case m.does < 17:
		if m.heading += 4; dice.IntN(60) == 0 {
			m.rest = dice.IntN(80)
		}
		move.HasRot, move.Rot = true, geom.Rot{Yaw: float32(m.heading)}
	default:
		if m.push(t, in.Swing{}); dice.IntN(20) == 0 {
			m.rest = dice.IntN(40)
		}
	}
	if keys != m.keys {
		m.keys = keys
		m.push(t, in.Input{Flags: keys})
	}
	if move.HasRot {
		m.push(t, move)
	}
	m.push(t, in.TickEnd{})
}

// TestSpeedOfGroups logs what the systems of a tick take while groups of 20 players are 300 blocks apart, each with slimes around it.
// It needs GOPHER_PERF, which may be the number of players.
func TestSpeedOfGroups(t *testing.T) {
	packs, _ := filepath.Glob(filepath.Join(os.Getenv("GOPHER_PACK_DIR"), "*.gvp"))
	if os.Getenv("GOPHER_PERF") == "" || len(packs) == 0 {
		t.Skip("GOPHER_PERF or GOPHER_PACK_DIR is not set")
	}
	players, _ := strconv.Atoi(os.Getenv("GOPHER_PERF"))
	if players < 2 {
		players = 100
	}
	pack := packs[len(packs)-1]
	data, err := versionpack.Load(versionpack.Options{Pack: pack, Bundle: pack + "d", Layouts: codec.Layouts})
	if err != nil {
		t.Fatal(err)
	}
	d := newDisk(data)
	d.workers, d.arena = runtime.GOMAXPROCS(0), 4096
	r := start(t, d, func(o *Options) {
		o.Sessions = session.Settings{Max: players, View: 5, Simulation: 5, ChatLines: -1}
		world := o.World
		o.World = func(dim key.Key, name string) World {
			w := world(dim, name)
			w.Simulation = 5
			return w
		}
	})
	r.run("difficulty easy")
	r.run("gamerule minecraft:spawn_mobs false")
	dice, list, bots := rand.New(rand.NewPCG(1, 2)), make([]*member, players), make([]*roamer, players)
	for i := range list {
		list[i] = &member{does: i % groupSize}
		bots[i] = &list[i].roamer
	}
	r.enter(bots, 5)
	side := int(math.Ceil(math.Sqrt(float64(players) / groupSize)))
	r.do(func() {
		for i, m := range list {
			group := i / groupSize
			m.middle = geom.Vec3{X: float64(group%side) * groupsApart, Z: float64(group/side) * groupsApart}
			m.who = r.station(bots[i], i, geom.Vec3{X: m.middle.X + dice.Float64()*20 - 10, Z: m.middle.Z + dice.Float64()*20 - 10})
			m.goal = m.pos
			forever := entities.Effect{ID: data.ID("minecraft:mob_effect", "minecraft:saturation"), Ticks: entities.Endless}
			r.entities.AddEffect(m.who.body.Entity, forever, entities.ByOrder, nil)
		}
	})
	engine := r.server.Engine()
	wait := func(ticks int) {
		for from := engine.Stats().Ticks; engine.Stats().Ticks < from+uint64(ticks); {
			time.Sleep(10 * time.Millisecond)
		}
	}
	for wait(200); ; wait(50) { // until everybody has land below its feet
		waits := false
		r.do(func() {
			waits = slices.ContainsFunc(list, func(m *member) bool { return r.main().level.Blocks.Column(entity.ChunkAt(m.who.body.Body.Pos)) == nil })
		})
		if !waits {
			break
		}
	}
	r.do(func() {
		level, slime := r.main().level, data.ID("minecraft:entity_type", "minecraft:slime")
		for i, m := range list {
			for range 3 {
				r.entities.Spawn(level, slime, geom.Vec3{X: m.middle.X + dice.Float64()*80 - 40, Y: m.pos.Y, Z: m.middle.Z + dice.Float64()*80 - 40}, entities.Summoned)
			}
			if i%3 == 0 {
				r.entities.DropItem(level, geom.Vec3{X: m.middle.X + 45, Y: m.pos.Y, Z: m.middle.Z + float64(i%40)}, geom.Vec3{}, item.Stack{Item: r.items.Item("minecraft:stone"), Count: 1}, 0)
			}
		}
		engine.AddInput(system{"bots", func(*tick.Tick) {
			for _, m := range list {
				switch p := m.who.body; {
				case !m.link.full:
					r.arrives(&m.roamer)
				case !p.Dead():
					m.pos = p.Body.Pos
					m.act(t, dice)
				default:
					if m.rest--; m.rest < 0 {
						m.rest, m.link.full = 20, false
						m.push(t, in.Respawn{})
					}
				}
			}
		}})
	})
	wait(200)
	measured := make(chan tick.Survey, 1)
	r.do(func() { engine.Survey(10*time.Second, func(s tick.Survey) { measured <- s }) })
	s := <-measured
	r.do(func() {
		if stayed := r.sessions.Online(); stayed != players {
			t.Errorf("%d of %d players are left", stayed, players)
		}
		lines := make([]string, 0, len(s.Parts))
		for _, p := range s.Parts {
			lines = append(lines, fmt.Sprintf("%-28s %7.3f ms", p.Name, float64(p.Spent.Microseconds())/1000/float64(s.Ticks)))
		}
		t.Logf("%d players, %d ticks, %.1f ms each:\n%s", players, s.Ticks, float64(s.Work.Microseconds())/1000/float64(s.Ticks), strings.Join(slices.DeleteFunc(lines, func(l string) bool { return strings.HasSuffix(l, " 0.000 ms") }), "\n"))
	})
}
