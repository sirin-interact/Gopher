package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type blockEntity = *world.BlockEntity

// entityData is what a block entity knows. Save writes it into the saved form, next to everything nobody models.
type entityData interface {
	Save(into *nbt.Compound)
}

// ensureEntity gives the block at p its block entity.
func (l *level) ensureEntity(p pos, s state) {
	k := l.kind(s)
	if e := l.entity(p); e != nil && e.Type == k.entityType {
		return
	}
	if d := k.entity(l, p, s); d != nil {
		l.adoptData(p, k.entityType, d)
	}
}

func (l *level) adoptData(p pos, kind registry.ID, d entityData) {
	if e := l.attach(p, kind, d); e != nil {
		l.follow(e)
	}
}

// attach makes a block entity that does nothing yet. It is nil where no chunk is loaded.
func (l *level) attach(p pos, kind registry.ID, d entityData) blockEntity {
	c := l.world.Column(p.Chunk())
	if c == nil {
		return nil
	}
	e := &world.BlockEntity{Type: kind, Pos: p, Data: d}
	if plain, ok := d.(*plainData); ok {
		plain.of = e
	}
	c.PutEntity(e)
	return e
}

// follow lets a block entity tick when its block has something to do for it.
func (l *level) follow(e blockEntity) {
	l.wakeAt(e.Pos)
	l.watch(e)
	k := l.kind(l.get(e.Pos))
	l.hearsAt(e, k)
	if k.run != nil {
		t := &ticker{at: e.Pos, entity: e, slot: len(l.tickers)}
		l.tickers = append(l.tickers, t)
		l.turns.add(t)
	}
}

func (l *level) watch(e blockEntity) {
	if d, ok := e.Data.(*Storage); ok {
		d.of, d.shown = e, l.kind(l.get(e.Pos)).shown
		d.Inventory.Watch(func(slot int) {
			l.touched(e.Pos)
			if s := l.get(e.Pos); l.kind(s).stored != nil {
				l.kind(s).stored(l, e.Pos, s, slot)
			}
		})
	}
}

func (l *level) dropEntity(p pos) { l.discard(l.takeEntity(p), true) }

// vacate is dropEntity for a block that is about to get another state, which may be one of the same block.
func (l *level) vacate(p pos, next state) {
	l.discard(l.takeEntity(p), loses(l.kind(l.get(p)), l.kind(next)))
}

// takeEntity takes a block entity out of the world with all that it holds. It returns nil without one.
func (l *level) takeEntity(p pos) blockEntity {
	c := l.world.Column(p.Chunk())
	if c == nil {
		return nil
	}
	delete(l.lids, p)
	delete(l.pens, p)
	e := c.RemoveEntity(p)
	if e != nil {
		l.b.kept++
		l.wakeAt(p)
	}
	return e
}

// discard lets nobody use a block entity any more that was taken out of the world. goes tells that its block goes as well.
func (l *level) discard(e blockEntity, goes bool) {
	if e == nil {
		return
	}
	if d, ok := e.Data.(*Storage); ok {
		if d.song() != registry.None || goes && d.jukebox() != nil {
			l.happen(e.Pos, "SOUND_STOP_JUKEBOX_SONG", 0, 0)
		}
		d.Inventory.Watch(nil)
		d.Inventory.Abandon()
	}
}

// adopt turns the saved form of a block entity into what its block works with.
func (l *level) adopt(e blockEntity) {
	s := l.get(e.Pos)
	k := l.kind(s)
	if k.entity == nil || k.entityType != e.Type {
		return
	}
	saved := e.Extra
	if saved == nil {
		saved = nbt.NewCompound()
	}
	if k.read != nil {
		e.Data = k.read(l.b, saved)
	} else {
		e.Data = k.plain(e)
	}
	l.follow(e)
}

// changed has the chunk of a place written with the next save.
func (l *level) changed(p pos) {
	if c := l.world.Column(p.Chunk()); c != nil {
		c.Dirty = true
	}
}

// touched marks the chunk of a block entity as changed and lets comparators look again, also those at the other half
// of a double chest.
func (l *level) touched(p pos) {
	l.wakeAt(p)
	l.changed(p)
	s := l.get(p)
	first, second, double := l.halves(p, s)
	l.measured(first, l.b.table.Block(s))
	if double {
		l.measured(second, l.b.table.Block(s))
	}
}

// refresh shows the new data of a block entity to everybody who has the chunk.
func (l *level) refresh(p pos) {
	e := l.entity(p)
	if e == nil {
		return
	}
	c := l.world.Column(p.Chunk())
	c.Dirty = true
	c.Rev++ // or the chunk would be sent with the old data
	if c.Changed(p) {
		return // clients get the data right behind the block, and could do nothing with it before
	}
	d, ok := e.Data.(interface{ ClientData() *nbt.Compound })
	if !ok {
		return
	}
	if shown := d.ClientData(); shown != nil {
		m := &l.b.messages.data
		*m = out.BlockEntityData{Pos: p, Type: e.Type, Data: shown}
		l.b.env.Audience.Chunk(l.Level, p.Chunk(), m)
	}
}

// plainData belongs to block entities without behaviour. Their data stays as it is.
type plainData struct {
	of    blockEntity
	shown bool
	bare  bool // clients may hear of it without any data
}

func (k *kind) plain(of blockEntity) *plainData {
	return &plainData{of: of, shown: k.shown, bare: k.bare}
}

func plainEntity(l *level, _ pos, s state) entityData { return l.kind(s).plain(nil) }

// shownClasses are the blocks that clients draw with the data of their entity. All others keep it to themselves, such as
// the commands in command blocks.
var shownClasses = []string{
	"BannerBlock", "WallBannerBlock", "BeaconBlock", "BedBlock", "BrushableBlock", "CampfireBlock", "ConduitBlock", "CopperGolemStatueBlock", "WeatheringCopperGolemStatueBlock",
	"CreakingHeartBlock", "DecoratedPotBlock", "EndGatewayBlock", "JigsawBlock", "PiglinWallSkullBlock", "PlayerHeadBlock", "PlayerWallHeadBlock", "ShelfBlock", "SkullBlock",
	"SpawnerBlock", "StructureBlock", "TrialSpawnerBlock", "VaultBlock", "WallSkullBlock", "WitherSkullBlock", "WitherWallSkullBlock",
}

func (d *plainData) Save(*nbt.Compound) {}

// hidden are the keys that say more than a client should know, or nothing to it.
var hidden = [...]string{"id", "x", "y", "z", "keepPacked", "LootTable", "LootTableSeed", loot.SavedRefill, "lock", "components", "server_data", "SpawnPotentials"}

func (d *plainData) ClientData() *nbt.Compound {
	if !d.shown || d.of == nil || d.of.Extra == nil {
		return nil
	}
	return visible(d.of.Extra)
}

// Shown reports whether clients hear of a new block that has no data yet.
func (d *plainData) Shown() bool { return d.bare }

func visible(saved *nbt.Compound) *nbt.Compound {
	c := nbt.NewCompound()
	for name, v := range saved.All() {
		if !slices.Contains(hidden[:], name) {
			c.Put(name, v)
		}
	}
	if c.Len() == 0 {
		return nil
	}
	return c
}

// signalData is the output of a comparator.
type signalData struct{ power int32 }

func newSignal(l *level, _ pos, _ state) entityData {
	l.b.kept++
	return &signalData{}
}

func (d *signalData) Save(into *nbt.Compound) { into.Put("OutputSignal", d.power) }

func readSignal(b *Blocks, c *nbt.Compound) entityData {
	b.kept++
	n, _ := c.Int32("OutputSignal")
	return &signalData{min(max(n, 0), fullPower)}
}

// named are the keys in the data of blocks that hold a name, or something with such keys in it.
var named = [...]string{"LootTable", "note_block_sound", "primary_effect", "secondary_effect", "SpawnData", "SpawnPotentials", "spawn_data", "spawn_potentials", "data", "equipment", "loot_table",
	"normal_config", "ominous_config", "loot_tables_to_eject", "config", "override_loot_table_to_display", "patterns", "pattern"}

// spell writes names in full that a command has left without their namespace, and leaves out what can be none. Of the beings in spawners
// that is only the kind: what rides on them or what they carry stays as it is.
func spell(c *nbt.Compound) {
	for _, where := range named {
		switch v, _ := c.Get(where); v := v.(type) {
		case string:
			spellOut(c, where, v)
		case *nbt.Compound:
			spell(v)
		case *nbt.List:
			for _, x := range v.Items {
				if inner, ok := x.(*nbt.Compound); ok {
					spell(inner)
				}
			}
		}
	}
	if being, ok := c.Compound("entity"); ok {
		if name, ok := being.String("id"); ok {
			spellOut(being, "id", name)
		}
	}
}

func spellOut(c *nbt.Compound, where, name string) {
	if full := key.Full(name); full.Valid() {
		c.Put(where, string(full))
	} else {
		c.Delete(where)
	}
}

// fillIn puts names, scores and data into the texts of a block entity that has got new ones.
func (l *level) fillIn(p pos, e blockEntity) {
	at, env := l.place(p, l.get(p)), &l.b.env
	switch d := e.Data.(type) {
	case *signData:
		if env.Texts != nil && (d.rights || !l.b.signItems()) {
			for _, side := range d.sides {
				for _, name := range [...]string{"messages", "filtered_messages"} {
					if lines, ok := side.List(name); ok {
						side.Put(name, uniform(lines.Items, func(line any) any { return env.Texts(at, line) }))
					}
				}
			}
		}
	case *Storage:
		if env.Books == nil || !l.b.table.Has(at.State, block.HasBook) || d.Machine == nil || empty(d.Inventory.Get(0)) {
			return
		}
		book := d.Inventory.Get(0)
		if filled := env.Books(at, book); !item.Equal(filled, book) {
			saved := nbt.NewCompound()
			d.Save(saved)
			page, _ := saved.Int32("Page")
			d.Inventory.Set(0, filled) // which opens another book at its first page
			d.Save(saved)
			d.Machine.Read(saved.Put("Page", page))
		}
	}
}

func newMoving(l *level, _ pos, _ state) entityData { return &movingData{table: l.b.table} }

// shortStates is the data version from which on saved states are written as id and properties.
const shortStates = 5006

// readState reads both spellings of a state that versions use.
func readState(t *block.Table, c *nbt.Compound, name string) state {
	v, _ := c.Get(name)
	if text, ok := v.(string); ok {
		s, _ := t.Find(key.Full(text))
		return s
	}
	saved, ok := v.(*nbt.Compound)
	if !ok {
		return block.Air
	}
	id, ok := saved.String("Name")
	if !ok {
		id, _ = saved.String("id")
	}
	s, ok := t.Find(key.Full(id))
	if !ok {
		return block.Air
	}
	props, ok := saved.Compound("Properties")
	if !ok {
		props, _ = saved.Compound("properties")
	}
	if props != nil {
		info := &t.Data.Blocks[t.Block(s)]
		for name, v := range props.All() {
			if word, ok := v.(string); ok {
				s, _ = info.With(s, name, word)
			}
		}
	}
	return s
}

// EntityData returns the saved form of the block entity at a place, or nil.
func (b *Blocks) EntityData(l *tick.Level, at geom.BlockPos) *nbt.Compound {
	return SavedEntity(b.of(l).entity(at))
}

// SavedEntity returns what a block entity knows in its saved form, or nil without one. Its place is not part of it.
func SavedEntity(e *world.BlockEntity) *nbt.Compound {
	if e == nil {
		return nil
	}
	c := nbt.NewCompound()
	if e.Extra != nil {
		c = e.Extra.Clone()
	}
	if d, ok := e.Data.(entityData); ok {
		d.Save(c)
	}
	return c
}

// SetEntityData replaces what the block entity at a place knows. A record that is gone from it goes from the block, too.
func (b *Blocks) SetEntityData(l *tick.Level, at geom.BlockPos, data *nbt.Compound) bool {
	lvl := b.of(l)
	data = lvl.penned(at, data)
	d := lvl.peek(at)
	held := d != nil && b.table.Has(lvl.get(at), block.HasRecord) && (d.fired || d.Machine != nil && d.Machine.Working() != 0)
	if !lvl.describe(at, data) {
		return false
	}
	if held {
		d.fired = true
	}
	return true
}

// describe replaces the data as commands do, after which a block goes on showing the book or record it had.
func (l *level) describe(at pos, data *nbt.Compound) bool {
	e := l.entity(at)
	if e == nil {
		return false
	}
	before := e.Data
	d, _ := before.(*Storage)
	ran, _ := before.(*commandData)
	song := d.song()
	e.Extra = data.Clone()
	spell(e.Extra)
	switch k := l.kind(l.get(at)); {
	case k.is(hive):
		l.b.readBees(e.Extra)
		e.Data = k.plain(e)
	case d != nil: // stays, because plugins hold it and players look into it
		d.read(e.Extra)
	case k.read != nil:
		e.Data = k.read(l.b, e.Extra)
	default:
		e.Data = k.plain(e)
	}
	l.fillIn(at, e)
	switch now := e.Data.(type) { // what the block works out for itself
	case *conduit:
		if was, ok := before.(*conduit); ok {
			now.awake, now.loaded, now.murmurs, now.frame = was.awake, was.loaded, was.murmurs, was.frame
		}
	case *beacon:
		if was, ok := before.(*beacon); ok {
			now.levels = was.levels
		}
	case *catalyst:
		l.seethe(at, e, now)
	case *sculk:
		if was, ok := before.(*sculk); ok { // stays, because what it hears is on its way to it
			was.frequency, was.warning, was.reach = now.frequency, now.warning, now.reach
			e.Data = was
		}
		if x := l.earAt(at); x != nil {
			x.stretch(e.Data.(*sculk), l.kind(l.get(at)))
		}
	}
	if d, ok := e.Data.(*commandData); ok && d.always && !d.powered && !(ran != nil && ran.always) {
		l.startCommand(at, l.get(at), d)
	}
	l.watch(e)
	l.refresh(at)
	l.touched(at)
	l.songChanged(at, song)
	return true
}
