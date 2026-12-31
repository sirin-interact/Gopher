package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestTimeWithoutPlayers looks at how fast beings get ready to vanish.
func TestTimeWithoutPlayers(t *testing.T) {
	for _, darkness := range []uint8{0, night} {
		inEveryPack(t, testSky{darkness: darkness}, func(t *testing.T, b *lab) {
			b.join("Anna", 0.5, 64, 0.5)
			monster := int32(300)
			if darkness == night {
				monster = 100
			}
			for name, want := range map[string]int32{
				"husk": monster, "creeper": monster, "piglin": monster, "silverfish": monster, "slime": 100, "hoglin": 100, "cow": 100,
				"pillager": 200, "vindicator": 200, "ravager": 200, "witch": 200, "vex": 300, // raiders with a will have 300
			} {
				e, m := b.put(name, 47.5, 64, 0.5)
				m.Still = true
				b.pass(100)
				equal(t, name+": time that counts after 100 ticks", m.mind.idle, want)
				if m.Stays = true; b.data.Version.Data < staysRest {
					want = 0
				} else {
					want *= 2
				}
				b.pass(100)
				equal(t, name+": of one that never vanishes", m.mind.idle, want)
				b.exit(e, entity.Discarded)
			}
		})
	}
}

func TestWhoStrollsAlone(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		moves := func(name string, ticks int) bool {
			if !b.has(key.MC(name)) {
				return true
			}
			e, m := b.put(name, 40.5, 64, 0.5)
			defer b.exit(e, entity.Discarded)
			at := e.Body.Pos
			for range ticks {
				m.mind.idle = boredAfter / 2 // or it vanishes
				if b.pass(1); between(geom.Vec3{X: e.Body.Pos.X, Y: at.Y, Z: e.Body.Pos.Z}, at) > 1 {
					return true
				}
			}
			return false
		}
		for _, name := range []string{
			"armadillo", "axolotl", "camel", "frog", "goat", "hoglin", "iron_golem", "piglin", "piglin_brute", "sniffer", "villager", "warden", "zoglin", "breeze",
			"camel_husk", "copper_golem", "creaking",
		} {
			equal(t, name+" strolls", moves(name, 6000), true)
		}
		for _, name := range []string{"cow", "zombie", "pillager", "wolf"} {
			equal(t, name+" strolls", moves(name, 600), false)
		}
	})
}

func TestMonstersAppearInACircle(t *testing.T) {
	b := newWild(t, `{"spawners": {"monster": [{"type": "minecraft:spider", "weight": 1, "minCount": 4, "maxCount": 4}]}}`, &testSky{darkness: night})
	b.place(-192, 60, -192, 191, 63, 191, "stone")
	b.light(64)
	b.join("Anna", 0.5, 64, 0.5)
	x := spawning{b.Entities}
	for p, want := range map[geom.ChunkPos]bool{{X: 7, Z: 1}: true, {X: -8, Z: -2}: true, {X: 5, Z: 5}: true, {X: 7, Z: 7}: false, {X: -8, Z: 5}: false, {X: 8, Z: 0}: false} {
		found := false
		for n := range uint64(2000) {
			tk, k := &tick.Tick{Number: n}, tick.RegionKey{X: p.X >> tick.RegionShift, Z: p.Z >> tick.RegionShift}
			x.Regions(tk, nil)
			found = found || len(x.Compute(tk, 0, k, []geom.ChunkPos{p}, nil)) > 0
		}
		equal(t, fmt.Sprint("somebody appears around ", p), found, want)
	}
}

func TestWhoFillsTheLimits(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		kind := b.Types.ID("minecraft:zombie")
		far := b.Spawn(b.level, kind, geom.Vec3{X: 200.5, Y: 64, Z: 0.5}, Naturally)
		named := b.Spawn(b.level, kind, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, Naturally)
		named.Logic.(*Mob).Stays = true
		b.Spawn(b.level, kind, geom.Vec3{X: 9.5, Y: 64, Z: 0.5}, Naturally)
		for all, want := range map[bool]int32{false: 2, true: 2} {
			r := b.rooms[0]
			r.set.CountAll = all
			r.zone.move(r)
			b.count(r)
			group := b.data.Entities[kind].Category
			equal(t, "all zombies that count", r.census.total[group], want)
			equal(t, "those of the player", r.census.at[0][group], want-1)
		}
		b.exit(far, entity.Discarded)
	})
}

// TestWhoFillsTheLimitsAndStays has beings that never vanish. Those of the official server that count all the same are the first ones.
func TestWhoFillsTheLimitsAndStays(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		r := b.rooms[0]
		r.set.CountAll = true
		r.zone.move(r)
		for _, c := range []struct {
			name   string
			change func(e *entity.Entity, m *Mob)
			want   int32
		}{
			{"zombie_villager", func(_ *entity.Entity, m *Mob) { m.Nature.(*deadVillager).Trader.XP = 5 }, 1},
			{"zombie_villager", func(_ *entity.Entity, m *Mob) { m.Nature.(*deadVillager).Left = 1000 }, 1},
			{"shulker", nil, 1}, {"piglin_brute", nil, 1}, {"elder_guardian", nil, 1}, {"warden", nil, 1}, {"wandering_trader", nil, 1},
			{"creaking", func(_ *entity.Entity, m *Mob) { m.Nature.(*Creaking).Home = &geom.BlockPos{Y: 64} }, 1},
			{"ocelot", func(_ *entity.Entity, m *Mob) { m.Nature.(*Ocelot).Trusts = true }, 1},
			{"zombie_villager", func(_ *entity.Entity, m *Mob) { m.Nature.(*deadVillager).Trader.XP, m.Stays = 5, true }, 0},
			{"enderman", func(_ *entity.Entity, m *Mob) { m.Nature.(*Enderman).Carries = b.state("dirt") }, 0},
			{"dolphin", func(_ *entity.Entity, m *Mob) { m.Gear[MainHand] = b.stack("stick", 1) }, 0},
			{"cod", func(e *entity.Entity, _ *Mob) { e.Extra.PutBool(savedBucket, true) }, 0},
			{"sulfur_cube", func(_ *entity.Entity, m *Mob) { m.Nature.(*SulfurCube).Bucket = true }, 0},
		} {
			if b.Types.ID(key.MC(c.name)) == registry.None {
				continue
			}
			e, m := b.put(c.name, 5.5, 64, 0.5)
			if c.change != nil {
				c.change(e, m)
			}
			equal(t, c.name+" never vanishes", m.remains(e), true)
			b.count(r)
			equal(t, c.name+" that counts", r.census.total[b.data.Entities[e.Type].Category], c.want)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestNobodyAppearsWherePlayersBegin has a world spawn that is 17 blocks above the ground.
func TestNobodyAppearsWherePlayersBegin(t *testing.T) {
	b := newWild(t, `{"spawners": {"monster": [{"type": "minecraft:spider", "weight": 1, "minCount": 4, "maxCount": 4}]}}`, &testSky{darkness: night})
	b.place(-192, 60, -192, 191, 63, 191, "stone")
	b.light(64)
	b.join("Anna", 60.5, 64, 0.5)
	x := spawning{b.Entities}
	births := func(tries uint64) (inside, below int) {
		for n := range tries {
			tk := &tick.Tick{Number: n}
			x.Regions(tk, nil)
			var chunks []geom.ChunkPos
			for i := range int32(16) {
				chunks = append(chunks, geom.ChunkPos{X: i&3 - 2, Z: i>>2 - 2})
			}
			for _, in := range x.Compute(tk, 0, tick.RegionKey{}, chunks, nil) {
				if at := middle(in.Pos); between(at, geom.Vec3{X: 0.5, Y: 81.5, Z: 0.5}) < 24*24 {
					inside++
				} else if math.Hypot(at.X-0.5, at.Z-0.5) < 20 {
					below++
				}
			}
		}
		return inside, below
	}
	if inside, _ := births(400); inside == 0 {
		t.Error("nobody appears in a world without such a place")
	}
	b.env.Start = func(*tick.Level) (geom.BlockPos, bool) { return geom.BlockPos{Y: 81}, true }
	inside, below := births(2000)
	equal(t, "births within 24 blocks", inside, 0)
	equal(t, "births farther below it", below > 0, true)
	b.env.Start = func(*tick.Level) (geom.BlockPos, bool) { return geom.BlockPos{Y: 81}, false }
	if inside, _ := births(400); inside == 0 {
		t.Error("nobody appears in a level where players do not begin")
	}
}
