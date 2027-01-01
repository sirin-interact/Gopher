package plugapi

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// ViewMake makes the window of a table or a merchant that its player does not see yet.
func (o ops) ViewMake(id, menu int32, where *Loc, merchant int32) (int32, error) {
	a := o.api
	p, _, err := a.player(id)
	if err != nil {
		return noShelf, err
	}
	screen, name := a.game.Screen(p), a.data.Reg[menuRegistry].Key(registry.ID(menu))
	x := around{shelves: func() int32 { return 0 }, maps: a.game.Maps}
	if where != nil {
		l, pos, _, err := a.place(*where)
		if err != nil {
			return noShelf, err
		}
		x = a.around(l, blockAt(pos))
	}
	var w *container.Window
	if table, ok := tables[name]; ok {
		w = table.open(screen, x)
	} else {
		if name != "minecraft:merchant" {
			return noShelf, fmt.Errorf("%w: no window of a block for the menu %q", ErrUnsupported, name)
		}
		t, err := a.trader(merchant)
		if err != nil {
			return noShelf, err
		}
		w = screen.Merchant(container.Station{}, t)
	}
	top := a.topOf(p, w)
	a.shelves.byID[top].made = true
	return top, nil
}

// ViewShow opens such a window. It returns -1 when another plugin refused.
func (o ops) ViewShow(id, top int32, title text.Text) (int32, error) {
	a := o.api
	p, _, err := a.player(id)
	if err != nil {
		return noView, err
	}
	x, err := a.shelf(top)
	if err != nil {
		return noView, err
	}
	screen := a.game.Screen(p)
	switch {
	case x.window == nil || x.window.Player != screen.Inv:
		return noView, fmt.Errorf("%w: the window belongs to somebody else", ErrArgument)
	case p.Dead():
		return noView, fmt.Errorf("%w: %s is dead", ErrState, p.Name)
	case screen.Window() == x.window:
		return x.window.ID(), nil
	}
	w := x.window
	if !screen.Open(w, title) || screen.Window() != w {
		a.forgetWindow(w)
		return noView, nil
	}
	return w.ID(), nil
}

// window finds the window over an inventory. The player only matters for one that is also seen elsewhere, such as that of a furnace.
func (o ops) window(id, top int32) (*container.Window, error) {
	a := o.api
	if x := a.shelves.byID[top]; x != nil && x.window != nil {
		return x.window, nil
	}
	p, s, err := a.player(id)
	if err != nil {
		return nil, err
	}
	w := a.meet(s).opening
	if w == nil {
		w = a.game.Screen(p).Window()
	}
	if a.topOf(p, w) != top {
		return nil, ErrGone
	}
	return w, nil
}

func (o ops) ViewNumbers(id, top int32) ([]int32, error) {
	w, err := o.window(id, top)
	if err != nil {
		return nil, err
	}
	return w.Numbers(), nil
}

func (o ops) ViewTune(id, top, what, v int32) error {
	w, err := o.window(id, top)
	if err == nil && !w.Tune(int(what), v) {
		err = fmt.Errorf("%w: number %d of the window %q", ErrArgument, what, w.Kind)
	}
	return err
}

func (o ops) ViewChoices(id, top int32) ([]string, error) {
	w, err := o.window(id, top)
	if err != nil {
		return nil, err
	}
	return words(w.Choices()), nil
}

func (o ops) PlayerMine(id int32, at geom.BlockPos) (bool, error) {
	p, _, err := o.api.player(id)
	if err != nil {
		return false, err
	}
	if o.api.game.Works == nil {
		return false, ErrUnsupported
	}
	return !p.Dead() && o.api.game.Works.Mine(p, at), nil
}

// PlayerHit lets mobs hit, too.
func (o ops) PlayerHit(id, target int32) error {
	by, _, err := o.api.living(id)
	if err != nil {
		return err
	}
	e, err := o.api.entity(target)
	if err != nil {
		return err
	}
	if p, ok := by.Logic.(*entities.Player); ok {
		o.api.game.Entities.Strike(p, e)
	} else {
		o.api.game.Entities.LetHit(by, e)
	}
	return nil
}

func (o ops) EntityHeal(id int32, amount float64, reason string) error {
	e, _, err := o.api.living(id)
	if err != nil {
		return err
	}
	if !finite(amount) {
		return ErrArgument
	}
	o.api.game.Entities.Heal(e, float32(amount), entities.Heal(reason))
	return nil
}

func (o ops) EntityHurt(id int32, amount float64, kind, by, direct int32, where *Loc) error {
	e, err := o.api.entity(id)
	if err != nil {
		return err
	}
	src := entities.Source{Type: registry.ID(kind)}
	if src.By, err = o.api.optional(by); err != nil {
		return err
	}
	if src.Direct, err = o.api.optional(direct); err != nil {
		return err
	}
	if src.Direct == src.By {
		src.Direct = nil
	}
	if where != nil {
		src.At = &geom.Vec3{X: where.X, Y: where.Y, Z: where.Z}
	}
	types := o.api.data.Reg["minecraft:damage_type"]
	if types == nil || kind < 0 || int(kind) >= len(types.Keys) || !(amount >= 0) {
		return ErrArgument
	}
	o.api.game.Entities.Hurt(e, src, float32(amount))
	return nil
}

func (o ops) EntityFight(id int32) (Fight, error) {
	e, l, err := o.api.living(id)
	if err != nil {
		return Fight{}, err
	}
	pains, met, ticks := l.Fight(e)
	f := Fight{Hurting: len(pains) > 0, Fighting: met, Ticks: ticks, Last: l.LastHit()}
	for _, p := range pains {
		told := Pain{Type: int32(p.Type), By: idOr(p.By), Direct: idOr(p.Direct), Amount: p.Amount, Fallen: p.Fallen}
		if p.At != nil {
			where := at(o.api.worldOf(e), *p.At, geom.Rot{})
			told.At = &where
		}
		f.Pains = append(f.Pains, told)
	}
	return f, nil
}

func (o ops) EntitySetFight(id int32, pains []Pain) error {
	e, _, err := o.api.living(id)
	if err != nil {
		return err
	}
	types := o.api.data.Reg["minecraft:damage_type"]
	kept := make([]entities.Pain, len(pains))
	for i, p := range pains {
		if types == nil || p.Type < 0 || int(p.Type) >= len(types.Keys) {
			return ErrArgument
		}
		kept[i] = entities.Pain{Type: registry.ID(p.Type), By: entity.ID(max(p.By, 0)), Direct: entity.ID(max(p.Direct, 0)), Amount: p.Amount, Fallen: p.Fallen}
		if p.At != nil {
			kept[i].At = &geom.Vec3{X: p.At.X, Y: p.At.Y, Z: p.At.Z}
		}
	}
	o.api.game.Entities.Remember(e, kept)
	return nil
}

func idOr(id entity.ID) int32 {
	if id == 0 {
		return nobody
	}
	return int32(id)
}

func (o ops) BlockBreakWhole(w int32, at geom.BlockPos, tool item.Stack, suits bool) (bool, error) {
	l, ok, err := o.api.changing(w, at)
	if err != nil || !ok {
		return false, err
	}
	if o.api.game.Works == nil {
		return false, ErrUnsupported
	}
	return o.api.game.Works.BreakWhole(l, at, tool, suits), nil
}
