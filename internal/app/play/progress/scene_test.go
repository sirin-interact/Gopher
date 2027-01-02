package progress

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// testData is the small version of entitytest with items that have components.
func testData(files map[string]string) *registry.Data {
	d := entitytest.New()
	items := itemtest.Data(itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "egg", Stack: 16}, itemtest.Spec{Name: "iron_chestplate", Durability: 240},
		itemtest.Spec{Name: "netherite_ingot"}, itemtest.Spec{Name: "leather_boots", Durability: 65}, itemtest.Spec{Name: "elytra", Durability: 432},
		itemtest.Spec{Name: "stick"}, itemtest.Spec{Name: "oak_planks"}, itemtest.Spec{Name: "torch"}, itemtest.Spec{Name: "coal"},
		itemtest.Spec{Name: "bow", Durability: 384}, itemtest.Spec{Name: "crossbow", Durability: 465})
	for _, name := range []key.Key{"minecraft:item", "minecraft:data_component_type"} {
		d.Reg[name] = items.Reg[name]
	}
	d.Items = items.Items
	delete(d.Tags, "minecraft:item") // they have the numbers of the items before
	itemtest.Registry(d, "enchantment", nil)
	itemtest.Registry(d, "menu", []string{"crafting"})
	itemtest.Registry(d, "dialog", []string{"links"})
	itemtest.Files(d, files)
	return d
}

// scene is a flat world with a service and everything it told others.
type scene struct {
	*Service
	t      testing.TB
	data   *registry.Data
	beings *entities.Entities
	blocks *entitytest.Blocks
	level  *tick.Level
	rules  map[key.Key]int32 // 1 when missing
	clock  time.Time
	now    uint64
	idle   int // turns in which nothing happened

	said   []text.Text
	sounds []key.Key
	given  []item.Stack
	warned []error
}

func (s *scene) Rule(_ *tick.Level, name key.Key) int32 {
	if v, ok := s.rules[name]; ok {
		return v
	}
	return 1
}
func (*scene) Difficulty(*tick.Level) uint8 { return 2 }

type nobody struct{}

func (nobody) Watchers(*entity.Entity, out.Message)                              {}
func (nobody) Near(*tick.Level, geom.Vec3, float64, *entity.Entity, out.Message) {}
func (nobody) Everyone(out.Message)                                              {}

// listener takes down what can be heard.
type listener struct {
	nobody
	s *scene
}

func (l listener) Near(_ *tick.Level, _ geom.Vec3, _ float64, _ *entity.Entity, m out.Message) {
	if m, ok := m.(*out.Sound); ok {
		l.s.sounds = append(l.s.sounds, m.Name)
	}
}

// newScene reads files, by path. change may be nil.
func newScene(t testing.TB, files map[string]string, change func(*Env)) *scene {
	t.Helper()
	return sceneOf(t, testData(files), change)
}

// sceneOf is newScene with the data of a version.
func sceneOf(t testing.TB, d *registry.Data, change func(*Env)) *scene {
	t.Helper()
	items, err := item.NewCatalog(d)
	if err != nil {
		t.Fatal(err)
	}
	table, err := enchant.Load(items)
	if err != nil {
		t.Fatal(err)
	}
	recipes, err := recipe.Load(items, table)
	if err != nil {
		t.Fatal(err)
	}
	s := &scene{t: t, data: d, blocks: entitytest.NewBlocks(d, 8), rules: map[key.Key]int32{"minecraft:limited_crafting": 0, "minecraft:spawn_mobs": 0}, clock: time.UnixMilli(1_700_000_000_000)}
	if s.beings, err = entities.New(entities.Env{Data: d, Items: items, Rules: s, Audience: listener{s: s}, Seed: 1}); err != nil {
		t.Fatal(err)
	}
	s.level = &tick.Level{Dim: &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24}, Blocks: s.blocks}
	s.beings.AddLevel(s.level)
	env := Env{
		Items: items, Recipes: recipes, Loot: loot.New(recipes), Entities: func() *entities.Entities { return s.beings }, Rule: s.Rule,
		Rand: rand.New(rand.NewPCG(1, 2)), Say: func(x text.Text) { s.said = append(s.said, x) },
		Give: func(_ *entities.Player, x item.Stack) { s.given = append(s.given, x) }, Warn: func(err error) { s.warned = append(s.warned, err) },
		Now: func() time.Time { return s.clock },
	}
	if change != nil {
		change(&env)
	}
	s.Service = New(env)
	return s
}

// person is a player with a screen and a client that keeps what it got.
type person struct {
	*entities.Player
	screen *container.Screen
	inv    *inventory.Inventory
	got    []out.Message
	levels int32
}

func (p *person) Send(m out.Message)   { p.got = append(p.got, m) }
func (p *person) Drop(item.Stack)      {}
func (p *person) Held() int            { return 0 }
func (p *person) Creative() bool       { return false }
func (p *person) Spectator() bool      { return false }
func (p *person) Levels() int32        { return p.levels }
func (p *person) AddLevels(n int32)    { p.levels += n }
func (p *person) Reward(int32)         {}
func (p *person) Rand() enchant.Rand   { return rand.New(rand.NewPCG(3, 4)) }
func (p *person) EnchantSeed() int32   { return 0 }
func (p *person) SetEnchantSeed(int32) {}

// join adds a player with what was saved, nil for somebody new.
func (s *scene) join(name string, saved *nbt.Compound) *person {
	p := &person{}
	p.inv = inventory.New(s.env.Items, inventory.PlayerSize)
	p.Player = s.beings.NewPlayer(entity.UUID{byte(len(s.players) + 1)}, name, p.inv, entities.Survival)
	p.Player.Client = p
	p.screen = container.NewScreen(s.env.Recipes, p, p.inv, nil)
	if s.Load(p.Player, saved); saved != nil {
		s.beings.LoadPlayer(p.Player, saved)
	}
	s.beings.Join(p.Player, entities.Place{Level: s.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
	s.Join(p.Player, p.screen)
	return p
}

// turns runs ticks for these players.
func (s *scene) turns(n int, list ...*person) {
	for range n {
		s.now++
		s.Begin(s.now)
		for _, p := range list {
			p.Age++
			s.turn(p)
		}
	}
}

// turn also checks that Idles does the same as Turn when it does anything.
func (s *scene) turn(p *person) {
	st := s.players[p.ID]
	if st == nil {
		return
	}
	before, heard, blown := *st, len(p.got), entities.Blown{}
	before.watch.effects = slices.Clone(before.watch.effects)
	if p.Blown != nil {
		blown = *p.Blown
	}
	if s.Idles(p.Player, s.now) {
		idle := *st
		*st = before
		if s.Turn(p.Player, s.now); len(p.got) != heard {
			s.t.Errorf("%s was idle in tick %d and gets %T", p.Name, s.now, p.got[heard])
		} else if !reflect.DeepEqual(idle, *st) || blown != (entities.Blown{}) && (p.Blown == nil || *p.Blown != blown) {
			s.t.Errorf("%s was idle in tick %d, but a turn does more", p.Name, s.now)
		}
		s.idle++
		return
	}
	if !reflect.DeepEqual(before, *st) {
		s.t.Errorf("%s was not idle in tick %d and changed", p.Name, s.now)
	}
	s.Turn(p.Player, s.now)
}

// taken returns the messages of one type since the last call and forgets all others.
func taken[M out.Message](p *person) (list []M) {
	for _, m := range p.got {
		if m, ok := m.(M); ok {
			list = append(list, m)
		}
	}
	p.got = nil
	return list
}
