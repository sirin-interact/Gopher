package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/game"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	overworld = key.Key("minecraft:overworld")
	nether    = key.Key("minecraft:the_nether")
	theEnd    = key.Key("minecraft:the_end")

	worldFile    = "paper-world.yml"
	blocksAChunk = 16
	flatType     = "minecraft:flat"
)

// newWorld describes the world that is created when there is none in dir.
func (s *site) newWorld(dir string) *store.NewWorld {
	c := s.settings
	seed := rand.Int64()
	if c.Seed != nil {
		seed = *c.Seed
	}
	if _, err := os.Stat(filepath.Join(dir, "level.dat")); err != nil && c.LevelType != flatType {
		s.log.Warnf("Gopher cannot make terrain of the type %s yet, so the new world %q is flat", strings.TrimPrefix(string(c.LevelType), "minecraft:"), c.LevelName)
	}
	return &store.NewWorld{Seed: seed, GameType: int32(c.Gamemode), Difficulty: c.Difficulty, Hardcore: c.Hardcore, Structures: true, Dimensions: flatWorld()}
}

// flatWorld has the layers of Minecraft's usual flat world. The nether and the end wait for a generator.
func flatWorld() *nbt.Compound {
	layers := nbt.NewList(nbt.CompoundKind)
	for _, l := range []struct {
		block  string
		height int32
	}{{"bedrock", 1}, {"dirt", 2}, {"grass_block", 1}} {
		layers.Append(nbt.NewCompound().Put("block", "minecraft:"+l.block).Put("height", l.height))
	}
	flat := nbt.NewCompound().Put("biome", "minecraft:plains").PutBool("features", false).PutBool("lakes", false).
		Put("layers", layers).Put("structure_overrides", nbt.NewList(nbt.String))
	dimension := func(kind key.Key, generator *nbt.Compound) *nbt.Compound {
		return nbt.NewCompound().Put("type", string(kind)).Put("generator", generator)
	}
	noise := func(settings string, biomes *nbt.Compound) *nbt.Compound {
		return nbt.NewCompound().Put("type", "minecraft:noise").Put("settings", settings).Put("biome_source", biomes)
	}
	return nbt.NewCompound().
		Put(string(overworld), dimension(overworld, nbt.NewCompound().Put("type", flatType).Put("settings", flat))).
		Put(string(nether), dimension(nether, noise("minecraft:nether", nbt.NewCompound().Put("type", "minecraft:multi_noise").Put("preset", "minecraft:nether")))).
		Put(string(theEnd), dimension(theEnd, noise("minecraft:end", nbt.NewCompound().Put("type", "minecraft:the_end"))))
}

// land is a dimension with its settings.
type land struct {
	config.World
	refusal error
	reach   []int32 // in chunks, by entity type
}

// lands reads the settings of dimensions when they are first needed. Only the tick goroutine uses it.
type lands struct {
	site  *site
	level *store.Level
	known map[key.Key]*land
}

// nameOf is what Paper calls the world of a dimension.
func nameOf(level string, dim key.Key) string {
	switch dim {
	case overworld:
		return level
	case nether:
		return level + "_nether"
	case theEnd:
		return level + "_the_end"
	}
	return level + "_" + strings.NewReplacer(":", "_", "/", "_").Replace(string(dim))
}

func (l *lands) of(dim key.Key) (*land, error) {
	if w := l.known[dim]; w != nil {
		return w, nil
	}
	c := l.site.settings
	name := nameOf(c.LevelName, dim)
	w := &land{}
	var err error
	// Up to 1.21.11 the file is in the world folder, not in that of the dimension.
	if w.World, err = c.World(name, filepath.Join(l.level.Folder(dim), worldFile), filepath.Join(c.WorldContainer, name, worldFile)); err != nil {
		return nil, err
	}
	if g := c.Generators[name]; g.Generator != "" {
		w.refusal = fmt.Errorf("its generator %s is a plugin", g.Generator)
	}
	if w.AntiXray.Enabled {
		l.site.log.Warnf("Anti-xray is on for %s, but Gopher does not hide ores yet", name)
	}
	w.reach = reachOf(l.site.data, &w.Tracking, c.EntityRange)
	l.known[dim] = w
	return w, nil
}

func (l *lands) world(dim key.Key) game.World {
	w, err := l.of(dim)
	if err != nil {
		l.site.log.Errorf("The settings of %s cannot be read, so it gets those of the overworld: %v", dim, err)
		w = l.known[overworld]
		l.known[dim] = w
	}
	return game.World{Simulation: w.SimulationDistance, AutoSave: w.AutoSaveInterval, Refusal: w.refusal, Reach: func(kind registry.ID) int32 { return w.reach[kind] }}
}

// reachOf turns the tracking distances into chunks for every entity type. Types that clients never see stay invisible.
func reachOf(d *registry.Data, t *config.Tracking, percent int) []int32 {
	reach := make([]int32, len(d.Entities))
	for i := range reach {
		e := &d.Entities[i]
		if e.TrackRange <= 0 {
			continue
		}
		blocks := t.Other
		switch category := d.Enums["MobCategory"][e.Category]; {
		case e.Key == "minecraft:player":
			blocks = t.Player
		case strings.HasSuffix(string(e.Key), "_display"):
			blocks = t.Display
		case category == "monster":
			blocks = t.Monster
		case category == "misc":
			blocks = t.Misc
		case category != "":
			blocks = t.Animal
		}
		reach[i] = int32((blocks*percent/100 + blocksAChunk - 1) / blocksAChunk)
	}
	return reach
}

func permissionsOf(c *config.Config) (*cmds.Permissions, error) {
	list, err := c.Permissions()
	if err != nil {
		return nil, err
	}
	words := [...]string{config.Operators: "op", config.NotOperators: "!op", config.Everybody: "true", config.Nobody: "false"}
	doc := map[string]any{}
	for _, p := range list {
		children := map[string]any{}
		for name, given := range p.Children {
			children[name] = given
		}
		doc[p.Name] = map[string]any{"default": words[p.Default], "children": children}
	}
	return cmds.ParsePermissions(doc)
}

func plainLists(aliases map[string][]string) map[string]any {
	doc := map[string]any{}
	for name, lines := range aliases {
		list := make([]any, len(lines))
		for i, line := range lines {
			list[i] = line
		}
		doc[name] = list
	}
	return doc
}
