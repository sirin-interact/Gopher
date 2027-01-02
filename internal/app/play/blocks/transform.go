package blocks

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	honeycombs  = "honeycomb" // the Transformer of honeycombs
	insideFace  = "clicked_face"
	newTools    = 777  // the protocol of 26.3, since which files tell what tools do to blocks
	lastOf263   = 5023 // the version of its data
	shearsFirst = 779  // since this protocol shears cut the tips of vines before they do anything else to them
)

// others are the items that do something of their own to blocks. They change none by their Transformer, even where they do nothing.
var others = [...]key.Key{
	"minecraft:flint_and_steel", "minecraft:fire_charge", "minecraft:bone_meal", "minecraft:honeycomb", "minecraft:armor_stand", "minecraft:firework_rocket",
	"minecraft:painting", "minecraft:item_frame", "minecraft:glow_item_frame", "minecraft:ender_eye", "minecraft:lead", "minecraft:brush", "minecraft:end_crystal",
	"minecraft:debug_stick", "minecraft:potion", "minecraft:splash_potion", "minecraft:lingering_potion", "minecraft:lily_pad", "minecraft:frogspawn",
}

// learnTransforms makes the tables of the version work like files, and finds the items that never use these.
func (b *Blocks) learnTransforms() {
	b.transforms = map[string][]Transform{}
	waxes := b.data.LevelEvents["PARTICLES_WAX_ON"]
	for _, one := range b.data.Transforms {
		t := &one
		if t.Sound == registry.None && t.LevelEvent.Number != 0 && t.LevelEvent == waxes {
			t.Sound = b.sounds.Wax // a part of the particles up to 26.2
		}
		b.transforms[t.Tool] = append(b.transforms[t.Tool], Transform{t, func(_ *Blocks, l *tick.Level, at pos) (state, bool) {
			lvl := b.of(l)
			s := lvl.get(at)
			to, ok := t.Change(b.table.Block(s))
			switch {
			case !ok || to.NeedsAirAbove && !lvl.air(block.Next(at, geom.Up)):
				return block.Air, false
			case to.KeepProperties:
				return b.table.Copy(s, to.To), true
			}
			return to.To, true
		}})
	}
	b.ownUse = make([]bool, len(b.data.Items))
	for i := range b.data.Items {
		name := string(b.data.Items[i].Key)
		b.ownUse[i] = strings.HasSuffix(name, "minecart") || strings.HasSuffix(name, "_spawn_egg") || strings.HasSuffix(name, "_cushion")
	}
	for _, name := range others {
		if id := b.data.ID("minecraft:item", name); id != registry.None {
			b.ownUse[id] = true
		}
	}
}

// changes returns what the items with a Transformer do to blocks.
func (b *Blocks) changes(name string) []Transform {
	if name == "" {
		return nil
	}
	if list, ok := b.env.Items.Transforms(key.Key(name)); ok {
		return list
	}
	return b.transforms[strings.TrimPrefix(name, "minecraft:")]
}

// tooled returns what an item in the hand does to the block at a place.
func (l *level) tooled(at pos, s item.Stack) []Transform {
	k := &l.b.known
	if s.Item == k.honeycomb {
		return l.b.transforms[honeycombs] // files count for dispensers only
	}
	name := l.b.env.Items.Transformer(s)
	if name == "" || l.b.ownUse[s.Item] {
		return nil
	}
	b := l.b.data.BlockOf(l.get(at))
	if s.Item == k.compass && b.Key == "minecraft:lodestone" || s.Item == k.chart && strings.HasSuffix(b.Class, "BannerBlock") {
		return nil
	}
	return l.b.changes(name)
}

// shielded reports whether what blocks attacks in the off hand goes before a change by the item in the other one. Up to 26.2 only axes let it.
func (l *level) shielded(c *Click) bool {
	b := l.b
	return !c.Off && !c.By.Sneaking() && c.Stack.Item != b.known.honeycomb && (b.data.Version.Protocol >= newTools || b.isTool(c.Stack.Item, "axes")) &&
		b.env.Items.Parries(c.By.Held(true))
}

// isTool reports whether an item is in one of the tags of tools.
func (b *Blocks) isTool(id registry.ID, tag string) bool {
	return id > 0 && b.data.Tagged("minecraft:item", key.MC(tag), id)
}

// chosen finds the first change that works for the block at a place and the side from which it is used.
func (l *level) chosen(list []Transform, at pos, side face) (*Transform, state) {
	for i := range list {
		if t := &list[i]; t.ForbiddenFaces>>side&1 == 0 {
			if next, ok := t.Becomes(l.b, l.Level, at); ok {
				return t, next
			}
		}
	}
	return nil, block.Air
}

// transform changes a block with the item in the hand.
func (l *level) transform(at pos, c *Click, list []Transform) result {
	s := l.get(at)
	t, next := l.chosen(list, at, c.Side)
	if t == nil {
		return passed
	}
	if !c.By.Allowed(at, next) {
		return refused
	}
	if l.b.table.Block(next) != l.b.table.Block(s) { // as on Paper, nobody hears of a campfire that a shovel puts out
		tells := l.b.data.Version.Protocol >= newTools || !l.b.isTool(c.Stack.Item, "hoes") // and up to 26.2 a hoe only places the new soil
		if tells && !l.b.env.Listener.Touching(c.By.Body(), l.place(at, s), next) || l.get(at) != s || !l.shows(at, next, c, at) {
			return refused
		}
	}
	wears := l.b.env.Items.StackSize(c.Stack) == 1
	if !wears && t.ConsumesItem && !l.spend(c) {
		return refused
	}
	l.turnInto(at, next, t, c.Stack, c.Side, c.By.Body())
	if wears {
		l.wearOut(c, t.Damage)
	}
	return done
}

// turnInto lets a block become another one, with all that others notice of it. by did it, or is nil for a dispenser.
func (l *level) turnInto(at pos, next state, t *Transform, tool item.Stack, side face, by being) {
	s := l.get(at)
	var drops []item.Stack
	if t.Loot == tilledRoots && l.b.data.Version.Protocol < newTools {
		drops = append(l.b.takeDrops(), one(l.b.known.roots))
	} else if t.Loot != "" && l.b.env.Spoils != nil {
		drops = l.b.env.Spoils.Roll(l.Level, l.b.takeDrops(), t.Loot, &Broken{Pos: at, State: s, Entity: l.entity(at), Tool: tool, By: by})
	}
	how := change(0)
	if t.UpdateNeighbors {
		how, next = notify, l.settle(at, next)
	}
	if l.kind(s).is(copperChest) && t.BothHalves {
		l.transformHalf(at, s, next, how)
	}
	l.set(at, next, how)
	hears := entity.ID(0)
	if by != nil {
		hears = by.ID
	}
	l.hear(block.Middle(at), t.Sound, t.SoundName, t.SoundRange, 1, 1, hears)
	if t.LevelEvent.Number != 0 {
		l.showEvent(at, t.LevelEvent, 0, hears)
	}
	if t.Drop != insideFace {
		l.scatter(at, drops)
		return
	}
	l.popOut(at, side, drops, l.b.env.Beings.Throw)
}

func (l *level) transformHalf(at pos, s, to state, how change) {
	t := l.b.table
	if t.Get(s, block.Type) == block.ChestSingle || !l.kind(to).is(copperChest) {
		return
	}
	half := block.Next(at, l.joinedAt(s))
	if other := l.get(half); l.sameChest(s, other) {
		l.set(half, t.Copy(other, to), how|rigid)
	}
}

const (
	outOfFace   = 0.125                        // half of an item
	tilledRoots = "minecraft:till/rooted_dirt" // a table that only the versions with newTools have
)

// popOut drops the stacks in front of a side of a block and takes the buffer back.
func (l *level) popOut(p pos, side face, drops []item.Stack, throw func(l *tick.Level, at, speed geom.Vec3, s item.Stack)) {
	for _, s := range drops {
		if !empty(s) && l.flag("minecraft:block_drops") {
			at, speed := l.leaving(p, side)
			throw(l.Level, at, speed, s)
		}
	}
	l.b.returnDrops(drops)
}

// leaving returns where something comes out of a side of a block, and how fast.
func (l *level) leaving(p pos, side face) (at, speed geom.Vec3) {
	r := l.b.rand
	at, way := block.Middle(p), block.Toward(side)
	speed = geom.Vec3{X: r.Float64()*0.2 - 0.1, Y: r.Float64() * 0.1, Z: r.Float64()*0.2 - 0.1}
	place := func(at *float64, way float64) {
		if way == 0 {
			*at += r.Float64()*0.5 - 0.25
		} else {
			*at += way * (0.5 + outOfFace)
		}
	}
	place(&at.X, way.X)
	place(&at.Y, way.Y)
	place(&at.Z, way.Z)
	at.Y -= outOfFace
	switch {
	case way.X != 0:
		speed.X = way.X * 0.1
	case way.Z != 0:
		speed.Z = way.Z * 0.1
	default:
		speed.Y = 0.1 + way.Y*0.1
	}
	return at, speed
}

// hear plays a sound that may be known only by its name.
func (l *level) hear(at geom.Vec3, id registry.ID, name key.Key, far, volume, pitch float32, except entity.ID) {
	if id != registry.None || name == "" {
		l.soundAt(at, id, volume, pitch, except)
		return
	}
	m := &l.b.messages.sound
	*m = out.Sound{ID: registry.None, Name: name, Range: -1, Source: blockSounds, At: at, Entity: -1, Volume: volume, Pitch: pitch, Seed: l.b.rand.Int64()}
	reach := near * float64(max(volume, 1))
	if far > 0 {
		m.Range, reach = far, float64(far)
	}
	l.b.env.Audience.Nearby(l.Level, at, reach, except, m)
}
