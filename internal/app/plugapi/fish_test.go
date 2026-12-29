package plugapi

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// TestPluginsFish lets a plugin look at bobbers and catches that are in no world yet, refuse them and change the experience.
func TestPluginsFish(t *testing.T) {
	r := newRig(t)
	r.join("Steve")
	refuse, states, bobber := true, []Fishing(nil), nobody
	r.host.On(event.KindPlayerFish, func(e event.Event) {
		x := e.(*event.PlayerFish)
		states, bobber = append(states, Fishing(x.State)), x.Hook
		if hook, err := r.api.Core().EntityInfo(x.Hook); err != nil || hook.Type != r.typeOf("fishing_bobber") {
			t.Errorf("the bobber is %+v, %v", hook, err)
		}
		if _, err := r.api.Core().EntityInfo(x.Caught); (err == nil) != (Fishing(x.State) == FishingCaughtFish) {
			t.Errorf("state %d with the catch %d: %v", x.State, x.Caught, err)
		}
		x.XP += 7
		x.Cancelled = refuse
	})
	r.do(func() {
		p := bodyOf(r.sessions.ByName("Steve"))
		p.Inventory.Set(p.Held, item.Stack{Item: r.item("minecraft:fishing_rod"), Count: 1})
		if r.entities.UseItem(p, false) || r.others(0) != 0 || len(r.host.gone) != 1 {
			t.Errorf("a refused bobber flies, the plugins heard %+v", r.host.gone)
		}
		refuse = false
		if !r.entities.UseItem(p, false) || r.others(0) != 1 {
			t.Error("no bobber flies")
		}
		hook, _ := r.api.entity(bobber)
		for _, no := range []bool{true, false} {
			refuse = no
			drop, _ := r.api.Core().WorldDropItem(r.here(4, 1, 4), r.stones(1), false)
			got, _ := r.api.entity(drop)
			c := entities.Catch{State: entities.CaughtFish, Hook: hook, Got: got, XP: 2}
			if r.api.Beings().Fishing(p, &c) == no || c.XP != 9 {
				t.Errorf("refused %v: %+v", no, c)
			}
		}
	})
	if want := []Fishing{FishingFishing, FishingFishing, FishingCaughtFish, FishingCaughtFish}; !slices.Equal(states, want) {
		t.Errorf("the plugins heard %v", states)
	}
}
