package plugapi

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestHands(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var actions []Action
	r.host.On(event.KindPlayerInteract, func(e event.Event) {
		x := e.(*event.PlayerInteract)
		actions = append(actions, Action(x.Action))
		switch Action(x.Action) {
		case ActionLeftClickBlock:
			x.UseBlock = uint8(ResultDeny)
		case ActionRightClickAir:
			x.UseItem = uint8(ResultDeny)
			if x.Held != r.stones(2) || x.Block != noBlock || x.Face != noFace {
				t.Errorf("event %+v", x)
			}
		}
	})
	r.host.On(event.KindPlayerItemHeld, func(e event.Event) {
		x := e.(*event.PlayerItemHeld)
		x.Cancelled = x.From == 0 && x.To == 3
	})
	r.host.On(event.KindPlayerSwapHands, func(e event.Event) {
		x := e.(*event.PlayerSwapHands)
		x.Main, x.Off = x.Off, x.Main
	})
	r.host.On(event.KindPlayerInteractEntity, func(e event.Event) {
		x := e.(*event.PlayerInteractEntity)
		x.Cancelled = x.Hand == 1
	})
	var data string
	r.host.On(event.KindPluginMessage, func(e event.Event) {
		x := e.(*event.PluginMessage)
		data = x.Channel + " " + string(x.Data)
	})
	r.do(func() {
		p := r.people[entity.ID(c.id)].body
		p.Inventory.Set(0, r.stones(2))
		if r.api.Striking(p, geom.BlockPos{Y: 1}, geom.Up) {
			t.Error("a denied block is hit")
		}
		if r.api.Waving(p, false, false) {
			t.Error("a denied item is used")
		}
		if !r.api.Waving(p, true, true) {
			t.Error("the air is not hit")
		}
		if want := []Action{ActionLeftClickBlock, ActionRightClickAir, ActionLeftClickAir}; !slices.Equal(actions, want) {
			t.Errorf("actions %v", actions)
		}
		if r.api.Holding(p, 3) || !r.api.Holding(p, 4) {
			t.Error("the wrong slots are free")
		}
		main, off := r.stones(1), item.Stack{}
		if !r.api.Swapping(p, &main, &off) || !main.Empty() || off != r.stones(1) {
			t.Errorf("the hands hold %v and %v", main, off)
		}
		cow, _ := r.api.entity(r.spawnCow(r.here(3, 1, 3)))
		if r.api.Meeting(p, cow, in.Interact{Off: true, At: geom.Vec3{Y: 1}}) || !r.api.Meeting(p, cow, in.Interact{}) {
			t.Error("the wrong meeting is forbidden")
		}
		r.api.Received(p, in.Payload{Channel: "minecraft:brand", Data: []byte("vanilla")})
		if data != "minecraft:brand vanilla" {
			t.Errorf("received %q", data)
		}
	})
}

// TestSmallEvents covers what beings go through.
func TestSmallEvents(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	seen := map[event.Kind]event.Event{}
	for _, k := range []event.Kind{event.KindEntityRegainHealth, event.KindEntityCombust, event.KindFoodLevelChange, event.KindPlayerGameModeChange,
		event.KindPlayerToggle, event.KindEntityDeath} {
		r.host.On(k, func(e event.Event) {
			seen[k] = e
			switch x := e.(type) {
			case *event.EntityRegainHealth:
				x.Amount = 2
			case *event.EntityCombust:
				x.Seconds = 1
			case *event.FoodLevelChange:
				x.Food = 7
			}
		})
	}
	r.do(func() {
		p := r.people[entity.ID(c.id)].body
		r.entities.SetHealth(p.Entity, 10)
		r.entities.Heal(p.Entity, 5, "MAGIC")
		r.entities.Ignite(p.Entity, 200)
		r.entities.SetFood(p, 3)
		r.entities.SetSneaking(p, true)
		if p.Health != 12 || p.Fire != 20 || p.Food.Level != 7 {
			t.Errorf("health %v, fire %d, food %d", p.Health, p.Fire, p.Food.Level)
		}
		if x := seen[event.KindEntityRegainHealth].(*event.EntityRegainHealth); x.Reason != "MAGIC" || x.ID != c.id {
			t.Errorf("event %+v", x)
		}
		if x := seen[event.KindPlayerToggle].(*event.PlayerToggle); Toggle(x.What) != ToggleSneak || !x.On {
			t.Errorf("event %+v", x)
		}
		r.entities.SetMode(p, 1)
		if x := seen[event.KindPlayerGameModeChange].(*event.PlayerGameModeChange); x.Mode != 1 || ModeCause(x.Cause) != ModeCauseUnknown {
			t.Errorf("event %+v", x)
		}
		if err := r.api.Core().PlayerSetMode(c.id, 0); err != nil {
			t.Error(err)
		}
		if x := seen[event.KindPlayerGameModeChange].(*event.PlayerGameModeChange); ModeCause(x.Cause) != ModeCausePlugin {
			t.Errorf("event %+v", x)
		}
		r.host.On(event.KindPlayerGameModeChange, func(e event.Event) {
			x, why := e.(*event.PlayerGameModeChange), text.Plain("not here")
			x.Cancelled, x.Message = x.Mode == 1, &why
		})
		if r.entities.SetMode(p, 1) || p.ModeNote != text.Plain("not here") {
			t.Errorf("a plugin that refuses says %v", p.ModeNote)
		}
		if !r.entities.SetMode(p, 2) || p.ModeNote.Value != nil {
			t.Errorf("a plugin that allows says %v", p.ModeNote)
		}
	})
}
