package registry

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestPaths(t *testing.T) {
	for _, x := range []struct {
		folder, ending, path string
		name                 key.Key
	}{
		{"loot_table", ".json", "data/minecraft/loot_table/chests/igloo_chest.json", "minecraft:chests/igloo_chest"},
		{"worldgen/biome", ".json", "data/my_pack/worldgen/biome/a.json", "my_pack:a"},
		{"structure", ".nbt", "data/a.b-c/structure/x/y/z.nbt", "a.b-c:x/y/z"},
	} {
		if got := PathOf(x.folder, x.name, x.ending); got != x.path {
			t.Errorf("PathOf(%s) = %s, want %s", x.name, got, x.path)
		}
		if got, ok := NameOf(x.path, x.folder, x.ending); !ok || got != x.name {
			t.Errorf("NameOf(%s) = %s, %v, want %s", x.path, got, ok, x.name)
		}
	}
	for _, path := range []string{
		"", "data/", "data/minecraft", "data/minecraft/recipe", "pack.mcmeta", "assets/minecraft/recipe/a.json", "minecraft/recipe/a.json",
		"data/minecraft/recipes/a.json", "data/minecraft/recipe.json", "data/minecraft/recipe/a.nbt", "data/minecraft/advancement/recipe/a.json", "data/recipe/a.json",
	} {
		if name, ok := NameOf(path, "recipe", ".json"); ok {
			t.Errorf("%q is the recipe %s", path, name)
		}
	}
}

func TestSaveState(t *testing.T) {
	d := &Data{
		Blocks: []Block{{Key: "minecraft:air"}, {Key: "minecraft:lever", First: 1, Default: 2, Props: []Property{{Name: "face", Values: []string{"floor", "wall"}, Stride: 2}, {Name: "powered", Values: []string{"true", "false"}, Stride: 1}}}},
	}
	d.States = make([]StateInfo, 5)
	for s := 1; s < 5; s++ {
		d.States[s].Block = 1
	}
	b := &d.Blocks[1]
	for s := State(0); s < 5; s++ {
		for _, version := range []int32{ShortStates - 1, ShortStates} {
			d.Version.Data = version
			got := d.SaveState(s)
			name, properties := "Name", "Properties"
			if version == ShortStates {
				name, properties = "id", "properties"
			}
			var want any
			switch {
			case version == ShortStates && s == d.BlockOf(s).Default:
				want = string(d.BlockOf(s).Key)
			case s == 0:
				want = nbt.NewCompound().Put(name, "minecraft:air")
			default:
				want = nbt.NewCompound().Put(name, "minecraft:lever").Put(properties,
					nbt.NewCompound().Put("face", b.Props[0].Values[b.Index(s, 0)]).Put("powered", b.Props[1].Values[b.Index(s, 1)]))
			}
			if !nbt.Equal(got, want) {
				t.Errorf("state %d of version %d is %v, want %v", s, version, nbt.Format(got), nbt.Format(want))
			}
		}
	}
}
