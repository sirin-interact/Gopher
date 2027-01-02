package game

import (
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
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

// dark reports whether it is dark enough to sleep.
func (l *land) dark() bool { return l.sky.open && l.sky.darkness >= dusk }

// spoken reads a message in the form of the data files.
func spoken(doc string) (text.Text, bool) {
	n, err := datafile.Parse([]byte(doc))
	if err != nil {
		return text.Text{}, false
	}
	return text.Text{Value: n.NBT()}, true
}

// sleep sends a player to bed. A plugin may force it, whatever speaks against that. Who can get into the bed comes back there from now on, also when
// it does not sleep after all. It reports whether the player sleeps.
func (g *Game) sleep(p *entities.Player, at geom.BlockPos, forced bool) bool {
	l, find := g.entities.Level(p.Entity), g.blocks.BedAt
	if forced {
		find = g.blocks.AnyBedAt
	}
	bed, ok := find(l, at)
	if _, asleep := p.Asleep(); !ok || asleep || p.Dead() {
		return false
	}
	if bed.Taken {
		if !forced && !g.entities.Rouse(l, bed.Head) {
			p.Tell(translated("block.minecraft.bed.occupied"), true)
		}
		return false
	}
	how := entities.Sleeps
	place := g.land(l)
	dark := place.dark()
	spot := entities.Bed{Head: bed.Head, Foot: bed.Foot, Way: bed.Way, Light: bed.Rule.Sleep != blocks.Never && !bed.Rule.Sleep.Now(dark)}
	switch {
	case !p.Reaches(spot):
		how = entities.TooFar
	case bed.Rule.Sleep == blocks.Never, bed.Rule.Sleep == blocks.InTheDark && !place.sky.open:
		how = entities.NotHere
	case bed.Covered:
		how = entities.Obstructed
	case !bed.Rule.Sleep.Now(dark):
		how = entities.NotNow
	}
	if bed.Rule.Home.Now(dark) && how != entities.TooFar && how != entities.Obstructed {
		g.entities.SetHome(p, &entities.Home{Spot: entities.Spot{Dim: l.Dim.Key, Pos: bed.Head}, Rot: p.Body.Rot}, entities.HomeByBed)
		if g.personOf(p.Entity) == nil {
			return false
		}
	}
	if forced {
		how = g.entities.PutToBed(p, spot)
	} else {
		how = g.entities.GoToBed(p, spot, how)
	}
	who := g.personOf(p.Entity)
	if who == nil {
		return false // a plugin has sent the player away
	}
	if forced && how != entities.Sleeps {
		return false
	}
	if how != entities.Sleeps {
		var note *text.Text
		if why, ok := refusals[how]; ok || how == entities.NotHere {
			m := translated(why)
			if how == entities.NotNow || how == entities.NotHere {
				if ok = bed.Rule.Refusal != ""; ok {
					m, ok = spoken(bed.Rule.Refusal)
				}
			}
			if ok {
				note = &m
			}
		}
		if (g.api == nil || g.api.Restless(p, bed.Head, how, spot.Light, &note)) && note != nil {
			p.Tell(*note, true)
		}
		return false
	}
	g.leaveBed(who) // of another one
	if now, asleep := p.Asleep(); !who.here || !asleep || now.Head != bed.Head {
		return false
	}
	own := &berth{l, bed.Head}
	who.bed = own
	g.blocks.Occupy(blocks.Place{Level: l, Pos: bed.Head}, true)
	if who.bed != own { // a plugin that has heard of the block has sent the player away
		g.blocks.Occupy(blocks.Place{Level: l, Pos: bed.Head}, false)
		return false
	}
	who.tally.slept(g.now)
	if bed.Straw {
		who.count(custom, "minecraft:sleep_in_straw_bed", 1)
	} else {
		who.count(custom, sleeps, 1)
	}
	g.boards.Set(scoreboard.Criterion{Kind: custom, Name: sinceRest}, who.body.Name, 0)
	g.countSleepers(place)
	if _, possible := g.enoughSleepers(place, 0); !possible && place.sky.open {
		p.Tell(translated("sleep.not_possible"), true)
	}
	return true
}

// berth is the bed that a person has taken.
type berth struct {
	level *tick.Level
	at    geom.BlockPos
}

// turnNight frees the beds of those who got up, wakes everybody whose bed is gone and the dead, and ends the night when enough people sleep.
func (g *Game) turnNight(*tick.Tick) {
	for _, p := range g.people {
		if p.bed == nil {
			continue
		}
		if _, asleep := p.body.Asleep(); asleep && g.entities.Level(p.body.Entity) == p.bed.level {
			bed, ok := g.blocks.BedAt(p.bed.level, p.bed.at)
			if ok && bed.Taken && bed.Rule.Sleep.Now(g.land(p.bed.level).dark()) && !p.body.Dead() && !p.Spectator() {
				p.tally.slept(g.now)
				continue
			}
			if ok {
				g.entities.WakeUp(p.body)
			} else {
				g.entities.LosesBed(p.body)
			}
			if _, asleep = p.body.Asleep(); asleep { // a plugin wants it so, and is asked again
				continue
			}
		}
		g.leaveBed(p)
	}
	for l := range g.all() {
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
	if bed, ok := g.blocks.BedAt(at.level, at.at); ok && bed.Rule.Vanishes {
		g.blocks.Collapse(at.level, bed)
	} else {
		g.blocks.Occupy(blocks.Place{Level: at.level, Pos: at.at}, false)
	}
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
	if all == 0 || !possible || !l.sky.open {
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
			_, l.sleepers, _ = g.awake(l) // nobody is told of it in the morning
			g.leaveBed(p)
		}
	}
	if (rules{g}).on(l.level, "minecraft:advance_weather") && l.sky.raining {
		was := l.sky
		l.sky.rain, l.sky.thunder, l.sky.raining, l.sky.thundering = 0, 0, false, false
		g.askWeather(l, &was, "SLEEP")
	}
}

const morning = 24000 // ticks between two of them

// startDay turns the clock of a dimension on to the next morning.
func (g *Game) startDay(l *land) {
	if !l.timed {
		return
	}
	c := l.clockOf(l.clock).Clock
	c.Ticks += morning - (c.Ticks%morning+morning)%morning
	timepiece{g, plugapi.SkipNightSkip}.SetClock(l.level, l.clock, c)
}

// home returns where a player comes back after its death, once reachHome is over, and whether there is such a place. lost says that there was one: the
// bed or the anchor has gone, or nobody has room there.
func (g *Game) home(p *entities.Player) (to entities.Place, ok, lost bool) {
	home := p.Home
	if home == nil {
		return to, false, false
	}
	for l := range g.all() {
		if l.dim.Key != home.Dim || l.level == nil {
			continue
		}
		if l.level.Blocks.Column(home.Pos.Chunk()) == nil {
			return to, false, false
		}
		to = entities.Place{Level: l.level, Rot: home.Rot}
		charges, anchored := g.blocks.AnchorAt(l.level, home.Pos)
		if bed, found := g.blocks.BedAt(l.level, home.Pos); found {
			to.Pos, to.Rot, ok = g.entities.BesideBed(l.level.Index, entities.Bed{Head: home.Pos, Foot: block.Add(home.Pos, bed.Foot.X-bed.Head.X, 0, bed.Foot.Z-bed.Head.Z)}, home.Rot.Yaw)
		} else if anchored && (charges > 0 || home.Forced) {
			to.Pos, to.Rot, ok = g.entities.BesideAnchor(l.level.Index, home.Pos)
		} else if home.Forced {
			to.Pos, ok = g.entities.Forced(l.level.Index, home.Pos)
		}
		return to, ok, !ok
	}
	return to, false, false
}
