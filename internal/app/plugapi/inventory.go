package plugapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const menuRegistry = "minecraft:menu"

// menus says which type of inventory the plugin API sees in a menu, and how many slots the menu has above those of the player.
var menus = map[key.Key]struct {
	kind  string
	slots int
}{
	"minecraft:generic_9x1": {"CHEST", 9}, "minecraft:generic_9x2": {"CHEST", 18}, "minecraft:generic_9x3": {"CHEST", 27},
	"minecraft:generic_9x4": {"CHEST", 36}, "minecraft:generic_9x5": {"CHEST", 45}, "minecraft:generic_9x6": {"CHEST", 54},
	"minecraft:generic_3x3": {"DISPENSER", 9}, "minecraft:crafter_3x3": {"CRAFTER", 9}, "minecraft:anvil": {"ANVIL", 3},
	"minecraft:beacon": {"BEACON", 1}, "minecraft:blast_furnace": {"BLAST_FURNACE", 3}, "minecraft:brewing_stand": {"BREWING", 5},
	"minecraft:crafting": {"WORKBENCH", 10}, "minecraft:enchantment": {"ENCHANTING", 2}, "minecraft:furnace": {"FURNACE", 3},
	"minecraft:grindstone": {"GRINDSTONE", 3}, "minecraft:hopper": {"HOPPER", 5}, "minecraft:lectern": {kindLectern, 1},
	"minecraft:loom": {"LOOM", 4}, "minecraft:merchant": {"MERCHANT", 3}, "minecraft:shulker_box": {kindShulker, 27},
	"minecraft:smithing": {"SMITHING", 4}, "minecraft:smoker": {"SMOKER", 3}, "minecraft:cartography_table": {"CARTOGRAPHY", 3},
	"minecraft:stonecutter": {"STONECUTTER", 2}, "minecraft:jukebox": {"JUKEBOX", 1},
}

// menuOfKind is menus the other way round, without the chests, whose menu depends on their size.
var menuOfKind = func() map[string]key.Key {
	list := map[string]key.Key{"DROPPER": "minecraft:generic_3x3"}
	for name, about := range menus {
		if about.kind != kindChest {
			list[about.kind] = name
		}
	}
	return list
}()

const (
	kindPlayer   = "PLAYER"
	kindEnder    = "ENDER_CHEST"
	kindCrafting = "CRAFTING" // the four slots next to the picture of a player
	kindChest    = "CHEST"    // also of everything that plugins make without a menu
	kindShulker  = "SHULKER_BOX"
	kindLectern  = "LECTERN"
)

// kindsOfBlocks are the types of inventories whose blocks have another name.
var kindsOfBlocks = map[string]string{"brewing_stand": "BREWING", "crafting_table": "WORKBENCH", "enchanting_table": "ENCHANTING",
	"cartography_table": "CARTOGRAPHY", "smithing_table": "SMITHING"}

func kindOfBlock(block key.Key) string {
	name := strings.TrimPrefix(string(block), "minecraft:")
	switch {
	case kindsOfBlocks[name] != "":
		return kindsOfBlocks[name]
	case strings.HasSuffix(name, "shulker_box"):
		return kindShulker
	case strings.HasSuffix(name, "chest") && name != "ender_chest":
		return kindChest
	case strings.HasSuffix(name, "_shelf"):
		return "SHELF"
	}
	return strings.ToUpper(name)
}

// content is what tells one inventory from another: its first slots and how many there are.
type content struct {
	first any // *inventory.Inventory, or *container.Window for slots that exist only there
	slots int
}

// shelf is an inventory that plugins know by a number.
type shelf struct {
	id        int32
	key       content
	mount     *mount // the first two slots, or nil
	parts     []*inventory.Inventory
	window    *container.Window // instead of parts
	kind      string
	menu      registry.ID
	title     *text.Text
	at        *Loc
	holder    int32
	made      bool    // by a plugin, which gives it back
	revisions []int64 // per slot, only for a plugin's own inventory
	freed     bool    // as soon as nobody looks at it
	shown     int     // windows that a plugin opened over it
	used      uint64
}

// mount is an animal whose saddle and armor are the first slots of an inventory.
type mount struct {
	game  *entities.Entities
	beast *entity.Entity
}

var mountSlots = [...]uint8{entities.Saddle, entities.BodyArmor}

func (m *mount) get(slot int) item.Stack {
	if l := entities.LivingOf(m.beast); l != nil {
		return l.Gear[mountSlots[slot]]
	}
	return item.Stack{}
}

func (s *shelf) len() int { return s.key.slots }

func (s *shelf) get(slot int) item.Stack {
	if s.window != nil {
		return s.window.Slots[slot].Get()
	}
	if s.mount != nil {
		if slot < len(mountSlots) {
			return s.mount.get(slot)
		}
		slot -= len(mountSlots)
	}
	for _, p := range s.parts {
		if slot < p.Len() {
			return p.Seen(slot)
		}
		slot -= p.Len()
	}
	return item.Stack{}
}

// leftover reports whether a container has vanished with something in it.
func (s *shelf) leftover() bool {
	return slices.ContainsFunc(s.parts, func(p *inventory.Inventory) bool {
		for i := range p.Len() {
			if p.Retired() && !p.Seen(i).Empty() {
				return true
			}
		}
		return false
	})
}

func (s *shelf) set(slot int, it item.Stack) {
	if s.window != nil {
		if to := &s.window.Slots[slot]; to.Inv != nil {
			to.Inv.Set(to.Index, it)
		} else {
			s.window.Replace(slot, it)
		}
		return
	}
	if s.mount != nil {
		if slot < len(mountSlots) {
			s.mount.game.Harness(s.mount.beast, mountSlots[slot], it)
			return
		}
		slot -= len(mountSlots)
	}
	for _, p := range s.parts {
		if slot < p.Len() {
			p.Change(slot, it)
			return
		}
		slot -= p.Len()
	}
}

// shelves are the inventories that plugins know.
type shelves struct {
	byID      map[int32]*shelf
	byContent map[content]*shelf
	byHolder  map[int32][]*shelf // of those who have some
	last      int32
	now       uint64
}

const (
	shelfLife  = 10 * 60 * 20      // ticks that the number of an inventory of the game stays valid without use
	leftLife   = 24 * 60 * 60 * 20 // the same while only plugins still see what is in it, which they may put back
	sweepEvery = 60 * 20

	manyShelves = 100_000 // more than that looks like a leak in a plugin
)

// known returns the inventory with this content, or nil when plugins have not seen it yet.
func (s *shelves) known(k content) *shelf {
	x := s.byContent[k]
	if x != nil {
		x.used = s.now
	}
	return x
}

func (s *shelves) put(x *shelf) *shelf {
	if known := s.known(x.key); known != nil {
		return known
	}
	s.last++
	x.id, x.used = s.last, s.now
	s.byID[x.id], s.byContent[x.key] = x, x
	if x.holder != nobody {
		s.byHolder[x.holder] = append(s.byHolder[x.holder], x)
	}
	return x
}

func (s *shelves) drop(x *shelf) {
	delete(s.byID, x.id)
	delete(s.byContent, x.key)
	if x.holder == nobody {
		return
	}
	if left := slices.DeleteFunc(s.byHolder[x.holder], func(y *shelf) bool { return x == y }); len(left) > 0 {
		s.byHolder[x.holder] = left
	} else {
		delete(s.byHolder, x.holder)
	}
}

func (s *shelves) dropHolder(id int32) {
	for _, x := range slices.Clone(s.byHolder[id]) {
		s.free(x)
	}
}

// free forgets an inventory once nobody looks at it any more.
func (s *shelves) free(x *shelf) {
	if x.freed = true; x.shown == 0 {
		s.drop(x)
	}
}

// sweep forgets what the game owns and nobody asked for lately. Whoever needs it again gets another number.
func (s *shelves) sweep(now uint64) {
	if s.now = now; now%sweepEvery != 0 {
		return
	}
	for _, x := range s.byID {
		if unused := now - x.used; !x.made && x.holder == nobody && unused > shelfLife && (unused > leftLife || !x.leftover()) {
			s.drop(x)
		}
	}
}

func (a *API) shelf(id int32) (*shelf, error) {
	x := a.shelves.byID[id]
	if x == nil {
		return nil, ErrGone
	}
	x.used = a.shelves.now
	return x, nil
}

func (a *API) slot(id, slot int32) (*shelf, error) {
	x, err := a.shelf(id)
	if err == nil && (slot < 0 || int(slot) >= x.len()) {
		return nil, fmt.Errorf("%w: an inventory of %d slots has none with the number %d", ErrArgument, x.len(), slot)
	}
	return x, err
}

func (x *shelf) content(slot int) SlotContent {
	result := SlotContent{Stack: x.get(slot)}
	if x.revisions != nil {
		result.Revision = x.revisions[slot]
	}
	return result
}

func (o ops) InvSlot(id, slot int32) (SlotContent, error) {
	x, err := o.api.slot(id, slot)
	if err != nil {
		return SlotContent{}, err
	}
	return x.content(int(slot)), nil
}

func (o ops) InvSlots(id int32) ([]SlotContent, error) {
	x, err := o.api.shelf(id)
	if err != nil {
		return nil, err
	}
	slots := make([]SlotContent, x.len())
	for i := range slots {
		slots[i] = x.content(i)
	}
	return slots, nil
}

func (o ops) InvWriteBack(id, slot int32, revision int64, it item.Stack) (int64, error) {
	x, err := o.api.slot(id, slot)
	if err != nil {
		return 0, err
	}
	if revision <= 0 || x.revisions == nil || x.revisions[slot] != revision || x.parts[0].Retired() {
		return 0, nil
	}
	x.set(int(slot), it)
	return x.revisions[slot], nil
}

func (o ops) InvGet(id, slot int32) (item.Stack, error) {
	x, err := o.api.slot(id, slot)
	if err != nil {
		return item.Stack{}, err
	}
	return x.get(int(slot)), nil
}

func (o ops) InvAll(id int32) ([]item.Stack, error) {
	x, err := o.api.shelf(id)
	if err != nil {
		return nil, err
	}
	list := make([]item.Stack, x.len())
	for i := range list {
		list[i] = x.get(i)
	}
	return list, nil
}

func (o ops) InvSet(id, slot int32, it item.Stack) error {
	x, err := o.api.slot(id, slot)
	if err == nil {
		x.set(int(slot), it)
	}
	return err
}

// InvSetAll empties the slots behind the end of the list.
func (o ops) InvSetAll(id int32, items []item.Stack) error {
	x, err := o.api.shelf(id)
	if err != nil {
		return err
	}
	if len(items) > x.len() {
		return fmt.Errorf("%w: %d items for %d slots", ErrArgument, len(items), x.len())
	}
	for i := range x.len() {
		var it item.Stack
		if i < len(items) {
			it = items[i]
		}
		x.set(i, it)
	}
	return nil
}

func (o ops) InvInfo(id int32) (InvInfo, error) {
	x, err := o.api.shelf(id)
	if err != nil {
		return InvInfo{}, err
	}
	return InvInfo{Kind: x.kind, Size: int32(x.len()), Menu: int32(x.menu), Title: x.title, At: x.at, Holder: x.holder}, nil
}

const (
	row       = 9
	mostSlots = 6 * row
)

// InvCreate makes an inventory for a plugin. menu is -1 for one that nobody can open as it is, or for a chest of any size.
func (o ops) InvCreate(size, menu int32, title text.Text) (int32, error) {
	if size <= 0 || size > mostSlots {
		return noShelf, fmt.Errorf("%w: an inventory with %d slots", ErrArgument, size)
	}
	x := &shelf{kind: kindChest, menu: registry.ID(menu), title: &title, holder: nobody, made: true}
	switch {
	case size == inventory.PlayerSize:
		x.kind, x.menu = kindPlayer, registry.None
	case menu == noMenu && size%row == 0:
		x.menu = o.api.data.ID(menuRegistry, key.MC(fmt.Sprintf("generic_9x%d", size/row)))
	}
	if x.menu != registry.None {
		about, ok := menus[o.api.data.Reg[menuRegistry].Key(x.menu)]
		if !ok || about.slots != int(size) {
			return noShelf, fmt.Errorf("%w: menu %d with %d slots", ErrArgument, menu, size)
		}
		x.kind = about.kind
	}
	x.parts = []*inventory.Inventory{inventory.New(o.api.game.Items, int(size))}
	// Watch the backing inventory so equal replacements and window clicks count too.
	revisions := make([]int64, size)
	x.revisions = revisions
	x.parts[0].Watch(func(slot int) { revisions[slot]++ })
	x.key = content{x.parts[0], int(size)}
	return o.api.shelves.put(x).id, nil
}

func (a *API) freeInventory(id int32) {
	if x := a.shelves.byID[id]; x != nil {
		a.shelves.free(x)
	}
}

// contentOf is false for no inventory at all.
func contentOf(parts []*inventory.Inventory) (k content, ok bool) {
	for _, p := range parts {
		if p == nil {
			return content{}, false
		}
		k.slots += p.Len()
	}
	if len(parts) == 0 {
		return content{}, false
	}
	k.first = parts[0]
	return k, true
}

func (a *API) shelve(x shelf) int32 {
	k, ok := contentOf(x.parts)
	if x.mount != nil && (ok || len(x.parts) == 0) {
		k, ok = content{x.mount.beast, k.slots + len(mountSlots)}, true
	}
	if !ok {
		return noShelf
	}
	x.key = k
	return a.shelves.put(&x).id
}

func (o ops) BlockInventory(w int32, p geom.BlockPos, whole bool) (int32, error) {
	if o.api.game.Blocks == nil {
		return noShelf, ErrUnsupported
	}
	l, _, err := o.api.chunk(w, p.Chunk())
	if err != nil {
		return noShelf, err
	}
	return o.api.HolderOf(l, p, whole), nil
}

// HolderOf returns the number by which plugins know the inventory of a block, or -1. Whoever opens a window over the
// inventory of a block calls it first, so that plugins can tell which block it is.
func (a *API) HolderOf(l *tick.Level, p geom.BlockPos, whole bool) int32 {
	return a.shelfAt(l, p, a.game.Blocks.Inventory(l, p, whole)...)
}

func (a *API) shelfAt(l *tick.Level, p geom.BlockPos, parts ...*inventory.Inventory) int32 {
	if k, ok := contentOf(parts); !ok {
		return noShelf
	} else if x := a.shelves.known(k); x != nil {
		return x.id
	}
	s, _ := l.Blocks.Get(p)
	kind := kindOfBlock(a.data.BlockOf(s).Key)
	where := Loc{W: int32(l.Index), X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
	return a.shelve(shelf{parts: parts, kind: kind, menu: a.menuFor(kind), at: &where, holder: nobody})
}

// Contents returns the slots of the inventory that plugins know by a number, or nil for one that is gone.
func (a *API) Contents(number int32) []*inventory.Inventory {
	x, err := a.shelf(number)
	if err != nil {
		return nil
	}
	return x.parts
}

// menuFor returns the menu that belongs to a type of inventory. That of a chest depends on its size.
func (a *API) menuFor(kind string) registry.ID {
	if name, ok := menuOfKind[kind]; ok {
		return a.data.ID(menuRegistry, name)
	}
	return registry.None
}

// Values of the parameter which of entity.inventory.
const (
	carried uint8 = iota
	enderChest
)

// EntityInventory returns -1 for what the entity does not have.
func (o ops) EntityInventory(id int32, which uint8) (int32, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return noShelf, err
	}
	p, ok := e.Logic.(*entities.Player)
	if !ok && which == carried {
		return o.api.CargoOf(e), nil
	} else if !ok {
		return noShelf, nil
	}
	x := shelf{kind: kindPlayer, menu: registry.None, holder: idOf(e)}
	from := p.Inventory
	if which == enderChest {
		x.kind, from = kindEnder, p.Ender
	} else if which != carried {
		return noShelf, fmt.Errorf("%w: no inventory %d", ErrArgument, which)
	}
	v, ok := from.(*inventory.Inventory)
	if !ok {
		return noShelf, nil
	}
	x.parts = []*inventory.Inventory{v}
	return o.api.shelve(x), nil
}

// CargoOf returns the number by which plugins know what a vehicle or a being carries, or -1.
func (a *API) CargoOf(e *entity.Entity) int32 {
	v, ok := a.game.Entities.Cargo(e).(*inventory.Inventory)
	if !ok {
		return a.bagOf(e)
	}
	x := shelf{parts: []*inventory.Inventory{v}, kind: kindChest, holder: idOf(e)}
	if v.Len() == hopperSize {
		x.kind = "HOPPER"
	}
	if x.menu = a.menuFor(x.kind); v.Len() == chestSize {
		x.menu = a.data.ID(menuRegistry, "minecraft:generic_9x3")
	}
	return a.shelve(x)
}

func (a *API) bagOf(e *entity.Entity) int32 {
	if _, ok := e.Logic.(*entities.Mob); !ok {
		return noShelf
	}
	x := shelf{kind: kindChest, menu: registry.None, holder: idOf(e)}
	if v, ok := a.game.Entities.Bag(e).(*inventory.Inventory); ok {
		x.parts = []*inventory.Inventory{v}
	}
	if a.game.Entities.Saddled(e.Type) {
		x.mount = &mount{a.game.Entities, e}
	}
	return a.shelve(x)
}

const (
	hopperSize = 5
	chestSize  = 27
)

// InvViewers returns the players who look at an inventory now.
func (o ops) InvViewers(id int32) ([]int32, error) {
	x, err := o.api.shelf(id)
	if err != nil {
		return nil, err
	}
	var list []int32
	for _, s := range o.api.game.Sessions.Players() {
		w := o.api.game.Screen(bodyOf(s)).Window()
		if w == x.window || len(x.parts) > 0 && w.Shows(x.parts[0]) || x.mount != nil && w.MountID() == idOf(x.mount.beast) {
			list = append(list, idOf(s.Body()))
		}
	}
	return list, nil
}

// menuOf returns the menu in which players see an inventory, or None. Slots of a window belong only to who has it open.
func (a *API) menuOf(x *shelf) registry.ID {
	switch {
	case x.window != nil:
		return registry.None
	case x.menu != registry.None:
		return x.menu
	}
	size := x.len()
	if x.kind == kindPlayer {
		size = 5 * row
	}
	if size%row != 0 || size > mostSlots {
		return registry.None
	}
	return a.data.ID(menuRegistry, key.MC(fmt.Sprintf("generic_9x%d", size/row)))
}
