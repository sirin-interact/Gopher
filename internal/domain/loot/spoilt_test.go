package loot

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// spoiltFolders have the files of a datapack that this package reads.
var spoiltFolders = []string{"loot_table", "predicate", "item_modifier", "enchantment", "trade_set", "villager_trade"}

type spoiltData struct {
	*registry.Data
	files map[string][]string
	docs  map[string][]byte
	good  *Tables
}

// town is a world whose creatures can be compared.
type town struct{ world }

func (town) About(e *entity.Entity) Entity { return &hero{mob{}, e} }

const longestRoll = 3 * time.Second // on a machine that does other things as well

// FuzzSpoilt uses files of the game after somebody has changed a few places in them. They may be left out, but nothing may
// break or take for ever.
func FuzzSpoilt(f *testing.F) {
	var versions []spoiltData
	for _, d := range itemtest.OldestAndNewest(f, loadPack) {
		v := spoiltData{Data: d, files: map[string][]string{}, docs: map[string][]byte{}, good: tables(f, d)}
		for _, folder := range spoiltFolders {
			v.files[folder] = d.Dir("data/minecraft/" + folder + "/")
			for _, path := range v.files[folder] {
				v.docs[path], _ = d.File(path)
			}
		}
		versions = append(versions, v)
	}
	for seed := range uint64(300) {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, seed uint64) {
		v := &versions[seed%uint64(len(versions))]
		s := &itemtest.Spoiler{Rand: rand.New(rand.NewPCG(seed, 1))}
		var folder string
		for len(v.files[folder]) == 0 {
			folder = spoiltFolders[s.IntN(len(spoiltFolders))]
		}
		for range 5 {
			s.Learn(v.docs[v.files[folder][s.IntN(len(v.files[folder]))]])
		}
		path := v.files[folder][s.IntN(len(v.files[folder]))]
		doc := s.Spoil(v.docs[path])
		begun := time.Now()
		defer func() {
			took, failure := time.Since(begun), recover()
			if len(doc) > 5000 {
				doc = append(doc[:5000:5000], "..."...)
			}
			if failure != nil {
				t.Logf("%s: %s", path, doc)
				panic(failure)
			}
			if took > longestRoll {
				t.Errorf("%s takes %v: %s", path, took, doc)
			}
		}()
		l := &Tables{parser: v.good.parser, loaded: map[key.Key]loaded{}}
		items := *v.good.items
		items.Data = itemtest.Overlay(v.Data, map[string][]byte{path: doc})
		l.items, l.tables = &items, l
		if seed%3 > 0 {
			l.Warn = func(error) {}
		}
		if seed%5 > 0 {
			l.Server = town{world{food: 1}}
		}
		stone := registry.State(1)
		contexts := []*Context{
			{Rand: s.Rand},
			{Rand: s.Rand, Luck: 2, Explosion: 3, ByPlayer: true, State: &stone, World: place{}, Tool: l.stack("diamond_pickaxe", 1), Damage: true, This: &mob{}, Attacker: &mob{}, Direct: &mob{},
				Dynamic: func(key.Key) []item.Stack { return []item.Stack{l.stack("brick", 1)} }, BlockEntity: func(registry.ID) (any, bool) { return nil, false }},
		}
		name := key.MC(strings.TrimSuffix(strings.TrimPrefix(path, "data/minecraft/"+folder+"/"), ".json"))
		apple := l.stack("apple", 3)
		for _, x := range contexts {
			switch folder {
			case "loot_table":
				list, _ := l.Roll(nil, name, x)
				for _, st := range list {
					l.items.Encode(st)
				}
			case "predicate":
				if holds, err := l.Predicate(name); err == nil {
					holds(x)
				}
			case "item_modifier":
				if change, err := l.Modifier(name); err == nil {
					l.items.Encode(change(x, apple))
				}
			case "trade_set", "villager_trade":
				sets := v.files["trade_set"]
				if folder == "villager_trade" {
					path = sets[s.IntN(len(sets))]
				}
				set := key.MC(strings.TrimSuffix(strings.TrimPrefix(path, "data/minecraft/trade_set/"), ".json"))
				offers, _ := l.Offers(set, x)
				if len(offers) > 1000 {
					t.Fatalf("%d offers", len(offers))
				}
				for i := range offers {
					offers[i].Price(l.items)
				}
			case "enchantment":
				l.useSpells(s.Rand, name, x)
			}
		}
	})
}

// useSpells does with an enchantment whatever can be done with one.
func (t *Tables) useSpells(r *rand.Rand, name key.Key, x *Context) {
	table, _ := enchant.Load(t.items)
	if table == nil {
		return
	}
	t.enchantments = table
	spells, _ := t.Spells()
	id := t.items.Data.ID(enchant.Registry, name)
	for _, what := range []string{"iron_sword", "bow", "crossbow", "trident", "fishing_rod", "iron_chestplate", "iron_boots", "apple"} {
		plain := t.stack(what, 1)
		table.Select(r, plain, 1+r.Int32N(30), []registry.ID{id})
		table.Offers(r, 15, plain)
		table.Compatible(id, id)
		for _, level := range []int32{1, 5, 255} {
			st := table.With(plain, []enchant.Level{{ID: id, Level: level}})
			table.Worth(st)
			for q := range Quantity(len(quantityNames)) {
				spells.Change(q, "mainhand", st, 1, x)
			}
			for _, slot := range []string{"mainhand", "chest", "feet", ""} {
				deeds := spells.Stabbed(spells.Ticked(nil, slot, st, x), slot, st, x)
				for _, side := range []Side{Attacker, Victim, Missile} {
					deeds = spells.After(deeds, side, slot, st, x)
				}
				spells.Grounded(spells.Launched(deeds, st, x), st, x)
				spells.Immune(slot, st, x)
				deeds, works := spells.Moved(nil, slot, st, x, nil)
				spells.Moved(deeds, slot, st, x, works)
				spells.Boosts(nil, slot, st)
				spells.Lives(slot, st)
			}
			spells.Binds(st)
			spells.Vanishes(st)
			for v := range voices {
				spells.Voice(v, st)
			}
		}
	}
}
