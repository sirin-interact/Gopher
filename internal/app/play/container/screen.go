package container

import (
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	maxWindowID = 100
	// A creative client may throw this many made-up items at once, then one each time this many syncs passed.
	creativeDrops    = 74
	creativeDropWait = 20
)

// Player is what windows need from the one who looks at them.
type Player interface {
	Send(out.Message)
	Drop(item.Stack) // thrown on the ground in front of the player
	Held() int       // selected hotbar slot
	Creative() bool
	Spectator() bool // or dead: may not touch anything
	Levels() int32
	AddLevels(n int32)   // negative to spend
	Reward(points int32) // experience orbs next to the player
	Rand() enchant.Rand
	EnchantSeed() int32
	SetEnchantSeed(int32)
}

// Screen is what one player sees of items: the inventory, the cursor and the open window. Tick goroutine only.
//
// Whatever a client does, it is answered by the Sync at the end of the tick, so that many packets cannot make the server
// send large items again and again.
type Screen struct {
	Inv   *inventory.Inventory
	Books BookLimit
	// Count adds to a statistic of the player. It may be nil.
	Count func(kind, name key.Key, n int64)

	book     *recipe.Book
	player   Player
	listener Listener
	hooks    Hooks
	hashes   *item.Hashes
	own      *Window
	open     *Window
	closing  bool // the listener hears about it
	over     bool // the player has left, and its inventory is saved
	full     bool // the next Sync sends the whole window
	offhand  bool // the next Sync sends the other hand
	lastID   int32
	left     struct { // the window that closed last
		id   int32
		sent sent
	}
	drops   int
	writing int // syncs until the player may change a book again
}

// NewScreen returns the windows of a player whose inventory is inv. A nil listener allows everything.
func NewScreen(b *recipe.Book, p Player, inv *inventory.Inventory, l Listener) *Screen {
	s := &Screen{Inv: inv, Books: UsualBooks, book: b, player: p, listener: l, hashes: item.NewHashes(b.Items)}
	s.own = s.ownWindow()
	return s
}

// Window returns the open window, or the one every player has.
func (s *Screen) Window() *Window {
	if s.open != nil {
		return s.open
	}
	return s.own
}

// Open shows a window in place of the present one. It is false when a listener refused, or is just hearing about the end
// of another window.
func (s *Screen) Open(w *Window, title text.Text) bool {
	former := s.open
	s.Close(Replaced)
	if s.closing || s.listener != nil && !s.listener.Opening(w, &title) || s.over {
		if former != nil && s.open == nil {
			s.player.Send(&out.CloseScreen{Container: former.id})
		}
		s.release(w)
		return false
	}
	for s.open != nil { // the listener may have opened another one
		s.Close(Replaced)
	}
	if s.over { // and sent the player away when that closed
		s.release(w)
		return false
	}
	s.lastID = s.lastID%maxWindowID + 1
	w.id, s.open = s.lastID, w
	w.learn(s.own)
	s.show(w, title)
	if s.hooks.Opened != nil {
		s.hooks.Opened()
	}
	return true
}

func (s *Screen) show(w *Window, title text.Text) {
	if w.mount != nil {
		w.mount.Container = w.id
		s.player.Send(w.mount)
	} else {
		s.player.Send(&out.OpenScreen{Container: w.id, Menu: s.book.Items.ID("minecraft:menu", w.Kind), Title: title})
	}
	s.full = false
	w.resend(s.player.Send)
	if w.opened != nil {
		w.opened()
	}
}

// Retitle gives the open window another title. It is false when there is none.
func (s *Screen) Retitle(title text.Text) bool {
	if s.open == nil {
		return false
	}
	s.show(s.open, title)
	return true
}

// Close ends the open window. The client is told unless another one takes its place: it would put the pointer of the mouse
// into the middle. Items that would be gone with the window go back to the player. What comes after the player has left falls on the ground.
func (s *Screen) Close(why Reason) {
	if s.over {
		defer s.Inv.Seal()
	}
	if s.closing {
		if s.over { // the listener has sent the player away, and what the window still has would miss the saved inventory
			if s.open != nil {
				s.release(s.open)
			}
			s.release(s.own)
		}
		return
	}
	if w := s.open; w != nil {
		s.close(w, why, why != Replaced)
	}
	s.release(s.own) // its cursor is in use when a listener set it while the other window opened
}

// Leave closes the window of a player who leaves. The inventory takes nothing any more, because it is saved next.
func (s *Screen) Leave() {
	s.over = true
	s.Close(Disconnected)
}

// Closed is called when the client closed a window itself, perhaps before it heard that the server had closed it.
func (s *Screen) Closed(m in.CloseContainer) {
	if w := s.Window(); w.id == m.Container && !s.closing {
		s.close(w, ByPlayer, false)
	}
	if s.left.id == m.Container {
		s.own.repeat(&s.left.sent)
		s.left.sent = sent{}
	}
}

func (s *Screen) close(w *Window, why Reason, tell bool) {
	if s.listener != nil {
		s.closing = true
		s.listener.Closed(w, why)
		s.closing = false
	}
	if w == s.own {
		s.release(w)
		return
	}
	s.open = nil
	if tell {
		s.player.Send(&out.CloseScreen{Container: w.id})
	}
	s.own.learn(w)
	s.left.id, s.left.sent = w.id, w.seen.sent
	w.seen.sent = sent{}
	s.full = s.full || w.hotbar.Last == 0 // the window did not tell the client about the player's own items
	s.release(w)
	if w.Station.Closed != nil {
		w.Station.Closed()
	}
}

// release gives the player everything that would be gone with the window.
func (s *Screen) release(w *Window) {
	s.hashes.Forget()
	w.Reset()
	carried := w.Carried
	w.Carried = item.Stack{}
	s.Give(carried)
	for _, v := range w.loose {
		content := v.Clear()
		if w != s.own {
			v.Retire()
		}
		for _, x := range content {
			s.Give(x)
		}
	}
}

// Give adds an item to the player's inventory and drops what does not fit.
func (s *Screen) Give(x item.Stack) {
	if rest := s.Inv.Give(x, s.player.Held()); !rest.Empty() {
		s.player.Drop(rest)
	}
}

// Sync runs once per tick, after the client's packets. It closes a window whose station is gone and sends what the client
// does not know yet.
func (s *Screen) Sync() { s.turn(false) }

// Rest stands for Sync in ticks in which changes may wait. What the client has asked for still goes out.
func (s *Screen) Rest() { s.turn(true) }

func (s *Screen) turn(calm bool) {
	if s.open != nil && !s.open.valid() {
		s.Close(OutOfReach)
	}
	s.drops, s.writing = max(s.drops-1, 0), max(s.writing-1, 0)
	if calm && !s.full && !s.offhand {
		return
	}
	w := s.refreshed()
	if s.offhand && w != s.own {
		s.syncOffhand()
	}
	if s.full {
		w.resend(s.player.Send)
	} else {
		w.sync(s.player.Send)
	}
	s.full, s.offhand = false, false
}

// Idle reports whether Sync would do nothing. Several goroutines may ask at once, each about its own screens.
func (s *Screen) Idle() bool {
	w := s.own
	return s.open == nil && !s.full && !s.offhand && s.drops <= 0 && s.writing <= 0 && w.refresh == nil && w.props == nil &&
		!w.seen.pending && !w.seen.cursor && w.seen.revs == w.revs() && item.Equal(w.Carried, w.seen.carried)
}

// refreshed lets the open window work out what it offers. A listener may open or close windows there, so the one that is
// open afterwards is returned.
func (s *Screen) refreshed() *Window {
	if w := s.Window(); w.refresh != nil {
		w.refresh()
	}
	return s.Window()
}

// SlotOf returns the slot of the open window for a place in the inventory of the player. It is false when the window does not show it.
func (s *Screen) SlotOf(place int) (slot int, ok bool) {
	slot = s.Window().places[place]
	return slot, slot != notInWindow
}

// Resend makes the next Sync send the whole window again.
func (s *Screen) Resend() { s.full = true }

// usable returns the window the player may work in now, or nil.
func (s *Screen) usable() *Window {
	w := s.refreshed()
	if s.player.Spectator() {
		return nil
	}
	if !w.valid() {
		s.Close(OutOfReach)
		return nil
	}
	return w
}

// Click carries out a click. The client has already done it on its side, so everything it got wrong is sent again.
func (s *Screen) Click(m in.Click) {
	w := s.usable()
	if w == nil || w.id != m.Container || !w.clickable(int(m.Slot)) {
		s.undo(&m)
		return
	}
	c := inventory.Click{Slot: int(m.Slot), Button: int(m.Button), Mode: inventory.Mode(m.Mode), Creative: s.player.Creative()}
	if cursor, ok := s.allowed(w, &c); ok {
		if w.click(c); cursor != nil {
			w.Carried = *cursor
		}
	}
	if s.Window() != w {
		s.release(w) // what the click still put on the cursor after the window was closed
	}
	if !s.shows(w, m.Container) {
		s.undo(&m)
		return
	}
	s.offhand = s.offhand || c.Mode == inventory.Swap && c.Button == inventory.Offhand
	if m.State == w.state {
		clear(w.seen.sent.places[:]) // everything has arrived
	} else {
		s.full = true
	}
	w.claim(&m)
}

const betweenSlots = -1 // what clients say for the frame of a window

// clickable is false for places that no window has. Listeners would not know what to make of them.
func (w *Window) clickable(slot int) bool {
	return slot == inventory.Outside || slot >= betweenSlots && slot < len(w.Slots)
}

// undo corrects a client that carried out a click for which its window was not, or is no longer, there.
func (s *Screen) undo(m *in.Click) {
	if w := s.Window(); m.Container == w.id {
		w.claim(m)
	} else if m.Container == s.own.id {
		s.own.claim(m)
	}
	s.Resend()
}

// syncOffhand corrects the one slot that a click can change although no window but the player's own shows it.
func (s *Screen) syncOffhand() {
	x := s.Inv.Get(inventory.Offhand)
	s.own.seen.slots[ownOff], s.own.seen.wrong[ownOff] = x, false
	s.player.Send(&out.Slot{Container: s.own.id, State: s.own.nextState(), Slot: ownOff, Item: x})
}

// allowed asks the listener about a click. The player may have another window afterwards. cursor is what the listener
// wants to be left there, if it cares.
func (s *Screen) allowed(w *Window, c *inventory.Click) (cursor *item.Stack, ok bool) {
	if s.listener == nil {
		return nil, true
	}
	if one, ok := w.SingleDrag(*c); ok {
		w.Reset()
		*c = one
	}
	id := w.id
	ok = true
	if d, several := w.Spreads(*c); several {
		left := d.Left
		if ok = s.listener.Dragging(w, &d); !item.Equal(left, d.Left) {
			cursor = &d.Left
		}
	} else if c.Mode != inventory.Drag {
		ok = s.listener.Clicking(w, *c, w.Describe(*c))
	}
	if !ok {
		w.Reset()
	}
	return cursor, ok && s.shows(w, id) && w.valid()
}

// shows is false when the window was closed, even if it was opened again, and when the player has left.
func (s *Screen) shows(w *Window, id int32) bool { return !s.over && s.Window() == w && w.id == id }

// Button presses a button of the window, such as an offer of the enchanting table.
func (s *Screen) Button(m in.ContainerButton) {
	if w := s.usable(); w != nil && w.id == m.Container && w.button != nil {
		w.button(m.Button)
	}
}

// Toggle turns a slot of a crafter on or off. The next Sync always answers, as older numbers may still reach the client.
func (s *Screen) Toggle(m in.ToggleSlot) {
	w := s.Window()
	if w.id != m.Container || w.toggle == nil || m.Slot < 0 || int(m.Slot) >= w.main.First {
		return
	}
	w.seen.props.values[m.Slot] = -1
	if s.usable() == w {
		w.toggle(int(m.Slot), m.On)
	}
}

// Rename sets the name an anvil gives.
func (s *Screen) Rename(m in.Rename) {
	if w := s.usable(); w != nil && w.rename != nil {
		w.rename(m.Name)
	}
}

// ChooseItem sets which item the bundle in a slot gives out next.
func (s *Screen) ChooseItem(m in.BundleItem) {
	w := s.usable()
	if w == nil {
		return
	}
	slot := int(m.Slot)
	was := w.Chosen(slot)
	if w.Choose(slot, int(m.Item)); s.listener != nil {
		if now := w.Chosen(slot); now != was {
			s.listener.Scrolled(w, slot, was, now)
		}
	}
}

// ChooseOffer selects an offer of a villager.
func (s *Screen) ChooseOffer(m in.Trade) {
	if w := s.usable(); w != nil && w.trade != nil {
		w.trade(m.Index)
	}
}

// ChooseEffects sets the effects of a beacon.
func (s *Screen) ChooseEffects(m in.Beacon) {
	if w := s.usable(); w != nil && w.effects != nil {
		w.effects(m.Primary, m.Secondary)
	}
}

// Creative puts an item that a creative client made up into the player's inventory, or on the ground.
func (s *Screen) Creative(m in.CreativeSlot) {
	x := s.book.Items.Clean(m.Item)
	if !s.player.Creative() || x.Count > s.book.Items.StackSize(x) {
		return
	}
	short := s.book.Items.Shorten(x, s.Books.Texts)
	if at := int(m.Slot); at > ownResult && at < len(s.own.Slots) {
		slot := &s.own.Slots[at]
		slot.Inv.Set(slot.Index, short)
		s.own.seen.slots[at], s.own.seen.wrong[at] = x, false
	} else if at < 0 && !x.Empty() && s.drops < creativeDrops*creativeDropWait {
		s.drops += creativeDropWait
		s.player.Drop(short)
	}
}

// DropHeld throws the held item, or one of it. The client has already removed it.
func (s *Screen) DropHeld(all bool) {
	if s.player.Spectator() {
		return
	}
	held, n := s.player.Held(), int32(1)
	before := s.Inv.Get(held)
	if all {
		n = before.Count
	}
	x, w := s.Inv.Take(held, n), s.Window()
	if x.Empty() {
		return
	}
	// Dropping can change the slot again, and then the client has to hear of it.
	if at := w.places[held]; at != notInWindow {
		w.seen.wrong[at] = w.seen.wrong[at] || !item.Equal(w.seen.slots[at], before)
		w.seen.slots[at] = s.Inv.Get(held)
	}
	s.player.Drop(x)
}

// SwapHands exchanges the held item with the one in the other hand.
func (s *Screen) SwapHands() {
	if s.player.Spectator() {
		return
	}
	held := s.player.Held()
	main, off := s.Inv.Get(held), s.Inv.Get(inventory.Offhand)
	s.Inv.Set(held, off)
	s.Inv.Set(inventory.Offhand, main)
}

// Clear takes away up to most items that match, all when it is negative, and only counts them when it is 0. What the player crafts with
// and what the cursor holds belong to it.
func (s *Screen) Clear(match func(item.Stack) bool, most int) (count int) {
	take := func(x item.Stack) int32 {
		if x.Empty() || !match(x) {
			return 0
		}
		n := x.Count
		if most > 0 {
			n = min(n, int32(most-count))
		}
		count += int(n)
		return n
	}
	for _, v := range [...]*inventory.Inventory{s.Inv, s.own.crafts.in} {
		for i := range v.Len() {
			if n := take(v.Get(i)); n > 0 && most != 0 {
				v.Take(i, n)
			}
		}
	}
	if w := s.Window(); !w.Carried.Empty() {
		if n := take(w.Carried); n > 0 && most != 0 {
			if w.Carried.Count -= n; w.Carried.Count <= 0 {
				w.Carried = item.Stack{}
			}
		}
	}
	return count
}

// Grid is what the player crafts with outside of a crafting table.
func (s *Screen) Grid() *inventory.Inventory { return s.own.crafts.in }

// SetCursor replaces what the cursor holds. What it held is gone.
func (s *Screen) SetCursor(x item.Stack) { s.Window().Carried = x }
