package store

import (
	"path/filepath"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

// NewWorld describes a world that does not exist yet.
type NewWorld struct {
	Seed       int64
	GameType   int32
	Difficulty uint8
	Hardcore   bool
	Structures bool
	BonusChest bool
	// Dimensions holds the type and the generator of every dimension, as in world_gen_settings. Without it terrain is normal.
	Dimensions *nbt.Compound
	DataPacks  []string  // enabled besides vanilla
	Disabled   []string  // datapacks
	Features   []key.Key // that are on, none for the usual
}

// levelFormat is the version of level.dat itself, unchanged since 2012.
const levelFormat = 19133

// versionHistory is the data version from which on level.dat lists the versions that saved it.
const versionHistory = 5006

func normalTerrain() *nbt.Compound {
	dims := nbt.NewCompound()
	for _, d := range []struct {
		dim, kind key.Key
		settings  string
		biomes    *nbt.Compound
	}{
		{overworld, overworld, "minecraft:overworld", nbt.NewCompound().Put("type", "minecraft:multi_noise").Put("preset", "minecraft:overworld")},
		{nether, nether, "minecraft:nether", nbt.NewCompound().Put("type", "minecraft:multi_noise").Put("preset", "minecraft:nether")},
		{end, end, "minecraft:end", nbt.NewCompound().Put("type", "minecraft:the_end")},
	} {
		generator := nbt.NewCompound().Put("type", "minecraft:noise").Put("settings", d.settings).Put("biome_source", d.biomes)
		dims.Put(string(d.dim), nbt.NewCompound().Put("type", string(d.kind)).Put("generator", generator))
	}
	return dims
}

// create writes a new world in the layout of Paper. level.dat comes last, so an interrupted start begins again.
func (l *Level) create() error {
	w := l.o.New
	dims := w.Dimensions
	if dims == nil {
		dims = normalTerrain()
	}
	settings := nbt.NewCompound().Put("seed", w.Seed).Put("dimensions", dims.Clone())
	settings.PutBool("generate_structures", w.Structures).PutBool("bonus_chest", w.BonusChest)
	if !l.layout.old {
		// The chunks of a world that lost its level.dat are still there, and so must be its seed.
		found, err := l.saved(overworld, genSettings)
		if err != nil {
			return err
		}
		if own, ok := found.Compound("dimensions"); ok && found.Has("seed") {
			settings, dims = found, own
		}
	}

	packs := nbt.NewList(nbt.String, "vanilla")
	for _, name := range w.DataPacks {
		packs.Append(name)
	}
	data := nbt.NewCompound().Put("version", int32(levelFormat)).Put("LevelName", filepath.Base(l.o.Dir))
	data.Put("GameType", w.GameType).PutBool("allowCommands", false).PutBool("initialized", false)
	sign(data)
	data.Put("DataPacks", nbt.NewCompound().Put("Enabled", packs).Put("Disabled", namesOf(w.Disabled)))
	if len(w.Features) > 1 {
		data.Put("enabled_features", namesOf(w.Features))
	}
	if l.version >= versionHistory {
		data.Put("version_history", nbt.NewList(nbt.Int, l.version))
	}
	info := &port.LevelInfo{Difficulty: w.Difficulty, Hardcore: w.Hardcore, Raw: data}
	if w.Hardcore {
		info.Difficulty = hard
	}
	if l.layout.old {
		intoLevel(data, genSettings, settings)
		data.Put("DayTime", int64(0))
	} else {
		for name := range dims.All() {
			if !HasFolder(key.Key(name)) {
				continue
			}
			if err := l.putSaved(key.Key(name), genSettings, settings); err != nil {
				return err
			}
			if !filesys.Exists(l.layout.own(key.Key(name), overrides)) {
				if err := l.saveOverrides(key.Key(name), info); err != nil {
					return err
				}
			}
			if _, err := l.worldID(key.Key(name)); err != nil {
				return err
			}
		}
	}
	l.describe(data, info)
	return l.writeLevel(l.o.Dir, data)
}

func namesOf[T ~string](names []T) *nbt.List {
	list := nbt.NewList(nbt.String)
	for _, name := range names {
		list.Append(string(name))
	}
	return list
}

// sign tells who has made a world.
func sign(data *nbt.Compound) {
	data.PutBool("WasModded", true).Put("ServerBrands", nbt.NewList(nbt.String, "Gopher"))
}
