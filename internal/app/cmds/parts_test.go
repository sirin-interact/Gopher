package cmds

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/sites"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// things is what the parts for execute, data, loot and function hold. Tests read and change it.
type things struct {
	disk    map[key.Key]any // files of the world: a compound, or an error for one that cannot be read
	drops   []drop
	gear    map[slotKey]item.Stack // what is not in the bag of a player
	bars    bars
	watches map[key.Key]float64
	related map[relation][]*entity.Entity
	asleep  map[geom.ChunkPos]bool // chunks that are loaded and do not move
	sky     Sky                    // of the first level

	items  *item.Catalog
	tables *loot.Tables
}

type drop struct {
	item.Stack
	at, speed geom.Vec3
	delay     int32
}

type slotKey struct {
	id entity.ID
	n  int
}

type relation struct {
	id   entity.ID
	name string
}

// newThings has the boss bar test:bar and the stopwatch test:watch.
func newThings() things {
	return things{
		disk: map[key.Key]any{}, gear: map[slotKey]item.Stack{}, related: map[relation][]*entity.Entity{}, asleep: map[geom.ChunkPos]bool{},
		bars: bars{"test:bar": {most: 100}}, watches: map[key.Key]float64{"test:watch": 1.5},
	}
}

// gameWith is a game with a datapack, whose files are given by their path.
func gameWith(files map[string]string) *game {
	g := newGame()
	g.install(files)
	return g
}

// install puts the files of a datapack over those of the version. Functions are read by New.
func (g *game) install(files map[string]string) {
	under, list := g.data.Files, g.data.Dir
	g.data.Files = func(path string) ([]byte, bool) {
		if doc, ok := files[path]; ok {
			return []byte(doc), true
		}
		return under(path)
	}
	g.data.Dir = func(prefix string) []string {
		paths := slices.Clone(list(prefix))
		for path := range files {
			if strings.HasPrefix(path, prefix) {
				paths = append(paths, path)
			}
		}
		slices.Sort(paths)
		return slices.Compact(paths)
	}
}

func (g *game) parts() Parts {
	g.catalog()
	return Parts{
		Saved: g.saved, BlockData: editor{g}, Rewriter: g, Drops: g, Slots: g, Loot: g.tables, Bars: g.bars, Stopwatches: g.stopwatches,
		Subject:    func(e *entity.Entity) loot.Entity { return subject{g, e} },
		Remains:    g.remains,
		Related:    func(e *entity.Entity, name string) []*entity.Entity { return g.related[relation{e.ID, name}] },
		Active:     func(l *tick.Level, p geom.ChunkPos) bool { return l.Blocks.Column(p) != nil && !g.asleep[p] },
		Raining:    func(l *tick.Level) bool { return l.Index == 0 && g.sky >= Rain },
		Thundering: func(l *tick.Level) bool { return l.Index == 0 && g.sky == Thunder },
		Stopwatch:  func(name key.Key) (float64, bool) { v, ok := g.watches[name]; return v, ok },
	}
}

func (g *game) stopwatches() []key.Key { return slices.Sorted(maps.Keys(g.watches)) }

// catalog reads the items and the loot tables of the data when they are first needed.
func (g *game) catalog() *item.Catalog {
	if g.items != nil {
		return g.items
	}
	items, err := item.NewCatalog(g.data)
	if err != nil {
		panic(err)
	}
	enchants, err := enchant.Load(items)
	if err != nil {
		panic(err)
	}
	book, err := recipe.Load(items, enchants)
	if err != nil {
		panic(err)
	}
	g.items, g.tables = items, loot.New(book)
	return items
}

func (g *game) saved(name key.Key) (*nbt.Compound, error) {
	switch file := g.disk[name].(type) {
	case error:
		return nil, file
	case *nbt.Compound:
		return file, nil
	}
	return nil, nil
}

// restart writes what c stored to the disk, as bytes, and returns the commands of the next run.
func (g *game) restart(t testing.TB, c *Commands) *Commands {
	t.Helper()
	for name, file := range c.Storages() {
		_, back, err := nbt.Decode(nbt.Encode(nil, "", file))
		if err != nil {
			t.Fatal(err)
		}
		g.disk[name] = back
	}
	return New(g.env())
}

const chestSize = 27

// renew takes the data away that belonged to the old block at a place. Some get slots, others with data an empty compound.
func (g editor) renew(l *tick.Level, at geom.BlockPos) {
	column := l.Blocks.Column(at.Chunk())
	column.RemoveEntity(at)
	block := g.data.BlockOf(column.Get(at.X, at.Y, at.Z))
	if block.Entity == registry.None {
		return
	}
	e := &world.BlockEntity{Type: block.Entity, Pos: at, Extra: nbt.NewCompound()}
	if n := map[key.Key]int{"minecraft:chest": chestSize, "minecraft:chiseled_bookshelf": 6, "minecraft:lectern": 1}[block.Key]; n > 0 {
		e.Data = inventory.New(g.catalog(), n)
	}
	column.PutEntity(e)
}

// chest returns the slots of the chest a test put somewhere.
func (g *game) chest(level int, at geom.BlockPos) *inventory.Inventory {
	return editor{g}.Inventory(g.levels[level], at, false)[0]
}

func blockEntity(l *tick.Level, at geom.BlockPos) *world.BlockEntity {
	if column := l.Blocks.Column(at.Chunk()); column != nil {
		return column.Entity(at)
	}
	return nil
}

// Saved returns a copy without id, x, y and z, as the real one does.
func (g editor) Saved(l *tick.Level, at geom.BlockPos) *nbt.Compound {
	e := blockEntity(l, at)
	if e == nil {
		return nil
	}
	c := e.Extra.Clone()
	if v, ok := e.Data.(*inventory.Inventory); ok {
		c.Put("Items", v.Write())
	}
	return c
}

func (g editor) SetSaved(l *tick.Level, at geom.BlockPos, data *nbt.Compound) bool {
	e := blockEntity(l, at)
	if e == nil {
		return false
	}
	e.Extra = data.Clone()
	if v, ok := e.Data.(*inventory.Inventory); ok {
		list, _ := data.List("Items")
		v.Read(list)
	}
	return true
}

func (g editor) Inventory(l *tick.Level, at geom.BlockPos, _ bool) []*inventory.Inventory {
	if e := blockEntity(l, at); e != nil {
		if v, ok := e.Data.(*inventory.Inventory); ok {
			return []*inventory.Inventory{v}
		}
	}
	return nil
}

func (g editor) Stow(l *tick.Level, at geom.BlockPos, s item.Stack) item.Stack {
	v := g.Inventory(l, at, false)[0]
	return v.Add(s, 0, v.Len())
}

// Rewrite takes only data that describes the same entity at some place, and leaves it where it is.
func (g *game) Rewrite(e *entity.Entity, data *nbt.Compound) error {
	id, _ := data.String("id")
	uuid, _ := data.Get("UUID")
	pos, _ := data.List("Pos")
	switch {
	case g.failure != nil:
		return g.failure
	case key.Key(item.Canonical(id)) != g.data.Entities[e.Type].Key:
		return fmt.Errorf("%s cannot turn into %q", g.data.Entities[e.Type].Key, id)
	case !nbt.Equal(uuid, entity.UUID(e.UUID).Ints()):
		return errors.New("another UUID")
	case pos.Len() != 3 || pos.Kind != nbt.Double:
		return errors.New("no valid position")
	}
	adopt(e, data)
	return nil
}

func adopt(e *entity.Entity, data *nbt.Compound) {
	e.Extra, e.Tags = data, nil
	tags, _ := data.List("Tags")
	for i := range tags.Len() {
		if name, ok := tags.Items[i].(string); ok {
			e.Tags = append(e.Tags, name)
		}
	}
}

func (g *game) SetVelocity(e *entity.Entity, v geom.Vec3) { e.Body.Vel = v }

// DropItem remembers the drop. What it returns is in no level, because the small registry of entities has no items.
func (g *game) DropItem(_ *tick.Level, at, speed geom.Vec3, s item.Stack, delay int32) *entity.Entity {
	if g.refuse || s.Empty() {
		return nil
	}
	g.drops = append(g.drops, drop{s, at, speed, delay})
	g.last++
	return &entity.Entity{ID: g.last, Body: entity.Body{Pos: at, Vel: speed}}
}

// slot turns the number of a slot into its place in the bag of p, or -1.
func (p *player) slot(n int) int {
	switch {
	case n >= 0 && n < inventory.MainSize:
		return n
	case n == command.SlotMainHand:
		return p.held
	case n == command.SlotOffHand:
		return inventory.Offhand
	case n >= command.SlotFeet && n <= command.SlotHead:
		return inventory.Feet + n - command.SlotFeet
	case n == command.SlotBody:
		return inventory.BodyArmor
	case n == command.SlotSaddle:
		return inventory.Saddle
	}
	return -1
}

// Slot knows the hands and the armour of animals, and all slots of players.
func (g *game) Slot(e *entity.Entity, n int) (item.Stack, bool) {
	p, player := e.Logic.(*player)
	if player && p.slot(n) >= 0 {
		return p.bag.Get(p.slot(n)), true
	}
	has := n >= command.SlotMainHand && n <= command.SlotHead && slices.Contains([]key.Key{"minecraft:cow", "minecraft:pig", "minecraft:zombie"}, g.data.Entities[e.Type].Key)
	if g.data.Entities[e.Type].Key == "minecraft:item" {
		has = n == 0
	}
	if player {
		has = n >= command.SlotEnder && n < command.SlotEnder+27 || n == command.SlotCarried || n >= command.SlotHorse && n < command.SlotHorse+4
	}
	return g.gear[slotKey{e.ID, n}], has
}

func (g *game) SetSlot(e *entity.Entity, n int, s item.Stack) bool {
	if _, ok := g.Slot(e, n); !ok || g.refuse {
		return false
	}
	if p, ok := e.Logic.(*player); ok && p.slot(n) >= 0 {
		if !s.Empty() && (n == command.SlotBody && g.catalog().EquipmentSlot(s) != "body" ||
			n == command.SlotSaddle && g.catalog().EquipmentSlot(s) != "saddle") {
			return false
		}
		p.bag.Set(p.slot(n), s)
	} else {
		g.gear[slotKey{e.ID, n}] = s
	}
	return true
}

// remains is the loot table with the name of the entity, when there is one.
func (g *game) remains(e *entity.Entity) (key.Key, bool) {
	name := key.MC("entities/" + strings.TrimPrefix(string(g.data.Entities[e.Type].Key), vanillaSpace))
	_, ok := g.data.Files(registry.PathOf("loot_table", name, ".json"))
	return name, ok
}

// subject is an entity as loot tables see it.
type subject struct {
	g *game
	e *entity.Entity
}

func (s subject) Type() registry.ID     { return s.e.Type }
func (s subject) Being() *entity.Entity { return s.e }

func (s subject) Vehicle() loot.Entity {
	for _, l := range s.g.levels {
		if e := l.Ents.ByID(s.e.Vehicle); e != nil {
			return subject{s.g, e}
		}
	}
	return nil
}

func (s subject) level() *tick.Level {
	return s.g.levels[slices.IndexFunc(s.g.levels, func(l *tick.Level) bool { return l.Dim.Key == s.e.Dim })]
}

func (s subject) Place() (w loot.World, at, origin geom.Vec3) {
	return sites.Site{Level: s.level(), Data: s.g.data}, s.e.Body.Pos, s.e.Body.Pos
}

func (s subject) Passengers() (list []loot.Entity) {
	for _, id := range s.e.Riders {
		list = append(list, subject{s.g, s.level().Ents.ByID(id)})
	}
	return list
}

func (s subject) Equipment(slot string) item.Stack {
	n, ok := map[string]int{"mainhand": command.SlotMainHand, "offhand": command.SlotOffHand, "feet": command.SlotFeet, "legs": command.SlotLegs, "chest": command.SlotChest, "head": command.SlotHead}[slot]
	if !ok {
		return item.Stack{}
	}
	stack, _ := s.g.Slot(s.e, n)
	return stack
}

func (s subject) Flag(name string) bool   { return name == "is_on_ground" && s.e.Body.OnGround }
func (subject) Component(key.Key) any     { return nil }
func (subject) Detail(string, string) any { return nil }

// addObjectives puts kills on the board, and health that only the game may write.
func (g *game) addObjectives() {
	for name, criterion := range map[string]key.Key{"kills": "dummy", "health": scoreboard.Health} {
		g.boards.Main().Add(scoreboard.Objective{Name: name, Title: text.Plain(name), Criterion: scoreboard.Criterion{Name: criterion}})
	}
}

func (g *game) setScore(owner, objective string, v int32) {
	g.boards.Main().Put(g.boards.Main().Objective(objective), owner, v)
}

// kills returns the score of an owner, 0 without one.
func (g *game) kills(owner string) int32 { return valueOf(g.boards.Main().Objective("kills"), owner) }

// bars are boss bars in memory.
type bars map[key.Key]*bar

type bar struct{ value, most int32 }

func (b bars) Names() []key.Key { return slices.Sorted(maps.Keys(b)) }

func (b bars) SetBar(name key.Key, most bool, value int32) bool {
	bar := b[name]
	switch {
	case bar == nil:
		return false
	case most:
		bar.most = value
	default:
		bar.value = value
	}
	return true
}
