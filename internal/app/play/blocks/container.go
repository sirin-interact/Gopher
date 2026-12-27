package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Inventory holds stacks. The inventory package implements it.
type Inventory interface {
	Len() int
	Get(i int) item.Stack
	Set(i int, s item.Stack)
	// Watch calls f after every change.
	Watch(f func(slot int))
	Read(*nbt.List)
	Write() *nbt.List
}

// Port is a slot that hoppers reach from one side of a container.
type Port struct {
	Inventory Inventory
	Index     int
	Takes     func(item.Stack) bool // nil for everything
	Gives     func(item.Stack) bool
}

// Machine is a furnace or a brewing stand.
type Machine interface {
	Inventory() Inventory
	// Tick works for one tick.
	Tick() Work
	// Working says how the block shows it: 1 for a burning furnace, one bit per bottle for a brewing stand.
	Working() int
	Reach(side geom.Face) []Port
	Read(*nbt.Compound)
	Write(*nbt.Compound)
}

// Work is what a machine did in one tick.
type Work struct {
	Changed bool
	Spill   item.Stack // has no room in the machine
	Event   string     // name of a level event, or empty
}

// Goods makes what containers hold.
type Goods interface {
	Inventory(slots int) Inventory
	// Machine makes the furnace or brewing stand of a block class.
	Machine(class string) Machine
	Same(a, b item.Stack) bool
	// Fill puts the content of a loot table into a container that nobody has opened yet.
	Fill(at Place, table key.Key, seed int64, into Inventory)
}

// Storage is the block entity data of everything that holds stacks.
type Storage struct {
	Inventory Inventory
	Machine   Machine // nil for plain containers

	table    key.Key // loot that waits for the first look
	seed     int64
	viewers  int
	cooldown int32 // of a hopper
	ticked   int64
}

var slotsOf = map[string]int{
	"ChestBlock": 27, "TrappedChestBlock": 27, "CopperChestBlock": 27, "WeatheringCopperChestBlock": 27, "BarrelBlock": 27, "ShulkerBoxBlock": 27,
	"DispenserBlock": 9, "DropperBlock": 9, "HopperBlock": 5,
}

func (b *Blocks) newStorage(class string) *Storage {
	if b.env.Goods == nil {
		return nil
	}
	if n := slotsOf[class]; n > 0 {
		return &Storage{Inventory: b.env.Goods.Inventory(n)}
	}
	m := b.env.Goods.Machine(class)
	if m == nil {
		return nil
	}
	return &Storage{Inventory: m.Inventory(), Machine: m}
}

func storageOf(class string) (func(*level, pos, state) entityData, func(*Blocks, *nbt.Compound) entityData) {
	fresh := func(l *level, _ pos, _ state) entityData {
		if d := l.b.newStorage(class); d != nil {
			return d
		}
		return &plainData{}
	}
	read := func(b *Blocks, saved *nbt.Compound) entityData {
		d := b.newStorage(class)
		if d == nil {
			return &plainData{}
		}
		if d.Machine != nil {
			d.Machine.Read(saved)
			return d
		}
		items, _ := saved.List("Items")
		d.Inventory.Read(items)
		if table, ok := saved.String("LootTable"); ok {
			d.table = key.Key(table)
			d.seed, _ = saved.Int64("LootTableSeed")
		}
		d.cooldown, _ = saved.Int32("TransferCooldown")
		return d
	}
	return fresh, read
}

func (d *Storage) Save(into *nbt.Compound) {
	if d.Machine != nil {
		d.Machine.Write(into)
		return
	}
	if d.table != "" {
		into.Put("LootTable", string(d.table)).Put("LootTableSeed", d.seed)
		return
	}
	into.Put("Items", d.Inventory.Write())
	if d.Inventory.Len() == slotsOf["HopperBlock"] {
		into.Put("TransferCooldown", d.cooldown)
	}
}

// storing gives a behaviour what all containers have.
func storing(class string, b behavior) behavior {
	b.entity, b.read = storageOf(class)
	b.measure = fullness
	if b.emptied == nil {
		b.emptied = spill
	}
	if b.use == nil {
		b.use = openStorage
	}
	return b
}

// storageAt returns the content of a container, after its loot was laid out.
func (l *level) storageAt(p pos) *Storage {
	e := l.entity(p)
	if e == nil {
		return nil
	}
	d, ok := e.Data.(*Storage)
	if !ok {
		return nil
	}
	if d.table != "" {
		table := d.table
		d.table = ""
		if e.Extra != nil {
			e.Extra.Delete("LootTable")
			e.Extra.Delete("LootTableSeed")
		}
		l.b.env.Goods.Fill(l.place(p, l.get(p)), table, d.seed, d.Inventory)
	}
	return d
}

// spill drops everything a broken container holds.
func spill(l *level, p pos, _ state) {
	d := l.storageAt(p)
	if d == nil {
		return
	}
	for i := range d.Inventory.Len() {
		if s := d.Inventory.Get(i); !empty(s) {
			d.Inventory.Set(i, item.Stack{})
			l.b.env.Beings.Pop(l.Level, p, s)
		}
	}
	l.measured(p, l.b.table.Block(l.get(p)))
}

// halves returns the two parts of a double chest, the one of the first rows first.
func (l *level) halves(p pos, s state) (first, second pos, double bool) {
	t := l.b.table
	kind := t.Get(s, block.Type)
	if !l.kind(s).is(chest) || kind == block.ChestSingle {
		return p, pos{}, false
	}
	other := block.Next(p, l.joinedAt(s))
	if there := l.get(other); !l.kind(there).is(chest) || !l.sameChest(s, there) || t.Get(there, block.Type) == kind || t.Get(there, block.Type) == block.ChestSingle {
		return p, pos{}, false
	}
	if kind == block.ChestRight {
		return p, other, true
	}
	return other, p, true
}

func fullness(l *level, p pos, s state) int {
	first, second, double := l.halves(p, s)
	slots, filled, any := 0, float32(0), false
	count := func(d *Storage) {
		if d == nil {
			return
		}
		slots += d.Inventory.Len()
		for i := range d.Inventory.Len() {
			if st := d.Inventory.Get(i); !empty(st) {
				filled += float32(st.Count) / float32(max(l.b.env.Items.StackSize(st), 1))
				any = true
			}
		}
	}
	count(l.storageAt(first))
	if double {
		count(l.storageAt(second))
	}
	if !any || slots == 0 {
		return 0
	}
	return 1 + int(filled/float32(slots)*14)
}

// lidBlocked reports whether something above keeps a chest shut.
func (l *level) lidBlocked(p pos) bool {
	return l.b.table.Any(l.get(block.Next(p, geom.Up)), registry.Conducts)
}

func openStorage(l *level, p pos, s state, c *Click) result {
	first, second, double := l.halves(p, s)
	if l.kind(s).is(chest) && (l.lidBlocked(first) || double && l.lidBlocked(second)) {
		return done
	}
	w := Window{Kind: Container}
	if d := l.storageAt(first); d == nil {
		return passed
	}
	w.Entities[0] = l.entity(first)
	if double && l.storageAt(second) != nil {
		w.Entities[1] = l.entity(second)
	}
	c.By.Open(l.place(p, s), w)
	return done
}

// Opened counts the players who look into a container, so that its lid moves. The caller tells when a window that was
// shown by Player.Open was really opened, and calls Closed for every one of them.
func (b *Blocks) Opened(l *tick.Level, at geom.BlockPos) { b.of(l).look(at, 1) }
func (b *Blocks) Closed(l *tick.Level, at geom.BlockPos) { b.of(l).look(at, -1) }

func (l *level) look(p pos, by int) {
	s := l.get(p)
	first, second, double := l.halves(p, s)
	for _, at := range [2]pos{first, second} {
		if at == second && !double {
			break
		}
		if d := l.storageAt(at); d != nil {
			l.moveLid(at, l.get(at), d, by, at == first)
		}
	}
}

func (l *level) moveLid(p pos, s state, d *Storage, by int, loud bool) {
	was := d.viewers
	d.viewers = max(0, d.viewers+by)
	k := l.kind(s)
	x := &l.b.sounds
	open, shut := x.ChestOpen, x.ChestClose
	switch {
	case k.is(shulkerBox):
		open, shut = x.ShulkerOpen, x.ShulkerClose
	case l.b.table.Has(s, block.Open):
		open, shut = x.BarrelOpen, x.BarrelClose
	case !k.is(chest):
		return
	}
	if k.lidOpen != registry.None {
		open, shut = k.lidOpen, k.lidShut
	}
	if (was == 0) != (d.viewers == 0) {
		sound := shut
		if d.viewers > 0 {
			sound = open
		}
		if loud {
			l.sound(p, sound, 0.5, l.b.rand.Float32()*0.1+0.9, 0)
		}
		if l.b.table.Has(s, block.Open) {
			l.set(p, l.b.table.Put(s, block.Open, d.viewers > 0), notify)
		}
	}
	if !l.b.table.Has(s, block.Open) {
		l.announce(p, s, 1, uint8(min(d.viewers, 255)))
	}
	if k.power != nil && was != d.viewers {
		aroundWithBelow(l, p, s)
	}
}

func trappedPower(l *level, p pos, _ state, _ face) int {
	if e := l.entity(p); e != nil {
		if d, ok := e.Data.(*Storage); ok {
			return min(d.viewers, fullPower)
		}
	}
	return 0
}

func trappedStrong(l *level, p pos, s state, side face) int {
	if side == geom.Down {
		return trappedPower(l, p, s, side)
	}
	return 0
}

// runMachine lets a furnace or brewing stand work, and shows it.
func runMachine(l *level, p pos, s state, e blockEntity) {
	d, ok := e.Data.(*Storage)
	if !ok || d.Machine == nil {
		return
	}
	work := d.Machine.Tick()
	if c := l.world.Column(p.Chunk()); work.Changed && c != nil {
		c.Dirty = true
	}
	if !empty(work.Spill) {
		l.b.env.Beings.Pop(l.Level, p, work.Spill)
	}
	if work.Event != "" {
		l.happen(p, work.Event, 0, 0)
	}
	t, now := l.b.table, d.Machine.Working()
	next := t.Put(s, block.Lit, now&1 != 0)
	if t.Has(s, block.HasBottle0) {
		for i := range 3 {
			next = t.Put(next, block.HasBottle0+block.Property(i), now>>i&1 != 0)
		}
	}
	if next != s {
		l.set(p, next, notify)
	}
}

// ports adds the slots that a container offers at a side to list.
func (l *level) ports(list []Port, p pos, side face) []Port {
	s := l.get(p)
	if l.kind(s).is(composter) {
		return l.composterPorts(list, p, side)
	}
	first, second, double := l.halves(p, s)
	d := l.storageAt(first)
	if d == nil {
		return list
	}
	if d.Machine != nil {
		return append(list, d.Machine.Reach(side)...)
	}
	list = allPorts(list, d.Inventory)
	if double {
		if d := l.storageAt(second); d != nil {
			list = allPorts(list, d.Inventory)
		}
	}
	return list
}

func allPorts(list []Port, v Inventory) []Port {
	for i := range v.Len() {
		list = append(list, Port{Inventory: v, Index: i})
	}
	return list
}

// insert puts one item into the first port that takes it.
func (l *level) insert(to []Port, s item.Stack) bool {
	for _, port := range to {
		if port.Takes != nil && !port.Takes(s) {
			continue
		}
		there := port.Inventory.Get(port.Index)
		if empty(there) {
			s.Count = 1
			port.Inventory.Set(port.Index, s)
			return true
		}
		if there.Count < l.b.env.Items.StackSize(there) && l.b.env.Goods.Same(there, s) {
			there.Count++
			port.Inventory.Set(port.Index, there)
			return true
		}
	}
	return false
}

// moveOne moves one item from the first port that gives something the others take.
func (l *level) moveOne(from, to []Port, allowed func(item.Stack) bool) bool {
	for _, port := range from {
		s := port.Inventory.Get(port.Index)
		if empty(s) || port.Gives != nil && !port.Gives(s) {
			continue
		}
		moved := s
		moved.Count = 1
		if allowed != nil && !allowed(moved) || !l.insert(to, moved) {
			continue
		}
		if s.Count--; s.Count == 0 {
			s = item.Stack{}
		}
		port.Inventory.Set(port.Index, s)
		return true
	}
	return false
}

// compostSlot makes a composter look like a slot.
type compostSlot struct {
	Inventory
	l      *level
	p      pos
	output bool
}

func (c compostSlot) Get(int) item.Stack {
	if s := c.l.get(c.p); c.output && c.l.b.table.Get(s, block.Level) == compostReady {
		return one(c.l.b.known.boneMeal)
	}
	return item.Stack{}
}

func (c compostSlot) Set(_ int, s item.Stack) {
	now := c.l.get(c.p)
	switch {
	case !c.output:
		c.l.compost(c.p, now, s.Item)
	case empty(s):
		c.l.set(c.p, c.l.b.table.With(now, block.Level, 0), notify)
	}
}

func (l *level) composterPorts(list []Port, p pos, side face) []Port {
	level := l.b.table.Get(l.get(p), block.Level)
	switch {
	case side == geom.Up && level < compostFull:
		return append(list, Port{Inventory: compostSlot{l: l, p: p}, Takes: func(s item.Stack) bool {
			_, ok := l.b.data.Compost(s.Item)
			return ok
		}})
	case side == geom.Down && level == compostReady:
		return append(list, Port{Inventory: compostSlot{l: l, p: p, output: true}})
	}
	return list
}
