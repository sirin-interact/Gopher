package game

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestTheDeadLeaveWhatTheirWindowsHold(t *testing.T) {
	d := newDisk(testData())
	r, h := startWithPlugins(t, d)
	deaths := hear[event.PlayerDeath](h, nil)
	a := r.join("Alice")
	who := a.person()
	stone := item.Stack{Item: itemOf(d.data, "minecraft:stone"), Count: 5}
	r.do(func() {
		who.screen.Window().Carried = stone
		crafts := &who.screen.Window().Slots[1]
		crafts.Inv.Set(crafts.Index, stone)
		r.entities.Kill(who.body.Entity)
	})
	if len(*deaths) != 1 || len((*deaths)[0].Drops) != 1 || (*deaths)[0].Drops[0].Count != 10 {
		t.Errorf("the plugins heard of %+v", *deaths)
	}
	if n := r.lying("minecraft:stone"); n != 10 {
		t.Errorf("%d stones lie around", n)
	}
	a.push(in.Respawn{})
	a.settle()
	r.do(func() {
		for i := range who.screen.Inv.Len() {
			if st := who.screen.Inv.Get(i); !st.Empty() {
				t.Errorf("slot %d of the next life has %+v", i, st)
			}
		}
	})
}

// TestWhoIsSentAwayFinishesFirst kicks a player who breaks a block. As in the game the block still breaks, plugins hear of all that belongs to
// it, and the player leaves afterwards.
func TestWhoIsSentAwayFinishesFirst(t *testing.T) {
	d := newDisk(testData())
	d.data.Version.Protocol = protocol26_4
	r, h := startWithPlugins(t, d)
	a := r.join("Alice")
	who := a.person()
	id := int32(who.body.ID)
	var heard []string
	note := func(what string, p int32) {
		info, err := h.core.EntityInfo(p)
		if heard = append(heard, what); p != id || err != nil || info.UUID != idOf("Alice") || who.session.Gone() {
			t.Errorf("%s is about %d, %+v, %v, gone %v", what, p, info, err, who.session.Gone())
		}
	}
	hear(h, func(e *event.BlockBreak) {
		_ = h.core.PlayerKick(id, text.Plain("away"))
		note("break", e.P)
	})
	hear(h, func(e *event.BlockDrops) { note("drops", e.P) })
	hear(h, func(e *event.PlayerKick) { note("kick", e.P) })
	hear(h, func(e *event.PlayerQuit) { note("quit", e.P) })
	at := geom.BlockPos{X: 8, Y: 3, Z: 8}
	a.settle() // the blocks look once in a tick whether anybody listens
	r.do(func() {
		if ok, err := h.core.PlayerMine(id, at); !ok || err != nil {
			t.Errorf("the block stays: %v, %v", ok, err)
		}
	})
	r.until("Alice to leave", func() (gone bool) { r.do(func() { gone = who.session.Gone() }); return gone })
	r.do(func() {
		if want := []string{"kick", "break", "drops", "quit"}; !slices.Equal(heard, want) {
			t.Errorf("plugins heard %q, want %q", heard, want)
		}
	})
}

// TestKickedByTheirDeath is about plugins that put out whoever dies.
func TestKickedByTheirDeath(t *testing.T) {
	for _, way := range []struct {
		name string
		kick func(r *rig, h *host, p *person)
	}{
		{"plugin", func(_ *rig, h *host, p *person) { _ = h.core.PlayerKick(int32(p.body.ID), text.Plain("dead")) }},
		{"command", func(r *rig, _ *host, p *person) { keeper{r.Game}.Kick(player{p}, text.Plain("dead")) }},
	} {
		t.Run(way.name, func(t *testing.T) {
			d := newDisk(testData())
			r, h := startWithPlugins(t, d)
			a := r.join("Alice")
			who := a.person()
			h.On(event.KindPlayerDeath, func(event.Event) { way.kick(r, h, who) })
			r.hold(who, 2, "minecraft:stone", 5)
			var saved *nbt.Compound
			r.do(func() {
				r.entities.Kill(who.body.Entity)
			})
			r.until("Alice to leave", func() (gone bool) { r.do(func() { gone = who.session.Gone() }); return gone })
			r.do(func() { saved = r.entities.SavePlayer(who.body) })
			if n := r.lying("minecraft:stone"); n != 5 {
				t.Errorf("%d stones lie around", n)
			}
			if list, _ := saved.List("Inventory"); list.Len() != 0 {
				t.Errorf("Alice also keeps %s", nbt.Format(saved))
			}
		})
	}
}

func TestPluginsEndALifeWithoutDamage(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	hits := hear(h, func(e *event.EntityDamage) { e.Cancelled = true })
	a := r.join("Alice")
	who := a.person()
	r.do(func() {
		if err := h.core.EntitySetNumber(int32(who.body.ID), uint16(plugapi.NumHealth), 0); err != nil || !who.body.Dead() {
			t.Errorf("%v, health %v", err, who.body.Health)
		}
	})
	if len(*hits) != 0 {
		t.Errorf("the plugins heard of %+v", *hits)
	}
}

// TestWhoIsBehindAnExplosion looks at what plugins hear, which protect against creepers and TNT by the damager and the cause.
func TestWhoIsBehindAnExplosion(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	r.run("difficulty normal")
	hits := hear[event.EntityDamage](h, nil)
	who := r.join("Alice").person()
	at := r.where(who.body.Entity)
	heard := func(what string, by, direct *entity.Entity) {
		t.Helper()
		r.until("the explosion", func() (done bool) {
			r.do(func() { done = len(*hits) > 0 })
			return done
		})
		r.do(func() {
			id := int32(-1)
			if by != nil {
				id = int32(by.ID)
			}
			if x := (*hits)[0]; x.Cause != "ENTITY_EXPLOSION" || x.ID != int32(who.body.ID) || x.Direct != int32(direct.ID) || x.By != id {
				t.Errorf("%s: the plugins heard of %+v", what, x)
			}
			*hits = nil
		})
	}
	var thing *entity.Entity
	r.do(func() {
		thing = r.entities.DropItem(r.main().level, plusX(at, 9), geom.Vec3{}, item.Stack{Item: itemOf(r.disk.data, "minecraft:stone"), Count: 1}, 0)
		if _, err := h.core.WorldExplode(plugapi.Loc{X: at.X + 1, Y: at.Y, Z: at.Z}, 1, false, false, int32(thing.ID)); err != nil {
			t.Error(err)
		}
	})
	heard("a thing", nil, thing)
	creeper := r.put("minecraft:creeper", plusX(at, 2))
	r.do(func() {
		m := creeper.Logic.(*entities.Mob)
		m.Still, m.Nature.(*entities.Creeper).Lit, m.Nature.(*entities.Creeper).Swell = false, true, 29
		who.body.SetPause(0)
	})
	heard("a creeper", creeper, creeper)
	if !r.pullBack(creeper, at) {
		t.Error("the creeper is still there")
	}
}

// TestProtectedFromExplosions: whom a plugin protects from the damage is not blown away either.
func TestProtectedFromExplosions(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	r.run("difficulty normal")
	protects := true
	h.On(event.KindEntityDamage, func(e event.Event) { e.(*event.EntityDamage).Cancelled = protects })
	body := r.join("Alice").person().body
	cow := r.put("minecraft:cow", plusX(r.where(body.Entity), 2))
	blown := func() (list [2]geom.Vec3) {
		r.do(func() {
			body.SetPause(0)
			at := body.Body.Pos
			if _, err := h.core.WorldExplode(plugapi.Loc{X: at.X + 1, Y: at.Y, Z: at.Z}, 1, false, false, -1); err != nil {
				t.Error(err)
			}
			list = [2]geom.Vec3{body.Body.Vel, cow.Body.Vel}
		})
		return list
	}
	if v := blown(); v != [2]geom.Vec3{} {
		t.Errorf("the protected fly with %v", v)
	}
	protects = false
	if v := blown(); v[0].X >= 0 || v[1].X <= 0 {
		t.Errorf("the others fly with %v", v)
	}
}

// TestRefusedThrowsAreTakenBack is about clients, which use up at once what they throw.
func TestRefusedThrowsAreTakenBack(t *testing.T) {
	d := newDisk(testData())
	r, h := startWithPlugins(t, d)
	a := r.join("Alice")
	who := a.person()
	h.On(event.KindProjectileLaunch, func(e event.Event) { e.(*event.ProjectileLaunch).Cancelled = true })
	resent := func() (n int) {
		for _, m := range a.read() {
			if _, ok := m.(*out.Contents); ok {
				n++
			}
		}
		return n
	}
	r.hold(who, 0, "minecraft:snowball", 5)
	a.settle()
	before := resent()
	a.push(in.Use{})
	a.settle()
	if n := resent(); n != before+1 {
		t.Errorf("a snowball: %d times the whole inventory", n-before)
	}
}

// TestWhatExplosionsLeave names the rules that decide how much of the blocks is lost.
func TestWhatExplosionsLeave(t *testing.T) {
	g := &Game{data: testData()}
	for kind, want := range map[string]string{"creeper": "mob", "tnt_minecart": "tnt", "end_crystal": "block"} {
		id := g.data.ID("minecraft:entity_type", key.MC(kind))
		if id == registry.None {
			continue
		}
		if got := (ground{g}).decayOf(&entity.Entity{Type: id}); got != key.MC(want+"_explosion_drop_decay") {
			t.Errorf("%s follows %s", kind, got)
		}
	}
}

func TestTheDeadAreOnNoLocatorBarInEveryVersion(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, _ *host) {
		who := r.join("Alice").person()
		r.do(func() {
			alive := r.signal(who.body.Entity).Sends
			r.entities.Kill(who.body.Entity)
			if dead := r.signal(who.body.Entity).Sends; alive <= 0 || dead != 0 {
				t.Errorf("Alice is seen from %v blocks away, and from %v when she is dead", alive, dead)
			}
		})
	})
}

func TestEffectsWithoutParticlesHaveNoIcon(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, _ *host) {
		who := r.join("Alice").person()
		for end, want := range map[string]uint8{"": entities.Visible | entities.Icon, " 0 false": entities.Visible | entities.Icon, " 0 true": 0} {
			r.must("effect clear Alice")
			r.must("effect give Alice minecraft:speed 10" + end)
			r.do(func() {
				if list := who.body.Effects(); len(list) != 1 || list[0].Flags != want {
					t.Errorf("%q gives %+v, want the flags %d", end, list, want)
				}
			})
		}
	})
}
