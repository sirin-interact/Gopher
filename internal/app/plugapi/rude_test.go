package plugapi

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestWorldsThatCloseBeforeSomebodyAppears has a plugin that unloads a world while it is asked about something that is about to appear there.
func TestWorldsThatCloseBeforeSomebodyAppears(t *testing.T) {
	for kind, appear := range map[event.Kind]func(r *rig, where Loc) (int32, error){
		event.KindItemSpawn: func(r *rig, where Loc) (int32, error) { return r.api.Core().WorldDropItem(where, r.stones(3), false) },
		event.KindCreatureSpawn: func(r *rig, where Loc) (int32, error) {
			return r.api.Core().WorldSpawn(where, r.typeOf("cow"), nil, "CUSTOM")
		},
	} {
		r := newRig(t)
		var told int32
		r.host.On(kind, func(e event.Event) {
			told = arriving(e)
			if ok, err := r.api.Core().WorldUnload(1, false); !ok || err != nil {
				t.Errorf("event %d: the world stays: %v", kind, err)
			}
		})
		r.do(func() {
			if id, err := appear(r, Loc{W: 1, X: 4, Y: 1, Z: 4}); id != nobody || err != nil {
				t.Errorf("event %d: %d appears in a world that is closed: %v", kind, id, err)
			}
			if told <= 0 || !slices.ContainsFunc(r.host.gone, func(g gone) bool { return g.id == told }) {
				t.Errorf("event %d: the plugins never hear that %d is gone", kind, told)
			}
		})
	}
}

// TestWorldsThatCloseInsideAnEvent asks about somebody who has gone, for whom an event is, after the plugin has closed a world.
func TestWorldsThatCloseInsideAnEvent(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow, _ := r.api.entity(r.spawnCow(r.here(3, 1, 3)))
		_ = core.EntityRemove(int32(cow.ID))
		asked := false
		r.host.On(event.KindAttackReset, func(e event.Event) {
			asked = true
			if ok, err := core.WorldUnload(1, false); !ok || err != nil {
				t.Errorf("the world stays: %v", err)
			}
			if _, err := core.EntityInfo(e.(*event.AttackReset).ID); err != nil {
				t.Errorf("nobody knows the being that the event is about: %v", err)
			}
		})
		if r.api.Beings().Resetting(r.people[entity.ID(c.id)].body, cow, 1); !asked {
			t.Error("nobody was asked")
		}
	})
}

// TestExplodingTwice has a creeper that is gone as soon as others hear that it explodes.
func TestExplodingTwice(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(9, 1, 9))
		r.blocks.blown = func() { _ = core.EntityRemove(cow) }
		if err := core.EntitySetMeta(cow, "explode", int8(1)); err != nil {
			t.Errorf("it explodes, but the plugin gets %v", err)
		}
	})
}

// TestBeingsThatNeverAppear lets plugins allow something that does not come after all, because whoever brought it has gone meanwhile.
func TestBeingsThatNeverAppear(t *testing.T) {
	r := newRig(t)
	r.host.On(event.KindCreatureSpawn, func(event.Event) {})
	r.host.On(event.KindEntityTransform, func(event.Event) {})
	var missed, came []int32
	r.do(func() {
		being := func() *entity.Entity {
			e, err := r.api.make(r.here(3, 1, 3), r.typeOf("cow"), nil)
			if err != nil {
				t.Fatal(err)
			}
			return e
		}
		egg, calf, there := being(), being(), being()
		if ears := r.api.Beings(); !ears.Spawning(egg, r.levels[0], "SPAWNER_EGG") || !ears.Transforming(there, []*entity.Entity{calf}, "INFECTION") || !ears.Spawning(there, r.levels[0], "CUSTOM") {
			t.Fatal("a plugin minds")
		}
		if err := r.entities.Enter(there, r.levels[0]); err != nil {
			t.Fatal(err)
		}
		missed, came = []int32{int32(egg.ID), int32(calf.ID)}, []int32{int32(there.ID)}
	})
	r.ticks(2)
	r.do(func() {
		for _, id := range append(missed, came...) {
			if gone := slices.ContainsFunc(r.host.gone, func(g gone) bool { return g.id == id }); gone != slices.Contains(missed, id) {
				t.Errorf("the plugins hear that %d is gone: %t", id, gone)
			}
		}
	})
}
