package blocks

import (
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Inventory holds stacks. The inventory package implements it.
type Inventory interface {
	Len() int
	Get(i int) item.Stack
	Set(i int, s item.Stack)
	// Put adds a stack to a slot and returns what did not fit. Take removes up to n items.
	Put(i int, s item.Stack) item.Stack
	Take(i int, n int32) item.Stack
	// Retire empties it for good and returns what was in it. Whoever still holds it can neither take nor put.
	Retire() []item.Stack
	// Abandon is Retire without anybody getting what was in it, except that plugins go on seeing it.
	Abandon()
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

// Machine is a container that does something by itself.
type Machine interface {
	Inventory() Inventory
	// Tick works for one tick.
	Tick() Work
	// Working says how the block shows it: one bit per bottle for a brewing stand, 1 for others that burn, craft or hold something.
	Working() int
	// Experience returns what the work was worth since the last call.
	Experience() int32
	Reach(side geom.Face) []Port
	// Read takes the state out of saved data. What it leaves there is saved again, unless Write puts something else.
	Read(*nbt.Compound)
	Write(*nbt.Compound)
}

// Asking is a machine that asks before it works.
type Asking interface {
	// Listen names who is asked from now on, nil for nobody.
	Listen(Worker)
}

// Settled is a Machine whose work depends on its place.
type Settled interface {
	// Settle names the place for the next tick.
	Settle(Place, Sky)
}

// Gauge is a machine in which comparators read something else than how full it is.
type Gauge interface{ Signal() int }

// Work is what a machine did in one tick.
type Work struct {
	Idle    bool // no timer or retry is pending, and a slot or block change will wake the machine
	Changed bool
	Spill   item.Stack // has no room in the machine
	Empty   item.Stack // what a fuel was in, without room, too
	Event   string     // name of a level event, or empty
	Data    int32      // of the event
	Power   bool       // a jukebox began or ended its signal, or somebody turned a page
}

// Goods makes what containers hold.
type Goods interface {
	Inventory(slots int) Inventory
	// Machine makes what works in the blocks of a class.
	Machine(class string) Machine
	// Fill puts the content of a loot table into a container that nobody has opened yet.
	Fill(at Place, table key.Key, seed int64, by *entity.Entity, into Inventory)
	// Roast returns what a campfire makes of a stack, the ticks it needs, and the name of the recipe. It fails for what no
	// campfire cooks.
	Roast(s item.Stack) (meal item.Stack, ticks int32, recipe key.Key, ok bool)
	// Recipes grows when recipes come or go.
	Recipes() uint64
}

// Storage is the block entity data of everything that holds stacks.
type Storage struct {
	Inventory Inventory
	Machine   Machine // nil for plain containers

	table    key.Key // loot that waits for the first look
	seed     int64
	refill   *loot.Refill // nil when there will be no other loot
	viewers  int
	held     bool  // open for a plugin
	pressed  bool  // shut by a plugin, whoever looks in
	lid      int   // the viewers that the lid shows
	user     being // that has opened it and is no player
	cooldown int32 // of a hopper
	ticked   int64
	last     int32 // slot of a bookshelf that somebody used last, counted from 1
	single   bool  // saved as one item
	quiet    bool  // says nothing of its items while it is empty
	of       blockEntity
	shown    bool
	fired    bool // the machine has lit its block itself
}

var slotsOf = map[string]int{
	"ChestBlock": 27, "TrappedChestBlock": 27, "CopperChestBlock": 27, "WeatheringCopperChestBlock": 27, "BarrelBlock": 27, "ShulkerBoxBlock": 27,
	"DispenserBlock": 9, "DropperBlock": 9, "HopperBlock": 5,
	"ChiseledBookShelfBlock": bookSlots, "DecoratedPotBlock": 1, "ShelfBlock": shelfSlots,
}

func (b *Blocks) newStorage(class string) *Storage {
	if b.env.Goods == nil {
		return nil
	}
	if n := slotsOf[class]; n > 0 {
		return &Storage{Inventory: b.env.Goods.Inventory(n), single: n == 1, quiet: class == "ShulkerBoxBlock"}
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
		d.read(saved)
		return d
	}
	return fresh, read
}

// read replaces what is inside. Whoever holds the inventory or looks into it sees the new content.
func (d *Storage) read(saved *nbt.Compound) {
	d.Inventory.Watch(nil)
	if d.fired = false; d.Machine != nil {
		d.Machine.Read(saved)
		return
	}
	items, _ := saved.List("Items")
	if own, ok := saved.Compound("item"); ok && d.single {
		items = nbt.NewList(nbt.CompoundKind, own.Clone().Put("Slot", int8(0)))
	}
	d.Inventory.Read(items)
	d.last, d.table, d.seed, d.refill = 0, "", 0, nil
	if last, ok := saved.Int32("last_interacted_slot"); ok {
		d.last = min(max(last, -1), bookSlots-1) + 1
	}
	if table, ok := saved.String("LootTable"); ok {
		d.table = key.Key(table)
		d.seed, _ = saved.Int64("LootTableSeed")
		if d.refill = loot.ReadRefill(saved, d.table, d.seed); d.refill != nil {
			d.table = ""
		}
	}
	d.cooldown, _ = saved.Int32("TransferCooldown")
}

// onlyItem writes the item of an inventory with one slot, or returns nil when it is empty.
func onlyItem(v Inventory) *nbt.Compound {
	list := v.Write()
	if list.Len() == 0 {
		return nil
	}
	x := list.Items[0].(*nbt.Compound).Clone()
	x.Delete("Slot")
	return x
}

func (d *Storage) Save(into *nbt.Compound) {
	if d.Machine != nil {
		d.Machine.Write(into)
		return
	}
	if d.table != "" {
		into.Put("LootTable", string(d.table))
		if d.seed != 0 {
			into.Put("LootTableSeed", d.seed)
		}
		return
	}
	if d.single {
		into.Delete("item")
		if x := onlyItem(d.Inventory); x != nil {
			into.Put("item", x)
		}
		return
	}
	if list := d.Inventory.Write(); list.Len() > 0 || !d.quiet {
		into.Put("Items", list)
	} else {
		into.Delete("Items")
	}
	if d.refill != nil {
		d.refill.Save(into)
	}
	if d.Inventory.Len() == bookSlots {
		into.Put("last_interacted_slot", d.last-1)
	}
	if d.Inventory.Len() == slotsOf["HopperBlock"] {
		into.Put("TransferCooldown", d.cooldown)
	}
}

// ClientData is what clients draw of a shelf or a pot.
func (d *Storage) ClientData() *nbt.Compound {
	if !d.shown || d.of == nil {
		return nil
	}
	all := d.of.Extra.Clone()
	if all == nil {
		all = nbt.NewCompound()
	}
	d.Save(all)
	return visible(all)
}

func (d *Storage) Shown() bool { return d.shown }

// storing gives a behaviour what all containers have.
func storing(class string, b behavior) behavior {
	b.entity, b.read = storageOf(class)
	if b.measure == nil {
		b.measure = fullness
	}
	if b.emptied == nil {
		b.emptied = spill
	}
	if b.use == nil {
		b.use, b.views = openStorage, true
	}
	return b
}

// Unrolled reports whether the loot of a container still waits for the first look. What it was filled from is no loot of its item.
func (d *Storage) Unrolled() bool { return d.table != "" }

// peek returns a container as it is, with its loot still hidden.
func (l *level) peek(p pos) *Storage {
	if e := l.entity(p); e != nil {
		d, _ := e.Data.(*Storage)
		return d
	}
	return nil
}

// unrolled reports whether the loot of a container still waits for the first look.
func (l *level) unrolled(p pos) bool {
	d := l.peek(p)
	return d != nil && d.Unrolled()
}

func (l *level) isVacant(p pos) bool {
	d := l.peek(p)
	return d == nil || isEmpty(d.Inventory)
}

// storageAt returns the content of a container, after its loot was laid out.
func (l *level) storageAt(p pos) *Storage { return l.storageFor(p, nil) }

// storageFor is storageAt for a player who opens the container, which may bring new loot.
func (l *level) storageFor(p pos, by *entity.Entity) *Storage {
	d := l.peek(p)
	if d == nil {
		return nil
	}
	table, seed := d.table, d.seed
	if table == "" && (d.refill == nil || by == nil) {
		return d
	}
	if table == "" {
		how, now := &l.settings.Refills, time.Now().UnixMilli()
		if !d.refill.Due(how, now) || !l.b.env.Listener.Refilling(l.place(p, l.get(p)), by, d.refill.Allows(how, by.UUID, now)) {
			return d
		}
		if l.peek(p) != d || d.refill == nil { // a plugin has changed it meanwhile
			return l.peek(p)
		}
		table, seed = d.refill.Table, d.refill.Seed
	}
	l.layOut(p, d, table, seed, by)
	return l.peek(p) // a plugin may have taken it away
}

// layOut puts loot into a container. by is nil when nobody has opened it.
func (l *level) layOut(p pos, d *Storage, table key.Key, seed int64, by *entity.Entity) {
	if d.table = ""; d.of.Extra != nil {
		for _, name := range [...]string{"LootTable", "LootTableSeed", loot.SavedRefill} {
			d.of.Extra.Delete(name)
		}
	}
	var who entity.UUID
	if by != nil {
		who = by.UUID
	}
	d.refill = d.refill.Filled(&l.settings.Refills, table, seed, who, time.Now().UnixMilli(), l.b.rand)
	s := l.get(p)
	l.b.env.Goods.Fill(l.place(p, s), table, seed, by, d.Inventory)
	l.feat(p, s, LootFound, table, 0, nil)
}

// spill drops everything a broken container holds.
func spill(l *level, p pos, _ state, e blockEntity) {
	l.clear(p, e, func(s item.Stack) { l.shed(p, s) })
}

// clear takes everything out of a container that is broken.
func (l *level) clear(p pos, e blockEntity, drop func(item.Stack)) {
	d, ok := e.Data.(*Storage)
	if !ok {
		return
	}
	if d.Unrolled() {
		l.layOut(p, d, d.table, d.seed, nil)
	}
	for _, s := range d.retire() {
		drop(s)
	}
	if d.Machine != nil {
		if points := d.Machine.Experience(); points > 0 {
			l.b.env.Beings.Award(l.Level, block.Middle(p), points)
		}
	}
	l.measured(p, l.b.table.Block(l.get(p)))
}

// retire takes everything out for good, so that a window that is still open cannot take it once more.
func (d *Storage) retire() []item.Stack {
	d.Inventory.Watch(nil)
	return d.Inventory.Retire()
}

// contentOf lists what a container holds, nothing for other block entities.
func contentOf(e blockEntity) (list []item.Stack) {
	if e != nil {
		if d, ok := e.Data.(*Storage); ok {
			for i := range d.Inventory.Len() {
				list = append(list, d.Inventory.Get(i))
			}
		}
	}
	return list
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

// splitLid shuts the other half of a chest when one half goes, because the windows that show both of them close.
func (l *level) splitLid(p pos, old state) {
	if l.b.table.Get(old, block.Type) == block.ChestSingle {
		return
	}
	other := block.Next(p, l.joinedAt(old))
	there := l.get(other)
	left := l.peek(other)
	if left == nil || !l.kind(there).is(chest) || l.b.table.Get(there, block.Type) == block.ChestSingle || block.Next(other, l.joinedAt(there)) != p {
		return
	}
	n := left.viewers
	if left.held {
		n--
	}
	if left.user = nil; n > 0 {
		l.moveLid(other, there, left, -n, true, false)
	}
}

func fullness(l *level, p pos, s state) int {
	first, second, double := l.halves(p, s)
	if l.shut(s, first, second, double) {
		return 0
	}
	var x filling
	if d := l.storageAt(first); d != nil {
		x.add(l.b, d.Inventory)
	}
	if double {
		if d := l.storageAt(second); d != nil {
			x.add(l.b, d.Inventory)
		}
	}
	return x.signal()
}

// filling is how full some inventories are together, in stacks.
type filling struct {
	slots  int
	stacks float32
}

func (x *filling) add(b *Blocks, v Inventory) {
	x.slots += v.Len()
	for i := range v.Len() {
		if st := v.Get(i); !empty(st) {
			x.stacks += float32(st.Count) / float32(max(b.env.Items.StackSize(st), 1))
		}
	}
}

// signal is what a comparator makes of it.
func (x *filling) signal() int {
	if x.stacks == 0 {
		return 0
	}
	return 1 + int(x.stacks/float32(x.slots)*14)
}

func gauge(l *level, p pos, _ state) int {
	if d := l.peek(p); d != nil {
		if m, ok := d.Machine.(Gauge); ok {
			return m.Signal()
		}
	}
	return 0
}

// lidBlocked reports whether something above keeps a chest shut.
func (l *level) lidBlocked(p pos) bool {
	return l.b.table.Any(l.get(block.Next(p, geom.Up)), registry.Conducts) || !l.settings.HeedlessLids && l.b.env.Beings.CatOn(l.Level, p)
}

// shut reports whether something keeps a chest or one of its halves shut. Other containers have no lid that needs room above.
func (l *level) shut(s state, first, second pos, double bool) bool {
	return l.kind(s).is(chest) && (l.lidBlocked(first) || double && l.lidBlocked(second))
}

func openStorage(l *level, p pos, s state, c *Click) result {
	first, second, double := l.halves(p, s)
	if l.shut(s, first, second, double) {
		return done
	}
	if l.peek(first) == nil {
		return passed
	}
	if c.By.Spectator() && (l.unrolled(first) || double && l.unrolled(second)) {
		c.By.Send(&out.SystemChat{Text: text.Text{Value: nbt.NewCompound().Put("translate", "container.spectatorCantOpen").Put("color", "red")}, ActionBar: true})
		return refused
	}
	halves := func(find func(pos) *Storage) (all [2]*world.BlockEntity) {
		if find(first) != nil {
			all[0] = l.entity(first)
		}
		if double && find(second) != nil {
			all[1] = l.entity(second)
		}
		return all
	}
	find, by := l.peek, c.By.Body()
	if !c.By.Spectator() {
		find = func(p pos) *Storage { return l.storageFor(p, by) }
	}
	c.By.Open(l.place(p, s), Window{Kind: Container, Entities: halves(l.peek), Fill: func() [2]*world.BlockEntity { return halves(find) }})
	return done
}

// Opened counts the players who look into a container, so that its lid moves. The caller tells when a window that was
// shown by Player.Open was really opened, and calls Closed for every one of them.
func (b *Blocks) Opened(l *tick.Level, at geom.BlockPos) { b.of(l).look(at, 1, false) }
func (b *Blocks) Closed(l *tick.Level, at geom.BlockPos) { b.of(l).look(at, -1, false) }

// look is firm when a plugin moves the lid, which everybody hears.
func (l *level) look(p pos, by int, firm bool) {
	s := l.get(p)
	if x, open := l.lids[p]; open || l.b.table.In(s, l.b.enders) {
		l.moveEnderLid(p, s, x, enderLid{max(x.viewers+by, 0), x.held})
		return
	}
	first, second, double := l.halves(p, s)
	for _, at := range [2]pos{first, second} {
		if at == second && !double {
			break
		}
		if d := l.storageAt(at); d != nil {
			l.moveLid(at, l.get(at), d, by, at == first, firm)
		}
	}
}

func (l *level) moveLid(p pos, s state, d *Storage, by int, loud, firm bool) {
	k := l.kind(s)
	was, looked := d.lid, d.viewers
	d.viewers = max(0, looked+by)
	if firm {
		d.pressed = by < 0 && !k.is(chest)
	} else if by > 0 && k.is(shulkerBox) {
		d.pressed = false
	}
	d.pressed = d.pressed && d.viewers > 0
	if d.lid = d.viewers; d.pressed {
		d.lid = 0
	}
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
	if firm || (was == 0) != (d.lid == 0) {
		sound, what := shut, noise.ContainerClose
		if by > 0 {
			sound, what = open, noise.ContainerOpen
		}
		l.noiseAt(what, p, l.b.deed.by, s)
		if loud {
			l.sound(p, sound, 0.5, l.b.rand.Float32()*0.1+0.9, 0)
		}
		if l.b.table.Has(s, block.Open) {
			l.swap(p, s, l.b.table.Put(s, block.Open, d.lid > 0), notify)
		}
	}
	if !l.b.table.Has(s, block.Open) {
		if firm && by < 0 && d.lid > 0 {
			l.announce(p, s, 1, 0)
		}
		l.announce(p, s, 1, uint8(min(d.lid, 255)))
	}
	if k.power != nil && looked != d.viewers && !(firm && looked == 0) { // Paper does not tell of a lid alone
		aroundWithBelow(l, p, s)
	}
	if k.is(shulkerBox) && was == 0 && d.lid > 0 {
		l.gape(p, s)
		l.watchLid(p)
	}
}

// enderLid is what keeps an ender chest open: players who look into it, and a plugin.
type enderLid struct {
	viewers int
	held    bool
}

func (x enderLid) count() int {
	if x.held {
		return x.viewers + 1
	}
	return x.viewers
}

func (l *level) holdEnderLid(p pos, s state, open bool) {
	if x := l.lids[p]; x.held != open {
		l.moveEnderLid(p, s, x, enderLid{x.viewers, open})
	}
}

// moveEnderLid is moveLid for an ender chest, whose block entity knows nothing.
func (l *level) moveEnderLid(p pos, s state, from, to enderLid) {
	if delete(l.lids, p); !l.b.table.In(s, l.b.enders) {
		return
	}
	was, now := from.count(), to.count()
	if now > 0 {
		if l.lids == nil {
			l.lids = map[pos]enderLid{}
		}
		l.lids[p] = to
	}
	if from.held != to.held || (was == 0) != (now == 0) {
		sound, what := l.b.sounds.EnderClose, noise.ContainerClose
		if now > was {
			sound, what = l.b.sounds.EnderOpen, noise.ContainerOpen
		}
		l.noiseAt(what, p, l.b.deed.by, s)
		l.sound(p, sound, 0.5, l.b.rand.Float32()*0.1+0.9, 0)
	}
	if from.held && !to.held && now > 0 {
		l.announce(p, s, 1, 0)
	}
	l.announce(p, s, 1, uint8(min(now, 255)))
}

func trappedPower(l *level, p pos, _ state, _ face) int {
	if d := l.peek(p); d != nil {
		return min(d.viewers, fullPower)
	}
	return 0
}

func trappedStrong(l *level, p pos, s state, side face) int {
	if side == geom.Down {
		return trappedPower(l, p, s, side)
	}
	return 0
}

func runMachine(l *level, p pos, s state, e blockEntity) {
	if l.work(p, s, e).Idle {
		l.waitForChange()
	}
}

// work lets a machine work for one tick, and shows it.
func (l *level) work(p pos, s state, e blockEntity) (work Work) {
	d, ok := e.Data.(*Storage)
	if !ok || d.Machine == nil {
		return work
	}
	if m, ok := d.Machine.(Asking); ok {
		var asked Worker
		if l.b.hot&Works != 0 {
			asked = l.b.env.Listener.Working(l.place(p, s))
		}
		m.Listen(asked)
	}
	if m, ok := d.Machine.(Settled); ok {
		m.Settle(l.place(p, s), l.b.env.Sky)
	}
	work = d.Machine.Tick()
	l.showWork(p, s, d, work)
	return work
}

// showWork lets others know what a machine did.
func (l *level) showWork(p pos, s state, d *Storage, work Work) {
	if work.Changed {
		l.changed(p)
	}
	for _, s := range [...]item.Stack{work.Spill, work.Empty} {
		if !empty(s) {
			l.toss(p, s)
		}
	}
	if work.Event != "" {
		l.happen(p, work.Event, work.Data, 0)
	}
	t, now := l.b.table, d.Machine.Working()
	next := s
	for _, shows := range [...]block.Property{block.Lit, block.HasRecord, block.HasBook} {
		if t.Has(s, shows) {
			if on := now&1 != 0; on || d.fired { // builders light furnaces that never burn, and show books that are not there
				next, d.fired = t.Put(s, shows, on), on
			}
			break
		}
	}
	if t.Has(s, block.HasBottle0) {
		for i := range 3 {
			next = t.Put(next, block.HasBottle0+block.Property(i), now>>i&1 != 0)
		}
	}
	if next != s && l.get(p) == s { // a listener may have broken the block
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
	var takes func(item.Stack) bool
	if l.kind(s).cabinet == bookcase {
		return l.bookPorts(list, d.Inventory)
	}
	if l.kind(s).is(shulkerBox) {
		takes = l.b.fitsInBox
	}
	list = allPorts(list, d.Inventory, takes)
	if double {
		if d := l.storageAt(second); d != nil {
			list = allPorts(list, d.Inventory, takes)
		}
	}
	return list
}

func allPorts(list []Port, v Inventory, takes func(item.Stack) bool) []Port {
	for i := range v.Len() {
		list = append(list, Port{Inventory: v, Index: i, Takes: takes})
	}
	return list
}

// Stow puts a stack into the slots of the container at a place that take it, whatever the side, and returns the rest. Of a
// large chest it is only the half at the place.
func (b *Blocks) Stow(l *tick.Level, at geom.BlockPos, s item.Stack) item.Stack {
	lvl := b.of(l)
	d := lvl.storageAt(at)
	if d == nil {
		return s
	}
	sides := []face{geom.Up}
	if d.Machine != nil {
		sides = append(sides, geom.North, geom.Down)
	}
	single := lvl.kind(lvl.get(at)).cabinet == bookcase
	for _, side := range sides {
		for _, port := range lvl.ports(nil, at, side) {
			if port.Inventory != d.Inventory || empty(s) || port.Takes != nil && !port.Takes(s) {
				continue
			}
			part := s
			if single {
				part = s.WithCount(1)
			}
			s = s.WithCount(s.Count - part.Count + port.Inventory.Put(port.Index, part).Count)
		}
	}
	return s
}

// insert puts one item into the first port that takes it.
func insert(to []Port, s item.Stack) bool {
	s.Count = 1
	for _, port := range to {
		if (port.Takes == nil || port.Takes(s)) && empty(port.Inventory.Put(port.Index, s)) {
			return true
		}
	}
	return false
}

// moveOne moves one item, or as many as the settings want, from the first port at a that gives something the ports at b take.
// pull tells which of the two is at work.
func (l *level) moveOne(from []Port, a Place, to []Port, b Place, pull bool) bool {
	for _, port := range from {
		s := port.Inventory.Get(port.Index)
		if empty(s) || port.Gives != nil && !port.Gives(s) || !l.roomFor(to, s) {
			continue
		}
		l.tried = true
		n := min(max(l.settings.HopperAmount, 1), s.Count)
		if !l.settings.HopperQuiet && l.b.hot&Transfers != 0 {
			given := s.WithCount(n)
			if !l.b.env.Listener.Transferring(a, b, &given, pull) || !item.Equal(port.Inventory.Get(port.Index), s) {
				continue
			}
			if !item.Equal(given, s.WithCount(n)) {
				if l.swapped(port, n, to, given, a.Pos) {
					return true
				}
				continue
			}
		}
		// A listener can break either block as soon as its content changes, so an item is never in both.
		moved := int32(0)
		for ; moved < n && item.Same(port.Inventory.Get(port.Index), s); moved++ {
			moving := port.Inventory.Take(port.Index, 1)
			if empty(moving) {
				break
			}
			if !insert(to, moving) {
				if rest := port.Inventory.Put(port.Index, moving); !empty(rest) {
					l.toss(a.Pos, rest)
				}
				break
			}
		}
		if moved > 0 {
			return true
		}
	}
	return false
}

// swapped lets something else arrive than the n items that leave a port. What does not fit any more goes back in their form.
func (l *level) swapped(from Port, n int32, to []Port, given item.Stack, at pos) bool {
	taken := from.Inventory.Take(from.Index, n)
	if empty(taken) {
		return false
	}
	moved := int32(0)
	for ; moved < given.Count && insert(to, given); moved++ {
	}
	if moved > 0 || empty(given) {
		return true
	}
	if rest := from.Inventory.Put(from.Index, taken); !empty(rest) {
		l.toss(at, rest)
	}
	return false
}

// roomFor reports whether insert would find a place.
func (l *level) roomFor(to []Port, s item.Stack) bool {
	s.Count = 1
	for _, port := range to {
		have := port.Inventory.Get(port.Index)
		if (empty(have) || item.Same(have, s) && have.Count < l.b.env.Items.StackSize(s)) && (port.Takes == nil || port.Takes(s)) {
			return true
		}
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

func (c compostSlot) Put(_ int, s item.Stack) item.Stack {
	if now := c.l.get(c.p); !c.l.kind(now).is(composter) || !c.l.compost(c.p, now, s.WithCount(1), nil, nil) {
		return s
	}
	return item.Stack{}
}

func (c compostSlot) Take(int, int32) item.Stack {
	s := c.Get(0)
	c.l.set(c.p, c.l.b.table.With(c.l.get(c.p), block.Level, 0), notify)
	return s
}

func (l *level) composterPorts(list []Port, p pos, side face) []Port {
	level := l.b.table.Get(l.get(p), block.Level)
	switch {
	case side == geom.Up && level < compostFull:
		return append(list, Port{Inventory: compostSlot{l: l, p: p}, Takes: func(s item.Stack) bool {
			_, ok := l.b.env.Items.Compost(s)
			return ok
		}})
	case side == geom.Down && level == compostReady:
		return append(list, Port{Inventory: compostSlot{l: l, p: p, output: true}})
	}
	return list
}
