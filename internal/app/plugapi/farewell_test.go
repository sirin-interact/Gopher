package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// TestSwingsForPlugins: a plugin chooses how an arm moves, and learns who could hit critically.
func TestSwingsForPlugins(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	cow := int32(0)
	r.do(func() { cow = r.spawnCow(r.here(9, 1, 9)) })
	r.ticks(3)
	c.forget()
	r.do(func() {
		core := r.api.Core()
		if _, err := core.EntityOrder(cow, "swingAs", nbt.NewCompound().PutBool("off", true).Put("kind", int32(2)).Put("ticks", int32(12))); err != nil {
			t.Error(err)
		}
		if v, err := core.EntityOrder(c.id, "crits", cow); err != nil || v != int8(0) {
			t.Errorf("who stands hits critically: %v, %v", v, err)
		}
		if _, err := core.EntityOrder(c.id, "crits", int32(9999)); err == nil {
			t.Error("nobody can be hit")
		}
		if _, err := core.EntityOrder(c.id, "lands", nbt.NewCompound()); err != nil {
			t.Error(err)
		}
	})
	r.ticks(2)
	if m := last[*out.ArmSwing](c); m.ID != cow || !m.Off || m.Kind != 2 || m.Ticks != 12 {
		t.Errorf("the client sees %+v", m)
	}
}

// TestWhyTheyWent: the last ones that plugins knew are remembered.
func TestWhyTheyWent(t *testing.T) {
	r := newRig(t)
	r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(9, 1, 9))
		why := func(id int32) any { v, _ := core.EntityMeta(id, "exit"); return v }
		if v, is := why(cow).(string); is {
			t.Errorf("a cow is gone by %q that is there", v)
		}
		if err := core.EntityRemove(cow); err != nil {
			t.Fatal(err)
		}
		if why(cow) != "PLUGIN" {
			t.Errorf("the cow went by %v", why(cow))
		}
	})
	var x farewells
	for i := range int32(mostFarewells + 1) {
		x.note(i, entities.Died)
		x.note(i, entities.Dropped)
	}
	if x.why[0] != "" || x.why[1] != entities.Dropped || x.why[mostFarewells] != entities.Dropped || len(x.why) != mostFarewells || len(x.ids) != mostFarewells {
		t.Errorf("%q, %q and %q of %d", x.why[0], x.why[1], x.why[mostFarewells], len(x.why))
	}
}

// TestWhyAPlayerWent: one who comes back after a death under the same number is not gone.
func TestWhyAPlayerWent(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		if err := r.api.Core().EntitySetNumber(c.id, uint16(NumHealth), 0); err != nil {
			t.Fatal(err)
		}
		body := r.people[entity.ID(c.id)].body
		if _, ok := r.entities.Respawn(body, r.homeOf()); !ok {
			t.Fatal("it stays dead")
		}
		r.api.farewells.note(c.id, entities.Died)
		if v, _ := r.api.Core().EntityMeta(c.id, "exit"); nbt.Format(v) != "{}" {
			t.Errorf("who is back is gone by %v", v)
		}
		if err := r.api.Core().PlayerKick(c.id, text.Plain("bye")); err != nil {
			t.Error(err)
		}
	})
	r.leaves(c)
	r.do(func() {
		if v, _ := r.api.Core().EntityMeta(c.id, "exit"); v != string(entities.LeftBehind) {
			t.Errorf("who has left is gone by %v, not %s", v, entities.LeftBehind)
		}
	})
}
