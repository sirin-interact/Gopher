package game

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// of returns the entities of a type in the main level.
func (r *rig) of(name key.Key) (list []*entity.Entity) {
	r.Helper()
	kind := r.disk.data.ID("minecraft:entity_type", name)
	r.do(func() {
		l := r.main().level
		for x := int32(-6); x <= 6; x++ {
			for z := int32(-6); z <= 6; z++ {
				for _, e := range l.Ents.InChunk(geom.ChunkPos{X: x, Z: z}) {
					if e.Type == kind {
						list = append(list, e)
					}
				}
			}
		}
	})
	return list
}

func (r *rig) put(name key.Key, at geom.Vec3) *entity.Entity {
	r.Helper()
	var e *entity.Entity
	r.do(func() {
		if e = r.entities.Spawn(r.main().level, r.disk.data.ID("minecraft:entity_type", name), at, entities.ByPlugin); e != nil {
			if m, ok := e.Logic.(*entities.Mob); ok {
				m.Still, m.Stays = true, true
			}
		}
	})
	if e == nil {
		r.Fatalf("%s does not appear", name)
	}
	return e
}

// pullBack puts somebody who was pushed away where it was, and reports whether it is gone.
func (r *rig) pullBack(e *entity.Entity, to geom.Vec3) (gone bool) {
	r.Helper()
	r.do(func() {
		if gone = e.Removed != entity.Alive; !gone {
			r.entities.Move(e, entities.Place{Level: r.entities.Level(e), Pos: to})
		}
	})
	return gone
}

// where reads the place of a being on the tick goroutine.
func (r *rig) where(e *entity.Entity) (at geom.Vec3) {
	r.Helper()
	r.do(func() { at = e.Body.Pos })
	return at
}

func plusX(p geom.Vec3, x float64) geom.Vec3 { return geom.Vec3{X: p.X + x, Y: p.Y, Z: p.Z} }

// TestPlayersFight hits a player and an animal, and looks at what clients and plugins hear of it.
func TestPlayersFight(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	a, b := r.join("Alice"), r.join("Bob")
	alice, bob := a.person(), b.person()
	deaths := hear(h, func(e *event.EntityDeath) { e.XP = 7 })
	clicks := hear[event.PlayerInteract](h, nil)
	spared := false
	hits := hear(h, func(e *event.EntityDamage) { e.Cancelled = spared })

	a.push(in.Attack{Entity: int32(bob.body.ID)}, in.Swing{})
	a.settle()
	r.do(func() {
		if bob.body.Health >= 20 {
			t.Error("Bob is not hurt")
		}
	})
	if len(*hits) != 1 || (*hits)[0].ID != int32(bob.body.ID) || (*hits)[0].By != int32(alice.body.ID) || (*hits)[0].Cause != "ENTITY_ATTACK" {
		t.Errorf("the plugins heard of %+v", *hits)
	}
	if len(*clicks) != 0 {
		t.Errorf("a hit is also a click into the air: %+v", *clicks)
	}
	if !has(b, func(m *out.Hurt) bool { return m.ID == int32(bob.body.ID) && m.Cause == int32(alice.body.ID) }) ||
		!has(b, func(m *out.EntityVelocity) bool { return m.ID == int32(bob.body.ID) }) {
		t.Error("the client of Bob does not see the hit")
	}

	cow := r.put("minecraft:cow", plusX(a.at(), 1))
	spared = true
	a.push(in.Attack{Entity: int32(cow.ID)})
	a.settle()
	r.do(func() {
		if entities.LivingOf(cow).Health != 10 {
			t.Error("a hit that a plugin forbids hurts")
		}
	})
	spared = false
	r.until("the death of the cow", func() (gone bool) {
		a.wait(12)
		a.push(in.Attack{Entity: int32(cow.ID)})
		a.settle()
		gone = r.pullBack(cow, plusX(a.at(), 1))
		return gone
	})
	if len(*deaths) != 1 || (*deaths)[0].By != int32(alice.body.ID) {
		t.Errorf("the plugins heard of %+v", *deaths)
	}
	r.until("the experience", func() (got bool) {
		r.do(func() { got = alice.body.XP.Total == 7 })
		return got
	})
}

// eachRealVersion runs a test for every pack in GOPHER_PACK_DIR, in flat worlds.
func eachRealVersion(t *testing.T, test func(t *testing.T, r *rig, h *host)) {
	t.Helper()
	inHaste(t, 1, test)
}

// inHaste does the same with ticks that follow each other faster than usual.
func inHaste(t *testing.T, haste int, test func(t *testing.T, r *rig, h *host)) {
	t.Helper()
	withPacks(t, haste, nil, test)
}

// withPacks also has datapacks that can be read again.
func withPacks(t *testing.T, haste int, shelf func(pack string, d *registry.Data) port.DatapackStore, test func(t *testing.T, r *rig, h *host)) {
	t.Helper()
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	packs, err := filepath.Glob(filepath.Join(dir, "*.gvp"))
	if err != nil || len(packs) == 0 {
		t.Fatalf("no packs found: %v", err)
	}
	for _, pack := range packs {
		t.Run(strings.TrimSuffix(filepath.Base(pack), ".gvp"), func(t *testing.T) {
			t.Parallel()
			data, err := versionpack.Load(versionpack.Options{Pack: pack, Bundle: pack + "d", Layouts: codec.Layouts})
			if err != nil {
				t.Fatal(err)
			}
			c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: data, Packets: data.Packets})
			if err != nil {
				t.Fatal(err)
			}
			d := newDisk(data)
			d.end, d.haste = true, haste
			if _, err := d.levels.Open(t.Context()); err != nil {
				t.Fatal(err)
			}
			made := d.saved(genSettings)
			list, _ := made.Compound("dimensions")
			flat, _ := list.Compound(string(overworld))
			d.put(genSettings, nbt.NewCompound().Put("dimensions", nbt.NewCompound().Put(string(overworld), flat).Put(string(theNether), flat).Put(string(theEnd), flat)))
			if err := d.levels.Close(); err != nil {
				t.Fatal(err)
			}
			d.levels.Info.Difficulty = 2
			h := &host{own: "greet"}
			r := start(t, d, func(o *Options) {
				o.Component = c.Component
				if shelf != nil {
					o.Datapacks = shelf(pack, data)
				}
				o.Plugins = &Plugins{Bus: h, Host: func() plugapi.Host { return h }, Touch: h.Touch}
				world := o.World
				o.World = func(dim key.Key, name string) World {
					w := world(dim, name)
					w.PortalSearch = 128
					return w
				}
			})
			h.core = r.API().Core()
			r.run("gamerule minecraft:spawn_mobs false")
			test(t, r, h)
		})
	}
}

func (r *rig) must(line string) {
	r.Helper()
	if said := r.run(line); strings.Contains(said, "<--") || strings.Contains(strings.ToLower(said), "unknown") || strings.Contains(said, "command.") {
		r.Fatalf("%s: %s", line, said)
	}
}

func (c *client) look(yaw, pitch float32) {
	c.r.Helper()
	c.push(in.Move{Rot: geom.Rot{Yaw: yaw, Pitch: pitch}, HasRot: true, OnGround: true}, in.TickEnd{})
	c.settle()
}

func (c *client) wait(ticks uint64) {
	c.r.Helper()
	from := c.r.server.Engine().Stats().Ticks
	c.r.until("some ticks", func() bool { return c.r.server.Engine().Stats().Ticks >= from+ticks })
}

// TestAttacksOfNoClient throws out who hits what a client does not let it hit, as far as it can reach.
func TestAttacksOfNoClient(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	kicks := hear[event.PlayerKick](h, nil)
	stone := item.Stack{Item: r.items.Item("minecraft:stone"), Count: 1}
	invalid, self := plugapi.KickCauseInvalidEntityAttacked, plugapi.KickCauseSelfInteraction
	for _, x := range []struct {
		name  string
		what  func(a *client) *entity.Entity
		stays bool
		cause plugapi.KickCause
	}{
		{"Item", func(a *client) (e *entity.Entity) {
			at := plusX(a.at(), 1)
			r.do(func() { e = r.entities.DropItem(r.main().level, at, geom.Vec3{}, stone, entities.NeverPicked) })
			return e
		}, false, invalid},
		{"Far", func(a *client) (e *entity.Entity) {
			at := plusX(a.at(), 9)
			r.do(func() { e = r.entities.DropItem(r.main().level, at, geom.Vec3{}, stone, entities.NeverPicked) })
			return e
		}, true, 0},
		{"Self", func(a *client) *entity.Entity { return a.person().body.Entity }, false, self},
		{"Clicker", func(a *client) *entity.Entity { return a.person().body.Entity }, false, self},
	} {
		a := r.join(x.name)
		*kicks = nil
		if id := int32(x.what(a).ID); x.name == "Clicker" {
			a.push(in.Interact{Entity: id})
		} else {
			a.push(in.Attack{Entity: id})
		}
		a.settle()
		var here bool
		r.do(func() { here = r.sessions.ByName(x.name) != nil })
		if here != x.stays || len(*kicks) != 0 == x.stays || !here && plugapi.KickCause((*kicks)[0].Cause) != x.cause {
			t.Errorf("%s: here %v, and the plugins heard of %+v", x.name, here, *kicks)
		}
	}
}

// TestSpectatorsAttackItems: they are thrown out, too, until the version in which they only look through what they click.
func TestSpectatorsAttackItems(t *testing.T) {
	for protocol, stays := range map[int32]bool{watchesApart - 1: false, watchesApart: true} {
		data := testData()
		data.Version.Protocol = protocol
		r := start(t, newDisk(data), nil)
		a := r.join("Anna")
		anna, at := a.person(), plusX(a.at(), 1)
		var e *entity.Entity
		r.do(func() {
			r.entities.SetMode(anna.body, entities.Spectator)
			stone := item.Stack{Item: r.items.Item("minecraft:stone"), Count: 1}
			e = r.entities.DropItem(r.main().level, at, geom.Vec3{}, stone, entities.NeverPicked)
		})
		a.push(in.Attack{Entity: int32(anna.body.ID)}, in.Interact{Entity: int32(anna.body.ID)})
		a.settle()
		r.do(func() {
			if r.sessions.ByName("Anna") == nil {
				t.Errorf("protocol %d: thrown out for a click on itself", protocol)
			}
		})
		a.push(in.Attack{Entity: int32(e.ID)})
		a.settle()
		r.do(func() {
			if here := r.sessions.ByName("Anna") != nil; here != stays {
				t.Errorf("protocol %d: here %v, want %v", protocol, here, stays)
			}
		})
	}
}

// TestSignsThatAreNowhere lets a plugin ask for a text with a sign that only the client has.
func TestSignsThatAreNowhere(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	a := r.join("Alice")
	id := int32(a.person().body.ID)
	written := hear(h, func(e *event.SignText) { e.Cancelled = true })
	at := geom.BlockPos{X: 3, Y: 200, Z: -4}
	r.do(func() {
		if _, err := r.API().Core().EntityOrder(id, "sign", nbt.NewCompound().Put("pos", []int32{at.X, at.Y, at.Z}).PutBool("front", true)); err != nil {
			t.Error(err)
		}
	})
	a.settle()
	if !has(a, func(m *out.OpenSign) bool { return m.Pos == at && m.Front }) {
		t.Error("no sign opens")
	}
	a.push(in.SignText{Pos: at, Front: true, Lines: [4]string{"42"}})
	a.settle()
	if len(*written) != 1 || (*written)[0].Block != at || (*written)[0].P != id || (*written)[0].Lines[0] != "42" {
		t.Errorf("the plugin reads %+v", *written)
	}
}

func TestASwingAtNothingTakesStrength(t *testing.T) {
	r, _ := startWithPlugins(t, newDisk(testData()))
	a := r.join("Alice")
	alice := a.person().body
	r.do(func() { alice.SetSinceSwing(1000) })
	a.push(in.Swing{})
	a.settle()
	r.do(func() {
		if n := alice.SinceSwing(); n >= 1000 {
			t.Errorf("the last swing was %d ticks ago", n)
		}
	})
}

func TestCombatOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		at := a.at()
		targets := hear[event.EntityTarget](h, nil)
		shots := hear[event.EntityShootBow](h, nil)

		// A sharp sword kills a zombie, which leaves experience.
		r.must(`give Alice minecraft:diamond_sword[minecraft:enchantments={"minecraft:sharpness":5}]`)
		zombie := r.put("minecraft:zombie", plusX(at, 2))
		a.wait(20)
		a.push(in.Attack{Entity: int32(zombie.ID)})
		a.settle()
		r.do(func() {
			if left := entities.LivingOf(zombie).Health; left > 10.5 || left < 8.5 {
				t.Errorf("a sword with sharpness leaves a zombie %v health", left)
			}
			if st := who.screen.Inv.Get(0); r.items.Damage(st) != 1 {
				t.Errorf("the sword has %d damage", r.items.Damage(st))
			}
		})
		r.until("the death of the zombie", func() (gone bool) {
			a.wait(13)
			a.push(in.Attack{Entity: int32(zombie.ID)})
			a.settle()
			gone = r.pullBack(zombie, plusX(at, 2))
			return gone
		})
		r.until("the experience", func() (got bool) {
			r.do(func() { got = who.body.XP.Total >= 5 })
			return got
		})

		// An arrow from a drawn bow hits a cow.
		r.must("clear Alice")
		r.must("give Alice minecraft:bow")
		r.must("give Alice minecraft:arrow 3")
		cow := r.put("minecraft:cow", geom.Vec3{X: at.X, Y: at.Y, Z: at.Z + 6})
		a.look(0, 5)
		a.push(in.Use{})
		a.wait(24)
		a.push(in.Dig{Action: in.ReleaseUse})
		r.until("the arrow", func() (hit bool) {
			r.do(func() { hit = entities.LivingOf(cow).Health < 5 })
			return hit
		})
		if len(*shots) != 1 || (*shots)[0].Force != 1 {
			t.Errorf("the plugins heard of the shots %+v", *shots)
		}

		// A potion makes strong, bread feeds.
		r.must("clear Alice")
		r.must(`give Alice minecraft:potion[minecraft:potion_contents={potion:"minecraft:strength"}]`)
		a.push(in.Use{})
		strength := r.data.ID("minecraft:mob_effect", "minecraft:strength")
		r.until("the potion", func() (works bool) {
			r.do(func() { works = who.body.Effect(strength) == 1 })
			return works
		})
		r.do(func() {
			if st := who.screen.Inv.Get(0); st.Item != itemOf(r.data, "minecraft:glass_bottle") {
				t.Errorf("Alice holds %+v after the potion", st)
			}
			who.body.Food.Level = 5
		})
		r.must("clear Alice")
		r.must("give Alice minecraft:bread")
		a.push(in.Use{})
		r.until("the meal", func() (fed bool) {
			r.do(func() { fed = who.body.Food.Level == 10 })
			return fed
		})

		// A mob with a will of its own finds Alice and hurts her, and her armor protects her.
		r.must("clear Alice")
		r.must("time set midnight")
		hunter := r.put("minecraft:zombie", plusX(at, 5))
		r.do(func() { hunter.Logic.(*entities.Mob).Still = false })
		r.until("a hit of the zombie", func() (hurt bool) {
			r.do(func() { hurt = who.body.Health < 20 })
			return hurt
		})
		if len(*targets) == 0 || (*targets)[0].Target != int32(who.body.ID) || (*targets)[0].Reason != "CLOSEST_PLAYER" {
			t.Errorf("the plugins heard of the targets %+v", *targets)
		}
		r.do(func() { r.entities.Kill(hunter) })
	})
}

// TestLootOfEveryVersion lets beings die and looks for what they leave.
func TestLootOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		at := geom.Vec3{X: 12.5, Y: 4, Z: 12.5}
		for range 12 {
			cow := r.put("minecraft:cow", at)
			r.do(func() { r.entities.Kill(cow) })
		}
		r.until("beef", func() bool {
			for _, e := range r.of("minecraft:item") {
				if it, ok := e.Logic.(*entities.Item); ok && it.Stack.Item == itemOf(r.data, "minecraft:beef") {
					return true
				}
			}
			return false
		})
	})
}

// TestPluginsChooseTheLoot opens a barrel for the first time.
func TestPluginsChooseTheLoot(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		p := a.at()
		at := geom.BlockPos{X: int32(p.X) + 1, Y: int32(p.Y), Z: int32(p.Z)}
		heard := hear(h, func(e *event.LootMade) { e.Items = []item.Stack{{Item: itemOf(r.data, "minecraft:emerald"), Count: 7}} })
		r.must(fmt.Sprintf(`setblock %d %d %d minecraft:barrel{LootTable:"minecraft:chests/simple_dungeon"}`, at.X, at.Y, at.Z))
		a.push(in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}})
		a.settle()
		if len(*heard) != 1 || (*heard)[0].Table != "minecraft:chests/simple_dungeon" || (*heard)[0].Block != at || (*heard)[0].By != int32(a.person().body.ID) {
			t.Fatalf("heard %+v", *heard)
		}
		r.must(fmt.Sprintf(`execute if items block %d %d %d container.* minecraft:emerald[minecraft:count=7]`, at.X, at.Y, at.Z))
	})
}

func TestBedsOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a, b := r.join("Alice"), r.join("Bob")
		who, bob := a.person(), b.person()
		p := a.at()
		foot := geom.BlockPos{X: int32(p.X) + 1, Y: int32(p.Y), Z: int32(p.Z)}
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=foot,facing=east] strict", foot.X, foot.Y, foot.Z))
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=head,facing=east] strict", foot.X+1, foot.Y, foot.Z))
		use := in.UseOn{Pos: foot, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}}
		tries, fails := hear[event.PlayerBedEnter](h, nil), hear[event.BedFail](h, nil)
		homes := hear(h, func(x *event.PlayerHome) {
			if x.At != nil && *x.At != (plugapi.Loc{X: float64(foot.X + 1), Y: float64(foot.Y), Z: float64(foot.Z), Yaw: x.At.Yaw, Pitch: x.At.Pitch}) || x.Tells != (x.Note != nil) {
				t.Errorf("the plugins hear of the home %+v", x)
			}
		})
		r.must("time set noon")
		a.push(use)
		a.settle()
		r.do(func() {
			if len(*homes) != 1 || !(*homes)[0].Tells || who.body.Home == nil || who.body.Home.Pos.X != foot.X+1 {
				t.Errorf("by day the bed becomes the home %+v, the plugins heard %+v", who.body.Home, *homes)
			}
		})
		if _, asleep := who.body.Asleep(); asleep || len(*tries) != 1 || (*tries)[0].Result != uint8(entities.NotNow) || !(*tries)[0].Light {
			t.Fatalf("Alice sleeps %v at noon, the plugins heard of %+v", asleep, *tries)
		}
		if len(*fails) != 1 || !(*fails)[0].Light {
			t.Errorf("at noon the plugins hear of %+v", *fails)
		}
		if !has(a, func(m *out.SystemChat) bool { return m.ActionBar && strings.Contains(plain(m.Text), "no_sleep") }) {
			t.Error("nobody tells Alice why she cannot sleep")
		}
		r.must("time set midnight")
		a.settle()
		a.push(use)
		a.settle()
		sleeps := func(p *person) (on bool) {
			r.do(func() { _, on = p.body.Asleep() })
			return on
		}
		if !sleeps(who) {
			t.Fatalf("Alice does not sleep at midnight: %+v", *tries)
		}
		if last := (*tries)[len(*tries)-1]; last.Light {
			t.Errorf("at midnight the plugins hear of %+v", last)
		}
		b.push(use)
		b.settle()
		if sleeps(bob) {
			t.Error("two people sleep in one bed")
		}
		a.wait(110)
		if !sleeps(who) {
			t.Fatal("the night ends although Bob is up")
		}
		up := hear[event.PlayerTeleport](h, nil)
		r.must("gamerule minecraft:players_sleeping_percentage 50")
		r.until("the morning", func() bool { return !sleeps(who) })
		r.do(func() {
			if len(*up) != 1 || (*up)[0].Cause != "EXIT_BED" || (*up)[0].To.X != who.body.Body.Pos.X {
				t.Errorf("Alice gets up at %+v, the plugins heard of %+v", who.body.Body.Pos, *up)
			}
			if day := (heavens{r.Game}).DayTime(r.main().level) % 24000; day > 200 {
				t.Errorf("Alice wakes up at %d", day)
			}
			if who.body.Home == nil || who.body.Body.Pose != r.entities.Types.Pose("standing") {
				t.Error("Alice does not stand beside her new home")
			}
		})
		if bed, ok := r.blockName(geom.BlockPos{X: foot.X + 1, Y: foot.Y, Z: foot.Z}, "occupied"); !ok || bed != "false" {
			t.Errorf("the bed is still taken: %q", bed)
		}

		// Alice comes back at her bed, until somebody walls it in or takes it away.
		back := func() (alive bool) {
			r.do(func() { alive = !who.body.Dead() && who.body.Removed == entity.Alive })
			return alive
		}
		lives := hear[event.PlayerRespawn](h, nil)
		heard := func(bed bool) {
			t.Helper()
			r.do(func() {
				if len(*lives) != 1 || (*lives)[0].Bed != bed || (*lives)[0].Missing == bed {
					t.Errorf("with a bed: %v, the plugins heard of %+v", bed, *lives)
				}
				*lives = nil
			})
		}
		r.must("tp Alice 40 20 40")
		r.must("kill Alice")
		a.push(in.Respawn{})
		r.until("her return", back)
		heard(true)
		if got := a.at(); got.X > p.X+5 || got.X < p.X-5 {
			t.Errorf("Alice comes back at %+v, her bed is at %+v", got, foot)
		}
		home := who.body.Home
		for i, spoils := range []string{
			fmt.Sprintf("fill %d %d %d %d %d %d minecraft:stone keep", foot.X-3, foot.Y, foot.Z-3, foot.X+4, foot.Y+3, foot.Z+3),
			fmt.Sprintf("setblock %d %d %d minecraft:air", foot.X, foot.Y, foot.Z),
		} {
			r.do(func() { r.entities.SetHome(who.body, home, entities.HomeByCommand) })
			r.must(spoils)
			r.must("tp Alice 40 20 40")
			r.must("kill Alice")
			a.push(in.Respawn{})
			r.until("her return after "+spoils, back)
			heard(false)
			told := 0
			for _, m := range a.read() {
				if e, ok := m.(*out.Event); ok && e.Code == eventNoReturn {
					told++
				}
				if c, ok := m.(*out.SystemChat); ok && strings.Contains(plain(c.Text), "spawn.not_valid") {
					t.Errorf("after %s Alice reads twice that her bed is gone", spoils)
				}
			}
			if told != i+1 {
				t.Errorf("after %s Alice has heard %d times that her bed is gone", spoils, told)
			}
		}
	})
}

// TestVillagersLeaveTheirBeds lets a player click on a bed in which a villager sleeps, and then again.
func TestVillagersLeaveTheirBeds(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		p := a.at()
		foot := geom.BlockPos{X: int32(p.X) + 1, Y: int32(p.Y), Z: int32(p.Z)}
		head := geom.BlockPos{X: foot.X + 1, Y: foot.Y, Z: foot.Z}
		r.must("time set midnight")
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=foot,facing=east,occupied=true] strict", foot.X, foot.Y, foot.Z))
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=head,facing=east,occupied=true] strict", head.X, head.Y, head.Z))
		r.must(fmt.Sprintf("summon minecraft:villager %d %d.5625 %d {sleeping_pos:[I;%d,%d,%d],Silent:1b}", head.X, head.Y, head.Z, head.X, head.Y, head.Z))
		a.settle()
		taken := func() string {
			used, _ := r.blockName(head, "occupied")
			return used
		}
		if taken() != "true" {
			t.Fatal("the villager does not sleep")
		}
		use := in.UseOn{Pos: foot, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}}
		a.push(use)
		a.settle()
		if _, asleep := a.person().body.Asleep(); asleep || taken() != "false" {
			t.Errorf("after one click Alice sleeps %v and the bed is taken %q", asleep, taken())
		}
		if has(a, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), "bed.occupied") }) {
			t.Error("Alice hears that the bed is occupied")
		}
		a.push(use)
		a.settle()
		if _, asleep := a.person().body.Asleep(); !asleep {
			t.Error("Alice does not sleep after the second click")
		}
	})
}

func TestSticksAndBooks(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who, p := a.person(), a.at()
		at := geom.BlockPos{X: int32(p.X) + 2, Y: int32(p.Y), Z: int32(p.Z)}
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:oak_log", at.X, at.Y, at.Z))
		r.must("give Alice minecraft:knowledge_book[minecraft:recipes=['minecraft:stick']]")
		a.push(in.Use{})
		a.settle()
		r.do(func() {
			if !r.progress.Knows(who.body.Entity, "minecraft:stick") || !who.screen.Inv.Get(0).Empty() {
				t.Errorf("Alice knows sticks %v and holds %v", r.progress.Knows(who.body.Entity, "minecraft:stick"), who.screen.Inv.Get(0))
			}
		})
		for _, recipes := range []string{"'minecraft:nothing','minecraft:chest'", ""} { // such a book teaches nothing and is used up all the same
			r.must("give Alice minecraft:knowledge_book[minecraft:recipes=[" + recipes + "]]")
			a.push(in.Use{})
			a.settle()
			r.do(func() {
				if r.progress.Knows(who.body.Entity, "minecraft:chest") || !who.screen.Inv.Get(0).Empty() {
					t.Errorf("a book of %q: Alice knows chests %v and holds %v", recipes, r.progress.Knows(who.body.Entity, "minecraft:chest"), who.screen.Inv.Get(0))
				}
			})
		}
		r.must("op Alice")
		r.must("gamemode creative Alice")
		r.must("give Alice minecraft:debug_stick")
		a.push(in.Dig{Action: in.StartDig, Pos: at, Face: geom.Up})
		a.settle()
		a.push(in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}})
		a.settle()
		if axis, ok := r.blockName(at, "axis"); !ok || axis != "z" {
			t.Errorf("the log lies along %q", axis)
		}
		for _, what := range []string{"select", "update"} {
			if !has(a, func(m *out.SystemChat) bool { return m.ActionBar && strings.Contains(plain(m.Text), what) }) {
				t.Errorf("nobody tells Alice about %s", what)
			}
		}
	})
}

func TestStrawBeds(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		if r.data.ID("minecraft:block", "minecraft:straw_bed") < 0 {
			return
		}
		a := r.join("Alice")
		who, p := a.person(), a.at()
		foot := geom.BlockPos{X: int32(p.X) + 1, Y: int32(p.Y), Z: int32(p.Z)}
		r.must("time set midnight")
		r.must("scoreboard objectives add rest minecraft.custom:minecraft.time_since_rest")
		r.until("a tired Alice", func() bool { return r.score("rest", "Alice") > 0 })
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:straw_bed[part=foot,facing=east] strict", foot.X, foot.Y, foot.Z))
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:straw_bed[part=head,facing=east] strict", foot.X+1, foot.Y, foot.Z))
		a.push(in.UseOn{Pos: foot, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}})
		a.settle()
		a.settle()
		if n := r.score("rest", "Alice"); n != 0 {
			t.Errorf("Alice sleeps, and the board says that she last rested %d ticks ago", n)
		}
		r.do(func() {
			if n := r.statistic(who.body, custom, sinceRest); n > 1 {
				t.Errorf("Alice sleeps, and her last rest was %d ticks ago", n)
			}
			if _, asleep := who.body.Asleep(); !asleep || who.body.Home != nil {
				t.Fatalf("Alice sleeps %v and has the home %+v", asleep, who.body.Home)
			}
			if n := r.statistic(who.body, custom, "minecraft:sleep_in_straw_bed"); n != 1 {
				t.Errorf("the statistics know %d nights on straw", n)
			}
			r.entities.WakeUp(who.body)
		})
		a.settle()
		if said := r.run("execute if entity @a[advancements={minecraft:adventure/sleep_in_bed=true}] run say dreams"); strings.Contains(said, "dreams") {
			t.Error("the dreams on straw are sweet")
		}
		r.do(func() {
			for dx := range int32(2) {
				if s, _ := who.session.Level().Blocks.Get(geom.BlockPos{X: foot.X + dx, Y: foot.Y, Z: foot.Z}); s != 0 {
					t.Errorf("%s is left of the bed", r.data.BlockOf(s).Key)
				}
			}
		})
		if len(r.of("minecraft:item")) != 0 {
			t.Error("the bed drops something")
		}
	})
}

func (r *rig) blockName(p geom.BlockPos, property string) (string, bool) {
	s := r.block(p)
	return r.data.BlockOf(s).Value(s, property)
}

// confirm answers the last teleport like a client.
func (c *client) confirm() {
	c.r.Helper()
	c.settle()
	m := last[*out.Position](c)
	c.push(in.TeleportDone{ID: m.ID, Pos: m.Pos, Rot: m.Rot}, in.Loaded{})
	c.settle()
}

func TestPortalsOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		passages := hear[event.PlayerPortal](h, nil)
		teleports := hear(h, func(e *event.PlayerTeleport) {
			if e.Cause == "NETHER_PORTAL" && len(*passages) == 0 {
				t.Error("the teleport comes before the portal")
			}
		})
		x, y, z := int32(4), int32(4), int32(4)
		r.must(fmt.Sprintf("fill %d %d %d %d %d %d minecraft:obsidian", x, y, z, x+3, y+4, z))
		r.must(fmt.Sprintf("fill %d %d %d %d %d %d minecraft:air", x+1, y+1, z, x+2, y+3, z))
		r.must("tp Alice 5.5 4 6.5")
		a.confirm()
		r.must("give Alice minecraft:flint_and_steel")
		a.push(in.UseOn{Pos: geom.BlockPos{X: x + 1, Y: y, Z: z}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
		a.settle()
		if s := r.block(geom.BlockPos{X: x + 1, Y: y + 1, Z: z}); r.data.BlockOf(s).Key != "minecraft:nether_portal" {
			t.Fatalf("there is %s in the frame", r.data.BlockOf(s).Key)
		}
		pig := r.put("minecraft:pig", geom.Vec3{X: 5.5, Y: 5, Z: 4.5})
		r.do(func() { pig.Logic.(*entities.Mob).Still = false })
		r.must("tp Alice 6 5 4.5")
		a.confirm()
		level := func() (name key.Key) {
			r.do(func() { name = r.entities.Level(who.body.Entity).Dim.Key })
			return name
		}
		r.until("the nether", func() bool { return level() == theNether })
		a.confirm()
		if len(*passages) != 1 || (*passages)[0].Cause != "NETHER_PORTAL" || !(*passages)[0].Create || (*passages)[0].Search != 128/netherScale {
			t.Errorf("the plugins heard of %+v", *passages)
		}
		r.do(func() {
			if x := (*teleports)[len(*teleports)-1]; x.Cause != "NETHER_PORTAL" || x.To.W == x.From.W || (geom.Vec3{X: x.To.X, Y: x.To.Y, Z: x.To.Z}) != who.body.Body.Pos {
				t.Errorf("the plugins heard of the teleport %+v, and Alice is at %v", x, who.body.Body.Pos)
			}
		})
		r.until("the pig", func() (found bool) {
			r.do(func() {
				nether := r.entities.Level(who.body.Entity)
				nether.Ents.InBox(entity.Grow(who.body.Body.Box(), 20, 20, 20), func(e *entity.Entity) bool {
					found = e.Type == pig.Type
					return !found
				})
			})
			return found
		})
		a.wait(30)
		if level() != theNether {
			t.Fatal("Alice goes back at once")
		}
		// The way back leads to the same portal, although it is no longer loaded or was built by hand.
		var out geom.Vec3
		r.do(func() { out = who.body.Body.Pos })
		a.push(in.Move{Pos: geom.Vec3{X: out.X, Y: out.Y, Z: out.Z + 2}, HasPos: true, OnGround: true}, in.TickEnd{})
		a.wait(20)
		a.push(in.Move{Pos: out, HasPos: true, OnGround: true}, in.TickEnd{})
		r.until("the overworld", func() bool { return level() == overworld })
		if got := a.at(); got.X < 4 || got.X > 8 || got.Z < 3 || got.Z > 6 {
			t.Errorf("Alice comes out at %+v", got)
		}
	})
}

func TestTheEndOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		refuse, keep := true, false
		passages := hear(h, func(e *event.PlayerPortal) { e.Cancelled = refuse })
		teleports := hear(h, func(e *event.PlayerTeleport) { e.Cancelled = keep && e.Cause == "END_PORTAL" })
		r.must("spawnpoint Alice 9 4 9")
		level := func() (name key.Key) {
			r.do(func() { name = r.entities.Level(who.body.Entity).Dim.Key })
			return name
		}
		r.must("setblock 4 4 4 minecraft:end_portal")
		r.must("tp Alice 4.5 4 4.5")
		a.confirm()
		r.until("the question to the plugins", func() (asked bool) {
			r.do(func() { asked = len(*passages) > 0 })
			return asked
		})
		a.wait(5)
		if level() != overworld {
			t.Fatal("Alice left although a plugin forbids it")
		}
		a.confirm()
		stepOut := func() {
			a.push(in.Move{Pos: geom.Vec3{X: 4.5, Y: 4, Z: 6.5}, HasPos: true, OnGround: true}, in.TickEnd{})
			a.wait(110)
		}
		r.do(func() {
			if refuse, keep = false, true; (*teleports)[len(*teleports)-1].Cause == "END_PORTAL" {
				t.Error("plugins hear of a teleport that the portal refuses")
			}
		})
		stepOut()
		a.push(in.Move{Pos: geom.Vec3{X: 4.5, Y: 4, Z: 4.5}, HasPos: true, OnGround: true}, in.TickEnd{})
		r.until("the question about the teleport", func() (asked bool) {
			r.do(func() { asked = (*teleports)[len(*teleports)-1].Cause == "END_PORTAL" })
			return asked
		})
		a.wait(5)
		if level() != overworld {
			t.Fatal("Alice left although a plugin forbids the teleport")
		}
		a.confirm()
		r.do(func() { keep = false })
		stepOut()
		a.push(in.Move{Pos: geom.Vec3{X: 4.5, Y: 4, Z: 4.5}, Rot: geom.Rot{Yaw: 10, Pitch: 20}, HasPos: true, HasRot: true, OnGround: true}, in.TickEnd{})
		r.until("the End", func() bool { return level() == theEnd })
		if got := who.body.Body.Rot; got != (geom.Rot{Yaw: 90, Pitch: 20}) {
			t.Errorf("Alice looks to %+v", got)
		}
		a.confirm()
		if at := a.at(); at != (geom.Vec3{X: 100.5, Y: 49, Z: 0.5}) {
			t.Errorf("Alice arrives at %+v", at)
		}
		end := who.session.Level()
		r.do(func() {
			if x := (*passages)[len(*passages)-1]; x.Cause != "END_PORTAL" {
				t.Errorf("the plugins heard of %+v", x)
			}
			for x := int32(98); x <= 102; x++ {
				if s, _ := end.Blocks.Get(geom.BlockPos{X: x, Y: 48, Z: 2}); r.data.BlockOf(s).Key != "minecraft:obsidian" {
					t.Errorf("%s in the platform", r.data.BlockOf(s).Key)
				}
			}
		})
		a.wait(15)
		gate := geom.BlockPos{X: 100, Y: 49, Z: 0}
		r.do(func() {
			r.blocks.Set(end, gate, stateOf(r.data, "minecraft:end_gateway"), true)
			r.blocks.SetEntityData(end, gate, nbt.NewCompound().Put("exit_portal", []int32{40, 30, -40}))
		})
		r.until("the exit of the gateway", func() bool { return a.at().X < 50 })
		if at := a.at(); who.session.Level() != end || at.X < 35 || at.X > 46 || at.Z < -45 || at.Z > -34 || at.Y != 4 {
			t.Errorf("Alice comes out of the gateway at %+v", at)
		}
		a.confirm()
		a.wait(15)
		// A new gateway finds its other end by itself, and a pearl gets through.
		near := block.At(a.at())
		fresh := geom.BlockPos{X: near.X + 5, Y: near.Y + 6, Z: near.Z}
		r.do(func() {
			r.blocks.Set(end, fresh, stateOf(r.data, "minecraft:end_gateway"), true)
			r.entities.Shoot(end, entities.Shot{Kind: r.entities.Types.ID("minecraft:ender_pearl"), By: who.body.Entity, At: geom.Vec3{X: float64(near.X) + 0.5, Y: float64(fresh.Y) + 0.8, Z: float64(near.Z) + 0.5}, Way: geom.Vec3{X: 1}, Force: 1.5})
		})
		r.until("the outer islands", func() bool { at := a.at(); return math.Hypot(at.X, at.Z) > 700 })
		r.do(func() {
			exit, _ := r.blocks.Saved(end, fresh).Get("exit_portal")
			far, ok := exit.([]int32)
			if !ok || math.Hypot(float64(far[0]), float64(far[2])) < 700 {
				t.Fatalf("the gateway leads to %v", exit)
			}
			back, _ := r.blocks.Saved(end, geom.BlockPos{X: far[0], Y: far[1], Z: far[2]}).Get("exit_portal")
			if home, ok := back.([]int32); !ok || home[0] != fresh.X || home[1] != fresh.Y {
				t.Errorf("the gateway there leads to %v", back)
			}
		})
		a.confirm()
		a.wait(15)
		r.do(func() {
			here := block.At(who.body.Body.Pos)
			r.blocks.Set(end, here, stateOf(r.data, "minecraft:end_portal"), true)
		})
		r.until("the credits", func() (rolls bool) {
			r.do(func() { rolls = who.watched != nil })
			return rolls
		})
		a.wait(5)
		if level() != theEnd {
			t.Error("Alice is home before the credits end")
		}
		var home plugapi.Loc
		r.do(func() { *passages = nil })
		lives := hear(h, func(x *event.PlayerRespawn) { home, x.At.X = x.At, 20.5 })
		a.push(in.Respawn{})
		r.until("the way home", func() bool { return level() == overworld })
		if len(*lives) != 1 || (*lives)[0].Reason != "END_PORTAL" || (*lives)[0].Missing || home.X < 8 || home.X > 11 || home.Z < 8 || home.Z > 11 {
			t.Errorf("the plugins hear that Alice comes home to %+v: %+v", home, *lives)
		}
		if at := a.at(); at.X != 20.5 || at.Z != home.Z || len(*passages) != 0 {
			t.Errorf("Alice comes home to %+v although a plugin sends her elsewhere, through %+v", at, *passages)
		}
	})
}

func TestFriendsOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		at := a.at()
		births := hear[event.CreatureSpawn](h, nil)

		// Two cows with wheat have a calf.
		one, two := r.put("minecraft:cow", plusX(at, 1.5)), r.put("minecraft:cow", plusX(at, 2.5))
		r.do(func() { one.Logic.(*entities.Mob).Still, two.Logic.(*entities.Mob).Still = false, false })
		r.must("give Alice minecraft:wheat 5")
		*births = nil
		a.push(in.Interact{Entity: int32(one.ID)}, in.Interact{Entity: int32(two.ID)})
		r.until("a calf", func() bool { return len(r.of("minecraft:cow")) == 3 })
		r.do(func() {
			calves := slices.DeleteFunc(slices.Clone(*births), func(x event.CreatureSpawn) bool { return x.Info.Type != int32(one.Type) }) // and an orb
			if st := who.screen.Inv.Get(0); st.Count != 3 || len(calves) != 1 || calves[0].Reason != "BREEDING" {
				t.Errorf("Alice has %d wheat left, the plugins heard of %+v", st.Count, *births)
			}
		})
		r.must("clear Alice")

		// A farmer trades.
		farmer := r.put("minecraft:villager", geom.Vec3{X: at.X, Y: at.Y, Z: at.Z + 2})
		r.do(func() { r.entities.SetJob(farmer, r.data.ID("minecraft:villager_profession", "minecraft:farmer"), 1) })
		a.push(in.Interact{Entity: int32(farmer.ID)})
		a.settle()
		window, offers := last[*out.OpenScreen](a), last[*out.Offers](a)
		if len(offers.List) == 0 || offers.Container != window.Container {
			t.Fatalf("the farmer offers %+v in %+v", offers, window)
		}
		r.do(func() {
			price := offers.List[0].First
			who.screen.Inv.Set(9, price.WithCount(price.Count*2))
		})
		a.push(in.Trade{Index: 0})
		a.settle()
		a.push(in.Click{Container: window.Container, Slot: 2, Mode: in.QuickMove})
		a.settle()
		r.do(func() {
			if n := farmer.Logic.(*entities.Mob).Nature.(*entities.Villager).Trader.Offers[0].Uses; n == 0 {
				t.Error("nothing was traded")
			}
		})
		a.push(in.CloseContainer{Container: window.Container})
		a.settle()
		r.do(func() {
			if r.entities.Serves(who.body, farmer) {
				t.Error("the farmer still waits for Alice")
			}
			r.entities.Kill(farmer)
		})

		// Alice rows, and gets off beside her boat. Nobody else is there to take a seat.
		r.must("kill @e[type=!player]")
		r.must("clear Alice")
		r.must("give Alice minecraft:oak_boat")
		boarded := hear[event.VehicleEnter](h, nil)
		a.look(90, 60)
		a.push(in.Use{})
		a.settle()
		boats := r.of("minecraft:oak_boat")
		if len(boats) != 1 {
			t.Fatalf("there are %d boats", len(boats))
		}
		a.push(in.Interact{Entity: int32(boats[0].ID)})
		a.settle()
		if !has(a, func(m *out.Passengers) bool {
			return m.ID == int32(boats[0].ID) && len(m.Riders) == 1 && m.Riders[0] == int32(who.body.ID)
		}) || len(*boarded) != 1 {
			t.Errorf("Alice does not see that she sits, the plugins heard of %+v", *boarded)
		}
		var from geom.Vec3
		r.do(func() { from = boats[0].Body.Pos })
		a.push(in.VehicleMove{Pos: plusX(from, -0.5), Rot: geom.Rot{Yaw: 90}, OnGround: true}, in.TickEnd{})
		a.settle()
		a.push(in.VehicleMove{Pos: plusX(from, -40), OnGround: true}, in.TickEnd{})
		a.settle()
		r.do(func() {
			if got := boats[0].Body.Pos; got.X > from.X-0.4 || got.X < from.X-0.7 {
				t.Errorf("the boat goes from %+v to %+v", from, got)
			}
		})
		if m := last[*out.VehicleMove](a); m.Pos.X > from.X-0.4 || m.Pos.X < from.X-0.7 {
			t.Errorf("the client hears that its boat is at %+v", m.Pos)
		}
		var seat geom.Vec3
		r.do(func() { seat = who.body.Body.Pos })
		off := hear[event.PlayerTeleport](h, nil)
		a.push(in.Input{Flags: 32})
		a.settle()
		a.confirm()
		r.do(func() {
			if len(*off) != 1 || (*off)[0].Cause != "DISMOUNT" || (*off)[0].From.X != seat.X || (*off)[0].To.X != who.body.Body.Pos.X {
				t.Errorf("Alice gets off at %+v, the plugins heard of %+v", who.body.Body.Pos, *off)
			}
			if who.body.Vehicle != 0 || len(*boarded) != 2 || !(*boarded)[1].Exit {
				t.Errorf("Alice still sits, the plugins heard of %+v", *boarded)
			}
			r.entities.Kill(boats[0])
		})

		// A dispenser shoots at a pig, which is so near that no arrow falls to the ground before it.
		r.must("tp Alice 9.5 4 4.5") // she may have got off between the two
		a.confirm()
		pig := r.put("minecraft:pig", geom.Vec3{X: 1.5, Y: 4, Z: 4.5})
		r.do(func() { pig.Still = true }) // it would walk out of the way
		r.must("setblock 1 4 1 minecraft:dispenser[facing=south]{Items:[{Slot:0b,id:\"minecraft:arrow\",count:5}]}")
		r.must("setblock 2 4 1 minecraft:redstone_block")
		r.until("the arrow of the dispenser", func() (hit bool) {
			r.do(func() { hit = entities.LivingOf(pig).Health < 10 })
			return hit
		})
	})
}

// TestMobsSurviveARestart saves a rider on its mount, with effects and names.
func TestMobsSurviveARestart(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	r.join("Alice")
	pig, chicken := r.put("minecraft:pig", geom.Vec3{X: 5.5, Y: 4, Z: 5.5}), r.put("minecraft:chicken", geom.Vec3{X: 5.5, Y: 5, Z: 5.5})
	r.do(func() {
		r.entities.Mount(chicken, pig)
		r.entities.AddEffect(chicken, entities.Effect{ID: d.data.ID("minecraft:mob_effect", "minecraft:speed"), Level: 3, Ticks: entities.Endless}, entities.ByUnknown, nil)
		r.entities.SetHealth(pig, 3)
	})
	r.stop(0)

	r = start(t, d, nil)
	r.join("Alice")
	pigs, chickens := r.of("minecraft:pig"), r.of("minecraft:chicken")
	if len(pigs) != 1 || len(chickens) != 1 {
		t.Fatalf("%d pigs and %d chickens come back", len(pigs), len(chickens))
	}
	r.do(func() {
		if chickens[0].Vehicle != pigs[0].ID || entities.LivingOf(pigs[0]).Health != 3 || !pigs[0].Logic.(*entities.Mob).Stays {
			t.Errorf("the chicken rides on %d, not on %d, which has %v health", chickens[0].Vehicle, pigs[0].ID, entities.LivingOf(pigs[0]).Health)
		}
		if list := entities.LivingOf(chickens[0]).Effects(); len(list) != 1 || list[0].Level != 3 {
			t.Errorf("the chicken has the effects %+v", list)
		}
	})
}

// TestSlowLandBehindPortals: the other side may take a minute to be made, and the world goes on meanwhile.
func TestSlowLandBehindPortals(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		gate := make(chan struct{})
		open := sync.OnceFunc(func() { close(gate) })
		t.Cleanup(open)
		r.disk.chunks.mu.Lock()
		r.disk.chunks.delay = func(name key.Key, _ geom.ChunkPos) {
			if name != overworld {
				<-gate
			}
		}
		r.disk.chunks.mu.Unlock()
		a, b := r.join("Alice"), r.join("Bob")
		alice, bob := a.person(), b.person()
		level := func(p *person) (name key.Key) {
			r.do(func() { name = r.entities.Level(p.body.Entity).Dim.Key })
			return name
		}
		away := func(p *person) (away bool) {
			r.do(func() {
				x := r.portals.by[p.body.ID]
				away = x != nil && x.away
			})
			return away
		}
		r.must("tp @a 10 4 10") // or they may stand where the lava comes
		a.confirm()
		b.confirm()
		r.must("fill 3 3 3 6 6 5 minecraft:obsidian")
		r.must("fill 4 4 4 5 5 4 minecraft:lava")
		r.must("fill 4 6 4 5 6 4 minecraft:end_portal")
		r.must("fill 13 3 4 16 7 4 minecraft:obsidian")
		r.must("fill 14 4 4 15 6 4 minecraft:air")
		r.must("setblock 14 4 4 minecraft:fire")
		r.must("gamemode survival Alice")
		r.must("tp Alice 5 6 4.5")
		a.confirm()
		r.must("tp Bob 15 4 4.5")
		b.confirm()
		r.until("both in their portals", func() bool { return away(alice) && away(bob) })
		b.push(in.Move{Pos: geom.Vec3{X: 15, Y: 4, Z: 6.5}, HasPos: true, OnGround: true}, in.TickEnd{})
		for i := range 40 {
			a.push(in.Move{Pos: geom.Vec3{X: 5, Y: 6 - float64(i)/20, Z: 4.5}, HasPos: true}, in.TickEnd{})
			a.wait(1)
		}
		open()
		r.until("the End", func() bool { return level(alice) == theEnd })
		r.until("the end of the search", func() bool { return !away(bob) })
		a.confirm()
		a.wait(5)
		r.do(func() {
			if alice.body.Health < 20 || alice.body.Fire > 0 {
				t.Errorf("Alice has %v health and burns for %d ticks", alice.body.Health, alice.body.Fire)
			}
		})
		if at := b.at(); level(bob) != overworld || at.Z != 6.5 {
			t.Errorf("Bob has left the portal, but is in %s at %v", level(bob), at)
		}
		b.push(in.Move{Pos: geom.Vec3{X: 15, Y: 4, Z: 4.5}, HasPos: true, OnGround: true}, in.TickEnd{})
		r.until("the nether", func() bool { return level(bob) == theNether })
	})
}

// TestSpectatorsClickPortals: a click is enough for them, however long the other side takes.
func TestSpectatorsClickPortals(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		alice := a.person()
		level := func() (name key.Key) {
			r.do(func() { name = r.entities.Level(alice.body.Entity).Dim.Key })
			return name
		}
		click := func(x, y, z int32) {
			a.push(in.UseOn{Pos: geom.BlockPos{X: x, Y: y, Z: z}, Face: geom.South, Cursor: [3]float32{0.5, 0.5, 1}})
		}
		r.must("gamemode spectator Alice") // or a portal takes her along where she stands
		r.gate(4, 5, 4)
		r.must("setblock 9 5 4 minecraft:end_portal")
		r.must("tp Alice 5 5 4.5")
		a.confirm()
		a.wait(20)
		if level() != overworld {
			t.Fatal("a spectator goes through a portal without a click")
		}
		r.must("tp Alice 5 5 6.5")
		a.confirm()
		vain := func(what string) {
			t.Helper()
			a.settle()
			if r.data.Version.Protocol >= protocol26_3 {
				if said := last[*out.SystemChat](a); !said.ActionBar || plain(said.Text) != `{translate:"spectator.cannot_teleport",color:"red"}` {
					t.Errorf("%s: Alice reads %s", what, plain(said.Text))
				}
			} else if a.hears("cannot_teleport") {
				t.Errorf("%s: this version has no words for it", what)
			}
			a.read()
			a.got = nil
		}
		click(4, 5, 4)
		a.wait(5)
		r.until("the end of the search", func() (over bool) {
			r.do(func() { x := r.portals.by[alice.body.ID]; over = x == nil || !x.away })
			return over
		})
		vain("no portal on the other side")
		r.must("gamerule minecraft:allow_entering_nether_using_portals false")
		click(4, 5, 4)
		a.wait(5)
		vain("a closed nether")
		r.must("gamerule minecraft:allow_entering_nether_using_portals true")
		r.must("setblock 5 5 4 minecraft:end_gateway")
		click(5, 5, 4)
		a.wait(5)
		vain("a gateway without an exit")
		nether := r.landNamed(theNether).level
		r.do(func() {
			if _, ok := r.blocks.FindPortal(nether, geom.BlockPos{Y: 5}, 128); ok {
				t.Error("a portal is built for a spectator")
			}
		})
		if level() != overworld {
			t.Fatal("a spectator travels although there is no portal on the other side")
		}
		loaded := func() (yes bool) {
			r.do(func() { yes = nether.Blocks.Column(geom.ChunkPos{}) != nil })
			return yes
		}
		r.disk.chunks.mu.Lock()
		r.disk.chunks.home = theNether // or the portal is not kept
		r.disk.chunks.mu.Unlock()
		r.must("execute in minecraft:the_nether run forceload add 0 0")
		r.until("the chunk of the nether", loaded)
		r.must("execute in minecraft:the_nether run fill 1 4 1 4 8 1 minecraft:obsidian")
		r.must("execute in minecraft:the_nether run fill 2 5 1 3 7 1 minecraft:nether_portal[axis=x] strict")
		r.must("execute in minecraft:the_nether run forceload remove 0 0")
		r.until("an empty nether", func() bool { return !loaded() })
		r.do(func() { clear(r.portals.searches) }) // the one in vain would be good for ten seconds
		gate := make(chan struct{})
		open := sync.OnceFunc(func() { close(gate) })
		t.Cleanup(open)
		r.disk.chunks.mu.Lock()
		r.disk.chunks.delay = func(name key.Key, _ geom.ChunkPos) {
			if name == theNether {
				<-gate
			}
		}
		r.disk.chunks.mu.Unlock()
		click(4, 5, 4)
		a.wait(20)
		open()
		if r.data.Version.Protocol < 777 { // that of 26.3
			a.wait(20)
			if level() != overworld {
				t.Error("this version takes spectators along")
			}
			return
		}
		r.until("the nether", func() bool { return level() == theNether })
		r.must("gamerule minecraft:players_nether_portal_creative_delay 1000")
		back := func(x int) {
			r.must(fmt.Sprintf("execute in minecraft:overworld run tp Alice %d.5 5 6.5", x))
			a.confirm()
			a.wait(2)
		}
		back(4)
		click(4, 5, 4)
		r.until("the nether again, without a pause", func() bool { return level() == theNether })
		back(9)
		click(9, 5, 4)
		r.until("the End", func() bool { return level() == theEnd })
		a.confirm()
		end, floor := alice.session.Level(), geom.BlockPos{X: 100, Y: 48}
		if at := a.at(); at != (geom.Vec3{X: 100.5, Y: 49, Z: 0.5}) {
			t.Errorf("Alice arrives at %+v", at)
		}
		r.do(func() {
			s, _ := end.Blocks.Get(floor)
			if built := r.data.BlockOf(s).Key == "minecraft:obsidian"; built != (r.data.Version.Protocol < protocol26_4) {
				t.Errorf("the platform is built for a spectator: %t", built)
			}
			r.blocks.Set(end, geom.BlockPos{X: 100, Y: 50, Z: -2}, stateOf(r.data, "minecraft:end_portal"), true)
		})
		a.wait(2)
		click(100, 50, -2)
		r.until("the way home without credits", func() bool { return level() == overworld })
		r.must("setblock 9 5 4 minecraft:end_gateway{Age:2398L,exit_portal:[I;20,5,4],ExactTeleport:1b}")
		back(9)
		r.do(func() {
			if !r.blocks.GatewayRests(r.main().level, geom.BlockPos{X: 9, Y: 5, Z: 4}) {
				t.Error("the gateway does not rest")
			}
		})
		click(9, 5, 4)
		r.until("the exit of a gateway that rests", func() bool { return a.at() == geom.Vec3{X: 20.5, Y: 5, Z: 4.5} })
	})
}

func TestNobodyTouchesWhatIsHidden(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	a := r.join("Alice")
	alice := a.person()
	cow := r.put("minecraft:cow", plusX(a.at(), 1))
	hits, clicks := hear[event.EntityDamage](h, nil), hear[event.PlayerInteractEntity](h, nil)
	r.do(func() { alice.session.Viewer().Hide(cow.UUID) })
	a.push(in.Attack{Entity: int32(cow.ID)}, in.Interact{Entity: int32(cow.ID)})
	a.settle()
	if len(*hits)+len(*clicks) != 0 {
		t.Errorf("the plugins heard of %+v and %+v", *hits, *clicks)
	}
	r.do(func() { alice.session.Viewer().Show(cow.UUID) })
	a.push(in.Interact{Entity: int32(cow.ID)})
	a.settle()
	if len(*clicks) == 0 {
		t.Error("it cannot be touched either when it is back")
	}
}
