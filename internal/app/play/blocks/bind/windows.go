package bind

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Screens implements Windows with the windows of the container package.
type Screens struct {
	Blocks *blocks.Blocks
	Ents   *entities.Entities
	Log    blocks.Logger
	// Of returns the screen of a player, or nil when it has none.
	Of func(*entities.Player) *container.Screen
	// Unlocks reports whether an item is the key of a lock in its saved form.
	Unlocks func(lock any, key item.Stack) bool
	// Bus tells plugins who opens containers, with a lock or without one. It may be nil.
	Bus event.Bus
	// Rest opens what is no container: command blocks and beds.
	Rest Windows
	// Maps knows the maps of the server. While it is nil, a cartography table only copies them.
	Maps container.Maps
	// Worn is asked before an anvil wears off, and may be nil.
	Worn func(p *entities.Player, w *container.Window, now registry.State, to *registry.State) bool
}

var _ Windows = (*Screens)(nil)

// titles are the names of windows by the class of their block.
var titles = map[string]string{
	"ChestBlock": "chest", "TrappedChestBlock": "chest", "CopperChestBlock": "chest", "WeatheringCopperChestBlock": "chest", "BarrelBlock": "barrel",
	"ShulkerBoxBlock": "shulkerBox", "EnderChestBlock": "enderchest", "FurnaceBlock": "furnace", "BlastFurnaceBlock": "blast_furnace", "SmokerBlock": "smoker",
	"BrewingStandBlock": "brewing", "DispenserBlock": "dispenser", "DropperBlock": "dropper", "HopperBlock": "hopper", "CraftingTableBlock": "crafting",
	"AnvilBlock": "repair", "EnchantingTableBlock": "enchant", "GrindstoneBlock": "grindstone_title", "LoomBlock": "loom", "SmithingTableBlock": "upgrade",
	"StonecutterBlock": "stonecutter", "BeaconBlock": "beacon", "CartographyTableBlock": "cartography_table", "CrafterBlock": "crafter", "LecternBlock": "lectern",
}

func (s *Screens) title(at blocks.Place, w *blocks.Window) text.Text {
	for _, e := range w.Entities {
		if e == nil {
			continue
		}
		if name, ok := e.Extra.Get("CustomName"); ok {
			return text.Text{Value: name}
		}
	}
	name := titles[s.Blocks.Table().Data.BlockOf(at.State).Class]
	if w.Entities[1] != nil {
		name = "chestDouble"
	}
	return text.Text{Value: nbt.NewCompound().Put("translate", "container."+name)}
}

// unlocks reports whether a player may look into a container, and tells it when not.
func (s *Screens) unlocks(p *entities.Player, at blocks.Place, e *world.BlockEntity) bool {
	lock, locked := e.Extra.Get("lock")
	if c, ok := lock.(*nbt.Compound); ok && c.Len() == 0 {
		locked = false
	}
	asked := s.Bus != nil && s.Bus.Wants(event.KindBlockLock)
	if !locked && !asked || p.Mode == entities.Spectator {
		return true
	}
	said := command.Translate("container.isLocked", s.title(at, &blocks.Window{Entities: [2]*world.BlockEntity{e}}))
	x := event.BlockLock{
		P: idOf(p.Entity), W: int32(at.Level.Index), Block: at.Pos, Key: p.Inventory.Get(p.Held), Verdict: byKey,
		Said: &said, Sound: "minecraft:block.chest.locked", Source: lockSounds, Volume: 1, Pitch: 1,
	}
	if asked {
		s.Bus.Fire(&x)
	}
	if x.Verdict == opens || x.Verdict == byKey && (!locked || s.Unlocks == nil || s.Unlocks(lock, x.Key)) {
		return true
	}
	if x.Said != nil {
		p.Tell(*x.Said, true)
	}
	if name := key.Key(x.Sound); name != "" && p.Client != nil {
		p.Client.Send(&out.Sound{
			ID: s.Blocks.Table().Data.ID("minecraft:sound_event", name), Name: name, Range: -1, Source: x.Source, At: p.Entity.Body.Pos, Entity: -1, Volume: x.Volume, Pitch: x.Pitch,
		})
	}
	return false
}

const (
	lockSounds = 4 // number of out.Sound.Source

	byKey uint8 = 1 // verdicts of event.BlockLock
	opens uint8 = 2
)

const letsGo = 8 // blocks from which on a window closes

// station keeps a window open as long as its block is there and the player is near.
func (s *Screens) station(p *entities.Player, at blocks.Place) container.Station {
	kind := s.Blocks.Table().Block(at.State)
	return container.Station{At: &at.Pos, Valid: func() bool {
		now, ok := at.Level.Blocks.Get(at.Pos)
		return ok && s.Blocks.Table().Block(now) == kind && s.Ents.Level(p.Entity) == at.Level && between(p.Entity.Body.Pos, block.Middle(at.Pos)) <= letsGo*letsGo
	}}
}

func (s *Screens) Open(p *entities.Player, at blocks.Place, w blocks.Window) {
	if w.Kind == blocks.SignText {
		if p.Client != nil {
			p.Client.Send(&out.BlockChange{Pos: at.Pos, State: at.State}) // which it may not have heard of yet
			p.Client.Send(&out.OpenSign{Pos: at.Pos, Front: w.Front})
		}
		return
	}
	if w.Kind == blocks.CommandEditor {
		// The editor asks for the data that clients do not get otherwise.
		if kind, data := s.Blocks.CommandData(at.Level, at.Pos); data != nil && p.Client != nil {
			p.Client.Send(&out.BlockEntityData{Pos: at.Pos, Type: kind, Data: data})
		}
		return
	}
	screen := s.Of(p)
	if screen == nil {
		return
	}
	if w.Kind == blocks.Container {
		for i, e := range w.Entities {
			if e == nil {
				continue
			}
			half := at
			half.Pos = e.Pos
			if i > 0 {
				half.State, _ = at.Level.Blocks.Get(e.Pos)
			}
			if !s.unlocks(p, half, e) {
				return
			}
			if d, ok := e.Data.(*blocks.Storage); ok && d.Sealed() && p.Mode == entities.Spectator {
				p.Tell(command.Translate("container.spectatorCantOpen"), true)
				return
			}
		}
		if w.Fill != nil && p.Mode != entities.Spectator {
			w.Entities = w.Fill()
		}
	}
	st := s.station(p, at)
	var window *container.Window
	switch w.Kind {
	case blocks.Crafting:
		window = screen.CraftingTable(st)
	case blocks.Anvil:
		st.Used = func() {
			s.Blocks.AnvilUsed(at.Level, at.Pos, func(now registry.State, to *registry.State) bool {
				return s.Worn == nil || s.Worn(p, window, now, to)
			})
		}
		window = screen.Anvil(st)
	case blocks.Enchanting:
		window = screen.EnchantingTable(st, func() int32 { return s.Blocks.EnchantingPower(at.Level, at.Pos) })
	case blocks.Grindstone:
		window = screen.Grindstone(st)
	case blocks.Loom:
		window = screen.Loom(st)
	case blocks.Smithing:
		window = screen.SmithingTable(st)
	case blocks.Stonecutting:
		window = screen.Stonecutter(st)
	case blocks.Beacon:
		window = s.beacon(screen, st, at)
	case blocks.Cartography:
		last := int64(-1)
		st.Used = func() { last = s.Blocks.MapMade(at.Level, at.Pos, last) }
		window = screen.CartographyTable(st, s.Maps)
	case blocks.EnderChest:
		if own, ok := p.Ender.(*inventory.Inventory); ok {
			window, _ = screen.Chest(st, own)
		}
	case blocks.Container:
		window = s.storage(p, screen, st, at, &w)
	default:
		s.Rest.Open(p, at, w)
		return
	}
	if window != nil && screen.Open(window, s.title(at, &w)) && window.Station.Closed != nil {
		s.Blocks.Opened(at.Level, at.Pos)
	}
}

// beacon shows a beacon. How large its pyramid is may change meanwhile.
func (s *Screens) beacon(screen *container.Screen, st container.Station, at blocks.Place) *container.Window {
	b := &container.Beacon{}
	b.Levels, b.Primary, b.Secondary = s.Blocks.Beacon(at)
	there := st.Valid
	st.Valid = func() bool {
		b.Levels, _, _ = s.Blocks.Beacon(at)
		return there()
	}
	st.Used = func() { s.Blocks.TuneBeacon(at, b.Primary, b.Secondary) }
	return screen.Beacon(st, b)
}

func (s *Screens) storage(p *entities.Player, screen *container.Screen, st container.Station, at blocks.Place, w *blocks.Window) *container.Window {
	var parts []*inventory.Inventory
	for _, e := range w.Entities {
		if e == nil {
			continue
		}
		d, ok := e.Data.(*blocks.Storage)
		if !ok {
			return nil
		}
		v, ok := d.Inventory.(*inventory.Inventory)
		if !ok {
			return nil
		}
		parts = append(parts, v)
	}
	if len(parts) == 0 {
		return nil
	}
	if p.Mode != entities.Spectator {
		st.Closed = func() { s.Blocks.Closed(at.Level, at.Pos) }
	}
	switch m := w.Entities[0].Data.(*blocks.Storage).Machine.(type) {
	case *oven:
		return screen.Furnace(st, m.Furnace)
	case *stand:
		return screen.BrewingStand(st, m.Brewing)
	case *crafter:
		return screen.Crafter(st, m.Crafter)
	case *lectern:
		if !m.Readable() {
			return nil
		}
		return screen.Lectern(st, m.Lectern, func() bool { return p.Mode != entities.Adventure })
	}
	switch s.Blocks.Table().Data.BlockOf(at.State).Class {
	case "ShulkerBoxBlock":
		return screen.ShulkerBox(st, parts[0])
	case "HopperBlock":
		return screen.Hopper(st, parts[0])
	case "DispenserBlock", "DropperBlock":
		return screen.Dispenser(st, parts[0])
	}
	window, err := screen.Chest(st, parts...)
	if err != nil {
		s.Log.Errorf("Cannot open the chest at %v: %v", at.Pos, err)
		return nil
	}
	return window
}

func (s *Screens) Sleep(p *entities.Player, at geom.BlockPos) { s.Rest.Sleep(p, at) }
