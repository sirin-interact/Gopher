package bind

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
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
	// Rest are the beds. All windows of the game are opened here.
	Rest Windows
	// Maps knows the maps of the server. While it is nil, a cartography table only copies them.
	Maps container.Maps
	// Count adds to the statistics of players. It may be nil.
	Count feat.Count
	// Worn is asked before an anvil wears off, and may be nil.
	Worn func(p *entities.Player, w *container.Window, now registry.State, to *registry.State) bool
}

// visits are the statistics of opened windows by the class of their block.
var visits = map[string]key.Key{
	"ChestBlock": "minecraft:open_chest", "CopperChestBlock": "minecraft:open_chest", "WeatheringCopperChestBlock": "minecraft:open_chest",
	"TrappedChestBlock": "minecraft:trigger_trapped_chest", "BarrelBlock": "minecraft:open_barrel", "ShulkerBoxBlock": "minecraft:open_shulker_box",
	"EnderChestBlock": "minecraft:open_enderchest", "DispenserBlock": "minecraft:inspect_dispenser", "DropperBlock": "minecraft:inspect_dropper",
	"HopperBlock": "minecraft:inspect_hopper", "FurnaceBlock": "minecraft:interact_with_furnace", "BlastFurnaceBlock": "minecraft:interact_with_blast_furnace",
	"SmokerBlock": "minecraft:interact_with_smoker", "BrewingStandBlock": "minecraft:interact_with_brewingstand", "LecternBlock": "minecraft:interact_with_lectern",
	"CraftingTableBlock": "minecraft:interact_with_crafting_table", "AnvilBlock": "minecraft:interact_with_anvil", "BeaconBlock": "minecraft:interact_with_beacon",
	"GrindstoneBlock": "minecraft:interact_with_grindstone", "LoomBlock": "minecraft:interact_with_loom", "SmithingTableBlock": "minecraft:interact_with_smithing_table",
	"StonecutterBlock": "minecraft:interact_with_stonecutter", "CartographyTableBlock": "minecraft:interact_with_cartography_table",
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

// middle returns the middle of a container, which is between the halves of a double chest.
func middle(w *blocks.Window) geom.Vec3 {
	m := block.Middle(w.Entities[0].Pos)
	if w.Entities[1] != nil {
		other := block.Middle(w.Entities[1].Pos)
		m.X, m.Z = (m.X+other.X)/2, (m.Z+other.Z)/2
	}
	return m
}

// unlocks reports whether a player may look into one of the parts of a container, and tells it when not.
func (s *Screens) unlocks(p *entities.Player, at blocks.Place, w *blocks.Window, e *world.BlockEntity) bool {
	lock, locked := e.Extra.Get("lock")
	if c, ok := lock.(*nbt.Compound); ok && c.Len() == 0 {
		locked = false
	}
	asked := s.Bus != nil && s.Bus.Wants(event.KindBlockLock)
	if !locked && !asked || p.Mode == entities.Spectator {
		return true
	}
	said := command.Translate("container.isLocked", s.title(at, w))
	x := event.BlockLock{
		P: idOf(p.Entity), W: int32(at.Level.Index), Block: e.Pos, Key: p.Inventory.Get(p.Held), Verdict: byKey,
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
	if name := key.Key(x.Sound); name != "" {
		s.Blocks.Sound(at.Level, &out.Sound{
			ID: s.Blocks.Table().Data.ID("minecraft:sound_event", name), Name: name, Range: -1, Source: x.Source, At: middle(w), Entity: -1, Volume: x.Volume, Pitch: x.Pitch,
		})
	}
	return false
}

const (
	lockSounds = 4 // number of out.Sound.Source

	byKey uint8 = 1 // verdicts of event.BlockLock
	opens uint8 = 2
)

const letsGo = 4 // blocks beyond the reach of a player from which on a window closes

// station keeps a window open as long as its block is there and the player is near.
func (s *Screens) station(p *entities.Player, at blocks.Place) container.Station {
	kind, reach := s.Blocks.Table().Block(at.State), s.Blocks.Table().Data.ID("minecraft:attribute", "minecraft:block_interaction_range")
	return container.Station{At: &at.Pos, Valid: func() bool {
		now, ok := at.Level.Blocks.Get(at.Pos)
		eyes := p.Entity.Body.Pos
		eyes.Y += float64(s.Ents.Eyes(p.Entity))
		return ok && s.Blocks.Table().Block(now) == kind && s.Ents.Level(p.Entity) == at.Level && blocks.Within(eyes, at.Pos, p.Value(reach)+letsGo)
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
	if w.Kind == blocks.Container || w.Kind == blocks.Beacon {
		for _, e := range w.Entities {
			if e != nil && !s.unlocks(p, at, &w, e) {
				return
			}
		}
		if w.Fill != nil {
			w.Entities = w.Fill()
		}
	}
	st := s.station(p, at)
	heard := func(sound key.Key) func() { // once in a tick
		last := int64(-1)
		return func() { last = s.Blocks.Took(at.Level, at.Pos, sound, last) }
	}
	var window *container.Window
	switch w.Kind {
	case blocks.Crafting:
		window = screen.CraftingTable(st)
	case blocks.Anvil:
		st.Used = func() {
			s.Blocks.AnvilUsed(at.Level, at.Pos, func(now registry.State, to *registry.State) bool {
				return p.Mode != entities.Creative && (s.Worn == nil || s.Worn(p, window, now, to))
			})
		}
		window = screen.Anvil(st)
	case blocks.Enchanting:
		st.Used = func() { s.Blocks.Enchanted(at.Level, at.Pos) }
		window = screen.EnchantingTable(st, func() int32 { return s.Blocks.EnchantingPower(at.Level, at.Pos) })
	case blocks.Grindstone:
		st.Used = func() { s.Blocks.Worked(at.Level, at.Pos, "SOUND_GRINDSTONE_USED") }
		window = screen.Grindstone(st)
	case blocks.Loom:
		st.Used = heard("minecraft:ui.loom.take_result")
		window = screen.Loom(st)
	case blocks.Smithing:
		st.Used = func() { s.Blocks.Worked(at.Level, at.Pos, "SOUND_SMITHING_TABLE_USED") }
		window = screen.SmithingTable(st)
	case blocks.Stonecutting:
		st.Used = heard("minecraft:ui.stonecutter.take_result")
		window = screen.Stonecutter(st)
	case blocks.Beacon:
		window = s.beacon(screen, st, at)
	case blocks.Cartography:
		st.Used = heard("minecraft:ui.cartography_table.take_result")
		window = screen.CartographyTable(st, s.Maps)
	case blocks.EnderChest:
		if own, ok := p.Ender.(*inventory.Inventory); ok {
			if p.Mode != entities.Spectator {
				st.Closed = func() { s.Blocks.Closed(at.Level, at.Pos) }
			}
			window, _ = screen.Chest(st, own)
		}
	case blocks.Container:
		window = s.storage(p, screen, st, at, &w)
	default:
		s.Rest.Open(p, at, w)
		return
	}
	if window == nil || !screen.Open(window, s.title(at, &w)) {
		return
	}
	if window.Station.Closed != nil {
		s.Blocks.Opened(at.Level, at.Pos)
	}
	if name := visits[s.Blocks.Table().Data.BlockOf(at.State).Class]; name != "" && p.Mode != entities.Spectator {
		s.Count.Once(p.Entity, name)
	}
	if t := s.Blocks.Table(); p.Mode != entities.Spectator && t.Data.Tagged("minecraft:block", "minecraft:guarded_by_piglins", t.Block(at.State)) {
		s.Ents.AngerPiglins(p, at.Pos, true)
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

// playlist returns what tells the slot from which the jukebox below a chest has its record, or nil when that is not shown.
func (s *Screens) playlist(at blocks.Place) func() int {
	d, below := s.Blocks.Table().Data, at.Level.Blocks.Column(at.Pos.Chunk()).Entity(block.Next(at.Pos, geom.Down))
	if _, ok := turnOf(below); !ok || titles[d.BlockOf(at.State).Class] != "chest" || d.ID("minecraft:menu", "minecraft:jukebox") == registry.None {
		return nil
	}
	return func() int {
		slot, _ := turnOf(below)
		return slot
	}
}

func (s *Screens) storage(p *entities.Player, screen *container.Screen, st container.Station, at blocks.Place, w *blocks.Window) *container.Window {
	if w.Entities[0] == nil { // the first half has gone while its loot was laid out
		w.Entities[0], w.Entities[1] = w.Entities[1], nil
	}
	var parts []*inventory.Inventory
	for _, e := range w.Entities {
		if e == nil {
			continue
		}
		there, half := st.Valid, e.Pos
		d, ok := e.Data.(*blocks.Storage)
		if !ok {
			return nil
		}
		v, ok := d.Inventory.(*inventory.Inventory)
		if !ok {
			return nil
		}
		parts = append(parts, v)
		st.Valid = func() bool { return there() && s.Blocks.Held(at.Level, half) == blocks.Inventory(v) } // chunks come back with everything anew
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
	if turn := s.playlist(at); turn != nil && len(parts) == 1 {
		return screen.Playlist(st, parts[0], turn)
	}
	window, err := screen.Chest(st, parts...)
	if err != nil {
		s.Log.Errorf("Cannot open the chest at %v: %v", at.Pos, err)
		return nil
	}
	return window
}

func (s *Screens) Sleep(p *entities.Player, at geom.BlockPos) { s.Rest.Sleep(p, at) }
