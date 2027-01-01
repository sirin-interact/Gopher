package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/adapter/landmaker"
	"github.com/sirin-interact/gopher/internal/adapter/migrate"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/app/game"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"github.com/sirin-interact/gopher/internal/platform/mem"
)

const (
	genSettings = key.Key("minecraft:world_gen_settings")

	// How long the helper waits for work before it ends.
	usualRest   = 5 * time.Minute
	crampedRest = time.Minute // where others need its memory

	// unfinishedLand is the value of GOPHER_NATIVE_WORLDGEN with which Go also makes worlds whose structures are not the same as in the game yet.
	unfinishedLand = "unfinished"
)

// helperDir also holds chunks that are only begun, so it stays with the world.
var helperDir = filepath.Join(".gopher", "helper")

// newHelper prepares the JVM that runs Minecraft's own code. It does not start before the first call.
func (s *site) newHelper() *helper.Helper {
	rest := usualRest
	if s.shares.Cramped() {
		rest = crampedRest
	}
	var first sync.Once
	return helper.New(helper.Options{
		EULAAccepted: s.agreed || !needsEULA,
		Runtime:      s.runtime,
		Data:         s.data,
		Plain:        s.line.SafeMode,
		Dir:          helperDir,
		Heap:         s.shares.HelperHeap,
		Small:        s.shares.Cramped(),
		Idle:         rest,
		Log:          slog.New(records{logger: s.log}),
		Running: func(on bool) {
			first.Do(s.introduceHelper)
			s.shares.HelperRuns(on)
		},
	})
}

func (s *site) introduceHelper() {
	size := s.shares.HelperSize() >> 20
	s.log.Infof("Starting Minecraft's own code, which makes new land and upgrades that of older versions. This may take a minute, and up to %d MiB of memory while there is work", size)
	if s.shares.Cramped() {
		s.log.Warnf("That leaves little memory for worlds and players. If chunks have to wait, give the server %d MiB more", size)
	}
}

// runtime looks for Java at every start of the helper, so that an operator can install it meanwhile.
func (s *site) runtime(ctx context.Context) (helper.Runtime, error) {
	java, err := s.files.Java(ctx)
	if err != nil {
		return helper.Runtime{}, err
	}
	jars, err := s.files.ServerJars(ctx, s.terminal.version)
	return helper.Runtime{Java: java.Path, Major: java.Major, ClassPath: jars}, err
}

// helped is a level whose land comes from the helper.
type helped struct {
	*store.Level
	helper *helper.Helper
	land   *landmaker.Maker // makes what Go can make, and leaves the rest to the helper
	guests *migrate.Worlds
	lands  *lands
	log    log.Logger
	root   *root
	shares *mem.Shares

	convert *converter // nil when chunks are converted as they are needed
}

// root is what the helper has to know about the level for every other world.
type root struct {
	dir  string
	data *nbt.Compound // level.dat
}

func (h helped) Open(ctx context.Context) (*port.LevelInfo, error) {
	info, err := h.Level.Open(ctx)
	if err != nil {
		return nil, err
	}
	h.root.dir, h.root.data = info.Root, info.Raw.Clone()
	for _, d := range info.Dimensions {
		h.shares.Tall(d.Height())
	}
	settings, err := h.Saved(nil, genSettings)
	if err == nil {
		err = h.helper.Open(helper.World{
			Dir: info.Root, Folder: h.Folder, Settings: onlyOpen(settings, info.Dimensions), Level: info.Raw,
			Seeds:   func(dim key.Key) helper.Seeds { return h.lands.seeds(dim, game.WorldName(info.Name, dim)) },
			Shallow: func(dim key.Key) bool { return !h.lands.orUsual(dim, game.WorldName(info.Name, dim)).BelowZero },
		})
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("prepare the terrain: %w", err), h.Level.Close())
	}
	if h.land != nil {
		dims, _ := settings.Compound("dimensions")
		for _, d := range info.Dimensions {
			var generator *nbt.Compound
			if entry, ok := dims.Compound(string(d.Key)); ok {
				generator, _ = entry.Compound("generator")
			}
			h.makeLand(d, generator, settings, info.Seed, game.WorldName(info.Name, d.Key))
		}
	}
	if h.convert != nil {
		if err := h.convert.convert(ctx, info.Dimensions); err != nil {
			return nil, errors.Join(err, h.Level.Close())
		}
	}
	return info, nil
}

// makeLand has the land of a dimension made in Go, as its settings say. One with seeds of its own for structures or features, which Go does not
// know, stays with the other generator.
func (h helped) makeLand(d *world.Dimension, generator, settings *nbt.Compound, seed int64, name string) {
	if seeds := h.lands.seeds(d.Key, name); len(seeds.Structures)+len(seeds.Features) > 0 {
		h.log.Infof("%s: the other generator makes the land, because its structures or features have seeds of their own", name)
		return
	}
	structures, _ := settings.Bool("generate_structures")
	if err := h.land.Register(d, generator, seed, structures); err != nil {
		h.log.Warnf("%s: the other generator makes the land: %v", name, err)
	}
}

// onlyOpen leaves out the dimensions that stay closed, because Minecraft reads none when it does not know the type of one.
func onlyOpen(settings *nbt.Compound, open []*world.Dimension) *nbt.Compound {
	all, _ := settings.Compound("dimensions")
	dims := nbt.NewCompound()
	for _, d := range open {
		if entry, ok := all.Get(string(d.Key)); ok {
			dims.Put(string(d.Key), entry)
		}
	}
	return settings.Clone().Put("dimensions", dims)
}

// AddWorld also tells the helper about the world. Without that it still has what plugins and the server can make.
func (h helped) AddWorld(w port.NewWorld) (*port.StoredWorld, error) {
	folder, belongs, err := h.Beside(w)
	if err == nil && folder != "" {
		if err = h.guests.TakeOver(context.Background(), migrate.World{Name: w.Name, Kind: string(w.Kind), Dir: folder, To: belongs}); err != nil {
			h.log.Errorf("The world %s stays closed, and its files are as they were: %v", w.Name, err) // plugins often keep it to themselves
		}
	}
	if err != nil {
		return nil, err
	}
	made, err := h.Level.AddWorld(w)
	if err != nil {
		return nil, err
	}
	settings, err := h.Saved(made.Dimension, genSettings)
	if err == nil && settings == nil { // the nether and the end may share those of the level
		settings, err = h.Saved(nil, genSettings)
	}
	if err == nil {
		err = h.helper.Open(helper.World{
			Dir: h.root.dir, Folder: h.Folder, Settings: settings, Level: h.root.data, Name: w.Key, Kind: w.Kind,
			Seeds:   func(dim key.Key) helper.Seeds { return h.lands.seeds(dim, w.Name) },
			Shallow: func(dim key.Key) bool { return !h.lands.orUsual(dim, w.Name).BelowZero },
		})
	}
	if err != nil {
		h.log.Warnf("Minecraft's own code cannot make land for %s: %v", w.Name, err)
	} else if h.convert != nil {
		if err := h.convert.convert(context.Background(), []*world.Dimension{made.Dimension}); err != nil {
			h.log.Warnf("Chunks of %s are converted when they are needed: %v", w.Name, err)
		}
	}
	if h.land != nil {
		h.makeLand(made.Dimension, made.Generator, settings, made.Seed, w.Name)
	}
	return made, nil
}

func (h helped) DropWorld(d *world.Dimension) error {
	if h.land != nil {
		h.land.Drop(d.Key)
	}
	h.helper.Drop(d.Key)
	return h.Level.DropWorld(d)
}

// Close gives the level free after the helper has written what belongs to it.
func (h helped) Close() error { return errors.Join(h.helper.Close(), h.Level.Close()) }
