package main

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/game"
	"github.com/sirin-interact/gopher/internal/app/play/cartography"
	"github.com/sirin-interact/gopher/internal/app/play/encounters"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

const (
	overworld = key.Key("minecraft:overworld")
	nether    = key.Key("minecraft:the_nether")
	theEnd    = key.Key("minecraft:the_end")

	debugWorld     = key.Key("minecraft:debug_all_block_states")
	debugOverworld = 779 // first protocol in which the other dimensions of such a world are usual ones

	worldFile    = "paper-world.yml"
	blocksAChunk = 16
)

// newWorld describes the world that is created when there is none in dir.
func (s *site) newWorld(dir string) *store.NewWorld {
	c := s.settings
	seed := rand.Int64()
	if c.Seed != nil {
		seed = *c.Seed
	}
	warnf := s.log.Warnf
	if _, err := os.Stat(filepath.Join(dir, "level.dat")); err == nil {
		warnf = func(string, ...any) {} // about settings that only count for new worlds
	}
	return &store.NewWorld{
		Seed: seed, GameType: int32(c.Gamemode), Difficulty: c.Difficulty, Hardcore: c.Hardcore, Structures: c.Structures, BonusChest: s.line.BonusChest,
		Dimensions: dimensionsOf(s.data, c.LevelType, c.GeneratorSettings, warnf),
		DataPacks:  slices.DeleteFunc(slices.Clone(c.InitialPacks), func(name string) bool { return name == vanillaPack }), Disabled: c.InitialOff,
		Features: s.data.Features,
	}
}

// dimensionsOf returns the dimensions of a type of world. Like the game it falls back to normal worlds and classic layers.
func dimensionsOf(d *registry.Data, kind key.Key, settings string, warnf func(string, ...any)) *nbt.Compound {
	dimensions, err := presetOf(d, kind)
	if err != nil {
		warnf("level-type %s is unknown, so the new world is a normal one: %v", kind, err)
		return nil
	}
	if kind == debugWorld && d.Version.Protocol < debugOverworld {
		for _, v := range dimensions.All() {
			if dim, ok := v.(*nbt.Compound); ok {
				dim.Put("generator", nbt.NewCompound().Put("type", "minecraft:debug"))
			}
		}
	}
	if settings = strings.TrimSpace(settings); settings == "" || settings == "{}" {
		return dimensions
	}
	main, _ := dimensions.Compound(string(overworld))
	generator, _ := main.Compound("generator")
	if name, _ := generator.String("type"); name != "minecraft:flat" {
		warnf("generator-settings only count for worlds of the type flat, not for %s", kind)
		return dimensions
	}
	layers, err := flatSettings(d, settings)
	if err != nil {
		warnf("generator-settings are not used, the new world gets grass on dirt: %v", err)
		return dimensions
	}
	generator.Put("settings", layers)
	return dimensions
}

// addedDimensions returns the dimensions that datapacks have, in the form of the settings of a world.
func addedDimensions(d *registry.Data, logger log.Logger) *nbt.Compound {
	found := nbt.NewCompound()
	for _, path := range d.Dir("data/") {
		name, ok := registry.NameOf(path, "dimension", ".json")
		if !ok {
			continue
		}
		file, _ := d.File(path)
		v, err := versionpack.NBT(file)
		if entry, ok := v.(*nbt.Compound); err == nil && ok && entry.Has("type") && entry.Has("generator") {
			found.Put(string(name), entry)
			continue
		}
		logger.Errorf("The dimension %s of a datapack stays closed, because its file has no type and no generator, %v", name, err)
	}
	return found
}

func presetOf(d *registry.Data, kind key.Key) (*nbt.Compound, error) {
	name := registry.PathOf("worldgen/world_preset", kind, ".json")
	file, ok := d.File(name)
	if !ok {
		return nil, fmt.Errorf("there is no file %s", name)
	}
	v, err := versionpack.NBT(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	preset, _ := v.(*nbt.Compound)
	dimensions, ok := preset.Compound("dimensions")
	if !ok {
		return nil, fmt.Errorf("%s has no dimensions", name)
	}
	return dimensions, nil
}

func flatSettings(d *registry.Data, settings string) (*nbt.Compound, error) {
	v, err := versionpack.NBT([]byte(settings))
	if err != nil {
		return nil, err
	}
	layers, ok := v.(*nbt.Compound)
	if !ok {
		return nil, errors.New("they are no JSON object")
	}
	if _, err := chunks.ReadFlat(d, layers); err != nil && !errors.Is(err, chunks.ErrBeyondLayers) {
		return nil, err
	}
	return layers, nil
}

// land is a dimension with its settings.
type land struct {
	config.World
	generator string  // the plugin that makes its chunks
	reach     []int32 // in chunks, by entity type
	heights   []int32 // in blocks
}

// lands reads the settings of dimensions when they are first needed.
type lands struct {
	site   *site
	config *config.Config
	level  *store.Level

	mu    sync.Mutex
	known map[key.Key]*land
}

// of also takes what plugins call the world, because the settings name it so.
func (l *lands) of(dim key.Key, name string) (*land, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if w := l.known[dim]; w != nil {
		return w, nil
	}
	c := l.config
	w := &land{generator: c.Generators[name].Generator}
	var err error
	// Up to 1.21.11 the file is in the world folder, not in that of the dimension.
	files := []string{filepath.Join(l.level.Folder(dim), worldFile), filepath.Join(c.WorldContainer, name, worldFile)}
	if w.World, err = c.World(name, files...); err != nil {
		return nil, err
	}
	l.site.drawSeeds(&w.Seeds, name, files)
	if p := c.Generators[name].BiomeProvider; p != "" {
		l.site.log.Warnf("The settings name the biome provider %s for %s, but only a generator can bring one yet", p, name)
	}
	w.reach, w.heights = reachOf(l.site.data, &w.Tracking, c.EntityRange), heightsOf(l.site.data, &w.TrackingHeights)
	l.known[dim] = w
	return w, nil
}

func (l *lands) orUsual(dim key.Key, name string) *land {
	w, err := l.of(dim, name)
	if err != nil {
		l.site.log.Errorf("The settings of %s cannot be read, so it gets those of the overworld: %v", dim, err)
		l.mu.Lock()
		defer l.mu.Unlock()
		w = l.known[overworld]
		l.known[dim] = w
	}
	return w
}

func (l *lands) world(dim key.Key, name string) game.World {
	w := l.orUsual(dim, name)
	return game.World{
		Orders: ordersOf(&w.World, l.site.log.Warnf), WindowPause: w.WindowPause, ToldSigns: w.ToldSigns, Twins: twinsOf(&w.World), OnlyPlayerTeams: !w.TeamsOfAll,
		Radius: l.config.MaxWorldSize, OpenSigns: w.SignsInSpawnProtection, NoTreasure: !w.TreasureMaps, NoCredits: !w.EndCredits, EveryDragonEgg: w.EveryDragonEgg, Bosses: bossesOf(&w.World), WideSearch: w.WideSearch, FlatBedrock: w.FlatBedrock, TreeSnow: w.TreeSnow, TeamNames: w.TeamNames, OldTreasures: w.OldTreasures, OldWares: w.OldWares, Frames: cartography.Frames{Marks: w.FramedMaps.Marks, Every: w.FramedMaps.Every}, PortalFar: !w.PortalSearchScaled, Beings: beingsOf(&w.World, l.config, dim), Blocks: blocksOf(&w.World, l.config),
		Simulation: w.SimulationDistance, AutoSave: w.AutoSaveInterval, Linger: int(w.UnloadDelay / tick.Period), RestsAlone: w.RestsAlone, PortalSearch: w.PortalSearchRadius, Generator: w.generator, AntiXray: publish.AntiXray(w.AntiXray), Reach: func(kind registry.ID) int32 { return w.reach[kind] },
		Height: func(kind registry.ID) int32 { return w.heights[kind] },
	}
}

// reachOf turns the tracking distances into chunks for every entity type. Types that clients never see stay invisible.
func reachOf(d *registry.Data, t *config.Tracking, percent int) []int32 {
	reach := make([]int32, len(d.Entities))
	for i := range reach {
		e := &d.Entities[i]
		if e.TrackRange <= 0 {
			continue
		}
		blocks := *groupOf(d, e, &t.Player, &t.Display, &t.Monster, &t.Misc, &t.Animal, &t.Other)
		if e.Key == "minecraft:ender_dragon" || e.Key == "minecraft:end_crystal" || e.Key == "minecraft:wither" { // to be seen from the ground, and its bar from afar
			blocks = max(blocks, int(e.TrackRange)*blocksAChunk)
		}
		reach[i] = int32((blocks*percent/100 + blocksAChunk - 1) / blocksAChunk)
	}
	return reach
}

// groupOf picks the setting that counts for an entity type.
func groupOf[T any](d *registry.Data, e *registry.EntityType, player, display, monster, misc, animal, other *T) *T {
	switch category := d.Enums["MobCategory"][e.Category]; {
	case e.Key == "minecraft:player":
		return player
	case strings.HasSuffix(string(e.Key), "_display"):
		return display
	case category == "monster":
		return monster
	case category == "misc":
		return misc
	case category != "":
		return animal
	}
	return other
}

// heightsOf returns how many blocks up and down every entity type is visible, 0 for any number.
func heightsOf(d *registry.Data, t *config.TrackingHeights) []int32 {
	heights := make([]int32, len(d.Entities))
	for i := range heights {
		if n := groupOf(d, &d.Entities[i], &t.Player, &t.Display, &t.Monster, &t.Misc, &t.Animal, &t.Other); t.Enabled && n.Set {
			heights[i] = int32(max(n.Value, 1))
		}
	}
	return heights
}

func bossesOf(w *config.World) encounters.Settings {
	return encounters.Settings{DragonHeard: w.DragonHeard, WitherHeard: w.WitherHeard, PodiumOnly: !w.RemoteRespawn, NoStrays: w.NoStrayDragons, LooseGuard: w.LooseGuard}
}

// permissionsOf reads permissions.yml. What it said before still counts while it cannot be read.
func permissionsOf(c *config.Config, before *cmds.Permissions) (*cmds.Permissions, error) {
	list, err := c.Permissions()
	if err != nil {
		same := *before
		return &same, fmt.Errorf("%w. Until this is repaired, the permissions stay as they are", err)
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
