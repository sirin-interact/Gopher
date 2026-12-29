package plugapi

import (
	"errors"
	"strconv"
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Skipping asks before a clock of a world jumps by some ticks. own says that it is the one of day and night there.
func (a *API) Skipping(l *tick.Level, clock key.Key, own bool, why Skip, ticks *int64) bool {
	if !a.bus.Wants(event.KindTimeSkips) {
		return true
	}
	x := event.TimeSkips{W: int32(l.Index), Clock: string(clock), Own: own, Why: uint8(why), Ticks: *ticks}
	a.bus.Fire(&x)
	*ticks = x.Ticks
	return !x.Cancelled
}

// SpawnMoved tells where the spawn of a world was.
func (a *API) SpawnMoved(l *tick.Level, was geom.BlockPos, look geom.Rot) {
	if a.bus.Wants(event.KindSpawnMoved) {
		a.bus.Fire(&event.SpawnMoved{W: int32(l.Index), Was: at(int32(l.Index), geom.Vec3{X: float64(was.X), Y: float64(was.Y), Z: float64(was.Z)}, look)})
	}
}

// Looting asks before a container that somebody opens gets its loot. The place has a vehicle when that is what carries it.
func (a *API) Looting(where blocks.Place, by *entity.Entity, table key.Key, luck float32, list []item.Stack) []item.Stack {
	if !a.bus.Wants(event.KindLootMade) {
		return list
	}
	x := event.LootMade{By: idOf(by), Holder: idOf(where.Cart), W: int32(where.Level.Index), Block: where.Pos, Table: string(table), Luck: luck, Items: list}
	a.bus.Fire(&x)
	if x.Cancelled {
		return nil
	}
	return x.Items
}

// senderOf returns the number of whoever runs a command. Everything without a body speaks as the console.
func senderOf(src *cmds.Source) int32 {
	if src == nil || src.Body == nil {
		return console
	}
	return idOf(src.Body)
}

// Ruling asks before a game rule changes. src is nil when a plugin wants that. It returns the new value.
func (a *API) Ruling(src *cmds.Source, l *tick.Level, r cmds.Rule, v int32) (int32, bool) {
	if !a.bus.Wants(event.KindRuleChange) {
		return v, true
	}
	x := event.RuleChange{W: int32(l.Index), Sender: senderOf(src), Api: src == nil, Rule: string(r.Name), V: ruleText(r, v)}
	was := x.V
	a.bus.Fire(&x)
	if x.Cancelled {
		return v, false
	}
	if x.V != was {
		if now, ok := ruleValue(r, x.V); ok {
			v = now
		}
	}
	return v, true
}

func ruleText(r cmds.Rule, v int32) string {
	if r.Switch {
		return strconv.FormatBool(v != 0)
	}
	return strconv.Itoa(int(v))
}

// ruleValue is false for what the rule cannot have.
func ruleValue(r cmds.Rule, text string) (int32, bool) {
	if r.Switch {
		return int32(truth(text == "true")), text == "true" || text == "false"
	}
	v, err := strconv.ParseInt(text, 10, 32)
	return int32(v), err == nil && v >= int64(r.Min) && v <= int64(r.Max)
}

// Hardening tells that the difficulty of a world is about to change. src is nil when a plugin wants that.
func (a *API) Hardening(src *cmds.Source, l *tick.Level, now uint8) {
	if a.bus.Wants(event.KindDifficultyChange) {
		a.bus.Fire(&event.DifficultyChange{W: int32(l.Index), Sender: senderOf(src), Api: src == nil, Now: now})
	}
}

// Bordering asks before a border gets another size or middle. It returns false when nothing of it is to happen.
func (a *API) Bordering(l *tick.Level, was cmds.Border, to *cmds.Border) bool {
	w := int32(l.Index)
	if resized := to.Target != was.Target || to.Ticks != was.Ticks || to.Size != was.Size; resized && a.bus.Wants(event.KindBorderMove) {
		x := event.BorderMove{W: w, Was: was.Size, Now: to.Target, Ticks: to.Ticks}
		before := x
		a.bus.Fire(&x)
		if x.Cancelled {
			to.Size, to.Target, to.Ticks = was.Size, was.Target, was.Ticks
		} else if x.Now != before.Now || x.Ticks != before.Ticks {
			if to.Target, to.Ticks = min(max(x.Now, 1), widestBorder), max(x.Ticks, 0); to.Ticks == 0 {
				to.Size = to.Target
			} else {
				to.Size = was.Size
			}
		}
	}
	if (to.X != was.X || to.Z != was.Z) && a.bus.Wants(event.KindBorderCenter) {
		x := event.BorderCenter{W: w, Was: geom.Vec3{X: was.X, Z: was.Z}, Now: geom.Vec3{X: to.X, Z: to.Z}}
		a.bus.Fire(&x)
		if to.X, to.Z = x.Now.X, x.Now.Z; x.Cancelled {
			to.X, to.Z = was.X, was.Z
		}
	}
	return *to != was
}

const widestBorder = 5.9999968e7

// Bordered tells that a border has reached its size after some ticks.
func (a *API) Bordered(l *tick.Level, was, now float64, ticks int64) {
	if a.bus.Wants(event.KindBorderRest) {
		a.bus.Fire(&event.BorderRest{W: int32(l.Index), Was: was, Now: now, Ticks: ticks})
	}
}

// Beginning and Ending tell of every tick.
func (a *API) Beginning(t *tick.Tick) {
	if a.bus.Wants(event.KindTickBegins) {
		a.bus.Fire(&event.TickBegins{N: int64(t.Number)})
	}
}

func (a *API) Ending(t *tick.Tick, took int64) {
	if a.bus.Wants(event.KindTickEnds) {
		pace, _ := ops{api: a}.TickPace()
		a.bus.Fire(&event.TickEnds{N: int64(t.Number), Took: took, Left: int64(float64(time.Second)/float64(pace.Rate)) - took})
	}
}

// Guarded tells that the whitelist counts now, or does not.
func (a *API) Guarded(on bool) {
	if a.bus.Wants(event.KindWhitelistSwitch) {
		a.bus.Fire(&event.WhitelistSwitch{On: on})
	}
}

// Whitelist returns the whitelist in a form that asks the plugins before every change.
func (a *API) Whitelist(list port.AccessList) port.AccessList { return invited{list, a} }

type invited struct {
	port.AccessList
	api *API
}

var errRefused = errors.New("a plugin does not want this")

func (g invited) asks(id, name string, added bool) error {
	if !g.api.bus.Wants(event.KindWhitelistEntry) {
		return nil
	}
	who, ok := command.ParseUUID(id)
	if !ok {
		return nil
	}
	x := event.WhitelistEntry{Who: Profile{ID: who, Name: name}, Added: added}
	if g.api.bus.Fire(&x); x.Cancelled {
		return errRefused
	}
	return nil
}

func (g invited) Put(x port.Access) error {
	if err := g.asks(x.ID, x.Name, true); err != nil {
		return err
	}
	return g.AccessList.Put(x)
}

func (g invited) Remove(id string) error {
	if x, ok := g.Get(id); ok {
		if err := g.asks(id, x.Name, false); err != nil {
			return err
		}
	}
	return g.AccessList.Remove(id)
}
