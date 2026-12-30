package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// click clicks a slot of the open window, counted from the end below zero.
func (c *client) click(slot int, mode in.ClickMode) {
	c.r.Helper()
	who, id := c.person(), int32(0)
	c.r.do(func() {
		w := who.screen.Window()
		if id = w.ID(); slot < 0 {
			slot += len(w.Slots)
		}
	})
	c.push(in.Click{Container: id, Slot: int16(slot), Mode: mode})
	c.settle()
}

// carried counts an item in the inventory and on the cursor of a player.
func (r *rig) carried(who *person, name key.Key) (n int32) {
	r.Helper()
	r.do(func() {
		for i := range who.screen.Inv.Len() {
			if st := who.screen.Inv.Get(i); st.Item == itemOf(r.data, name) {
				n += st.Count
			}
		}
		if st := who.screen.Window().Carried; st.Item == itemOf(r.data, name) {
			n += st.Count
		}
	})
	return n
}

// TestChangedMounts rewrites a horse whose window is open, as plugins do that store something about it.
func TestChangedMounts(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		alice := a.person()
		horse := r.summon("minecraft:horse", plusX(a.at(), 1.5), `{Tame:1b,NoAI:1b,PersistenceRequired:1b,equipment:{saddle:{id:"minecraft:saddle",count:1}}}`)
		a.push(in.Interact{Entity: int32(horse.ID), Sneaking: true})
		a.settle()
		if m := last[*out.MountScreen](a); m.Mount != int32(horse.ID) {
			t.Fatalf("Alice sees %+v", m)
		}
		for range 3 {
			r.must("data merge entity @e[type=horse,limit=1] {Temper:7}")
			a.click(0, in.QuickMove)
		}
		if n := r.carried(alice, "minecraft:saddle"); n != 1 {
			t.Errorf("one saddle became %d", n)
		}
		a.click(-1, in.QuickMove)
		r.do(func() {
			if n := entities.LivingOf(horse).Gear[entities.Saddle].Count; n != 1 {
				t.Errorf("the horse wears %d saddles in the end", n)
			}
			r.entities.Die(horse) // of nothing that anybody could blame
		})
		saddles := int32(0)
		for _, e := range r.of("minecraft:item") {
			if st := e.Logic.(*entities.Item).Stack; st.Item == itemOf(r.data, "minecraft:saddle") {
				saddles += st.Count
			}
		}
		if saddles != 1 {
			t.Errorf("the dead horse leaves %d saddles", saddles)
		}
	})
}
