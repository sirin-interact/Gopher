package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Herd is a group of entities for which the settings say how near a player has to be.
type Herd uint8

const (
	Animals Herd = iota
	Monsters
	Raiders
	Villagers
	Flying
	Water
	Things
	Herds
	sleepless = Herds
)

// Doze says when entities rest because no player is near.
type Doze struct {
	Beyond int32 // blocks to each side of a player, 0 for never
	Every  int32 // ticks after which one that dozes wakes up for a while, 0 for never
	For    int32
	Most   int32 // of them that wake up in one tick
}

const (
	napGap      = 20 // ticks between two looks of one that dozes at what is around it
	halfPlayer  = 0.3
	widestDozer = 16 // blocks, half of the largest slime at most
	frightened  = 40 // ticks that a villager stays awake because of a monster
)

func (s *Entities) readHerds() {
	s.herds = make([]Herd, len(s.data.Entities))
	for i := range s.herds {
		s.herds[i] = s.herdOf(registry.ID(i))
	}
}

func (s *Entities) herdOf(kind registry.ID) Herd {
	info := &s.data.Entities[kind]
	switch {
	case kind == s.known.item:
		return Things
	case !info.Is("Mob"), info.Is("EnderDragon"), info.Is("WitherBoss"):
		return sleepless
	case info.Is("Raider"):
		return Raiders
	case info.Is("AbstractVillager"):
		return Villagers
	case info.Is("Ghast"), info.Is("Phantom"):
		return Flying
	case int(info.Category) < len(s.data.Categories) && !s.data.Categories[info.Category].Friendly:
		return Monsters
	case info.Placement == "in_water":
		return Water
	}
	return Animals
}

// human is a living player who is no spectator.
type human struct {
	at  geom.Vec3
	who int // index in room.players
}

const (
	nearSight = 64  // blocks around a region in which its beings know all players
	wideSight = 160 // and up to which they ask for those around the region only
)

// humans returns the players of whom some may be up to reach blocks away from a being, in their usual order.
func (w *worker) humans(reach float64) []human {
	switch {
	case w.every || !(reach <= wideSight):
		return w.room.humans
	case reach <= nearSight:
		return w.near
	}
	if !w.wide.ready {
		w.wide.ready = true
		x, z := heartOf(w.wide.region)
		w.wide.near = w.room.humansAround(w.wide.near[:0], x, z, halfRegion+wideSight)
	}
	return w.wide.near
}

const halfRegion = 8 << tick.RegionShift // blocks

func heartOf(k tick.RegionKey) (x, z float64) {
	return float64(k.X)*2*halfRegion + halfRegion, float64(k.Z)*2*halfRegion + halfRegion
}

// gather finds the players around a region, and those who keep what is in it awake.
func (w *worker) gather(k tick.RegionKey) {
	w.orbs.ready, w.wide.ready, w.wide.region = false, false, k
	w.guards, w.every = w.guards[:0], false
	w.said.forget()
	r := w.room
	x, z := heartOf(k)
	w.near = r.humansAround(w.near[:0], x, z, halfRegion+nearSight)
	if r.doze <= 0 {
		return
	}
	for from, to := range r.where.patches.near(square(x, z, halfRegion+r.doze)) {
		for _, p := range r.where.list[from:to] {
			if max(math.Abs(p.at.X-x), math.Abs(p.at.Z-z)) < halfRegion+r.doze && (p.seen || !r.set.Unseen) {
				w.guards = append(w.guards, p.at)
			}
		}
	}
}

// guarded reports whether a player is within a number of blocks of a body, however far above or below.
func (w *worker) guarded(b *entity.Body, reach int32) bool {
	far := float64(reach) + halfPlayer + float64(b.Size.Width)/2
	for _, at := range w.guards {
		if math.Abs(at.X-b.Pos.X) <= far && math.Abs(at.Z-b.Pos.Z) <= far {
			return true
		}
	}
	return false
}

// drowse adds up how many wanted to wake up in the last tick, so that the lots of the next one let as many as may.
func (s *Entities) drowse() {
	for i, r := range s.rooms {
		if r == nil || r.doze <= 0 {
			continue
		}
		r.tired = [Herds]int32{}
		for n := range s.workers {
			w := &s.workers[n]
			for len(w.tired) <= i {
				w.tired = append(w.tired, [Herds]int32{})
			}
			for h := range r.tired {
				r.tired[h] += w.tired[i][h]
			}
			w.tired[i] = [Herds]int32{}
		}
	}
}

// dozes decides whether a being does nothing in this tick, because no player is near and nothing happens to it.
func (t *thought) dozes() bool {
	w, m, now := t.w, t.m, t.w.s.clock
	herd := w.s.herds[t.e.Type]
	if w.room.doze <= 0 || herd == sleepless {
		return false
	}
	set := &w.room.set.Dozes[herd]
	if set.Beyond <= 0 {
		return false
	}
	if w.guarded(&t.e.Body, set.Beyond) || t.busy() || t.arriving() {
		m.awake = now + 1
		return false
	}
	if now < m.awake {
		return false
	}
	if set.Every > 0 && now+1-m.awake >= uint64(set.Every) {
		w.tired[w.room.Index][herd]++ // one tick early, so that the first tick knows how many there are
		if n := w.room.tired[herd]; n > 0 && roll(t.e, 2)*float32(n) < float32(set.Most) {
			m.awake = now + uint64(set.For)
			return false
		}
	}
	return true
}

// busy reports whether something goes on that must not stop.
func (t *thought) busy() bool {
	m := t.m
	if m.Dead() || m.pause > 0 || m.Fire > 0 || m.fluids.Water > 0 && !t.atHome() || m.fluids.Lava > 0 || m.mind.target != 0 || m.scared > t.e.Age ||
		len(m.ailments) > 0 || m.Love > 0 || m.Growth < 0 && m.kind.breeds {
		return true
	}
	if t.w.s.herds[t.e.Type] == Raiders {
		if x := RaiderOf(t.e); x != nil && x.Active { // its raid begins far away from everybody
			return true
		}
	}
	switch x := m.Nature.(type) {
	case *Allay:
		if x.due > 0 || x.Heeds > 0 {
			return true
		}
	case *Creeper:
		return x.Lit || x.rising || x.Swell > 0
	case *Sheep:
		return x.Sheared
	case *Villager:
		return x.customer != 0 || t.e.Age < x.alarm.until
	}
	return t.restless()
}

// atHome reports whether a being that never leaves the water is in it. Monsters go on there, as nobody rests in farms.
func (t *thought) atHome() bool {
	return t.m.fluids.Water > 0 && t.m.kind.roams == swims && t.w.s.herds[t.e.Type] == Water
}

// nap is a tick of a being that dozes where it stands. It returns false when the being has to look after its body.
func (t *thought) nap() bool {
	m, e := t.m, t.e
	turn := (e.Age + int32(e.ID)) % napGap
	if turn == 0 || m.Growth == -1 || e.Vehicle == 0 && (!m.rest.now || e.Body.Vel != m.rest.speed) {
		return false
	}
	if t.vanishes() {
		t.dst = append(t.dst, removeLater(e.ID, Despawned))
		return true
	}
	t.labors()
	t.takesGear()
	if m.Growth != 0 {
		e.Next = e.Body
		t.dst = append(t.dst, moved(e))
	}
	return true
}

// labors is what villagers go on with while they doze.
func (t *thought) labors() {
	if set := &t.w.room.set; set.Tireless && !t.m.Still && t.m.kind.act != nil && t.w.s.herds[t.e.Type] == Villagers {
		t.m.kind.act(t)
	}
}

// startles wakes a villager up before a monster gets it.
func (t *thought) startles() {
	if !t.w.room.set.Fearful || t.w.s.herds[t.e.Type] != Villagers {
		return
	}
	scared := t.menaced("Zombie", 8) != nil
	for _, x := range villagerScares {
		scared = scared || t.menaced(x.class, x.reach) != nil
	}
	if scared {
		t.m.awake = t.w.s.clock + frightened
	}
}

// menaced returns the closest one around of a class that a being is afraid of.
func (t *thought) menaced(class string, reach float64) *entity.Entity {
	return t.closestOf(t.w.s.classes[class], reach, 3, func(_ *entity.Entity, m *Mob) bool { return !m.harmless() })
}

// lies reports whether an item stays as it is, because no player is near and it came to rest.
func (it *Item) lies(w *worker, e *entity.Entity) bool {
	now := e.Age + 1
	if w.room.doze <= 0 || !it.calm || e.Body.Vel != it.speed || (now+int32(e.ID))%napGap == 0 || now%mergeResting == 0 {
		return false
	}
	set := &w.room.set.Dozes[Things]
	return set.Beyond > 0 && !w.guarded(&e.Body, set.Beyond)
}

// calmDown remembers whether an item can stay as its last move has left it.
func (n *itemMotion) calmDown(e *entity.Entity, im *entity.Immersion, f *felt) {
	b := &e.Next
	n.speed = b.Vel
	n.calm = b.OnGround && b.Pos == e.Body.Pos && b.Vel.X == 0 && b.Vel.Z == 0 && im.Water <= 0 && im.Lava <= 0 && n.fire <= 0 && n.grip == (geom.Vec3{}) &&
		!f.noticed && f.flames == 0 && f.prickles == 0
}
