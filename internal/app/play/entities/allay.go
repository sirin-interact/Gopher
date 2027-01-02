package entities

import (
	"math"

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
)

// jukeboxes knows whether one plays. While the blocks do not know it, allays never dance.
type jukeboxes interface {
	Plays(l *tick.Level, at geom.BlockPos) bool
}

// Duplicated is the reason of an allay that comes out of another one.
const Duplicated Reason = "DUPLICATION"

const (
	allayFollows = 64.0 // blocks to its player
	allaySeeks   = 32.0 // blocks around itself
	allayTouch   = 1.0  // blocks between its body and an item
	allayThrows  = 3.0
	allayRests   = 60 // ticks after a throw in which it looks for nothing
	allayHears   = 16.0
	allayHeeds   = 600 // ticks that it stays with a note block
	allayMusic   = 10  // blocks to a jukebox
	allayChecks  = 20  // ticks between two looks whether it is further away than that
	allayWaits   = 6000
	allayHeals   = 10 // ticks for one point of health

	allayLoud    = 0.4
	allayHands   = 2.0  // volume when it gets or gives an item
	allayTaken   = 1.25 // pitch
	allayNear    = 3.0
	allayFar     = 16.0
	allayLooks   = 20 // ticks between two looks for items
	allayTries   = 200
	allayStrolls = 23 // one of so many times it goes elsewhere
	allayFresh   = 2  // ticks after its birth at which it goes somewhere, two of three times
	allaySide    = 10
	allayUp      = 5
	allayLands   = 25  // of 100 flights end on the ground
	allayTossed  = 0.2 // blocks per tick to the side
	allayLobbed  = 0.3 // the same up and down
	allaySings   = 10  // one of so many throws is heard
)

// allayTunes are the pitches of its throws.
var allayTunes = [...]float32{0.375, 0.5625, 0.625, 0.75, 1, 1.125, 1.25, 1.5, 1.875, 2, 2.25}

// Allay is what only allays have.
type Allay struct {
	Wait   int64       // ticks until it can be doubled again
	Player entity.UUID // whom it likes, zero for nobody
	Block  Spot        // the note block that it likes
	Heeds  int32       // ticks that it still does

	heard  Spot // the note block whose note is on its way to it
	due    int32
	far    float64       // blocks from there
	music  geom.BlockPos // the jukebox to which it dances
	dances bool

	friend entity.ID // of the last look
	wants  entity.ID // an item
	looks  int32     // the age at which it looks for items again, 0 before the first time
	tries  int32
	rests  int32
	tires  int32 // the age at which it gives up the place that it is on its way to
}

func allayKind() *species {
	k := &species{
		goals: []goal{
			staysAfloat(0), brainFears(0, 2.5), allayFetches(2, 1.75), allayBrings(3, 2.25), allayStays(4, 2.25), watches(6, 6), allayWanders(7, 1),
		},
		costs: path.Airy, voice: "allay", loud: allayLoud, calls: 80, heels: -1,
		nature: func() nature { return &Allay{} }, act: allayActs,
	}
	k.roams, k.wings, k.robed, k.choosy = flies, &wings{light: true}, robedNever, true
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
	x.Player, _ = entity.ReadUUID(liked)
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

func (x *Allay) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Allay)
	x.Wait, x.Player, x.Block, x.Heeds = f.Wait, f.Player, f.Block, f.Heeds
}

func (x *Allay) usual(put func(string, any)) { put("DuplicationCooldown", int64(0)) }

// allayRecalls writes one memory, or takes it away when v is nil.
func allayRecalls(c *nbt.Compound, name string, v any) {
	if v != nil {
		farmRemembers(c, name, nbt.NewCompound().Put("value", v))
	} else if all := memories(c); all.Has(name) {
		all.Delete(name)
	}
}

// allayDances reports whether an allay dances. Only what others see of it says so, which plugins change, too.
func (s *Entities) allayDances(e *entity.Entity) bool {
	slot := s.dances[e.Type]
	if int(slot) >= len(e.Meta) {
		return false
	}
	on, _ := e.Meta[slot].(bool)
	return on
}

func (s *Entities) allayDance(e *entity.Entity, on bool) { s.mark(e, "Allay", "DATA_DANCING", on) }

func (x *Allay) show(s *Entities, e *entity.Entity) {
	s.hint(e, "Allay", "DATA_CAN_DUPLICATE", x.Wait == 0, true)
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
			s.allayTold(c, "minecraft:entity.allay.item_given", 1)
			s.noise(c.e, noise.Action)
		}
		return true, true
	case held.Count > 0 && c.st.Count <= 0 && !c.Off:
		bag := emptyHand(s.Bag(c.e))
		x.Player = entity.UUID{}
		s.rearm(c.e, c.m, MainHand, item.Stack{})
		s.swing(c.e, c.m)
		s.allayTold(c, "minecraft:entity.allay.item_taken", allayTaken)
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

// allayTold plays a sound for everybody but the one who has clicked, who hears it already.
func (s *Entities) allayTold(c *click, name key.Key, pitch float32) {
	if quiet, _ := c.e.Meta[s.known.silent].(bool); !quiet {
		s.soundExcept(s.Level(c.e), c.e.Body.Pos, name, s.sourceOf(c.e), allayHands, pitch, c.p.Entity)
	}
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
	x.Wait = allayWaits // before anybody hears of it, who may use the next shard
	s.enter(child, r.Level)
	x.show(s, c.e)
	s.emit(c.e, "IN_LOVE_HEARTS")
	s.play(c.e, "minecraft:block.amethyst_block.chime", allayHands, 1, true)
	return true
}

// --- what it hears ------------------------------------------------------------------------------------------------------

// HearMusic lets the allays around a jukebox dance that plays.
func (s *Entities) HearMusic(l *tick.Level, at geom.BlockPos) {
	r := s.rooms[l.Index]
	r.ents.InBox(entity.Grow(entity.Size{Width: 1, Height: 1}.At(middle(at)), allayMusic, allayMusic, allayMusic), func(e *entity.Entity) bool {
		m, ok := e.Logic.(*Mob)
		if !ok || m.Dead() {
			return true
		}
		d := blockAt(e.Body.Pos)
		d.X, d.Y, d.Z = d.X-at.X, d.Y-at.Y, d.Z-at.Z
		if x, ok := m.Nature.(*Allay); ok && !s.allayDances(e) && d.X*d.X+d.Y*d.Y+d.Z*d.Z <= allayMusic*allayMusic {
			x.music, x.dances = at, true
			s.allayDance(e, true)
		}
		return true
	})
}

// HearNote tells the allays around a note block that it has just played. One to which a note is on its way hears no other, but of those that
// play in one tick it hears the nearest.
func (s *Entities) HearNote(l *tick.Level, at geom.BlockPos) {
	if !s.data.Tagged(gameEvents, "minecraft:allay_can_listen", s.data.ID(gameEvents, "minecraft:note_block_play")) {
		return
	}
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
		if far := math.Sqrt(between(ears, from)); ok && (x.due <= 0 || x.due == noteTakes(x.far) && far < x.far) && far <= allayHears && (x.Heeds <= 0 || x.Block == spot) && !s.allayMuffled(r, from, ears) {
			x.heard, x.due, x.far = spot, noteTakes(far), far
			to := nbt.NewCompound().Put("type", "minecraft:entity").Put("source_entity", int32(e.ID)).Put("y_offset", s.eye(e))
			s.env.Audience.Near(l, from, allayFollows, nil, &out.Particles{
				Type:    s.data.ID("minecraft:particle_type", "minecraft:vibration"),
				Options: nbt.NewCompound().Put("destination", to).Put("arrival_in_ticks", int32(far)), At: from, Count: 1,
			})
		}
		return true
	})
}

// noteTakes returns the ticks that a note is on its way over some blocks.
func noteTakes(far float64) int32 { return max(int32(far), 1) }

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

func allayActs(t *thought) {
	x := t.m.Nature.(*Allay)
	x.Heeds, x.rests = max(x.Heeds-1, 0), max(x.rests-1, 0)
	if x.due > 0 {
		if x.due--; x.due == 0 && (x.Heeds <= 0 || x.Block == x.heard) && t.hasNotes(x.heard.Pos) {
			x.Block, x.Heeds = x.heard, allayHeeds
		}
	}
	if x.Wait > 0 {
		if x.Wait--; x.Wait == 0 {
			t.plan(deed{do: showsItself})
		}
	}
	if (t.e.Age+1)%allayHeals == 0 && t.m.Health < float32(t.m.Value(t.w.s.known.maxHealth)) {
		t.plan(deed{do: mends})
	}
	if x.dances {
		t.plan(deed{do: allayListens})
	}
}

// allayListens lets one stop to dance when the music is over or too far away.
func allayListens(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Allay)
	far := e.Age%allayChecks == 0 && between(middle(x.music), e.Body.Pos) > allayMusic*allayMusic
	if box, ok := s.feeling.(jukeboxes); far || !ok || !box.Plays(s.Level(e), x.music) {
		x.dances = false
		s.allayDance(e, false)
	}
}

// --- items --------------------------------------------------------------------------------------------------------------

func (t *thought) hasNotes(at geom.BlockPos) bool {
	state, loaded := t.w.room.Blocks.Get(at)
	return !loaded || t.w.s.data.BlockOf(state).Key == "minecraft:note_block"
}

// allayHome returns the place that an allay brings items to: the eyes of its player, or above its note block.
func (t *thought) allayHome(x *Allay) (at geom.Vec3, noted, ok bool) {
	if x.Heeds > 0 && x.Block.Dim == t.w.room.Dim.Key {
		if t.hasNotes(x.Block.Pos) {
			return middle(geom.BlockPos{X: x.Block.Pos.X, Y: x.Block.Pos.Y + 1, Z: x.Block.Pos.Z}), true, true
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
	at = o.Body.Pos
	at.Y += float64(t.w.s.eye(o))
	return at, false, true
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

// allaySpots returns the closest item that it sees and would like to have.
func (t *thought) allaySpots() (best entity.ID) {
	if t.m.Gear[MainHand].Count <= 0 {
		return 0
	}
	most := allaySeeks * allaySeeks
	t.w.room.ents.Around(entity.Grow(geom.AABB{Min: t.b.Pos, Max: t.b.Pos}, allaySeeks, allaySeeks, allaySeeks), func(o *entity.Entity) bool {
		if far := between(o.Body.Pos, t.b.Pos); far <= most && t.allayFits(o) && t.sees(o) {
			best, most = o.ID, far
		}
		return true
	})
	return best
}

func allayFetches(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Allay)
		if t.opened() == nil {
			return false
		}
		if x.looks == 0 {
			x.looks = t.e.Age + t.m.mind.dice.below(allayLooks)
		}
		if left := x.looks - t.e.Age; left <= 0 || left > allayLooks { // plugins can make it younger
			x.looks, x.wants = t.e.Age+allayLooks, t.allaySpots()
		}
		if x.wants == 0 || x.rests > 0 {
			return false
		}
		x.tries, t.m.mind.retry = 0, 0
		o := t.w.room.ents.ByID(x.wants)
		return o != nil && t.allayFits(o)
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
		} else if entity.Overlap(entity.Grow(t.b.Box(), allayTouch, allayTouch, allayTouch), o.Body.Box()) {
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
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		t.m.mind.retry = 0
		return wants(t)
	}, stay: wants, run: func(t *thought) {
		x := t.m.Nature.(*Allay)
		home, noted, ok := t.allayHome(x)
		if !ok { // it stops when it thinks again
			return
		}
		t.lookAt(home, headTurn)
		if between(home, t.b.Pos) <= allayThrows*allayThrows {
			t.halt()
			t.plan(deed{do: allayGives, at: home, n: float32(switched(noted))})
		} else {
			t.allayGoes(home, pace)
		}
	}, end: halts}
}

// allayAims is the speed of what an allay throws to a place, a block above it.
func (s *Entities) allayAims(e *entity.Entity, to geom.Vec3) geom.Vec3 {
	from := e.Body.Pos
	d := geom.Vec3{X: to.X - from.X, Y: to.Y + 1 - from.Y, Z: to.Z - from.Z}
	n := max(math.Sqrt(d.X*d.X+d.Y*d.Y+d.Z*d.Z), boxMargin)
	return geom.Vec3{X: d.X / n * allayTossed, Y: d.Y / n * allayLobbed, Z: d.Z / n * allayTossed}
}

// allayGives throws one of what it has found. What a plugin takes away is gone, as with all that a being drops.
func allayGives(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r, bag := m.Nature.(*Allay), s.roomOf(e), s.Bag(e)
	if bag == nil || bag.Get(0).Count <= 0 {
		return
	}
	st := bag.Take(0, 1)
	o := s.newItem(s.mouth(e), s.allayAims(e, d.at), st, pickedAfter)
	o.Logic.(*Item).Thrower = e.UUID
	x.rests = allayRests
	o.Dim = r.Dim.Key
	if !s.env.Listener.Shedding(e, o) || !alive(o) || !s.release(o, r.Level, o.Logic.(*Item).Stack) || !s.still(r, e, m) {
		return
	}
	if quiet, _ := e.Meta[s.known.silent].(bool); !quiet && s.rand.IntN(allaySings) == 0 {
		name := key.Key("minecraft:entity.allay.item_thrown")
		s.env.Audience.Near(r.Level, e.Body.Pos, soundReach, nil, &out.Sound{
			ID: s.data.ID(sounds, name), Name: name, Range: -1, Source: s.sourceOf(e), At: e.Body.Pos, Entity: int32(e.ID), Volume: 1,
			Pitch: allayTunes[s.rand.IntN(len(allayTunes))], Seed: s.rand.Int64(),
		})
	}
	if p, ok := s.playerOf(r.ents.ByUUID(x.Player)); ok {
		under := d.at
		if d.n == 0 && s.data.Version.Data < version263 { // later what is below the eyes counts, not what the player stands on
			under = p.Body.Pos
		}
		at := beside(blockAt(under), geom.Down)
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
		d := &t.m.mind.dice
		rests := d.below(allayStrolls) != 0
		if t.e.Age < allayFresh+2 { // it looks every other tick
			rests = t.e.Age < allayFresh || d.below(3) == 0
		}
		if rests || t.w.s.allayDances(t.e) || !t.mayLook() {
			return false
		}
		fits := func(p geom.BlockPos) geom.BlockPos {
			if d.below(100) < allayLands {
				return t.w.paths.Ground(p, 2*deepest)
			}
			return p
		}
		to, ok := t.roost(allaySide, allayUp, float64(t.b.Rot.Yaw), wingWide, fits)
		if !ok && t.w.room.leads[t.e.ID] != nil { // often no place in front of it is close enough to its holder
			to, ok = t.roost(allaySide, allayUp, 0, 180, fits)
		}
		if !ok || !t.leave(to, pace) {
			return false
		}
		t.m.Nature.(*Allay).tires = t.e.Age + wingTires + d.below(wingVaries)
		return true
	}, stay: func(t *thought) bool { return t.walking() && t.e.Age < t.m.Nature.(*Allay).tires }, end: halts}
}
