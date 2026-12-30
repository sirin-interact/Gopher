package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// What a villager can claim.
const (
	claimHome = iota
	claimBell
	claimWork
	claimKinds
)

var claimNames = [claimKinds]string{"minecraft:home", "minecraft:meeting_point", "minecraft:job_site"}

// claimSeats is how many villagers can claim the same place.
var claimSeats = [claimKinds]int{claimHome: 1, claimBell: 32, claimWork: 1}

const (
	claimReach = 48  // blocks
	claimStray = 150 // blocks from something that it has claimed at which a villager gives it up
	claimEvery = 40  // ticks between two looks
	claimPause = 15  // looks that are left out, at most
	claimTries = 8   // places in a row to which no way leads until a villager leaves out some looks
	claimShut  = 64  // of these places that it remembers
)

// ClaimsOf returns the bed, the bell and the place of work that a villager has claimed, each without a dimension when it has none.
func ClaimsOf(e *entity.Entity) (list [claimKinds]Spot) {
	if m, ok := e.Logic.(*Mob); ok {
		if x, ok := m.Nature.(*Villager); ok {
			return x.claims
		}
	}
	return list
}

func (x *Villager) loadClaims(c *nbt.Compound) {
	for kind, name := range claimNames {
		at, _ := farmMemory(c, name).Compound("value")
		x.claims[kind], _ = readSpot(at)
	}
}

func (x *Villager) saveClaims(c *nbt.Compound) {
	for kind, name := range claimNames {
		var v *nbt.Compound
		if x.claims[kind].Dim != "" {
			v = nbt.NewCompound().Put("value", x.claims[kind].save())
		}
		farmRemembers(c, name, v)
	}
}

// taken returns the places of a kind that no other villager can claim any more, because those around one have.
func (r *room) taken(e *entity.Entity, kind int) (list []geom.BlockPos) {
	const around = 2 * claimReach
	seats := map[geom.BlockPos]int{}
	r.ents.InBox(entity.Grow(e.Body.Box(), around, around, around), func(o *entity.Entity) bool {
		if at := ClaimsOf(o)[kind]; o != e && at.Dim == r.Dim.Key && !LivingOf(o).Dead() {
			if seats[at.Pos]++; seats[at.Pos] == claimSeats[kind] {
				list = append(list, at.Pos)
			}
		}
		return true
	})
	return list
}

// claims lets a villager look for a bed and a bell now and then, and give up what is gone or out of its reach.
func (v *villageLife) claims(t *thought, x *Villager) {
	if (t.e.Age+int32(t.e.ID))%claimEvery != 0 {
		return
	}
	late := x.late(t)
	if late {
		x.shut[claimHome] = append(x.shut[claimHome], x.claims[claimHome].Pos)
	}
	for kind, at := range x.claims {
		if at.Dim == "" {
			continue
		}
		state, ok := t.w.room.Blocks.Get(at.Pos)
		if at.Dim != t.w.room.Dim.Key || between(middle(at.Pos), t.b.Pos) > claimStray*claimStray || ok && !v.fits(t.w.s, kind, state) || kind == claimHome && late {
			t.plan(deed{do: losesClaim, n: float32(kind)})
		}
	}
	if x.rests > 0 {
		x.rests--
		return
	}
	if !t.b.OnGround {
		return
	}
	missed, more := false, false
	for kind, wants := range [...][]registry.State{claimHome: v.beds, claimBell: v.bells} {
		if x.claims[kind].Dim != "" || len(wants) == 0 || kind == claimBell && t.m.Baby() {
			continue
		}
		if !t.mayLook() {
			return
		}
		taken, shut := t.w.room.taken(t.e, kind), &x.shut[kind]
		at, ok := t.seekFrom(blockAt(t.b.Pos), claimReach, claimReach, wants, func(p geom.BlockPos) bool {
			return between(middle(p), t.b.Pos) <= claimReach*claimReach && !slices.Contains(taken, p) && !slices.Contains(*shut, p)
		})
		switch {
		case ok && t.arrives(at):
			t.plan(deed{do: takesClaim, at: middle(at), n: float32(kind)})
			*shut = nil
		case ok && len(*shut) < claimShut:
			*shut = append(*shut, at)
			tries := len(*shut)%claimTries != 0
			missed, more = missed || !tries, more || tries
		default:
			missed, *shut = true, nil
		}
	}
	if more {
		return
	}
	if x.pause = min(2*x.pause+1, claimPause); !missed {
		x.pause = 0
	}
	x.rests = x.pause
}

// fits reports whether a block can be claimed as something.
func (v *villageLife) fits(s *Entities, kind int, state registry.State) bool {
	switch kind {
	case claimHome:
		return isOne(v.beds, state)
	case claimBell:
		return isOne(v.bells, state)
	}
	return s.jobs[s.data.States[state].Block] != registry.None
}

// arrives reports whether a being could walk next to a place.
func (t *thought) arrives(at geom.BlockPos) bool {
	f := t.w.paths
	_, found := f.Find(nil, t.walker(), f.Surface(blockAt(t.b.Pos)), at, 2, claimReach, claimReach*visitsPerBlock)
	return found
}

func takesClaim(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	kind, at, r := int(d.n), blockAt(d.at), s.roomOf(e)
	if !slices.Contains(r.taken(e, kind), at) { // or others were faster
		m.Nature.(*Villager).claims[kind] = Spot{r.Dim.Key, at}
	}
}

// losesClaim lets a villager forget a place. Without its workplace one that has never traded has no job any more.
func losesClaim(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, kind := m.Nature.(*Villager), int(d.n)
	if none := s.data.ID(professions, noJob); kind == claimWork && x.Trader.XP == 0 && x.Trader.Level <= 1 && !s.jobless(x) && none != registry.None {
		if x.customer != 0 || !s.env.Listener.Hiring(e, &none) || !s.still(s.roomOf(e), e, m) {
			return
		}
		if none != x.Job {
			s.SetJob(e, none, 1)
		}
	}
	x.claims[kind] = Spot{}
}

// seeksWork reports whether a villager looks for a block to work at.
func (t *thought) seeksWork(x *Villager) bool {
	switch job := t.w.s.data.Reg[professions].Key(x.Job); {
	case t.m.Baby(), job == nitwit:
		return false
	case job == noJob:
		return x.Trader.XP == 0
	}
	return x.claims[claimWork].Dim == ""
}

// employs reports whether a villager can work at a block.
func (s *Entities) employs(state registry.State, x *Villager) bool {
	job := s.jobs[s.data.States[state].Block]
	return job != registry.None && (job == x.Job || s.data.Reg[professions].Key(x.Job) == noJob)
}

const (
	restFrom  = 12000 // time of the day
	restUntil = 10
)

// resting reports whether it is the time of the day in which villagers do nothing.
func (s *Entities) resting(l *tick.Level) bool {
	now := s.DayTime(l, Days) % dayLength
	return s.env.Sky != nil && (now >= restFrom || now < restUntil)
}

// Days is the clock that villagers live by in every dimension.
const Days key.Key = "minecraft:overworld"

// DayTime returns the time of a clock, which has the name of the level that shows it. Levels of the same type have one of their own.
func (s *Entities) DayTime(l *tick.Level, clock key.Key) int64 {
	if s.env.Sky == nil {
		return 0
	}
	if r := s.byName[clock]; r != nil && r.Dim.Type != l.Dim.Type {
		l = r.Level
	}
	return s.env.Sky.DayTime(l)
}
