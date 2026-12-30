package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestPluginsHangThingsUp(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.main
		frame, err := core.WorldSpawn(r.here(3, 5, 3), r.typeOf("item_frame"), nil, "CUSTOM")
		if err != nil {
			t.Fatal(err)
		}
		e, _ := r.api.entity(frame)
		if e.Body.Hold == nil || e.Body.Hold.Block != (geom.BlockPos{X: 3, Y: 5, Z: 3}) {
			t.Errorf("it hangs at %+v", e.Body.Hold)
		}
		if ok, err := core.EntityHang(frame, uint8(geom.North), "", false); ok || err != nil {
			t.Errorf("it hangs on air: %v, %v", ok, err)
		}
		if ok, err := core.EntityHang(frame, uint8(geom.North), "", true); !ok || err != nil {
			t.Errorf("force does not help: %v, %v", ok, err)
		}
		for name, v := range map[string]any{"DATA_ITEM": r.api.game.Items.Encode(r.stones(5)), "DATA_ROTATION": int32(3), "Fixed": int8(1), "ItemDropChance": float32(0.5)} {
			if err := core.EntitySetMeta(frame, name, v); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		saved := r.api.savedForm(e)
		if in, _ := saved.Compound("Item"); in == nil || value(saved, "Facing") != int8(geom.North) || value(saved, "ItemRotation") != int8(3) || value(saved, "Fixed") != int8(1) || value(saved, "ItemDropChance") != float32(0.5) {
			t.Errorf("saved as %s", nbt.Format(saved))
		}

		painting, err := core.WorldSpawn(r.here(8, 5, 8), r.typeOf("painting"), nbt.NewCompound().Put("facing", int8(1)), "CUSTOM")
		if err != nil {
			t.Fatal(err)
		}
		if ok, err := core.EntityHang(painting, uint8(geom.West), "minecraft:pool", true); !ok || err != nil {
			t.Errorf("no other variant: %v, %v", ok, err)
		}
		_, err = core.EntityHang(painting, uint8(geom.West), "minecraft:nothing", true)
		r.wantErr("a painting that is none", err, ErrArgument)
		cow := r.spawnCow(r.here(3, 1, 3))
		_, err = core.EntityHang(cow, uint8(geom.West), "", true)
		r.wantErr("a cow on the wall", err, ErrArgument)

		other := r.spawnCow(r.here(5, 1, 3))
		if ok, err := core.EntityLead(cow, other); !ok || err != nil {
			t.Errorf("no lead: %v, %v", ok, err)
		}
		if holder, _ := core.EntityGetNumber(cow, uint16(NumLeashHolder)); int32(holder) != other {
			t.Errorf("%v holds the lead", holder)
		}
		if ok, err := core.EntityLead(cow, nobody); !ok || err != nil {
			t.Errorf("the lead stays: %v, %v", ok, err)
		}
		if ok, err := core.EntityLead(painting, cow); ok || err != nil {
			t.Errorf("a painting on a lead: %v, %v", ok, err)
		}
	})
}

func TestPluginsHearOfFramesAndStands(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core, beings := r.api.main, r.api.Beings()
		p := bodyOf(r.sessions.ByName("Steve"))
		id, err := core.WorldSpawn(r.here(3, 5, 3), r.typeOf("armor_stand"), nbt.NewCompound().Put("NoGravity", int8(1)), "CUSTOM")
		if err != nil {
			t.Fatal(err)
		}
		stand, _ := r.api.entity(id)
		forbid := func(e event.Event) { e.(interface{ SetCancelled(bool) }).SetCancelled(true) }

		stones, drops := r.stones(3), true
		for name, ask := range map[string]func() bool{
			"place":  func() bool { return beings.Placing(p, stand, geom.BlockPos{X: 1}, geom.Up, true, stones) },
			"arm":    func() bool { return beings.Arming(p, stand, stones, item.Stack{}, entities.Head, false) },
			"frame":  func() bool { return beings.Framing(p, stand, &stones, entities.FrameTurn) },
			"unhang": func() bool { return beings.Unhanging(stand, p.Entity, entities.ByBlast) },
			"tie":    func() bool { return beings.Tying(stand, p.Entity, p, false) },
			"untie":  func() bool { return beings.Untying(stand, nil, entities.TooLong, false, &drops) },
		} {
			if !ask() {
				t.Errorf("%s: nobody listens and it is forbidden", name)
			}
		}
		r.host.On(event.KindEntityPlace, func(e event.Event) {
			if x := e.(*event.EntityPlace); x.P != c.id || x.ID != id || x.Block.X != 1 || x.Face != uint8(geom.Up) || x.Hand != 1 {
				t.Errorf("placed %+v", x)
			}
			forbid(e)
		})
		r.host.On(event.KindPlayerArmorStand, func(e event.Event) {
			if x := e.(*event.PlayerArmorStand); x.Held.Count != 3 || x.Worn.Count != 0 || x.Slot != entities.Head {
				t.Errorf("dressed %+v", x)
			}
			forbid(e)
		})
		r.host.On(event.KindPlayerFrameChange, func(e event.Event) { e.(*event.PlayerFrameChange).It = r.stones(1) })
		r.host.On(event.KindEntityUnleash, func(e event.Event) {
			x := e.(*event.EntityUnleash)
			if x.P != nobody || x.Reason != "DISTANCE" {
				t.Errorf("untied %+v", x)
			}
			x.Drop = false
		})
		if beings.Placing(p, stand, geom.BlockPos{X: 1}, geom.Up, true, stones) || beings.Arming(p, stand, stones, item.Stack{}, entities.Head, false) {
			t.Error("nobody forbids it")
		}
		if !beings.Framing(p, stand, &stones, entities.FrameTurn) || stones.Count != 1 {
			t.Errorf("the frame gets %+v", stones)
		}
		if !beings.Untying(stand, nil, entities.TooLong, false, &drops) || drops {
			t.Error("the lead drops")
		}

		refused := false
		r.host.On(event.KindEntityDamage, func(e event.Event) { refused = e.(*event.EntityDamage).Refused })
		hit := entities.Hit{Source: r.api.game.Entities.Damage("minecraft:player_attack"), Amount: 1, Refused: true}
		if !beings.Hurting(stand, &hit) || !refused || hit.Refused {
			t.Errorf("a hit that plugins allow is %+v", hit)
		}
	})
}

func value(c *nbt.Compound, name string) any {
	v, _ := c.Get(name)
	return v
}

// TestEventsAboutSomebodyWhoIsGone wants plugins to learn who it was, also those that hear of it for the first time.
func TestEventsAboutSomebodyWhoIsGone(t *testing.T) {
	r := newRig(t)
	r.join("Steve")
	r.do(func() {
		core, beings := r.api.main, r.api.Beings()
		p := bodyOf(r.sessions.ByName("Steve"))
		heard := map[string]int32{}
		learns := func(what string, id int32) {
			heard[what] = id
			if who, err := core.EntityInfo(id); err != nil || who.ID != id || who.Type != r.typeOf("cow") || who.Flags>>FlagDead&1 == 0 {
				t.Errorf("%s: %+v, %v", what, who, err)
			}
		}
		r.host.On(event.KindEntitySheds, func(e event.Event) { learns("sheds", e.(*event.EntitySheds).ID) })
		r.host.On(event.KindAttackReset, func(e event.Event) { learns("reset", e.(*event.AttackReset).ID) })
		r.host.On(event.KindItemWear, func(e event.Event) { learns("mends", e.(*event.ItemWear).Orb) })
		r.host.On(event.KindEntityZap, func(e event.Event) { learns("zaps", e.(*event.EntityZap).Bolt) })
		r.host.On(event.KindPlayerExperience, func(e event.Event) { learns("learns", e.(*event.PlayerExperience).Orb) })
		points := int32(1)
		for what, tells := range map[string]func(*entity.Entity){
			"sheds": func(e *entity.Entity) {
				beings.Shedding(e, r.api.game.Entities.DropItem(r.levels[0], e.Body.Pos, geom.Vec3{}, r.stones(1), 0))
			},
			"reset":  func(e *entity.Entity) { beings.Resetting(p, e, 1) },
			"mends":  func(e *entity.Entity) { beings.Mending(p, e, r.stones(1), 0, 1, &points) },
			"zaps":   func(e *entity.Entity) { beings.Charging(p.Entity, e) },
			"learns": func(e *entity.Entity) { beings.Learning(p, e, 1) },
		} {
			id, err := core.WorldSpawn(r.here(3, 5, 3), r.typeOf("cow"), nil, "CUSTOM")
			if err != nil {
				t.Fatal(err)
			}
			cow, _ := r.api.entity(id)
			r.api.game.Entities.Vanish(cow)
			tells(cow)
			if heard[what] != id {
				t.Errorf("%s: nobody hears of %d but of %d", what, id, heard[what])
			}
		}
	})
	r.ticks(2)
	r.do(func() {
		if n := len(r.api.parted); n != 0 {
			t.Errorf("%d are remembered for good", n)
		}
	})
}

// TestStruckAndTakenAway has a plugin that removes whom lightning changes.
func TestStruckAndTakenAway(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.main
		var ids [2]int32
		for i := range ids {
			ids[i], _ = core.WorldSpawn(r.here(3, 5, 3), r.typeOf("cow"), nil, "CUSTOM")
		}
		cow, _ := r.api.entity(ids[0])
		bolt, _ := r.api.entity(ids[1])
		form, _ := core.WorldMake(r.here(3, 5, 3), r.typeOf("cow"), nil)
		into, _ := r.api.entity(form)
		r.host.On(event.KindEntityZap, func(event.Event) { _ = core.EntityRemove(ids[0]) })
		r.host.On(event.KindEntityTransform, func(event.Event) { t.Error("a cow turns into another one when it is gone") })
		if r.api.Beings().Zapping(cow, bolt, into) {
			t.Error("it is changed")
		}
	})
}
