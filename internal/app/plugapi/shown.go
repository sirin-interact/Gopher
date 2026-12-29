package plugapi

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const longestPackURL = 32767

func packOf(id [16]byte, url, sha1 string, forced bool, prompt *text.Text) (*out.Pack, error) {
	if len(url) > longestPackURL || len(sha1) > 40 {
		return nil, fmt.Errorf("%w: the address or the hash of the resource pack is too long", ErrArgument)
	}
	return &out.Pack{ID: id, URL: url, SHA1: sha1, Required: forced, Prompt: prompt}, nil
}

func (v voice) PlayerPack(id int32, pack [16]byte, url, sha1 string, forced bool, prompt *text.Text) error {
	m, err := packOf(pack, url, sha1, forced, prompt)
	if err != nil {
		return err
	}
	return v.one(id, m)
}

func (v voice) PlayerFakeTile(id int32, at geom.BlockPos, kind string, data any) error {
	what := v.api.data.ID(tileRegistry, key.Key(kind))
	if what == registry.None {
		return fmt.Errorf("%w: no block entity %q", ErrArgument, kind)
	}
	return v.one(id, &out.BlockEntityData{Pos: at, Type: what, Data: data})
}

func (v voice) PlayerCrack(id, by int32, at geom.BlockPos, stage int8) error {
	return v.one(id, &out.BreakProgress{Entity: by, Pos: at, Stage: stage})
}

func (v voice) PlayerFakeGear(id, wearer int32, slots []uint8, items []item.Stack) error {
	if len(slots) != len(items) || len(slots) == 0 {
		return fmt.Errorf("%w: %d items for %d slots", ErrArgument, len(items), len(slots))
	}
	m := &out.Equipment{ID: wearer, Slots: make([]out.EquipmentSlot, len(slots))}
	for i, slot := range slots {
		if slot > lastGearSlot {
			return fmt.Errorf("%w: no slot %d", ErrArgument, slot)
		}
		m.Slots[i] = out.EquipmentSlot{Slot: slot, Item: items[i]}
	}
	return v.one(id, m)
}

const lastGearSlot = 7 // the saddle

func (v voice) PlayerFakeHealth(id int32, health float32, food int32, saturation float32) error {
	return v.one(id, &out.Health{Health: health, Food: food, Saturation: saturation})
}

func (v voice) PlayerFakeLevel(id int32, bar float32, level int32) error {
	return v.one(id, &out.Experience{Bar: bar, Level: level})
}

func (v voice) PlayerFakeEffect(id, on, kind, ticks, amplifier int32, flags uint8) error {
	effects := v.api.data.Reg["minecraft:mob_effect"]
	if effects == nil || kind < 0 || int(kind) >= len(effects.Keys) {
		return fmt.Errorf("%w: no effect %d", ErrArgument, kind)
	}
	if ticks == 0 {
		return v.one(id, &out.RemoveEffect{ID: on, Effect: registry.ID(kind)})
	}
	return v.one(id, &out.Effect{ID: on, Effect: registry.ID(kind), Amplifier: amplifier, Duration: ticks, Flags: flags})
}

func (v voice) PlayerStatus(id, about int32, code uint8) error {
	return v.one(id, &out.EntityStatus{ID: about, Code: registry.EntityEvent{Number: int8(code)}})
}

func (v voice) PlayerGameEvent(id int32, code uint8, value float32) error {
	return v.one(id, &out.Event{Code: code, Value: value})
}

// ViewSetTitle leaves the own inventory alone, which has no title.
func (o ops) ViewSetTitle(id int32, title text.Text) error {
	p, s, err := o.api.player(id)
	if err != nil {
		return err
	}
	if !o.api.game.Screen(p).Retitle(title) {
		return fmt.Errorf("%w: no window is open", ErrState)
	}
	o.api.meet(s).title = title
	return nil
}

func (o ops) ViewSetNumber(id int32, what, value int16) error {
	p, s, err := o.api.player(id)
	if err != nil {
		return err
	}
	w := o.api.game.Screen(p).Window()
	if w.Kind == "" {
		return fmt.Errorf("%w: no window is open", ErrState)
	}
	s.Viewer().Send(&out.ContainerProperty{Container: w.ID(), Prop: what, Value: value})
	return nil
}
