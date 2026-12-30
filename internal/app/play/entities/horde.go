package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// What zombies of all kinds have in common. Shares and bonuses marked with * are those of the hardest places.
const (
	zombieLeads   = 0.05 // *share of leaders
	zombieBreaks  = 0.1  // *share that breaks doors, besides the leaders
	zombieFirm    = 0.05 // most that nobody can push it
	zombieCalls   = 0.1  // most of the chance to call another one
	zombieSees    = 1.5  // *most that it sees farther, which only counts from 1 on
	zombieMounts  = 0.05 // of the babies, on a chicken close by, and as many of the others on a new one
	zombieChicken = 5.0  // blocks to a chicken that it takes

	callLoses = float64(float32(0.05)) // what a call takes from the chance of both to call again
	callTries = 50
	callNear  = 7 // blocks between two zombies, and at least to all players
	callFar   = 40

	leadersWhole = 775 // protocol from which on leaders have all of their health at once

	mayBreak      = "CanBreakDoors"
	callsAttr     = "minecraft:spawn_reinforcements"
	forCall   Aim = "REINFORCEMENT_TARGET"
)

const (
	leaderKey, sightKey  key.Key = "minecraft:leader_zombie_bonus", "minecraft:zombie_random_spawn_bonus"
	callerKey, calleeKey key.Key = "minecraft:reinforcement_caller_charge", "minecraft:reinforcement_callee_charge"
)

// zombieGains gives a new zombie of any kind what is up to chance besides its age and its gear.
func zombieGains(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	s.scavenges(e, b, s.rooms[b.level.Index].set.ZombiesTake)
	hard, calls := float64(b.hard), s.data.ID(attributes, callsAttr)
	m.Modify(s.known.steadiness, out.Modifier{Key: bonusKey, Amount: s.rand.Float64() * zombieFirm}, false)
	if far := s.rand.Float64() * zombieSees * hard; far > 1 {
		m.Modify(s.known.followRange, out.Modifier{Key: sightKey, Amount: far, Op: addTotal}, false)
	}
	if s.data.Entities[e.Type].Class != "ZombifiedPiglin" {
		m.SetBase(calls, s.rand.Float64()*zombieCalls)
	}
	breaks := s.rand.Float64() < zombieBreaks*hard
	if s.rand.Float64() < zombieLeads*hard {
		breaks = true
		m.Modify(calls, out.Modifier{Key: leaderKey, Amount: 0.5 + s.rand.Float64()*0.25}, false)
		m.Modify(s.known.maxHealth, out.Modifier{Key: leaderKey, Amount: 1 + s.rand.Float64()*3, Op: addTotal}, false)
	}
	if breaks {
		e.Extra.PutBool(mayBreak, true)
	}
	m.mind.mounts = m.Baby()
}

// firstHealth is the health of a new being.
func (s *Entities) firstHealth(m *Mob) float32 {
	if s.data.Version.Protocol < leadersWhole && m.modified(s.known.maxHealth, leaderKey) {
		return float32(m.Base(s.known.maxHealth))
	}
	return float32(m.Value(s.known.maxHealth))
}

// zombieActs is what zombies of all kinds do in each tick besides their goals.
func zombieActs(t *thought) {
	m := &t.m.mind
	if m.mounts {
		m.mounts = false
		t.plan(deed{do: zombieRides})
	}
	if m.breaks, _ = t.e.Extra.Bool(mayBreak); m.breaks {
		m.breaks = t.w.room.breaksDoors(t.w.s.Types.Info(t.e.Type), 1<<hard)
	}
	t.undeadGathers()
}

// zombieRides puts a new baby on a chicken now and then.
func zombieRides(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r, kind := s.roomOf(e), s.Types.ID("minecraft:chicken")
	if kind == registry.None || e.Vehicle != 0 || !m.Baby() {
		return
	}
	var mount *entity.Entity
	if s.rand.Float64() < zombieMounts {
		r.ents.InBox(entity.Grow(e.Body.Box(), zombieChicken, 3, zombieChicken), func(o *entity.Entity) bool {
			if x, ok := o.Logic.(*Mob); ok && o.Type == kind && !x.Baby() && !x.Dead() && len(o.Riders) == 0 && o.Vehicle == 0 {
				mount = o
			}
			return mount == nil
		})
	} else if s.rand.Float64() < zombieMounts {
		mount = s.newMob(kind, e.Body.Pos)
		s.finish(mount, r.Level, Jockey)
		if s.SetGrowth(mount, 0); !s.appear(mount, r.Level, Jockey) {
			return
		}
	}
	if mount == nil || !s.still(r, e, m) || !s.in(r, mount) {
		return
	}
	if s.Seat(e, mount) {
		if x, ok := mount.Logic.(*Mob).Nature.(*Chicken); ok {
			x.Ridden = true
		}
	}
}

// --- doors --------------------------------------------------------------------------------------------------------------

// breaksThrough lets those of a kind go through closed doors who can break them. Its costs may not change any more.
func breaksThrough(k *species) {
	through := k.costs
	through[path.WoodenDoor] = 0
	k.tolls = func(m *Mob) *path.Costs {
		if m.mind.breaks {
			return &through
		}
		return &k.costs
	}
}

// battersAtOnce is batters for zombies, which hit every door in their way.
func battersAtOnce(rank int8) goal {
	may := func(t *thought) bool { return t.m.mind.breaks }
	g := batters(rank, may)
	stay := g.stay
	g.begin = func(t *thought) bool {
		p, ok := t.doorAhead()
		if !ok || !may(t) || !t.w.s.rule(t.w.room.Level, "minecraft:mob_griefing") {
			return false
		}
		p.Y++
		t.m.mind.wreck, t.m.mind.battered = p, 0
		t.plan(deed{do: cracksDoor, at: middle(p)})
		return true
	}
	g.stay = func(t *thought) bool { return may(t) && stay(t) }
	return g
}

// --- reinforcements -----------------------------------------------------------------------------------------------------

// zombieCallsAnother lets a zombie that is hurt in a hard world bring another one, which hunts the same victim. It is a wounded hook.
func zombieCallsAnother(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	r, calls := s.roomOf(e), s.data.ID(attributes, callsAttr)
	prey := r.ents.ByID(m.mind.target)
	if prey == nil {
		prey = h.By
	}
	if LivingOf(prey) == nil || r.difficulty != hard || s.rand.Float64() >= m.Value(calls) || !s.rule(r.Level, "minecraft:spawn_mobs") || !s.rule(r.Level, "minecraft:spawn_monsters") {
		return
	}
	w := &worker{s: s, room: r, space: r.space}
	for range callTries {
		m.mind.dice.next()
		at := blockAt(e.Body.Pos)
		at.X, at.Y, at.Z = at.X+s.callAway(), at.Y+s.callAway(), at.Z+s.callAway()
		if !w.lonely(at, callNear) || !w.suits(&m.mind.dice, e.Type, at, 0) {
			continue
		}
		spot := geom.Vec3{X: float64(at.X), Y: float64(at.Y), Z: float64(at.Z)} // the corner of a block, like in the game
		box, crowded := s.sizeOf(e.Type).At(spot), false
		r.ents.InBox(box, func(o *entity.Entity) bool {
			crowded = pushes(o)
			return !crowded
		})
		if crowded || !w.space.Free(box, entity.Stance{}) {
			continue
		}
		if o := s.Spawn(r.Level, e.Type, spot, Called); o != nil {
			m.Modify(calls, out.Modifier{Key: callerKey, Amount: m.modifier(calls, callerKey) - callLoses}, false)
			o.Logic.(*Mob).Modify(calls, out.Modifier{Key: calleeKey, Amount: -callLoses}, false)
			if alive(prey) && s.in(r, o) {
				s.SetTarget(o, prey, forCall)
			}
		}
		return
	}
}

// callAway is how far away another zombie appears in one direction.
func (s *Entities) callAway() int32 {
	return (callNear + s.rand.Int32N(callFar-callNear+1)) * (s.rand.Int32N(3) - 1)
}
