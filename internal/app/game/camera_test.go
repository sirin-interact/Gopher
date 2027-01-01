package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestSpectatorsOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a, b := r.join("Alice"), r.join("Bob")
		a.push(in.BatchDone{ChunksPerTick: 64}) // or no chunks come after the first ones
		camera := func(c *client) (id int32) {
			for _, m := range c.read() {
				if m, ok := m.(*out.Camera); ok {
					id = m.ID
				}
			}
			return id
		}
		r.must("summon cow ~ ~ ~ {NoAI:1b,Tags:[\"one\"]}")
		r.must("tp @e[type=cow] Alice")
		var cow *entity.Entity
		r.do(func() {
			for e := range r.main().level.Ents.(*entity.Index).All() {
				if r.data.Entities[e.Type].Key == "minecraft:cow" {
					cow = e
				}
			}
		})
		if said := r.run("spectate @e[type=cow,limit=1] Alice"); !strings.Contains(said, "not in spectator mode") {
			t.Error(said)
		}
		a.push(in.Spectate{Entity: int32(cow.ID), Named: true})
		if a.settle(); camera(a) != 0 {
			t.Error("somebody looks through other eyes in survival")
		}
		r.must("gamemode spectator Alice")
		a.push(in.Spectate{Entity: int32(cow.ID), Named: true})
		r.until("the eyes of the cow", func() bool { a.settle(); return camera(a) == int32(cow.ID) })
		r.must("tp @e[type=cow] ~ ~6 ~")
		r.until("Alice to follow", func() (ok bool) { r.do(func() { ok = a.personHere().body.Body.Pos == cow.Body.Pos }); return ok })
		if v, err := h.core.EntityGetNumber(int32(a.person().body.ID), uint16(plugapi.NumSpectated)); err != nil || int32(v) != int32(cow.ID) {
			t.Errorf("a plugin hears of %v, %v", v, err)
		}
		a.push(in.Input{Flags: keyboardDown})
		me := int32(a.person().body.ID)
		if a.settle(); camera(a) != me {
			t.Error("Alice cannot leave")
		}
		a.push(in.Input{})

		// A plugin lets her look through Bob, who goes to another world. She gets there, too, but does not look through him any more.
		bob := int32(b.person().body.ID)
		r.do(func() {
			if err := h.core.EntitySetNumber(me, uint16(plugapi.NumSpectated), float64(bob)); err != nil {
				t.Error(err)
			}
		})
		r.until("the eyes of Bob", func() bool { a.settle(); return camera(a) == bob })
		follows := func(what string, e func() *entity.Entity) {
			t.Helper()
			r.until("Alice beside "+what+" in the nether", func() (ok bool) {
				r.do(func() {
					it, body := e(), a.personHere().body
					ok = body.Dim == theNether && it != nil && body.Body.Pos == it.Body.Pos && body.Body.Rot == it.Body.Rot
				})
				return ok
			})
			a.settle()
			var of entity.ID
			if r.do(func() { of = a.personHere().camera.of }); of != 0 || camera(a) != me {
				t.Errorf("Alice still looks through the eyes of %s", what)
			}
		}
		r.must("execute in minecraft:the_nether run tp Bob 5 10 5 40 15")
		follows("Bob", func() *entity.Entity { return b.personHere().body.Entity })

		r.must("tp Alice @e[type=cow,limit=1]")
		r.must("spectate @e[type=cow,limit=1] Alice")
		r.until("the eyes of the cow again", func() bool { a.settle(); return camera(a) == int32(cow.ID) })
		r.must("execute in minecraft:the_nether run tp @e[type=cow] 9 12 9 70 0")
		follows("the cow", func() *entity.Entity { return a.personHere().session.Level().Ents.ByUUID(cow.UUID) })
		r.must("execute in minecraft:overworld run tp @e[type=cow] 9 12 9")

		// Somebody sends her to the same place of another world: she does not come back for the cow.
		r.must("tp Alice @e[type=cow,limit=1]")
		r.must("spectate @e[type=cow,limit=1] Alice")
		r.until("the eyes of the cow once more", func() (ok bool) { r.do(func() { ok = a.personHere().camera.told }); return ok })
		r.must("execute at Alice in minecraft:the_end run tp Alice ~ ~ ~")
		var dim key.Key
		r.until("her own eyes in the end", func() (ok bool) {
			r.do(func() { ok, dim = a.personHere().camera.of == 0, a.personHere().body.Dim })
			return ok
		})
		if dim != theEnd {
			t.Errorf("Alice was sent to the end and is in %s", dim)
		}

		r.must("tp Alice @e[type=cow,limit=1]")
		if said := r.run("spectate @e[type=cow,limit=1] Alice"); !strings.Contains(said, "spectating Cow") {
			t.Error(said)
		}
		if said := r.run("spectate Alice Alice"); !strings.Contains(said, "yourself") {
			t.Error(said)
		}
		r.must("gamemode survival Alice")
		r.until("her own eyes in survival", func() (ok bool) { r.do(func() { ok = a.personHere().camera.of == 0 }); return ok })
	})
}

func TestItemsAndPlacesOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := a.at()
		says := func(line, want string) {
			t.Helper()
			if said := r.run(line); !strings.Contains(said, want) {
				t.Errorf("%s: %q, want %q", line, said, want)
			}
		}
		a.fill(map[int]string{0: "stone", 1: "diamond_sword"})
		r.must(`item modify entity Alice hotbar.0 {"function":"minecraft:set_count","count":7}`)
		if n := a.count("stone"); n != 7 {
			t.Errorf("%d stones", n)
		}
		says(`item modify entity Alice hotbar.0 {"function":"minecraft:nonsense"}`, "<--")
		r.must(`item replace entity Alice hotbar.2 from entity Alice hotbar.0 [{"function":"minecraft:set_count","count":100},{"function":"minecraft:set_name","name":"Many","target":"custom_name"}]`)
		if n := a.count("stone"); n != 7+64 {
			t.Errorf("%d stones after a copy", n)
		}
		if strings.Contains(r.run("item fill entity Alice hotbar.* with dirt 3"), "Replaced") {
			if n := a.count("dirt"); n != 27 {
				t.Errorf("%d dirt", n)
			}
			r.must("item override entity Alice hotbar.* from entity Alice hotbar.0")
			if n := a.count("dirt"); n != 3 {
				t.Errorf("%d dirt are left", n)
			}
			r.must("item fill entity Alice hotbar.* with minecraft:arrow 1")
			r.must("item replace entity Alice container.* from entity Alice hotbar.*")
		} else if r.data.Version.Data >= 5000 {
			t.Error("item fill does not work")
		}

		bed := fmt.Sprintf("%d %d %d", int(at.X)+20, int(at.Y), int(at.Z))
		r.must("setblock " + bed + " minecraft:lectern")
		says("execute at Alice run locate poi minecraft:librarian", "[")
		says("execute at Alice run locate poi #minecraft:acquirable_job_site", "minecraft:librarian")
		says("execute at Alice run locate poi minecraft:butcher", "Could not find a point of interest")

		says("dialog show Alice minecraft:server_links", "Displayed dialog")
		says(`dialog show Alice {type:"minecraft:notice",title:"Hi"}`, "Displayed dialog")
		says("dialog show Alice a:b", "<--")
		says("dialog clear Alice", "Cleared dialog")
		if !has(a, func(m *out.Dialog) bool { return m.Body != nil }) {
			t.Error("Alice sees no dialog")
		}
		says("fetchprofile name Alice", "Resolved profile for name Alice: Alice [Copy Component]")
		says("fetchprofile id 00000000-0000-0000-0000-000000000009", "Failed to resolve profile")
	})
}
