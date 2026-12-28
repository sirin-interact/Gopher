package game

import (
	"context"
	"errors"
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	dusk          = 4 // darkness from which on people can sleep
	eventNoReturn = 0 // code of out.Event: the bed or anchor is gone
)

func translated(name string, with ...int) text.Text {
	c := nbt.NewCompound().Put("translate", name)
	if len(with) > 0 {
		list := nbt.NewList(nbt.String)
		for _, n := range with {
			list.Append(strconv.Itoa(n))
		}
		c.Put("with", list)
	}
	return text.Text{Value: c}
}

// refusals tell a player why it does not sleep.
var refusals = map[entities.BedResult]string{
	entities.NotNow: "block.minecraft.bed.no_sleep", entities.TooFar: "block.minecraft.bed.too_far_away", entities.Obstructed: "block.minecraft.bed.obstructed",
	entities.NotSafe: "block.minecraft.bed.not_safe",
}

// sleep sends a player to bed.
func (g *Game) sleep(p *entities.Player, at geom.BlockPos) {
	l := g.entities.Level(p.Entity)
	bed, ok := g.blocks.BedAt(l, at)
	if _, asleep := p.Asleep(); !ok || asleep || p.Dead() {
		return
	}
	if bed.Taken {
		p.Tell(translated("block.minecraft.bed.occupied"), true)
		return
	}
	how := entities.Sleeps
	place := g.land(l)
	switch {
	case !place.sky.open:
		how = entities.NotHere
	case bed.Covered:
		how = entities.Obstructed
	case place.sky.darkness < dusk:
		how = entities.NotNow
	}
	how = g.entities.GoToBed(p, entities.Bed{Head: bed.Head, Foot: bed.Foot, Way: bed.Way}, how)
	if how == entities.Sleeps || how == entities.NotNow || how == entities.NotSafe {
		g.entities.SetHome(p, entities.Home{Spot: entities.Spot{Dim: l.Dim.Key, Pos: bed.Head}, Rot: p.Body.Rot})
	}
	if how != entities.Sleeps {
		if why, ok := refusals[how]; ok {
			p.Tell(translated(why), true)
		}
		return
	}
	g.blocks.Occupy(blocks.Place{Level: l, Pos: bed.Head}, true)
	if who := g.personOf(p.Entity); who != nil {
		who.bed = &berth{l, bed.Head}
		who.tally.slept(g.now)
	}
	g.countSleepers(place)
}

// berth is the bed that a person has taken.
type berth struct {
	level *tick.Level
	at    geom.BlockPos
}

// turnNight frees the beds of those who got up, wakes everybody whose bed is gone, and ends the night when enough people sleep.
func (g *Game) turnNight(*tick.Tick) {
	for _, p := range g.people {
		if p.bed == nil {
			continue
		}
		if _, asleep := p.body.Asleep(); asleep && g.entities.Level(p.body.Entity) == p.bed.level {
			bed, ok := g.blocks.BedAt(p.bed.level, p.bed.at)
			if ok && bed.Taken && g.land(p.bed.level).sky.darkness >= dusk {
				continue
			}
			g.entities.WakeUp(p.body)
		}
		g.leaveBed(p)
	}
	for _, l := range g.lands {
		if l.level != nil && l.sleepers > 0 && l.sky.open {
			g.endNight(l)
		}
	}
}

func (g *Game) leaveBed(p *person) {
	if p.bed == nil {
		return
	}
	at := *p.bed
	p.bed = nil
	g.blocks.Occupy(blocks.Place{Level: at.level, Pos: at.at}, false)
	g.countSleepers(g.land(at.level))
}

// awake counts who has to sleep in a dimension and who does.
func (g *Game) awake(l *land) (all, asleep, deep int) {
	for _, p := range g.people {
		if g.entities.Level(p.body.Entity) != l.level || p.Spectator() {
			continue
		}
		_, sleeps := p.body.Asleep()
		if p.body.Sleepless && !sleeps {
			continue
		}
		if all++; sleeps {
			if asleep++; p.body.Slept() >= entities.DeeplyAfter {
				deep++
			}
		}
	}
	return all, asleep, deep
}

func (g *Game) enoughSleepers(l *land, all int) (needed int, possible bool) {
	percent := (rules{g}).Rule(l.level, "minecraft:players_sleeping_percentage")
	return max(int(math.Ceil(float64(all)*float64(percent)/100)), 1), percent <= 100
}

// countSleepers tells everybody how many people sleep, whenever that changes.
func (g *Game) countSleepers(l *land) {
	all, asleep, _ := g.awake(l)
	if asleep == l.sleepers {
		return
	}
	l.sleepers = asleep
	needed, possible := g.enoughSleepers(l, all)
	if all <= 1 || !possible || !l.sky.open {
		return
	}
	m := translated("sleep.players_sleeping", asleep, needed)
	if asleep >= needed {
		m = translated("sleep.skipping_night")
	}
	g.publisher.Everywhere(l.level, &out.SystemChat{Text: m, ActionBar: true})
}

func (g *Game) endNight(l *land) {
	all, _, deep := g.awake(l)
	if needed, possible := g.enoughSleepers(l, all); !possible || deep < needed {
		return
	}
	if (rules{g}).on(l.level, "minecraft:advance_time") {
		g.startDay(l)
	}
	for _, p := range g.people {
		if p.bed != nil && p.bed.level == l.level {
			g.entities.WakeUp(p.body)
			g.leaveBed(p)
		}
	}
	if (rules{g}).on(l.level, "minecraft:advance_weather") && l.sky.raining {
		l.sky.rain, l.sky.thunder, l.sky.raining, l.sky.thundering = 0, 0, false, false
	}
}

const morning = 24000 // ticks between two of them

// startDay turns the clock of a dimension on to the next morning.
func (g *Game) startDay(l *land) {
	if !l.timed {
		return
	}
	c := g.clock(l.clock).Clock
	c.Ticks += morning - (c.Ticks%morning+morning)%morning
	timepiece{g}.SetClock(l.clock, c)
}

// home returns where a player comes back after its death, which spends a charge of an anchor. ok is false without a bed or
// anchor. The player forgets them only when they are gone.
func (g *Game) home(p *entities.Player, died bool) (to entities.Place, ok bool) {
	home := p.Home
	if home == nil {
		return to, false
	}
	for _, l := range g.lands {
		if l.dim.Key != home.Dim || l.level == nil {
			continue
		}
		if _, err := g.chunks.Load(context.Background(), l.level, home.Pos.Chunk(), false); errors.Is(err, chunks.ErrAbsent) {
			p.Home = nil
			return to, false
		} else if err != nil {
			g.log.Warnf("%s cannot come back at its bed: %v", p.Name, err)
			return to, false
		}
		if bed, found := g.blocks.BedAt(l.level, home.Pos); found {
			return entities.Place{Level: l.level, Pos: g.entities.BesideBed(l.level.Index, entities.Bed{Head: bed.Head, Foot: bed.Foot, Way: bed.Way}), Rot: home.Rot}, true
		}
		if charges, found := g.blocks.AnchorAt(l.level, home.Pos); found && charges > 0 {
			if died {
				g.blocks.SpendAnchor(l.level, home.Pos)
			}
			return entities.Place{Level: l.level, Pos: g.entities.BesideBed(l.level.Index, entities.Bed{Head: home.Pos, Foot: home.Pos}), Rot: home.Rot}, true
		}
		if home.Forced {
			at := geom.Vec3{X: float64(home.Pos.X) + 0.5, Y: float64(home.Pos.Y), Z: float64(home.Pos.Z) + 0.5}
			return entities.Place{Level: l.level, Pos: at, Rot: home.Rot}, true
		}
		p.Home = nil
		break
	}
	return to, false
}
