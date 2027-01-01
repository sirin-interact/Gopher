// Package container runs the windows in which players move, craft, smelt, enchant and trade items.
//
// The server keeps the only true content. What a client claims is compared with it and corrected, never believed.
package container

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	stateMask   = 1<<15 - 1
	maxProps    = 16
	notInWindow = -1
	mainRows    = inventory.MainSize - inventory.HotbarSize
)

// Station is the block or entity a window belongs to. Functions that are nil are not called.
type Station struct {
	Valid  func() bool // false once the player has to let go of it
	Used   func()      // the player took what the station made
	Closed func()
	At     *geom.BlockPos // nil for a window without a block
	Lent   bool           // a plugin has made what the window shows, and nobody else knows what is in it
}

// Reason says why a window closed, in the words of the plugin API.
type Reason string

const (
	ByPlayer     Reason = "PLAYER"
	Replaced     Reason = "OPEN_NEW"
	OutOfReach   Reason = "CANT_USE"
	ByPlugin     Reason = "PLUGIN"
	Teleported   Reason = "TELEPORT"
	Died         Reason = "DEATH"
	Disconnected Reason = "DISCONNECT"
	Unloaded     Reason = "UNLOADED" // the own inventory of who has left
)

// Listener is told what a player is about to do and can forbid it. It may change inventories and open or close windows.
type Listener interface {
	Opening(w *Window, title *text.Text) bool
	Clicking(w *Window, c inventory.Click, a inventory.Action) bool
	// Dragging may replace what stays on the cursor.
	Dragging(w *Window, d *inventory.Spread) bool
	// Preparing may change what an anvil offers, its price, and what counts for the next offers.
	Preparing(w *Window, x *Repair)
	// Making may replace what a grid, a grindstone or a smithing table offers. repairs tells whether it is one item out of two.
	Making(w *Window, result *item.Stack, repairs bool)
	// Offering may change what an enchanting table offers, or forbid it. Enchanting is asked before it does that, and may change
	// the levels it takes and what it gives.
	Offering(w *Window, x item.Stack, shelves int32, offers []Offer) bool
	Enchanting(w *Window, x item.Stack, button int32, cost *int32, gives *[]enchant.Level) bool
	// Turning is asked before a player opens another page of a book on a lectern, and Removing before it takes the book.
	Turning(w *Window, old int32, page *int32) bool
	Removing(w *Window) bool
	Closed(w *Window, why Reason)

	// Choosing is asked before a player picks a recipe of a stonecutter or a pattern of a loom, and may name another one.
	Choosing(w *Window, choice *key.Key) bool
	// Tuning is asked before a player sets the effects of a beacon. It may change them, and whether that costs anything.
	Tuning(w *Window, primary, secondary *registry.ID, pays *bool) bool
	// Selecting is asked before a player picks an offer of a merchant, and Trading before it pays for one.
	Selecting(w *Window, offer int) bool
	Trading(w *Window, d *Deal) bool
	// Quoting is told whenever a merchant has looked anew which offer the payment is for, -1 for none, and what it gives for it.
	Quoting(w *Window, offer int, gives item.Stack)
	// Crafted is told what a player has taken out of a crafting grid.
	Crafted(w *Window, x item.Stack)
	// Emptying is told what a player takes out of a furnace, once for each recipe that gives experience for it, and may change that.
	Emptying(w *Window, x item.Stack, points *int32)
	// Scrolled is told that a player has chosen an item in a bundle, or -1 for none.
	Scrolled(w *Window, slot, was, now int)
}

// Repair is what an anvil offers.
type Repair struct {
	Made      item.Stack
	Cost      int32 // levels
	Materials int32 // taken from the second slot, 0 for all of them unless it only gives a name
	Limits
}

// Limits are the rules of one anvil.
type Limits struct {
	Most   int32 // levels from which on it refuses to work
	Beyond bool  // enchantments may get levels that they do not have
}

// Deal is a trade that is about to happen.
type Deal struct {
	Trader *Trader
	Index  int
	Offer  *item.Offer // that counts as used
	Gives  bool        // experience to the player
	Uses   bool        // it is used up a little
}

// Offer is one of the lines of an enchanting table: what it says it gives, and the levels a player needs.
type Offer struct {
	enchant.Level
	Cost int32
}

// Window is one menu of one player. Only the tick goroutine may use it.
type Window struct {
	inventory.Menu
	Kind    key.Key // entry of the menu registry, "" for the window every player has. That of a mount has no entry
	Station Station

	id, state    int32
	hashes       *item.Hashes
	loose        []*inventory.Inventory // given back to the player in the end
	lent         []lending
	main, hotbar inventory.Range
	places       [inventory.PlayerSize]int // slot of each place in the player's inventory
	sources      []*inventory.Inventory
	ranges       []inventory.Range

	props   func(*properties)
	refresh func() // works out what depends on more than the inputs, and may ask the listener
	button  func(int32)
	rename  func(string)
	named   func() string
	trade   func(int32)
	effects func(primary, secondary registry.ID)
	toggle  func(slot int, on bool) // of a slot whose state is the property of the same number
	numbers func() []int32          // instead of props for plugins
	tune    func(what int, v int32) bool
	choices func() []key.Key
	opened  func()
	crafts  *crafting
	trading *trading
	cooks   *Furnace
	lectern *Lectern
	mount   *out.MountScreen // opens it in place of a menu

	seen struct { // by the client
		slots   []item.Stack
		wrong   []bool
		carried item.Stack
		cursor  bool // is wrong
		props   properties
		revs    uint64
		pending bool // look at every slot again
		sent    sent
	}
}

// sent is what a window told the client of its own accord, and what the client ignored if it had closed the window by then.
type sent struct {
	places [inventory.PlayerSize]bool
	cursor bool
}

// properties are the numbers a client shows in a window, such as the progress of a furnace.
type properties struct {
	n      int
	values [maxProps]int16
}

func (p *properties) add(values ...int16) { p.n += copy(p.values[p.n:], values) }

func newWindow(s *Screen, kind string, st Station) *Window {
	w := &Window{Station: st, hashes: s.hashes}
	if kind != "" {
		w.Kind = key.MC(kind)
	}
	w.Items, w.Player, w.Drop = s.book.Items, s.Inv, s.player.Drop
	for i := range w.places {
		w.places[i] = notInWindow
	}
	return w
}

// ID is the number of the window on the network, 0 for the one every player has.
func (w *Window) ID() int32 { return w.id }

// Name returns the text that the player has entered, as far as the window has a place for one.
func (w *Window) Name() string {
	if w.named == nil {
		return ""
	}
	return w.named()
}

// Replace puts something else in place of what the window makes now. It returns false for a slot without an output.
func (w *Window) Replace(slot int, s item.Stack) bool {
	if slot < 0 || slot >= len(w.Slots) {
		return false
	}
	var c *computed
	switch x := w.Slots[slot].Output.(type) {
	case *computed:
		c = x
	case *crafting:
		c = &x.computed
	case *redrawn:
		c = x.computed
	default:
		return false
	}
	c.Offer()
	c.made, w.seen.pending = s, true
	return true
}

// Shows reports whether a slot of the window belongs to v.
func (w *Window) Shows(v *inventory.Inventory) bool { return slices.Contains(w.sources, v) }

func (w *Window) add(slots ...inventory.Slot) {
	for _, s := range slots {
		if s.Inv != nil && !w.Shows(s.Inv) {
			w.sources = append(w.sources, s.Inv)
		}
		if s.Inv != nil && s.Inv == w.Player {
			w.places[s.Index] = len(w.Slots)
		}
		w.Slots = append(w.Slots, s)
		w.seen.slots, w.seen.wrong = append(w.seen.slots, item.Stack{}), append(w.seen.wrong, false)
	}
}

func (w *Window) addAll(v *inventory.Inventory, accept func(item.Stack) bool) {
	for i := range v.Len() {
		w.add(inventory.Slot{Inv: v, Index: i, Accept: accept})
	}
}

// addLoose adds slots that exist only as long as the window does.
func (w *Window) addLoose(slots ...inventory.Slot) *inventory.Inventory {
	v := inventory.New(w.Items, len(slots))
	w.loose = append(w.loose, v)
	for i, s := range slots {
		s.Inv, s.Index = v, i
		w.add(s)
	}
	return v
}

// addPlayer adds the rows of the player's inventory. They follow the slots of the station in every window.
func (w *Window) addPlayer() {
	first := len(w.Slots)
	for i := inventory.HotbarSize; i < inventory.MainSize; i++ {
		w.add(inventory.Slot{Inv: w.Player, Index: i})
	}
	for i := range inventory.HotbarSize {
		w.add(inventory.Slot{Inv: w.Player, Index: i})
	}
	w.main = inventory.Range{First: first, Last: first + mainRows}
	w.hotbar = inventory.Range{First: first + mainRows, Last: first + inventory.MainSize}
}

func (w *Window) to(r ...inventory.Range) []inventory.Range {
	w.ranges = append(w.ranges[:0], r...)
	return w.ranges
}

// toPlayer is the way out of a station. Things that were made or stored fill the inventory from its end.
func (w *Window) toPlayer(fromEnd bool) []inventory.Range {
	return w.to(inventory.Range{First: w.main.First, Last: w.hotbar.Last, Backwards: fromEnd})
}

// otherRow moves between the hotbar and the rows above it.
func (w *Window) otherRow(at int) inventory.Range {
	if at < w.hotbar.First {
		return w.hotbar
	}
	return w.main
}

func slotAt(i int) inventory.Range { return inventory.Range{First: i, Last: i + 1} }

func always() bool { return true }

func flag(on bool) int16 {
	if on {
		return 1
	}
	return 0
}

func (w *Window) valid() bool {
	return (w.Station.Valid == nil || w.Station.Valid()) && !slices.ContainsFunc(w.sources, (*inventory.Inventory).Retired)
}

func (w *Window) used() {
	if w.Station.Used != nil {
		w.Station.Used()
	}
}

func (w *Window) revs() uint64 {
	var sum uint64
	for _, v := range w.sources {
		sum += v.Rev()
	}
	return sum
}

func (w *Window) nextState() int32 {
	w.state = (w.state + 1) & stateMask
	return w.state
}

// tells notes that the client is told about a slot, unless it knows already.
func (w *Window) tells(slot int) {
	if v := &w.Slots[slot]; v.Inv != nil && v.Inv == w.Player {
		w.seen.sent.places[v.Index] = true
	}
}

func (w *Window) matches(have item.Stack, c *in.Claim) bool {
	return w.hashes.Matches(have, c.Item, c.Count, c.Added, c.Removed)
}

// claim takes note of what the client believes after a click. Whatever cannot be confirmed is sent again.
func (w *Window) claim(m *in.Click) {
	for slot, c := range m.Changed {
		if slot < 0 || int(slot) >= len(w.Slots) {
			continue
		}
		have := w.Slots[slot].Get()
		w.seen.slots[slot], w.seen.wrong[slot] = have, !w.matches(have, &c)
	}
	w.seen.pending = true
	w.seen.carried, w.seen.cursor = w.Carried, !w.matches(w.Carried, &m.Carried)
}

// sync sends what the client shows wrongly.
func (w *Window) sync(send func(out.Message)) {
	if revs := w.revs(); revs != w.seen.revs || w.seen.pending {
		w.seen.revs, w.seen.pending = revs, false
		for i := range w.Slots {
			if have := w.Slots[i].Get(); w.seen.wrong[i] || !item.Equal(have, w.seen.slots[i]) {
				w.seen.slots[i], w.seen.wrong[i] = have, false
				w.tells(i)
				send(&out.Slot{Container: w.id, State: w.nextState(), Slot: int16(i), Item: have})
			}
		}
	}
	if w.seen.cursor || !item.Equal(w.Carried, w.seen.carried) {
		w.seen.carried, w.seen.cursor, w.seen.sent.cursor = w.Carried, false, true
		send(&out.CursorItem{Item: w.Carried})
	}
	w.syncProps(send, false)
}

// resend sends everything.
func (w *Window) resend(send func(out.Message)) {
	items := make([]item.Stack, len(w.Slots))
	for i := range items {
		if items[i] = w.Slots[i].Get(); w.seen.wrong[i] || !item.Equal(items[i], w.seen.slots[i]) {
			w.tells(i)
		}
	}
	copy(w.seen.slots, items)
	clear(w.seen.wrong)
	w.seen.carried, w.seen.cursor = w.Carried, false
	w.seen.revs, w.seen.pending = w.revs(), false
	send(&out.Contents{Container: w.id, State: w.nextState(), Items: items, Carried: w.Carried})
	w.syncProps(send, true)
}

func (w *Window) syncProps(send func(out.Message), all bool) {
	if w.props == nil {
		return
	}
	var now properties
	w.props(&now)
	for i, v := range now.values[:now.n] {
		if all || v != w.seen.props.values[i] {
			send(&out.ContainerProperty{Container: w.id, Prop: int16(i), Value: v})
		}
	}
	w.seen.props = now
}

// learn takes over what the client knows about the player's inventory from the window that was open before.
func (w *Window) learn(from *Window) {
	for place, at := range w.places {
		if other := from.places[place]; at != notInWindow && other != notInWindow {
			w.seen.slots[at], w.seen.wrong[at] = from.seen.slots[other], from.seen.wrong[other]
		}
	}
	w.seen.pending = true
	// The client may still show what was on the cursor when the other window opened.
	w.seen.cursor = !w.seen.carried.Empty()
}

// repeat makes the next sync tell the client again what it did not listen to.
func (w *Window) repeat(missed *sent) {
	for place, at := range w.places {
		if at != notInWindow && missed.places[place] {
			w.seen.wrong[at], w.seen.pending = true, true
		}
	}
	w.seen.cursor = w.seen.cursor || missed.cursor
}
