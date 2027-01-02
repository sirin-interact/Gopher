package plugapi

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const noView int32 = -1

// ViewOpen returns the number of the window, or -1 when another plugin refused. Nobody gets the own inventory in a window that
// shows it below anyway.
func (o ops) ViewOpen(id, i int32, title text.Text) (int32, error) {
	a := o.api
	p, _, err := a.player(id)
	if err != nil {
		return noView, err
	}
	x, err := a.shelf(i)
	if err == nil && x.away() { // others have their turn while its chunk is loaded
		if err = a.fetch(x); err == nil {
			p, _, err = a.player(id)
		}
	}
	if err != nil {
		return noView, err
	}
	if x.mount != nil && a.game.Mount != nil && !p.Dead() {
		if !a.game.Mount(p, x.mount.beast, title) {
			return noView, nil
		}
		return a.game.Screen(p).Window().ID(), nil
	}
	menu := a.menuOf(x)
	if menu == registry.None || x.kind == "JUKEBOX" || p.Dead() { // clients have other slots in that one
		return noView, fmt.Errorf("%w: the inventory cannot be opened", ErrState)
	}
	if x.holder == id && x.kind == kindPlayer {
		return noView, nil
	}
	parts := x.parts
	if x.kind == kindPlayer {
		parts = append(parts[:1:1], inventory.New(a.game.Items, 5*row-x.len()))
	}
	screen, station := a.game.Screen(p), container.Station{Valid: a.lasts(x), Lent: x.made}
	look := a.looks(p, x, &station)
	var w *container.Window
	switch x.kind {
	case kindShulker:
		w = screen.ShulkerBox(station, parts[0])
	case kindLectern:
		if w = a.lectern(p, x, screen, station); w == nil {
			return noView, fmt.Errorf("%w: there is no book on the lectern", ErrState)
		}
	default:
		w = screen.Plain(a.data.Reg[menuRegistry].Key(menu), station, parts...)
	}
	for i := x.len(); i < len(w.Slots) && w.Slots[i].Inv != w.Player; i++ {
		w.Slots[i].Accept = nothing // the last row of a player's inventory has empty places
	}
	a.shelves.byContent[content{w, topSlots(w)}] = x
	x.shown++
	if !screen.Open(w, title) || screen.Window() != w {
		a.forgetWindow(w)
		return noView, nil
	}
	look()
	return w.ID(), nil
}

// looks lets the lid of a container move for somebody who looks into it, once the returned call says that the window is open.
func (a *API) looks(p *entities.Player, x *shelf, station *container.Station) (begin func()) {
	if len(x.berths) == 0 || x.at == nil || p.Mode == entities.Spectator || a.game.Works == nil {
		return func() {}
	}
	l, err := a.level(x.at.W)
	if err != nil {
		return func() {}
	}
	at, open := x.berths[0].at, false
	station.Closed = func() {
		if open {
			a.game.Works.Look(l, at, false)
		}
	}
	return func() {
		open = true
		a.game.Works.Look(l, at, true)
	}
}

// lectern returns the window over a book on a lectern, which need not have a block, or nil when there is nothing to read.
func (a *API) lectern(p *entities.Player, x *shelf, screen *container.Screen, station container.Station) *container.Window {
	l := container.LecternOf(a.game.Items, x.parts[0])
	if x.at != nil && a.game.Works != nil {
		if level, at, _, err := a.place(*x.at); err == nil {
			block := blockAt(at)
			if there := a.game.Works.Lectern(level, block); there != nil && there.Slots == x.parts[0] {
				l, station.At = there, &block
			}
		}
	}
	if !l.Readable() {
		return nil
	}
	return screen.Lectern(station, l, func() bool { return p.Mode != entities.Adventure })
}

// around is what the window of a table depends on.
type around struct {
	shelves func() int32
	maps    container.Maps
	at      *geom.BlockPos
}

func (a *API) around(l *tick.Level, at geom.BlockPos) around {
	return around{func() int32 {
		if a.game.Blocks == nil {
			return 0
		}
		return a.game.Blocks.EnchantingPower(l, at)
	}, a.game.Maps, &at}
}

// tables are the blocks whose windows a plugin can open anywhere, by their menu, and the names of these windows.
var tables = map[key.Key]struct {
	title string
	open  func(*container.Screen, around) *container.Window
}{
	"minecraft:crafting": {"crafting", func(s *container.Screen, x around) *container.Window {
		return s.CraftingTable(container.Station{At: x.at})
	}},
	"minecraft:anvil": {"repair", func(s *container.Screen, x around) *container.Window { return s.Anvil(container.Station{At: x.at}) }},
	"minecraft:enchantment": {"enchant", func(s *container.Screen, x around) *container.Window {
		return s.EnchantingTable(container.Station{At: x.at}, x.shelves)
	}},
	"minecraft:grindstone": {"grindstone_title", func(s *container.Screen, x around) *container.Window {
		return s.Grindstone(container.Station{At: x.at})
	}},
	"minecraft:loom": {"loom", func(s *container.Screen, x around) *container.Window { return s.Loom(container.Station{At: x.at}) }},
	"minecraft:smithing": {"upgrade", func(s *container.Screen, x around) *container.Window {
		return s.SmithingTable(container.Station{At: x.at})
	}},
	"minecraft:stonecutter": {"stonecutter", func(s *container.Screen, x around) *container.Window {
		return s.Stonecutter(container.Station{At: x.at})
	}},
	"minecraft:cartography_table": {"cartography_table", func(s *container.Screen, x around) *container.Window {
		return s.CartographyTable(container.Station{At: x.at}, x.maps)
	}},
}

// ViewOpenBlock opens the window of a block that need not be there, and that stays open wherever the player goes. It returns
// -1 when another plugin refused.
func (o ops) ViewOpenBlock(id, menu int32, where Loc) (int32, error) {
	a := o.api
	p, _, err := a.player(id)
	if err != nil {
		return noView, err
	}
	name := a.data.Reg[menuRegistry].Key(registry.ID(menu))
	table, ok := tables[name]
	if !ok {
		return noView, fmt.Errorf("%w: no window of a block for the menu %q", ErrUnsupported, name)
	}
	if p.Dead() {
		return noView, fmt.Errorf("%w: %s is dead", ErrState, p.Name)
	}
	l, pos, _, err := a.place(where)
	if err != nil {
		return noView, err
	}
	screen := a.game.Screen(p)
	w := table.open(screen, a.around(l, blockAt(pos)))
	title := text.Text{Value: nbt.NewCompound().Put("translate", "container."+table.title)}
	if !screen.Open(w, title) || screen.Window() != w {
		a.forgetWindow(w)
		return noView, nil
	}
	return w.ID(), nil
}

func nothing(item.Stack) bool { return false }

// lasts tells whether an inventory is still the one in the game. What was saved with a chunk or a player must not be taken
// out of the old copy as well.
func (a *API) lasts(x *shelf) func() bool {
	if x.holder != nobody {
		return func() bool { return a.find(entity.ID(x.holder)) != nil }
	}
	if x.at == nil {
		return nil
	}
	p, _ := position(*x.at)
	at, w := blockAt(p), x.at.W
	return func() bool {
		l, err := a.level(w)
		return err == nil && l.Blocks.Column(at.Chunk()) != nil && slices.Equal(a.game.Blocks.Inventory(l, at, len(x.parts) > 1), x.parts)
	}
}

func (o ops) ViewClose(id int32, reason string) error {
	p, _, err := o.api.player(id)
	if err != nil {
		return err
	}
	o.api.game.Screen(p).Close(container.Reason(reason))
	return nil
}

func (o ops) ViewCursor(id int32) (item.Stack, error) {
	p, _, err := o.api.player(id)
	if err != nil {
		return item.Stack{}, err
	}
	return o.api.game.Screen(p).Window().Carried, nil
}

func (o ops) ViewSetCursor(id int32, it item.Stack) error {
	p, _, err := o.api.player(id)
	if err != nil {
		return err
	}
	o.api.game.Screen(p).SetCursor(it)
	return nil
}

// ViewInfo describes the window a player looks at, or the one that plugins are asked about right now.
func (o ops) ViewInfo(id int32) (ViewInfo, error) {
	a := o.api
	p, s, err := a.player(id)
	if err != nil {
		return ViewInfo{}, err
	}
	x := a.meet(s)
	w, number := x.opening, x.nextView()
	if w == nil {
		w = a.game.Screen(p).Window()
		number = w.ID()
	}
	v := ViewInfo{View: number, Top: a.topOf(p, w), Menu: noMenu, Title: text.Plain("")}
	if w.Kind != "" {
		v.Menu, v.Title = int32(a.data.ID(menuRegistry, w.Kind)), x.title
	}
	return v, nil
}

// topSlots counts the slots above those of the player.
func topSlots(w *container.Window) int {
	n := 0
	for n < len(w.Slots) && (w.Slots[n].Inv == nil || w.Slots[n].Inv != w.Player) {
		n++
	}
	return n
}

// topOf returns the inventory above the slots of the player in a window. Slots that belong to no inventory, such as those
// of a crafting grid with its result, are one of their own as long as the window is open.
func (a *API) topOf(p *entities.Player, w *container.Window) int32 {
	n := topSlots(w)
	if n == 0 {
		return noShelf
	}
	if id := w.MountID(); id != 0 {
		if e := a.find(entity.ID(id)); e != nil {
			return a.CargoOf(e)
		}
	}
	if x := a.shelves.byContent[content{w, n}]; x != nil {
		return x.id
	}
	x := shelf{kind: kindOf(w), menu: a.data.ID(menuRegistry, w.Kind), holder: nobody}
	if at := w.Station.At; at != nil {
		x.at = &Loc{W: a.locOf(p.Entity).W, X: float64(at.X), Y: float64(at.Y), Z: float64(at.Z)}
	}
	if _, table := tables[w.Kind]; !table { // what lies on one belongs to its window
		x.parts = partsOf(w.Slots[:n])
	}
	if x.parts != nil {
		if len(x.parts) == 1 && p.Ender == entities.Inventory(x.parts[0]) {
			x.kind, x.menu, x.holder = kindEnder, registry.None, idOf(p.Entity) // as for EntityInventory
		}
		return a.shelve(x)
	}
	x.window, x.key = w, content{w, n}
	return a.shelves.put(&x).id
}

// partsOf returns the inventories that some slots show from beginning to end, or nil when they show anything else.
func partsOf(slots []inventory.Slot) (parts []*inventory.Inventory) {
	for len(slots) > 0 {
		v := slots[0].Inv
		if v == nil || v.Len() > len(slots) {
			return nil
		}
		for i := range v.Len() {
			if slots[i].Inv != v || slots[i].Index != i {
				return nil
			}
		}
		parts, slots = append(parts, v), slots[v.Len():]
	}
	return parts
}

func kindOf(w *container.Window) string {
	if w.Kind == "" {
		return kindCrafting
	}
	if about, ok := menus[w.Kind]; ok && w.Kind != "minecraft:jukebox" { // that one shows the chest on a jukebox
		return about.kind
	}
	return kindChest
}

const lastWindowNumber = 100

// nextView is the number that the next window of a player gets.
func (p *peer) nextView() int32 { return p.lastView%lastWindowNumber + 1 }

func (a *API) forgetWindow(w *container.Window) {
	k := content{w, topSlots(w)}
	x := a.shelves.byContent[k]
	if x == nil {
		return
	}
	delete(a.shelves.byContent, k)
	if x.window != w {
		x.shown--
	}
	if x.window == w || x.freed && x.shown == 0 {
		a.shelves.drop(x)
	}
}
