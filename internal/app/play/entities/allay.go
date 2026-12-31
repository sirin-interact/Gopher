package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// jukeboxes knows whether one plays. While the blocks do not know it, allays never dance.
type jukeboxes interface {
	Plays(l *tick.Level, at geom.BlockPos) bool
}

// Duplicated is the reason of an allay that comes out of another one.
const Duplicated Reason = "DUPLICATION"

const (
	allayFollows = 64.0 // blocks to its player
	allaySeeks   = 32.0 // blocks around its player or note block
	allayTouch   = 1.3
	allayThrows  = 3.0
	allayRests   = 60 // ticks after a throw in which it looks for nothing
	allayHears   = 16.0
	allayHeeds   = 600 // ticks that it stays with a note block
	allayMusic   = 10  // blocks
	allayWaits   = 6000
	allayHeals   = 10 // ticks for one point of health

	allayCruise  = 1.5
	allayLoud    = 0.4
	allayHands   = 2.0  // volume when it gets or gives an item
	allayTaken   = 1.25 // pitch
	allayNear    = 4.0
	allayFar     = 16.0
	allayLooks   = 10 // one of so many times it looks for an item
	allayTries   = 200
	allayListens = 20 // ticks
	allayStrolls = 10
	allaySide    = 8
	allayUp      = 5
	allayHigh    = 5 // blocks above the ground
	allayTossed  = 0.3
)

// allayTunes are the pitches of its throws.
var allayTunes = [...]float32{0.375, 0.5625, 0.625, 0.75, 1, 1.125, 1.25, 1.5, 1.875, 2, 2.25}

// Allay is what only allays have.
type Allay struct {
	Wait   int64       // ticks until it can be doubled again
	Player entity.UUID // whom it likes, zero for nobody
	Block  Spot        // the note block that it likes
	Heeds  int32       // ticks that it still does

	friend entity.ID // of the last look
	wants  entity.ID // an item
	tries  int32
	rests  int32
}

func allayKind(boxes *[]registry.State) *species {
	k := &species{
		goals: []goal{
			staysAfloat(0), panics(0, 2.5), allayFetches(2, 1.75), allayBrings(3, 2.25), allayStays(4, 2.25), watches(6, 6), allayWanders(7, 1),
		},
		costs: path.Airy, voice: "allay", loud: allayLoud, calls: 80, heels: -1,
		nature: func() nature { return &Allay{} }, act: allayActs(boxes),
	}
	k.roams, k.cruise = flies, allayCruise
	k.uses, k.wards, k.wounded, k.sound = allayUses, allayWards, allayFalls, allaySounds
	return k
}

const (
	allayLiked  = "minecraft:liked_player"
	allayNoted  = "minecraft:liked_noteblock"
	allayCounts = "minecraft:liked_noteblock_cooldown_ticks"
)

func (x *Allay) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Wait = max(first(c.Int64("DuplicationCooldown")), 0)
	memories := first(first(c.Compound("Brain")).Compound("memories"))
	liked, _ := first(memories.Compound(allayLiked)).Get("value")
	x.Player, _ = uuidOf(liked)
	if at, ok := readSpot(first(first(memories.Compound(allayNoted)).Compound("value"))); ok {
		x.Block, x.Heeds = at, number(first(memories.Compound(allayCounts)), "value", 0)
	}
}

func (x *Allay) save(s *Entities, c *nbt.Compound) {
	note(c, "DuplicationCooldown", x.Wait, x.Wait == 0)
	var player, block, ticks any
	if x.Player != (entity.UUID{}) {
		player = uuidInts(x.Player)
	}
	if x.Heeds > 0 {
		block, ticks = x.Block.save(), x.Heeds
	}
	allayRecalls(c, allayLiked, player)
	allayRecalls(c, allayNoted, block)
	allayRecalls(c, allayCounts, ticks)
}

// allayRecalls writes one memory, or takes it away when v is nil.
func allayRecalls(c *nbt.Compound, name string, v any) {
	brain, _ := c.Compound("Brain")
	memories, _ := brain.Compound("memories")
	if v == nil {
		if memories.Has(name) {
			memories.Delete(name)
		}
		return
	}
	if brain == nil {
		brain = nbt.NewCompound()
		c.Put("Brain", brain)
	}
	if memories == nil {
		memories = nbt.NewCompound()
		brain.Put("memories", memories)
	}
	memories.Put(name, nbt.NewCompound().Put("value", v))
}

// allayDances reports whether an allay dances. Only what others see of it says so, which plugins change, too.
func (s *Entities) allayDances(e *entity.Entity) bool {
	slot := s.Types.Of(e.Type, "Allay", "DATA_DANCING")
	if int(slot) >= len(e.Meta) {
		return false
	}
	on, _ := e.Meta[slot].(bool)
	return on
}

func (s *Entities) allayDance(e *entity.Entity, on bool) { s.mark(e, "Allay", "DATA_DANCING", on) }

func (x *Allay) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Allay", "DATA_CAN_DUPLICATE", x.Wait == 0)
}

func allaySounds(m *Mob, sound string) (key.Key, float32, float32) {
	if sound == "ambient" {
		if sound = "ambient_without_item"; m.Gear[MainHand].Count > 0 {
			sound = "ambient_with_item"
		}
	}
	return key.Key("minecraft:entity.allay." + sound), m.kind.loud, 1
}

// --- its player ---------------------------------------------------------------------------------------------------------

func allayWards(s *Entities, _ *entity.Entity, m *Mob, h *Hit) bool {
	p, ok := s.playerOf(h.By)
	return ok && p.UUID == m.Nature.(*Allay).Player
}

// allayFalls lets one that dies drop what it holds in any case.
func allayFalls(_ *Entities, e *entity.Entity, m *Mob, _ *Hit) {
	if m.Dead() && m.Gear[MainHand].Count > 0 {
		SetDropChance(e, MainHand, alwaysDropped)
	}
}

func allayUses(s *Entities, c *click) (done, swings bool) {
	x, held := c.m.Nature.(*Allay), c.m.Gear[MainHand]
	switch {
	case x.Wait == 0 && s.allayDances(c.e) && c.st.Count > 0 && s.data.Tagged(itemTypes, "minecraft:duplicates_allays", c.st.Item):
		return true, s.allayDoubles(c, x)
	case held.Count <= 0 && c.st.Count > 0:
		if s.takeOne(c) {
			s.equip(c.e, c.m, MainHand, c.st.WithCount(1))
			x.Player, x.friend = c.p.UUID, c.p.ID
			s.play(c.e, "minecraft:entity.allay.item_given", allayHands, 1, true)
			s.noise(c.e, noise.Action)
		}
		return true, true
	case held.Count > 0 && c.st.Count <= 0 && !c.Off:
		bag := emptyHand(s.Bag(c.e))
		x.Player = entity.UUID{}
		s.skyUndress(c.e, c.m, MainHand)
		s.play(c.e, "minecraft:entity.allay.item_taken", allayHands, allayTaken, true)
		s.noise(c.e, noise.Action)
		if c.p.gone() { // because of somebody who has heard of it
			s.shed(c.e, s.Level(c.e), s.mouth(c.e), s.scattered(), held)
		} else if left := c.p.Inventory.Give(held, c.p.Held); left.Count > 0 {
			s.Throw(c.p, left)
		}
		if bag.Count > 0 {
			s.shedAfter(c.e, s.Level(c.e), s.mouth(c.e), s.allayAims(c.e, c.p.Body.Pos), bag, throwDelay)
		}
		return true, true
	}
	return false, false
}

// skyUndress takes a piece of gear from a being without dropping it.
func (s *Entities) skyUndress(e *entity.Entity, m *Mob, slot uint8) {
	s.dress(e, &m.Living, func(i uint8) item.Stack {
		if i == slot {
			return item.Stack{}
		}
		return m.Gear[i]
	})
}

func (s *Entities) allayDoubles(c *click, x *Allay) bool {
	r := s.roomOf(c.e)
	child := s.newMob(c.e.Type, c.e.Body.Pos)
	m := child.Logic.(*Mob)
	s.finish(child, r.Level, Duplicated)
	m.Nature.(*Allay).Wait, m.Stays = allayWaits, true
	s.present(child, m)
	if !s.welcome(child, r.Level, Duplicated) || !s.still(r, c.e, c.m) || x.Wait > 0 || !s.takeOne(c) {
		return false
	}
	s.enter(child, r.Level)
	x.Wait = allayWaits
	x.show(s, c.e)
	s.emit(c.e, "IN_LOVE_HEARTS")
	s.play(c.e, "minecraft:block.amethyst_block.chime", allayHands, 1, true)
	return true
}

// --- what it hears ------------------------------------------------------------------------------------------------------

// HearNote tells the allays around a note block that it has just played.
func (s *Entities) HearNote(l *tick.Level, at geom.BlockPos) {
	r, from := s.rooms[l.Index], middle(at)
	from.Y += 0.5
	spot := Spot{l.Dim.Key, at}
	r.ents.InBox(entity.Grow(geom.AABB{Min: from, Max: from}, allayHears, allayHears, allayHears), func(e *entity.Entity) bool {
		m, ok := e.Logic.(*Mob)
		if !ok || m.Dead() {
			return true
		}
		x, ok := m.Nature.(*Allay)
		ears := e.Body.Pos
		ears.Y += float64(s.eye(e))
		if far := math.Sqrt(between(ears, from)); ok && far <= allayHears && (x.Heeds <= 0 || x.Block == spot) && !s.allayMuffled(r, from, ears) {
			x.Block, x.Heeds = spot, allayHeeds
			to := nbt.NewCompound().Put("type", "minecraft:entity").Put("source_entity", int32(e.ID)).Put("y_offset", s.eye(e))
			s.env.Audience.Near(l, from, allayFollows, nil, &out.Particles{
				Type:    s.data.ID("minecraft:particle_type", "minecraft:vibration"),
				Options: nbt.NewCompound().Put("destination", to).Put("arrival_in_ticks", int32(far)), At: from, Count: 1,
			})
		}
		return true
	})
}

// allayMuffled reports whether wool is on the way of a sound.
func (s *Entities) allayMuffled(r *room, from, to geom.Vec3) bool {
	const step = 0.25
	n := int(math.Sqrt(between(from, to))/step) + 1
	for i := range n {
		f := float64(i) / float64(n)
		at := blockAt(geom.Vec3{X: from.X + (to.X-from.X)*f, Y: from.Y + (to.Y-from.Y)*f, Z: from.Z + (to.Z-from.Z)*f})
		state, _ := r.Blocks.Get(at)
		if s.data.Tagged(blocks, "minecraft:occludes_vibration_signals", s.data.States[state].Block) {
			return true
		}
	}
	return false
}

func allayActs(boxes *[]registry.State) func(*thought) {
	return func(t *thought) {
		x := t.m.Nature.(*Allay)
		x.Heeds, x.rests = max(x.Heeds-1, 0), max(x.rests-1, 0)
		if x.Wait > 0 {
			if x.Wait--; x.Wait == 0 {
				t.plan(deed{do: showsItself})
			}
		}
		if t.e.Age%allayHeals == 0 && t.m.Health < float32(t.m.Value(t.w.s.known.maxHealth)) {
			t.plan(deed{do: allayMends})
		}
		if (t.e.Age+int32(t.e.ID))%allayListens != 0 {
			return
		}
		if _, ok := t.w.s.feeling.(jukeboxes); !ok && !t.w.s.allayDances(t.e) {
			return
		}
		at, ok := t.seek(allayMusic, allayMusic, *boxes)
		if ok = ok && between(middle(at), t.b.Pos) <= allayMusic*allayMusic; ok || t.w.s.allayDances(t.e) {
			t.plan(deed{do: allayMoves, at: middle(at), n: float32(switched(ok))})
		}
	}
}

func allayMends(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.Heal(e, 1, Peaceful) }

// allayMoves makes one dance to a jukebox, or stop to.
func allayMoves(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	box, ok := s.feeling.(jukeboxes)
	if plays := ok && d.n > 0 && box.Plays(s.Level(e), blockAt(d.at)); plays != s.allayDances(e) {
		s.allayDance(e, plays)
	}
}

// --- items --------------------------------------------------------------------------------------------------------------

// allayHome returns the place that an allay brings items to.
func (t *thought) allayHome(x *Allay) (at geom.Vec3, noted, ok bool) {
	if x.Heeds > 0 && x.Block.Dim == t.w.room.Dim.Key {
		if state, loaded := t.w.room.Blocks.Get(x.Block.Pos); !loaded || t.w.s.data.BlockOf(state).Key == "minecraft:note_block" {
			return middle(x.Block.Pos), true, true
		}
		x.Heeds = 0
	}
	if x.Player == (entity.UUID{}) {
		return at, false, false
	}
	o := t.w.room.owner(&x.friend, x.Player)
	if o == nil || t.player(o.ID) == nil || between(o.Body.Pos, t.b.Pos) > allayFollows*allayFollows {
		return at, false, false
	}
	return o.Body.Pos, false, true
}

// allayLikes reports whether an item is like the one in its hand. Potions have to have the same effects, too.
func (s *Entities) allayLikes(m *Mob, st item.Stack) bool {
	mine := m.Gear[MainHand]
	if mine.Count <= 0 || st.Count <= 0 || st.Item != mine.Item {
		return false
	}
	a, _ := s.component(mine, "minecraft:potion_contents")
	b, _ := s.component(st, "minecraft:potion_contents")
	return (a == nil) == (b == nil) && (a == nil || nbt.Equal(a, b))
}

// allayRoom returns how many items of a kind still fit into its only slot.
func (s *Entities) allayRoom(bag Hold, st item.Stack) int32 {
	if bag == nil {
		return 0
	}
	most, has := s.env.Items.StackSize(st), bag.Get(0)
	if has.Count <= 0 {
		return most
	}
	if !item.Same(has, st) {
		return 0
	}
	return max(most-has.Count, 0)
}

// emptyHand takes everything out of the only slot of a bag.
func emptyHand(bag Hold) (st item.Stack) {
	if bag != nil {
		if st = bag.Get(0); st.Count > 0 {
			bag.Set(0, item.Stack{})
		}
	}
	return st
}

func (t *thought) allayFits(o *entity.Entity) bool {
	it, ok := o.Logic.(*Item)
	return ok && it.forMobs(o) && t.w.s.allayLikes(t.m, it.Stack) && t.w.s.allayRoom(t.opened(), it.Stack) > 0
}

func allayFetches(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Allay)
		if t.m.Gear[MainHand].Count <= 0 || x.rests > 0 || t.m.mind.dice.below(allayLooks) != 0 {
			return false
		}
		home, _, ok := t.allayHome(x)
		if !ok {
			return false
		}
		most := math.Inf(1)
		t.w.room.ents.Around(entity.Grow(geom.AABB{Min: home, Max: home}, allaySeeks, allaySeeks, allaySeeks), func(o *entity.Entity) bool {
			if far := between(o.Body.Pos, t.b.Pos); far < most && between(o.Body.Pos, home) <= allaySeeks*allaySeeks && t.allayFits(o) {
				x.wants, most = o.ID, far
			}
			return true
		})
		x.tries, t.m.mind.retry = 0, 0
		return !math.IsInf(most, 1)
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Allay)
		o := t.w.room.ents.ByID(x.wants)
		return o != nil && x.rests == 0 && t.allayFits(o)
	}, run: func(t *thought) {
		x := t.m.Nature.(*Allay)
		o := t.w.room.ents.ByID(x.wants)
		t.lookAtEntity(o, headTurn)
		if x.tries += 2; x.tries > allayTries {
			x.rests = allayRests
		} else if between(o.Body.Pos, t.b.Pos) <= allayTouch*allayTouch {
			t.plan(deed{do: allayTakes, other: o.ID})
		} else {
			t.allayGoes(o.Body.Pos, pace)
		}
	}, end: halts}
}

func allayTakes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, o := m.Nature.(*Allay), s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	it, ok := o.Logic.(*Item)
	if !ok || !s.allayLikes(m, it.Stack) {
		return
	}
	got, bag := item.Stack{}, s.Bag(e)
	if room := s.allayRoom(bag, it.Stack); room > 0 {
		got = s.grab(e, m, o, it, room)
	}
	if got.Count <= 0 {
		x.rests = allayRests
		return
	}
	if left := bag.Put(0, got); left.Count > 0 { // somebody who was asked has put something else into it
		s.shedAfter(e, s.Level(e), s.mouth(e), s.scattered(), left, throwDelay)
	}
}

// allayGoes keeps it on the way to a place that may move.
func (t *thought) allayGoes(to geom.Vec3, pace float64) {
	m := &t.m.mind
	if m.retry--; m.retry <= 0 && (!t.walking() || between(to, m.goal) > 1) && t.mayLook() {
		m.retry = 5
		t.walk(to, pace, 1)
	}
}

func allayBrings(rank int8, pace float64) goal {
	wants := func(t *thought) bool {
		x := t.m.Nature.(*Allay)
		_, _, ok := t.allayHome(x)
		if !ok {
			return false
		}
		bag := t.opened()
		return bag != nil && bag.Get(0).Count > 0
	}
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		t.m.mind.retry = 0
		return wants(t)
	}, stay: wants, run: func(t *thought) {
		x := t.m.Nature.(*Allay)
		home, noted, _ := t.allayHome(x)
		t.lookAt(home, headTurn)
		if between(home, t.b.Pos) <= allayThrows*allayThrows {
			t.plan(deed{do: allayGives, at: home, n: float32(switched(noted))})
		} else {
			t.allayGoes(home, pace)
		}
	}, end: halts}
}

func (s *Entities) allayAims(e *entity.Entity, to geom.Vec3) geom.Vec3 {
	from := s.mouth(e)
	d := geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	n := max(math.Sqrt(d.X*d.X+d.Y*d.Y+d.Z*d.Z), 1)
	return geom.Vec3{X: d.X / n * allayTossed, Y: d.Y / n * allayTossed, Z: d.Z / n * allayTossed}
}

// allayGives throws everything that it has found. What a plugin takes away is gone, as with all that a being drops.
func allayGives(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r := m.Nature.(*Allay), s.roomOf(e)
	st := emptyHand(s.Bag(e))
	if st.Count <= 0 {
		return
	}
	o := s.newItem(s.mouth(e), s.allayAims(e, d.at), st, throwDelay)
	o.Logic.(*Item).Thrower = e.UUID
	x.rests = allayRests
	o.Dim = r.Dim.Key
	if !s.env.Listener.Shedding(e, o) || !alive(o) || !s.release(o, r.Level, o.Logic.(*Item).Stack) || !s.still(r, e, m) {
		return
	}
	s.play(e, "minecraft:entity.allay.item_thrown", 1, allayTunes[s.rand.IntN(len(allayTunes))], true)
	if p, ok := s.playerOf(r.ents.ByUUID(x.Player)); ok && d.n > 0 {
		at := x.Block.Pos
		state, _ := r.Blocks.Get(at)
		s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:allay_drop_item_on_block", At: &at, State: &state, Item: st})
	}
}

// allayStays keeps it close to its player or note block.
func allayStays(rank int8, pace float64) goal {
	far := func(t *thought, reach float64) bool {
		home, _, ok := t.allayHome(t.m.Nature.(*Allay))
		return ok && t.m.Gear[MainHand].Count > 0 && between(home, t.b.Pos) > reach*reach
	}
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		t.m.mind.retry = 0
		return far(t, allayFar)
	}, stay: func(t *thought) bool { return far(t, allayNear) }, run: func(t *thought) {
		home, _, _ := t.allayHome(t.m.Nature.(*Allay))
		t.allayGoes(home, pace)
	}, end: halts}
}

func allayWanders(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		if t.w.s.allayDances(t.e) || t.m.mind.dice.below(allayStrolls) != 0 || !t.mayLook() {
			return false
		}
		to, ok := t.place(allaySide, allayUp, nil)
		return ok && t.leave(t.skyLow(to, allayHigh), pace)
	}, stay: walking, end: halts}
}

// allayBoxes returns the states of jukeboxes with a record.
func allayBoxes(s *Entities) []registry.State {
	return slices.DeleteFunc(s.statesOf(func(b *registry.Block, _ registry.ID) bool { return b.Class == "JukeboxBlock" }), func(state registry.State) bool {
		full, _ := s.data.BlockOf(state).Value(state, "has_record")
		return full != "true"
	})
}
