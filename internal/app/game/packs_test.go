package game

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// cupboard keeps datapacks in memory.
type cupboard struct {
	pack string
	data *registry.Data

	mu    sync.Mutex
	names []string
	files map[string]map[string]string
}

func (s *cupboard) put(name string, files map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.files[name] == nil {
		s.names = append(s.names, name)
	}
	s.files[name] = files
}

func (s *cupboard) Datapacks() ([]port.Datapack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := []port.Datapack{{Name: "vanilla", Source: port.OfGame}}
	for _, name := range s.names {
		p := port.Datapack{Name: name, Source: port.OfWorld, Description: text.Plain("about " + name)}
		if s.files[name]["pack.mcmeta"] == "damaged" {
			p.Problem = "nobody can read it"
		}
		list = append(list, p)
	}
	return list, nil
}

func (s *cupboard) ReadDatapacks(names []string, warn func(error)) (*registry.Fresh, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := versionpack.Options{Pack: s.pack, Bundle: s.pack + "d", Warn: warn}
	for _, name := range names {
		if files, ok := s.files[name]; ok {
			fs := fstest.MapFS{"pack.mcmeta": {Data: []byte(`{"pack":{"min_format":1,"max_format":999}}`)}}
			for path, doc := range files {
				fs[path] = &fstest.MapFile{Data: []byte(doc)}
			}
			o.Datapacks = append(o.Datapacks, versionpack.Datapack{Name: name, FS: fs})
		}
	}
	return versionpack.Reload(o, s.data)
}

func (s *cupboard) MakeDatapack(string, text.Text) error { return errors.New("no room") }

func TestDatapacksOfEveryVersion(t *testing.T) {
	var shelves sync.Map
	withPacks(t, 1, func(pack string, d *registry.Data) port.DatapackStore {
		s := &cupboard{pack: pack, data: d, files: map[string]map[string]string{}}
		shelves.Store(d, s)
		return s
	}, func(t *testing.T, r *rig, _ *host) {
		v, _ := shelves.Load(r.data)
		packs := v.(*cupboard)
		r.until("the list of datapacks", func() (ok bool) { r.do(func() { ok = len(r.packs.known) > 0 }); return ok })
		a := r.join("Alice")
		itself := func(want string) {
			t.Helper()
			if said := r.run("scoreboard players get Alice runs"); !strings.Contains(said, want) {
				t.Errorf("want %q, got %q", want, said)
			}
		}
		again := func(line string, ok bool) {
			t.Helper()
			before := r.log.count("were read again")
			said := r.run(line)
			if !strings.Contains(said, "eloading") && !strings.Contains(said, "abling data pack") {
				t.Errorf("%s: %s", line, said)
			}
			if ok {
				r.until("the data to be read again", func() bool { return r.log.count("were read again") > before })
			}
		}
		r.must("scoreboard objectives add runs dummy")
		r.must("scoreboard players set Alice runs 0")
		r.must("advancement grant Alice only minecraft:story/root")

		// A plugin has a recipe of its own, takes one away and replaces another one.
		apple, stick, dirt := itemOf(r.data, "minecraft:apple"), itemOf(r.data, "minecraft:stick"), itemOf(r.data, "minecraft:dirt")
		one := func(id registry.ID) recipe.Choice { return recipe.Choice{Items: recipe.Ingredient{id}} }
		r.do(func() {
			for _, name := range []key.Key{"minecraft:stick", "minecraft:chest"} {
				if !r.book.Remove(name) {
					t.Errorf("there is no recipe %s", name)
				}
			}
			for name, result := range map[key.Key]registry.ID{"plugin:apple": apple, "minecraft:chest": stick} {
				if err := r.book.AddCrafting(name, 1, []recipe.Choice{one(dirt)}, item.Stack{Item: result, Count: 1}); err != nil {
					t.Error(err)
				}
			}
			r.progress.RecipesChanged()
		})
		r.must("recipe give Alice plugin:apple")

		first := map[string]string{
			"data/a/function/load.mcfunction":          "scoreboard players add Alice runs 1",
			"data/a/function/reward.mcfunction":        "scoreboard players add @s runs 100",
			"data/minecraft/tags/function/load.json":   `{"values":["a:load"]}`,
			"data/a/advancement/first.json":            `{"criteria":{"x":{"trigger":"minecraft:tick"}},"rewards":{"function":"a:reward"},"display":{"title":"First","description":"","icon":{"id":"minecraft:stone"}}}`,
			"data/a/advancement/hard.json":             `{"criteria":{"x":{"trigger":"minecraft:impossible"},"y":{"trigger":"minecraft:impossible"}}}`,
			"data/a/loot_table/box.json":               `{"pools":[{"rolls":1,"entries":[{"type":"minecraft:item","name":"minecraft:emerald"}]}]}`,
			"data/a/recipe/gem.json":                   `{"type":"minecraft:crafting_shapeless","ingredients":["minecraft:dirt","minecraft:dirt"],"result":{"id":"minecraft:diamond"}}`,
			"data/a/tags/block/soft.json":              `{"values":["minecraft:stone"]}`,
			"data/minecraft/tags/block/climbable.json": `{"values":["minecraft:stone"]}`,
			"data/a/predicate/yes.json":                `{"condition":"minecraft:random_chance","chance":1}`,
			"data/a/broken.txt":                        "",
			"data/a/advancement/broken.json":           `{"criteria":`,
		}
		packs.put("file/first", first)
		again("reload", true)
		a.wait(3)
		itself("has 101 [runs]")
		for _, line := range []string{"function a:load", "loot give Alice loot a:box", "recipe give Alice a:gem", "advancement grant Alice only a:hard x"} {
			if said := r.run(line); strings.Contains(said, "nknown") || strings.Contains(said, "<--") {
				t.Errorf("%s: %s", line, said)
			}
		}
		if n := a.count("emerald"); n != 1 {
			t.Errorf("Alice has %d emeralds", n)
		}
		r.do(func() {
			who := a.personHere()
			if !r.progress.Has(who.body.Entity, "minecraft:story/root", "") || !r.progress.Has(who.body.Entity, "a:first", "") {
				t.Error("an advancement is lost")
			}
			for name, there := range map[key.Key]bool{"plugin:apple": true, "minecraft:stick": false, "minecraft:chest": true, "a:gem": true, "minecraft:furnace": true} {
				if r.book.Has(name) != there {
					t.Errorf("recipe %s is there: %v", name, !there)
				}
			}
		})
		tags, reset := false, false
		for _, m := range a.read() {
			switch m := m.(type) {
			case *out.Tags:
				tags = tags || len(m.Tags["minecraft:block"]["a:soft"]) == 1
			case *out.Advancements:
				reset = reset || tags && m.Reset
			}
		}
		if !tags || !reset {
			t.Errorf("the client was told about tags: %v, and about advancements: %v", tags, reset)
		}

		// What stays counts, also for somebody who comes later. The present files replace all others.
		delete(first, "data/a/loot_table/box.json")
		first["data/a/function/load.mcfunction"] = "scoreboard players add Alice runs 1000"
		first["data/a/advancement/hard.json"] = `{"criteria":{"y":{"trigger":"minecraft:impossible"},"x":{"trigger":"minecraft:impossible"},"a":{"trigger":"minecraft:impossible"}}}`
		packs.put("file/first", first)
		packs.put("file/second", map[string]string{"data/b/function/new.mcfunction": "scoreboard players set Alice runs 7", "data/a/tags/block/soft.json": `{"replace":true,"values":["minecraft:dirt"]}`})
		again("reload", true)
		a.wait(3)
		itself("has 1102 [runs]")
		if said := r.run("loot give Alice loot a:box"); !strings.Contains(said, "find element 'a:box'") {
			t.Errorf("a table that is gone: %s", said)
		}
		r.do(func() {
			if !r.progress.Has(a.personHere().body.Entity, "a:hard", "x") {
				t.Error("a criterion is lost")
			}
		})
		r.must("function b:new")
		itself("has 7 [runs]")

		// A damaged one changes nothing and says why.
		packs.put("file/third", map[string]string{"pack.mcmeta": "[", "data/b/function/new.mcfunction": "say no"})
		again("reload", false)
		r.until("a word about the damage", func() bool { return r.log.count("file/third: pack.mcmeta") > 0 })
		r.must("function b:new")
		if said := r.run("datapack list"); !strings.Contains(said, "[vanilla (built-in)], [file/first (world)], [file/second (world)]") || !strings.Contains(said, "[file/third (world)]") {
			t.Errorf("the list is %s", said)
		}
		again(`datapack disable "file/second"`, false)
		r.until("the end of a function", func() bool { return strings.Contains(r.run("function b:new"), "nknown") })
		if said := r.run(`datapack enable "file/second" first`); !strings.Contains(said, "Enabling") {
			t.Error(said)
		}
		r.until("the function", func() bool { return !strings.Contains(r.run("function b:new"), "nknown") })
		if said := r.run("datapack list enabled"); !strings.Contains(said, "[file/second (world)], [vanilla (built-in)], [file/first (world)]") {
			t.Errorf("the list is %s", said)
		}
		for line, want := range map[string]string{
			`datapack enable "file/first"`: "already enabled", `datapack disable "file/x"`: "Unknown data pack", `datapack disable vanilla`: "cannot be disabled",
		} {
			if said := r.run(line); !strings.Contains(said, want) {
				t.Errorf("%s: %s", line, said)
			}
		}
		r.do(func() {
			c, _ := r.levels.info.Raw.Compound("DataPacks")
			if got := strings.Join(namesIn(c, "Enabled"), " ") + "|" + strings.Join(namesIn(c, "Disabled"), " "); got != "file/second vanilla file/first|file/third" {
				t.Errorf("level.dat has %s", got)
			}
		})
	})
}

func (*cupboard) Bundle(d *registry.Data) []byte { return versionpack.Bundle(d) }
