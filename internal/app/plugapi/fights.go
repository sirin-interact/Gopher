package plugapi

import (
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/encounters"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Raids returns what tells the plugins about raids. Hand it to the encounters package.
func (a *API) Raids() encounters.Herald { return raids{a} }

type raids struct{ *API }

func (r raids) Raiding(l *tick.Level, about encounters.Raid, by *entities.Player) bool {
	if !r.bus.Wants(event.KindRaidCalled) {
		return true
	}
	x := event.RaidCalled{W: int32(l.Index), Raid: raidForm(&about), P: idOf(by.Entity)}
	r.bus.Fire(&x)
	return !x.Cancelled
}

func (r raids) Arrived(l *tick.Level, about encounters.Raid, wave []*entity.Entity) {
	if r.bus.Wants(event.KindRaidWave) {
		r.bus.Fire(&event.RaidWave{W: int32(l.Index), Raid: raidForm(&about), Wave: idsOf(wave)})
	}
}

func (r raids) Decided(l *tick.Level, about encounters.Raid, heroes []*entities.Player) {
	if !r.bus.Wants(event.KindRaidDecided) {
		return
	}
	x := event.RaidDecided{W: int32(l.Index), Raid: raidForm(&about)}
	for _, p := range heroes {
		x.Heroes = append(x.Heroes, idOf(p.Entity))
	}
	r.bus.Fire(&x)
}

func (r raids) Ended(l *tick.Level, about encounters.Raid, why encounters.Ending) {
	if r.bus.Wants(event.KindRaidEnds) {
		r.bus.Fire(&event.RaidEnds{W: int32(l.Index), Raid: raidForm(&about), Why: string(why)})
	}
}

func (r raids) Resonating(l *tick.Level, bell geom.BlockPos, raiders []*entity.Entity) []*entity.Entity {
	if !r.bus.Wants(event.KindBellHums) {
		return raiders
	}
	x := event.BellHums{W: int32(l.Index), Block: bell, Shown: idsOf(raiders)}
	r.bus.Fire(&x)
	var shown []*entity.Entity
	for _, id := range x.Shown {
		if e, err := r.entity(id); err == nil && entities.LivingOf(e) != nil && r.game.Entities.Level(e) == l {
			shown = append(shown, e)
		}
	}
	return shown
}

func (r raids) Revealing(l *tick.Level, bell geom.BlockPos, e *entity.Entity) bool {
	if !r.bus.Wants(event.KindBellReveals) {
		return true
	}
	x := event.BellReveals{W: int32(l.Index), Block: bell, ID: idOf(e)}
	r.bus.Fire(&x)
	return !x.Cancelled
}

func (r raids) Bequeathing(l *tick.Level, at geom.BlockPos, egg *registry.State, leaves bool) bool {
	if !r.bus.Wants(event.KindDragonEgg) {
		return leaves
	}
	x := event.DragonEgg{W: int32(l.Index), Block: at, Leaves: leaves, To: *egg}
	r.bus.Fire(&x)
	*egg = x.To
	return !x.Cancelled
}

func idsOf(list []*entity.Entity) []int32 {
	ids := make([]int32, len(list))
	for i, e := range list {
		ids[i] = idOf(e)
	}
	return ids
}

func placeForm(at geom.BlockPos) []int32 { return []int32{at.X, at.Y, at.Z} }

func raidForm(r *encounters.Raid) *nbt.Compound {
	heroes := nbt.NewList(nbt.IntArray)
	for _, id := range r.Heroes {
		heroes.Append(uuidInts(id))
	}
	data := r.Data
	if data == nil {
		data = nbt.NewCompound()
	}
	return nbt.NewCompound().Put("id", r.ID).Put("omen", r.Omen).Put("center", placeForm(r.Center)).Put("status", r.Status).PutBool("started", r.Started).
		Put("spawned", r.Spawned).Put("groups", r.Groups).Put("waves", r.Waves).Put("ticks", r.Ticks).Put("health", r.Health).
		Put("heroes", heroes).Put("raiders", idsOf(r.Raiders)).Put("data", data)
}

func (a *API) raidsOf(l *tick.Level) any {
	list := nbt.NewList(nbt.CompoundKind)
	for _, r := range a.game.Encounters.Raids(l) {
		list.Append(raidForm(&r))
	}
	return list
}

// Fields of worlds with something behind them.
const (
	raidField     = "raid:"     // the id
	fightBarField = "fightBar:" // raid:ID, wither:ENTITY or dragon
)

// setRaid changes a raid. One that is over takes nothing.
func setRaid(a *API, l *tick.Level, id string, v any) bool {
	n, err := strconv.ParseInt(id, 10, 32)
	c, ok := v.(*nbt.Compound)
	if err != nil || !ok {
		return false
	}
	x := a.game.Encounters
	if level, ok := c.Int32("omen"); ok {
		x.SetOmen(l, int32(n), level)
	}
	if waves, ok := c.Int32("groups"); ok {
		x.SetWaves(l, int32(n), waves)
	}
	if data, ok := c.Compound("data"); ok {
		x.SetData(l, int32(n), data)
	}
	return true
}

func (a *API) dragonFight(l *tick.Level) any {
	f, ok := a.game.Encounters.FightIn(l)
	if !ok {
		return nbt.NewCompound()
	}
	c := nbt.NewCompound().Put("dragon", idOf(f.Dragon)).Put("calling", idsOf(f.Calling)).Put("healing", idsOf(f.Healing)).PutBool("before", f.Before).
		Put("stage", f.Stage).Put("gateways", f.Gateways)
	if f.Portal != nil {
		c.Put("portal", placeForm(*f.Portal))
	}
	return c
}

// setDragonFight tries what v asks for. Whether that worked shows the field itself.
func setDragonFight(a *API, l *tick.Level, v any) bool {
	c, ok := v.(*nbt.Compound)
	if !ok {
		return false
	}
	x := a.game.Encounters
	if on, ok := c.Bool("before"); ok {
		x.SetBefore(l, on)
	}
	if stage, ok := c.String("stage"); ok {
		x.SetStage(l, stage)
	}
	if ids, ok := c.Get("call"); ok {
		list, _ := ids.([]int32)
		crystals := make([]*entity.Entity, 0, len(list))
		for _, id := range list {
			if e, err := a.entity(id); err == nil {
				crystals = append(crystals, e)
			}
		}
		if len(crystals) == len(list) {
			x.CallDragon(l, crystals)
		}
	}
	if open, ok := c.Bool("podium"); ok {
		x.RaisePodium(l, open)
	}
	if c.Has("dim") {
		x.ResetCrystals(l)
	}
	if at, ok := c.Get("gateway"); ok {
		if to, _ := at.([]int32); len(to) == 3 {
			x.OpenGateway(l, &geom.BlockPos{X: to[0], Y: to[1], Z: to[2]})
		} else {
			x.OpenGateway(l, nil)
		}
	}
	return true
}

// fightBar finds out whose bar a field means.
func (a *API) fightBar(of string) (b encounters.BarOf, ok bool) {
	kind, id, _ := strings.Cut(of, ":")
	n, err := strconv.ParseInt(id, 10, 32)
	switch {
	case kind == "dragon":
		return b, true
	case err != nil:
	case kind == "raid":
		b.Raid = int32(n)
	case kind == "wither":
		b.Wither, err = a.entity(int32(n))
	}
	return b, err == nil && b != encounters.BarOf{}
}

func (a *API) fightBarOf(l *tick.Level, of string) any {
	which, ok := a.fightBar(of)
	b, there := encounters.Bar{}, false
	if ok {
		b, there = a.game.Encounters.BarFor(l, which)
	}
	if !there {
		return nbt.NewCompound()
	}
	viewers := make([]int32, len(b.Viewers))
	for i, p := range b.Viewers {
		viewers[i] = idOf(p.Entity)
	}
	title := b.Title.Value
	if title == nil {
		title = ""
	}
	return nbt.NewCompound().Put("title", title).Put("value", b.Value).Put("color", int32(b.Color)).Put("style", int32(b.Style)).Put("flags", int32(b.Flags)).
		PutBool("hidden", b.Hidden).Put("players", viewers)
}

func setFightBar(a *API, l *tick.Level, of string, v any) bool {
	c, isCompound := v.(*nbt.Compound)
	which, ok := a.fightBar(of)
	b, there := encounters.Bar{}, false
	if ok {
		b, there = a.game.Encounters.BarFor(l, which)
	}
	if !isCompound || !there {
		return isCompound // it may just be gone
	}
	for name, on := range map[string]bool{"show": true, "hide": false} {
		if id, ok := c.Int32(name); ok {
			e, err := a.entity(id)
			if err != nil {
				return true
			}
			p, isPlayer := e.Logic.(*entities.Player)
			return isPlayer && a.game.Encounters.Watch(l, which, p, on)
		}
	}
	if title, ok := c.Get("title"); ok {
		b.Title = text.Text{Value: title}
	}
	if value, ok := c.Float64("value"); ok && finite(value) {
		b.Value = float32(value)
	}
	for name, to := range map[string]*uint8{"color": &b.Color, "style": &b.Style, "flags": &b.Flags} {
		if n, ok := c.Int32(name); ok {
			*to = uint8(n)
		}
	}
	if hidden, ok := c.Bool("hidden"); ok {
		b.Hidden = hidden
	}
	return a.game.Encounters.ChangeBar(l, which, b)
}
