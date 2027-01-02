package blocks

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Click is the use of a block with one hand.
type Click struct {
	By     Player
	Off    bool
	Side   geom.Face
	Cursor geom.Vec3 // inside of the block, 0 to 1
	Stack  item.Stack

	spent bool // one of the used items has gone
}

// Reaction tells what a click did.
type Reaction uint8

const (
	Passed  Reaction = iota // nothing, somebody else may try
	Denied                  // nothing, and nobody else may
	ByItem                  // the item in the hand had an effect
	ByBlock                 // the block reacted as it does to any hand, such as a door
)

type result = Reaction

const passed, refused, done = Passed, Denied, ByItem

const looseReach = 1 // how much farther than its reach a client may click, because it moved meanwhile

func (b *Blocks) inReach(p Player, at pos) bool { return within(p, at, looseReach) }

func within(p Player, at pos, more float64) bool { return Within(p.Eyes(), at, p.Reach()+more) }

// Within reports whether some part of a block is not farther from the eyes of somebody than reach.
func Within(eyes geom.Vec3, at geom.BlockPos, reach float64) bool {
	near := func(v float64, low int32) float64 { return v - min(max(v, float64(low)), float64(low)+1) }
	x, y, z := near(eyes.X, at.X), near(eyes.Y, at.Y), near(eyes.Z, at.Z)
	return x*x+y*y+z*z <= reach*reach
}

// UseOn is ClickOn for whoever does not care what reacted. It reports false when neither the block nor the item had a use for it.
func (b *Blocks) UseOn(p Player, m *in.UseOn) bool { return b.ClickOn(p, m) != Passed }

// ClickOn handles a click on a block.
func (b *Blocks) ClickOn(p Player, m *in.UseOn) Reaction {
	l := b.of(p.Level())
	if m.Face > geom.East || !b.inReach(p, m.Pos) || !l.loaded(m.Pos) {
		b.correct(p, m.Pos)
		return Passed
	}
	p = steady{p, p.Hand()}
	c := &Click{By: p, Off: m.Off, Side: m.Face, Stack: p.Held(m.Off)}
	for i, at := range [3]*float64{&c.Cursor.X, &c.Cursor.Y, &c.Cursor.Z} {
		if v := float64(m.Cursor[i]); math.Abs(v-0.5) <= 0.5000001 {
			*at = v
		} else {
			return Passed
		}
	}
	done := b.acting(p.Body(), m.Pos)
	r := l.click(m.Pos, c)
	done()
	b.correct(p, m.Pos)
	b.correct(p, block.Next(m.Pos, m.Face))
	return r
}

// correct tells a client what is really there, because it guessed what its click does. A client that was sent elsewhere may
// not have the chunk any more.
func (b *Blocks) correct(p Player, at pos) {
	if !within(p, at, looseReach+1) { // the block next to the clicked one counts too
		return
	}
	if !b.of(p.Level()).inside(at) {
		return
	}
	if b.env.Conceals != nil && b.env.Conceals(p.Level(), at) {
		return
	}
	if s, ok := b.of(p.Level()).world.Get(at); ok {
		p.Send(&out.BlockChange{Pos: at, State: s})
	}
}

func (l *level) click(at pos, c *Click) result {
	s := l.get(at)
	useBlock, useItem := l.b.env.Listener.Using(c.By, l.place(at, s), c)
	if l.get(at) != s || c.By.Level() != l.Level {
		return refused
	}
	c.Stack = c.By.Held(c.Off)
	k := l.kind(s)
	if k.entity != nil && l.entity(at) == nil {
		l.ensureEntity(at, s) // not every generator makes them
	}
	if c.By.Spectator() {
		if useBlock && k.is(portal) && l.b.data.Version.Protocol >= spectatorsTravel {
			l.b.env.Beings.InPortal(c.By.Body(), l.place(at, s)) // gateways neither rest nor shine because of it
			return ByBlock
		}
		if useBlock && k.views {
			return byBlock(k.use(l, at, s, c))
		}
		if useItem {
			l.warn(at, c, passed)
		}
		return passed
	}
	hands := !empty(c.By.Held(false)) || !empty(c.By.Held(true))
	if useBlock && !(c.By.Sneaking() && hands) {
		if k.useWith != nil && !empty(c.Stack) {
			if r := k.useWith(l, at, s, c); r != passed {
				if r == done && !l.b.table.In(s, l.b.unsung) {
					l.b.countUse(c)
				}
				return r
			}
		}
		if k.use != nil && !c.Off {
			if r := k.use(l, at, s, c); r != passed {
				return byBlock(r)
			}
		}
	}
	if !useItem || empty(c.Stack) {
		return passed
	}
	if !l.hosts(c.By) { // others have heard of what the block did
		return refused
	}
	r := l.apply(at, c)
	if r == done {
		l.b.countUse(c)
	} else {
		l.warn(at, c, r)
	}
	return r
}

const (
	warnsBelow  = 775 // since this protocol players are told of the lower end of the world, too
	warnsOfFire = 779 // and that nothing burns beyond both ends
)

// warn tells a player that nothing can be built beyond the end of the world, when the click has done nothing else.
func (l *level) warn(at pos, c *Click, r result) {
	b, k, id, protocol := l.b, &l.b.known, c.Stack.Item, l.b.data.Version.Protocol
	if l.inside(block.Next(at, c.Side)) || c.Side == geom.Down && protocol < warnsBelow || empty(c.Stack) {
		return
	}
	switch {
	case b.data.Items[id].Block > 0, id == k.waterBucket, id == k.lavaBucket, id == k.snowBucket, b.data.InBucket(id) != registry.None:
	case (id == k.flint || id == k.fireCharge) && protocol >= warnsOfFire && r == passed: // else a plugin has forbidden to light the block
	default:
		return
	}
	l.tellEnd(c.By, c.Side)
}

// tellEnd names the last height of the world above or below.
func (l *level) tellEnd(p Player, side face) {
	what, y := "build.tooHigh", l.Dim.MinY+l.Dim.Height()-1
	if side == geom.Down {
		what, y = "build.tooLow", l.Dim.MinY
	}
	p.Send(&out.SystemChat{Text: text.Text{Value: nbt.NewCompound().Put("translate", what).Put("with", nbt.NewList(nbt.Int, y)).Put("color", "red")}, ActionBar: true})
}

// countUse adds the item of a click to the statistics.
func (b *Blocks) countUse(c *Click) {
	b.env.Count.Add(c.By.Body(), feat.Used, b.data.Items[c.Stack.Item].Key, 1)
}

func byBlock(r result) result {
	if r == done {
		return ByBlock
	}
	return r
}

// apply uses the item in the hand on a block.
func (l *level) apply(at pos, c *Click) result {
	b, k := l.b, &l.b.known
	if !c.By.Fits(c.Off, at) {
		return passed
	}
	id := c.Stack.Item
	if s := l.get(at); l.kind(s).is(campfire) && b.data.Version.Protocol < newTools && b.table.Is(s, block.Lit) && b.isTool(id, "shovels") && c.Side != geom.Down {
		return l.smother(at, s, c)
	}
	if id == k.shears && b.data.Version.Protocol >= shearsFirst {
		if r := l.trim(at, c); r != passed {
			return r
		}
	}
	places := b.data.Items[id].Block
	if places > 0 && b.kinds[places].is(floating) {
		return passed // it goes where its owner looks, see useInAir
	}
	list := l.tooled(at, c.Stack)
	if list != nil && l.shielded(c) {
		list = nil
	}
	if id == k.snowBucket || places > 0 {
		if !c.By.Touches(at) { // only to open a sign
			return refused
		}
		r := l.build(at, c)
		if r == passed {
			r = l.transform(at, c, list)
		}
		if r == passed {
			return refused
		}
		return r
	}
	if r := l.transform(at, c, list); r != passed {
		return r
	}
	switch id {
	case k.shears:
		return l.trim(at, c)
	case k.potion, k.splash, k.lingering:
		pay := func() bool { return l.swapFor(c, one(k.bottle)) }
		if b.data.Version.Data > lastOf263 && (id != k.potion || c.By.Creative()) {
			pay = func() bool { return l.spend(c) }
		}
		paid := func() bool { return l.shows(at, k.mud, c, at) && pay() }
		if c.Side == geom.Down || !b.env.Items.IsWater(c.Stack) || !l.muddy(at, c.By.Body(), paid) {
			return passed
		}
		return done
	case k.boneMeal:
		return l.useBoneMeal(at, c)
	case k.flint, k.fireCharge:
		return l.kindle(at, c)
	case k.eye:
		return l.fillFrame(at, c)
	}
	return passed
}

// trim keeps a vine from growing any longer.
func (l *level) trim(at pos, c *Click) result {
	s := l.get(at)
	if !l.b.table.In(s, l.b.tips) || fullyGrownVine(l, at, s) {
		return passed
	}
	next := l.b.table.With(s, block.Age, maxVineAge)
	if !c.By.Allowed(at, next) || !l.shows(at, next, c, at) {
		return refused
	}
	l.sound(at, l.b.sounds.VineCrop, 1, 1, c.By.Body().ID)
	l.set(at, next, notify)
	l.wearOut(c, 1)
	return done
}

// muddy lets water soak into soil. It is false for all other blocks.
func (l *level) muddy(at pos, by being, costs price) bool {
	s := l.get(at)
	if !l.b.table.In(s, l.b.tags.Soaks) || l.b.known.mud == block.Air || !l.b.env.Listener.Touching(by, l.place(at, s), l.b.known.mud) || l.get(at) != s || !costs.paid() {
		return false
	}
	if by != nil {
		top := block.Middle(at)
		top.Y += 0.5
		l.smoke(top, "splash", 5, 0.25, 1)
		l.sound(at, l.b.sounds.Splash, 1, 1, 0)
		l.sound(at, l.b.sounds.BottleEmpty, 1, 1, 0)
		l.noiseAt(noise.FluidPlace, at, nil, 0) // put down to nobody
	}
	defer l.b.hush()()
	l.set(at, l.b.known.mud, notify)
	return true
}

// smother puts out a campfire with a shovel.
func (l *level) smother(at pos, s state, c *Click) result {
	next := l.b.table.Put(s, block.Lit, false)
	if !c.By.Allowed(at, next) || !l.b.env.Listener.Touching(c.By.Body(), l.place(at, s), next) || l.get(at) != s || !l.shows(at, next, c, at) {
		return refused
	}
	l.happen(at, "SOUND_EXTINGUISH_FIRE", 0, 0)
	l.set(at, next, notify)
	l.wearOut(c, 1)
	return done
}

// price takes away what a player pays with, and is false when the player has gone or has it no longer. It is asked when nobody can refuse any more,
// but before anybody can react to what is paid for. Nil is free.
type price func() bool

func (x price) paid() bool { return x == nil || x() }

// pays reports whether a player is still there and has the used item in the same hand. A listener may have put it elsewhere, and then it would be
// there twice. What is used from then on is what the hand has now, which may be another one of its kind.
func (c *Click) pays() bool {
	if c.By.Gone() {
		return false
	}
	if c.By.Creative() {
		return true
	}
	now := c.By.Held(c.Off)
	if empty(now) || now.Item != c.Stack.Item {
		return false
	}
	c.Stack = now
	return true
}

// spend takes one of the used items away, except from players in creative mode. It is false when there is none: nothing may come of the use then.
func (l *level) spend(c *Click) bool {
	if !c.pays() {
		return false
	}
	if c.spent = true; c.By.Creative() {
		return true
	}
	s := c.Stack
	s.Count--
	if s.Count <= 0 {
		s = item.Stack{}
	}
	c.By.SetHeld(c.Off, s)
	return true
}

// feeder is who uses bone meal: a player, who loses it as soon as something is sure to grow, or nobody for dispensers and plugins.
type feeder struct {
	Player
	with *Click
}

// feeds takes the bone meal away. It is false when the player who used it has gone.
func (l *level) feeds(by Player) bool {
	x, ok := by.(feeder)
	return !ok || x.with == nil || l.spend(x.with)
}

// userOf returns the player who used bone meal, or nil.
func userOf(by Player) Player {
	if x, ok := by.(feeder); ok {
		return x.Player
	}
	return by
}

// stow moves one item from the hand into the first port that takes it. The hand is empty before anybody hears of it.
func (l *level) stow(c *Click, to []Port) bool {
	x := c.Stack.WithCount(1)
	if !l.roomFor(to, x) || !l.spend(c) {
		return false
	}
	if x = c.Stack.WithCount(1); !insert(to, x) && !c.By.Creative() {
		c.By.Give(x)
	}
	return true
}

// swapFor is spend for an item that leaves another one, such as a full bucket an empty one.
func (l *level) swapFor(c *Click, to item.Stack) bool {
	if !c.pays() {
		return false
	}
	switch {
	case c.By.Creative():
		if !empty(to) && to.Item != l.b.known.bucket && !c.By.Has(to) {
			c.By.Give(to)
		}
	case c.Stack.Count <= 1:
		c.By.SetHeld(c.Off, to)
	default:
		if l.spend(c); !empty(to) {
			c.By.Give(to)
		}
	}
	return true
}

func (l *level) wearOut(c *Click, points int32) {
	if held := c.By.Held(c.Off); !c.By.Creative() && held.Item == c.Stack.Item { // or a listener has put another tool there
		l.b.wear(c.By, c.Off, held, points)
	}
}

func (b *Blocks) wear(p Player, off bool, held item.Stack, points int32) {
	lost := b.env.Items.Wear(held, points)
	if lost <= 0 {
		return
	}
	lost = b.env.Listener.Wearing(p, off, points, lost)
	// The listener may have changed the item, but only the same kind of tool wears off.
	if now := p.Held(off); lost > 0 && now.Item == held.Item && now.Count > 0 {
		left := b.env.Items.Worn(now, lost)
		if p.SetHeld(off, left); empty(left) {
			b.env.Count.Add(p.Body(), feat.Broken, b.data.Items[now.Item].Key, 1)
			b.env.Beings.Shatter(p.Body(), off)
		}
	}
}

func empty(s item.Stack) bool { return s.Count <= 0 || s.Item <= 0 }

func one(id registry.ID) item.Stack {
	if id == registry.None {
		return item.Stack{}
	}
	return item.Stack{Item: id, Count: 1}
}

// blockOf returns the block a stack puts down, or air.
func (b *Blocks) blockOf(s item.Stack) registry.ID { return max(b.data.Items[s.Item].Block, 0) }

// givesWay reports whether a new block may take the place of what is at p.
func (l *level) givesWay(p pos, c *placing) bool {
	s, ok := l.world.Get(p)
	if !ok || !l.inside(p) {
		return false
	}
	if k := l.kind(s); k.merges != nil && l.b.isItemOf(c.stack, s) {
		return k.merges(l, c, s)
	}
	if l.kind(s).is(snowLayer) {
		return l.b.table.Get(s, block.Layers) == 1
	}
	return l.b.table.Any(s, registry.Replaceable)
}

func (b *Blocks) isItemOf(stack item.Stack, s state) bool {
	return !empty(stack) && b.data.Blocks[b.table.Block(s)].Item == stack.Item
}

// build puts the block of the item in the hand beside the clicked one, or in its place. It has passed when there is no room for it.
func (l *level) build(at pos, c *Click) result {
	p := c.By
	w := &placing{at: at, side: c.Side, cursor: c.Cursor, look: p.Body().Body.Rot, faced: p.Faced(), by: p, stack: c.Stack, replacing: true, sneaking: p.Sneaking()}
	if clicked := l.get(at); l.kind(clicked).is(scaffold) && l.b.isItemOf(c.Stack, clicked) {
		if w.extends = true; !l.extend(w) {
			return passed
		}
	} else if !l.givesWay(at, w) {
		w.at, w.replacing = block.Next(at, c.Side), false
		if !l.givesWay(w.at, w) {
			return passed
		}
	}
	s, ok := l.choose(w, c.Stack.Item)
	if s == block.Air {
		return passed
	}
	if s = l.b.marked(s, c.Stack); !p.Puts(w.at, s) {
		return refused
	}
	old, fits := l.get(w.at), ok && l.free(w.at, s)
	switch may := l.b.env.Listener.Fitting(p, l.place(w.at, s), c.Off, fits); {
	case l.get(w.at) != old || !l.hosts(p) || !may && fits:
		return refused
	case !may:
		return passed
	}
	now, allowed, ours := l.announcePlacing(w, s, old, at, c.Off)
	if !allowed || ours && now == old {
		return l.withdraw(w, s, now, ours)
	}
	pay := func() bool { return l.spend(c) }
	if c.Stack.Item == l.b.known.snowBucket {
		pay = func() bool { return l.swapFor(c, one(l.b.known.bucket)) }
	}
	if !pay() {
		return l.withdraw(w, s, now, ours)
	}
	if !ours { // a listener has made something else of it, such as burning TNT
		return done
	}
	s = now
	l.moveIn(w, c.Stack)
	l.setWith(w.at, s, notify, func() {
		if e := l.entity(w.at); e != nil && e == w.inside {
			l.follow(e)
		} else {
			l.imprint(w.at, c.Stack, p)
		}
	})
	l.finishPlacing(w, s)
	return done
}

// finishPlacing adds what belongs to a block that has just been set with all that its item brings along, such as the other half of a door, and
// lets everybody around hear of it.
func (l *level) finishPlacing(c *placing, s state) {
	if now := l.get(c.at); l.kind(now) == l.kind(s) && l.kind(now).followed != nil {
		l.kind(now).followed(l, c.at, now, c)
	}
	var by being
	var deaf entity.ID // the client of a player has played the sound already
	if c.by != nil {
		by = c.by.Body()
		deaf = by.ID
	}
	l.ownSound(c.at, s, placeSound, deaf)
	l.noiseAt(noise.BlockPlace, c.at, by, s)
}

// marked changes a state the way the item wants it.
func (b *Blocks) marked(s state, by item.Stack) state {
	for name, v := range b.env.Items.Properties(by).All() {
		value, _ := v.(string)
		s, _ = b.data.BlockOf(s).With(s, name, value)
	}
	return s
}

// harmful are the classes of blocks that can spawn anything or run commands, so only operators may place them with data of their own.
var harmful = []string{"CommandBlock", "LecternBlock", "StandingSignBlock", "WallSignBlock", "CeilingHangingSignBlock", "WallHangingSignBlock", "SpawnerBlock", "TrialSpawnerBlock"}

// imprint gives a new block entity what its item carried. by is nil when no player has placed it.
func (l *level) imprint(p pos, s item.Stack, by Player) {
	if l.entity(p) == nil {
		return
	}
	bare := slices.Contains(harmful, l.b.table.Data.BlockOf(l.get(p)).Class) && (by == nil || !by.Master())
	more := l.b.env.Items.Imprint(s, l.entity(p).Type, bare)
	if more == nil {
		return
	}
	data := l.b.EntityData(l.Level, p)
	if words := more.Has(signSides[0]) || more.Has(signSides[1]); words && l.b.signItems() && !l.b.env.SignsAsk {
		data.PutBool(signRights, false)
	}
	for name, v := range more.All() {
		data.Put(name, v)
	}
	l.b.SetEntityData(l.Level, p, data)
}

// announcePlacing shows the new block to the listener as if it was there already with all that its item brings, but without any effect on the neighbours.
// now is the state in which the listener leaves it. ours is false when he has put something else there, which stays then.
func (l *level) announcePlacing(w *placing, s, old state, against pos, off bool) (now state, allowed, ours bool) {
	if _, ok := l.world.Set(w.at, s); !ok {
		return s, false, true
	}
	if l.kind(old).entity == nil {
		w.inside = l.furnish(w.at, s, w.stack, w.by)
	}
	var more []Change
	if t := l.b.table; l.kind(s).followed != nil && (t.Has(s, block.Half) || t.Has(s, block.Part)) {
		half := block.Next(w.at, l.otherHalf(s))
		more = []Change{{half, l.get(half)}}
	} else if l.isMossCarpet(s) {
		if top, ok := l.drape(w.at, s, l.halfOfThem); ok {
			w.climbs, more = top.State, []Change{{top.Pos, l.get(top.Pos)}}
		}
	}
	allowed = l.b.env.Listener.Placing(w.by, l.place(w.at, s), old, more, against, off)
	if now = l.get(w.at); now != s && (w.inside == nil || l.entity(w.at) != w.inside) {
		return now, allowed, false
	}
	w.inside = l.takeEntity(w.at)
	l.world.Set(w.at, old)
	return now, allowed, true
}

// shows lets plugins see what an item makes of a block as if the player had placed it, because that is how they hear of tilled soil and stripped logs.
// It is false when one of them refuses, or when something else is there afterwards.
func (l *level) shows(at pos, next state, c *Click, against pos) bool {
	if !l.hosts(c.By) { // others have heard of it before
		return false
	}
	old, ok := l.world.Set(at, next)
	if !ok {
		return false
	}
	allowed := l.b.env.Listener.Placing(c.By, l.place(at, next), old, nil, against, c.Off)
	if l.get(at) != next {
		return false
	}
	l.world.Set(at, old)
	return allowed && l.hosts(c.By)
}

// withdraw forgets a block that is not going to be there after all.
func (l *level) withdraw(w *placing, s, now state, ours bool) result {
	l.discard(w.inside, false)
	if old := l.get(w.at); ours && now != s && old != now { // the neighbours know of what the listener made of it
		l.world.Set(w.at, now)
		l.set(w.at, old, notify)
	}
	return refused
}

// furnish gives a block that is about to be placed its entity with what its item carries. It does not tick yet.
func (l *level) furnish(p pos, s state, from item.Stack, by Player) blockEntity {
	k := l.kind(s)
	if k.entity == nil {
		return nil
	}
	d := k.entity(l, p, s)
	if d == nil {
		return nil
	}
	e := l.attach(p, k.entityType, d)
	l.watch(e)
	l.imprint(p, from, by)
	return e
}

// moveIn puts the block entity that a listener has seen, and may have filled, where its block is going to be. When he has put another item into the
// hand, that one counts.
func (l *level) moveIn(w *placing, used item.Stack) {
	c := l.world.Column(w.at.Chunk())
	if w.inside == nil || c == nil {
		return
	}
	if !item.Same(used, w.stack) {
		l.discard(w.inside, false)
		return
	}
	c.PutEntity(w.inside)
	l.b.kept++
}

// attack lets a block react to a player who starts to dig it.
func (l *level) attack(p Player, at pos, s state) {
	if k := l.kind(s); k.attacked != nil {
		k.attacked(l, at, s, p)
	}
}

// Use handles the use of an item in the air: buckets, bottles and plants that float find their own target.
func (b *Blocks) Use(p Player, off bool) bool {
	l := b.of(p.Level())
	p = steady{p, p.Hand()}
	c := &Click{By: p, Off: off, Stack: p.Held(off)}
	if empty(c.Stack) || p.Spectator() || !l.useInAir(c) {
		return false
	}
	if b.data.Items[c.Stack.Item].Block == registry.None || b.data.Version.Data > lastOf263 { // before, plants that float do not count
		b.countUse(c)
	}
	return true
}

func (l *level) useInAir(c *Click) bool {
	b, k, p, off := l.b, &l.b.known, c.By, c.Off
	switch id := c.Stack.Item; {
	case id == k.bucket:
		return l.scoop(c)
	case id == k.waterBucket:
		return l.pour(c, k.water)
	case id == k.lavaBucket:
		return l.pour(c, k.lava)
	case b.data.InBucket(id) != registry.None:
		return l.pour(c, k.water)
	case id == k.bottle:
		return l.fillBottle(c)
	case b.data.Items[id].Block > 0 && b.kinds[b.data.Items[id].Block].is(floating):
		at, side, ok := l.aim(p, true)
		if !ok || !p.Fits(off, at) || !l.ends.Holds(at) { // the protection of the spawn does not stop such plants
			return false
		}
		c.Side = side
		return l.build(block.Next(at, geom.Up), c) == done
	}
	return false
}

// aim finds the block a player looks at. With fluids, their sources count as blocks too.
func (l *level) aim(p Player, fluids bool) (pos, face, bool) {
	from, way := p.Eyes(), block.Gazing(p.Body().Body.Rot)
	reach := p.Reach()
	to := geom.Vec3{X: from.X + way.X*reach, Y: from.Y + way.Y*reach, Z: from.Z + way.Z*reach}
	return l.trace(from, to, fluids)
}

// trace returns the first block on the way from one point to another, and the side that was hit.
func (l *level) trace(from, to geom.Vec3, fluids bool) (hit pos, side face, ok bool) {
	t := l.b.table
	block.Walk(from, to, func(p pos) bool {
		s := l.get(p)
		best := 2.0
		boxes := t.Outline(s, p)
		if fluids && t.Fluid(s).Source {
			boxes = append(boxes[:len(boxes):len(boxes)], block.Cube)
		}
		for _, box := range boxes {
			if at, f, in := block.Clip(block.Placed(box, p), from, to); in && at < best {
				best, side, hit, ok = at, f, p, true
			}
		}
		return !ok
	})
	return hit, side, ok
}

// scooped reports whether a bucket gets a fluid out of a block. Kelp and seagrass keep theirs.
func (l *level) scooped(s state) bool {
	t := l.b.table
	return t.Fluid(s).Source && (t.Has(s, block.Waterlogged) || l.kind(s).is(liquid|bubbles))
}

// hearsItself returns whom not to tell a sound, because its game plays it when it uses a bucket or a bottle: 0 for a dispenser.
func hearsItself(by Player) entity.ID {
	if by == nil {
		return 0
	}
	return by.Body().ID
}

// bucketful returns the bucket with what can be taken out of a block, its sound and what is left of the block.
func (l *level) bucketful(s state) (full, sound registry.ID, rest state, ok bool) {
	t, k, x := l.b.table, &l.b.known, &l.b.sounds
	switch {
	case l.kind(s).is(powderSnow):
		return k.snowBucket, x.BucketFillSnow, block.Air, true
	case !l.scooped(s):
		return 0, 0, s, false
	case t.Liquid(s) == block.Lava:
		return k.lavaBucket, x.BucketFillLava, block.Air, true
	case t.Is(s, block.Waterlogged):
		return k.waterBucket, x.BucketFill, t.Put(s, block.Waterlogged, false), true
	}
	return k.waterBucket, x.BucketFill, block.Air, true
}

func (l *level) scoop(c *Click) bool {
	at, side, ok := l.aim(c.By, true)
	if !ok || !c.By.Fits(c.Off, at) || !c.By.Allowed(at, block.Air) {
		return false
	}
	s := l.get(at)
	full, sound, rest, ok := l.bucketful(s)
	if !ok {
		return false
	}
	left := one(full)
	if !l.b.env.Listener.Filling(c.By, l.place(at, s), at, side, true, c.Off, &left) || l.get(at) != s || !l.swapFor(c, left) {
		l.b.correct(c.By, at)
		return false
	}
	l.set(at, rest, notify)
	if l.kind(s).is(powderSnow) {
		l.b.showBreak(l, at, s, 0)
	}
	l.sound(at, sound, 1, 1, hearsItself(c.By))
	l.noiseAt(noise.FluidPickup, at, c.By.Body(), 0)
	l.b.env.Feats.Tell(c.By.Body(), feat.Feat{Kind: "minecraft:filled_bucket", Item: one(full)})
	return true
}

func (l *level) pour(c *Click, fluid state) bool {
	at, side, ok := l.aim(c.By, false)
	if !ok || !c.By.Fits(c.Off, at) || !c.By.Touches(at) {
		return false
	}
	clicked, left := at, one(l.b.known.bucket)
	if l.b.table.Liquid(fluid) != block.Water || c.By.Sneaking() || !l.wettable(l.get(at), c.By) {
		at = block.Next(at, side)
	}
	s, ok := l.world.Get(at)
	if !ok || !l.inside(at) || !c.By.Puts(at, fluid) || !l.b.env.Listener.Filling(c.By, l.place(at, s), clicked, side, false, c.Off, &left) || l.get(at) != s {
		l.b.correct(c.By, at)
		return false
	}
	if !l.empty(at, fluid, &c.Stack, c.By, func() bool { return l.swapFor(c, left) }) {
		l.b.correct(c.By, at)
		return false
	}
	return true
}

// wettable reports whether water from a bucket gets into a block and leaves it there. Only creative players do that to barriers. by is nil for a
// dispenser.
func (l *level) wettable(s state, by Player) bool {
	t := l.b.table
	return t.Has(s, block.Waterlogged) && !(l.kind(s).is(slab) && t.Get(s, block.Type) == block.SlabDouble) && (by != nil && by.Creative() || l.b.data.BlockOf(s).Class != "BarrierBlock")
}

// empty lets everything out of a bucket: a fluid, and the being that swims in it. Some beings need no water. The bucket is the one that was paid.
func (l *level) empty(at pos, fluid state, bucket *item.Stack, by Player, costs price) bool {
	b, sound := l.b, registry.ID(0)
	kind := b.data.InBucket(bucket.Item)
	if kind != registry.None {
		sound = b.sounds.BucketEmptyFish
		switch b.data.Entities[kind].Class {
		case "Axolotl":
			sound = b.sounds.BucketEmptyAxolotl
		case "Tadpole":
			sound = b.sounds.BucketEmptyTadpole
		case "SulfurCube":
			if !b.table.Any(l.get(at), registry.Replaceable|registry.Air) || !costs.paid() {
				return false
			}
			l.sound(at, b.sounds.BucketEmptyCube, 1, 1, 0)
			b.env.Beings.Pour(l.Level, at, *bucket)
			return true
		}
	}
	if !l.pourInto(at, fluid, sound, by, costs) {
		return false
	}
	if kind != registry.None {
		b.env.Beings.Pour(l.Level, at, *bucket)
	}
	return true
}

// pourInto empties a bucket at a place. Water vanishes where it is too hot. sound is that of the bucket, 0 for the usual one.
// The fluid washes away all that is not solid, but no gate to or from the End.
func (l *level) pourInto(at pos, fluid state, own registry.ID, by Player, costs price) bool {
	t := l.b.table
	s := l.get(at)
	k, wet := l.kind(s), t.Liquid(fluid) == block.Water
	holds := wet && (k.is(waterPlant) || l.wettable(s, by))
	if l.world.Fixed || !holds && (t.Any(s, registry.Solid) || k.is(portal) && !l.b.is(s, l.b.known.portal)) || !costs.paid() {
		return false
	}
	if wet && l.hot(at) {
		l.sound(at, l.b.sounds.FireExtinguish, 0.5, 2.6, 0)
		l.happen(at, "PARTICLES_WATER_EVAPORATING", 0, 0)
		return true
	}
	switch {
	case holds && t.Liquid(s) == block.Water: // and has it already
	case holds:
		now := l.flooded(at, s)
		l.set(at, now, notify)
		l.wake(at, now)
	default:
		if !t.Any(s, registry.Air|registry.Liquid) {
			if l.destroy(at, true); l.get(at) != s && !t.Any(l.get(at), registry.Air|registry.Liquid) { // somebody has put something else there
				return false
			}
		}
		if !l.set(at, fluid, notify) && l.get(at) != fluid {
			return false
		}
	}
	sound, source := l.b.sounds.BucketEmptyLava, uint8(blockSounds)
	if own != 0 {
		sound, source = own, neutralSounds
	} else if wet {
		sound = l.b.sounds.BucketEmpty
	}
	l.soundFrom(source, block.Middle(at), sound, 1, 1, hearsItself(by))
	l.noiseAt(noise.FluidPlace, at, l.b.deed.by, 0)
	return true
}

func (l *level) fillBottle(c *Click) bool {
	at, _, ok := l.aim(c.By, true)
	if !ok || l.b.table.Liquid(l.get(at)) != block.Water || !c.By.Touches(at) {
		return false
	}
	if !l.swapFor(c, l.b.env.Items.Bottled()) {
		return false
	}
	l.sound(at, l.b.sounds.BottleFill, 1, 1, hearsItself(c.By))
	l.noiseAt(noise.FluidPickup, at, c.By.Body(), 0)
	return true
}

// kindle uses flint and steel or a fire charge.
func (l *level) kindle(at pos, c *Click) result {
	b, t := l.b, l.b.table
	s := l.get(at)
	spark := ByFlint
	if c.Stack.Item == b.known.fireCharge {
		spark = ByFireball
	}
	target, now := at, state(0)
	if k := l.kind(s); k.is(burnable) && !t.Is(s, block.Lit) && !t.Is(s, block.Waterlogged) {
		now = t.Put(s, block.Lit, true)
	} else {
		target = block.Next(at, c.Side)
		if !l.air(target) || !l.inside(target) && !l.sparksOut(target) {
			return passed
		}
		now = l.fireAt(target)
		if !l.portalFits(target, block.Right(block.Looking(c.By.Body().Body.Rot.Yaw))) && !l.kind(now).stands(l, target, now) {
			return passed
		}
	}
	if !c.By.Touches(at) || !c.By.Puts(target, now) {
		return refused
	}
	if !l.inside(target) {
		return l.sparks(target, spark, c)
	}
	old := l.get(target)
	if !b.env.Listener.Igniting(l.place(target, old), spark, c.By.Body(), at) || l.get(target) != old || !l.shows(target, now, c, at) {
		return refused
	}
	if spark == ByFireball && !l.spend(c) {
		return refused
	}
	l.strikes(target, spark, c.By)
	l.set(target, now, notify)
	if target != at {
		if spark == ByFlint { // is heard where it strikes, a fire charge where the fire is
			target = at
		}
		l.noiseAt(noise.BlockPlace, target, c.By.Body(), now)
	}
	if spark == ByFlint {
		l.wearOut(c, 1)
	}
	return done
}

// sparksOut reports whether a lighter works right above the world. It did before players were told that nothing burns there.
func (l *level) sparksOut(at pos) bool {
	return l.b.data.Version.Protocol < warnsOfFire && at.Y >= l.Dim.MinY+l.Dim.Height()
}

// sparks uses a lighter up where no fire can be.
func (l *level) sparks(at pos, spark Spark, c *Click) result {
	if spark == ByFireball && !l.spend(c) {
		return refused
	}
	if l.strikes(at, spark, c.By); spark == ByFlint {
		l.wearOut(c, 1)
	}
	return done
}

const hearsFlint = 779 // since this protocol the game of a player does not play the sound of its own flint and steel

// strikes plays the sound of a lighter.
func (l *level) strikes(at pos, spark Spark, by Player) {
	b := l.b
	if spark == ByFireball {
		l.sound(at, b.sounds.ChargeUse, 1, (b.rand.Float32()-b.rand.Float32())*0.2+1, 0)
		return
	}
	source, except := uint8(playerSounds), entity.ID(0)
	if b.data.Version.Protocol < hearsFlint {
		source, except = blockSounds, by.Body().ID
	}
	l.soundFrom(source, block.Middle(at), b.sounds.FlintUse, 1, b.rand.Float32()*0.4+0.8, except)
}

const mealSwings = 775 // first protocol whose clients do not foresee that bone meal works

// waves shows the arm of a player who does something that clients do not foresee. They tell no swing of their own then.
func (l *level) waves(c *Click) {
	who := c.By.Body()
	m := &out.Animation{ID: int32(who.ID), Code: out.SwingMain}
	if c.Off {
		m.Code = out.SwingOff
	}
	if c.By.Send(m); l.b.armsTold() {
		l.b.env.Audience.Nearby(l.Level, who.Body.Pos, farther, who.ID, m)
	}
}

// armsTold reports whether clients tell each swing of their arms.
func (b *Blocks) armsTold() bool { return slices.Contains(b.data.Packets["play.serverbound"], "swing") }

func (l *level) useBoneMeal(at pos, c *Click) result {
	by, several := feeder{c.By, c}, c.Stack.Count > 1
	defer l.b.hush()()
	if !l.fertilize(at, by) && !l.fertilizeWater(at, c.Side, by) {
		return passed
	}
	if !c.spent { // nothing grew this time
		l.spend(c)
	}
	if l.b.data.Version.Protocol >= mealSwings {
		l.waves(c)
	}
	if several && !c.By.Gone() { // the last one makes no noise
		who := c.By.Body()
		l.noise(noise.UseFinish, who.Body.Pos, who, 0)
	}
	return done
}

// fertilizeWater lets something grow in the water on a side of a block.
func (l *level) fertilizeWater(at pos, side face, by Player) bool {
	to := block.Next(at, side)
	if !l.b.table.Sturdy(l.get(at), side, block.Full) || !l.feedWater(to, side, by) {
		return false
	}
	l.happen(to, "PARTICLES_AND_SOUND_PLANT_GROWTH", 15, 0)
	return true
}

func (l *level) fertilize(at pos, by Player) bool {
	s := l.get(at)
	k := l.kind(s)
	if k.fertilize == nil || !k.fertilize(l, at, s, by) {
		return false
	}
	l.happen(at, "PARTICLES_AND_SOUND_PLANT_GROWTH", 15, 0)
	return true
}

// useFence ties what a player leads to a fence.
func useFence(l *level, p pos, _ state, c *Click) result {
	if l.b.env.Beings.Tie(c.By.Body(), p, c.Off) {
		return done
	}
	return passed
}
