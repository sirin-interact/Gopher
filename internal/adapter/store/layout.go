package store

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

const (
	overworld = key.Key("minecraft:overworld")
	nether    = key.Key("minecraft:the_nether")
	end       = key.Key("minecraft:the_end")
)

// newFolders is the data version from which on every dimension has its folder below dimensions/.
const newFolders = 4772

// layout says where the files of a world are. There are four: up to 1.21.11 and since 26.1, each as vanilla and as Paper has it.
type layout struct {
	dir   string // of the level
	old   bool
	paper bool
	added *places
}

func findLayout(dir string, version int32) layout {
	l := layout{dir: dir, old: version < newFolders, paper: true, added: &places{}}
	switch {
	case l.old:
		// Paper gives each dimension a world folder of its own, next to that of the overworld.
		if !filesys.Exists(dir+"_nether") && !filesys.Exists(dir+"_the_end") {
			l.paper = !filesys.Exists(filepath.Join(dir, "DIM-1")) && !filesys.Exists(filepath.Join(dir, "DIM1"))
		}
	case hasLevel(dir):
		for _, name := range []key.Key{metadata, overrides, genSettings} {
			l.paper = l.paper && filesys.Exists(l.own(overworld, name))
		}
	}
	return l
}

func split(k key.Key) (namespace, path string) {
	namespace, path, _ = strings.Cut(string(k), ":")
	return namespace, path
}

// HasFolder reports whether the files of a dimension get a folder of their own inside of the world. Whoever makes a world picks the names.
func HasFolder(dim key.Key) bool {
	namespace, path := split(dim)
	return !strings.ContainsAny(namespace, `/\`) && !strings.Contains(path, `\`) && !slices.Contains(strings.Split(path, "/"), "..") &&
		filepath.IsLocal(namespace) && filepath.IsLocal(filepath.FromSlash(path)) && namespace != "." && filepath.Clean(path) != "."
}

func (l layout) root(dim key.Key) string {
	if at, ok := l.added.of(dim); ok {
		return at.root
	}
	if !l.old || !l.paper {
		return l.dir
	}
	switch dim {
	case overworld:
		return l.dir
	case nether:
		return l.dir + "_nether"
	case end:
		return l.dir + "_the_end"
	}
	namespace, path := split(dim)
	return l.dir + "_" + namespace + "_" + filepath.FromSlash(path)
}

func (l layout) folder(dim key.Key) string {
	if at, ok := l.added.of(dim); ok {
		return at.folder
	}
	root := l.root(dim)
	if l.old {
		switch dim {
		case overworld:
			return root
		case nether:
			return filepath.Join(root, "DIM-1")
		case end:
			return filepath.Join(root, "DIM1")
		}
	}
	namespace, path := split(dim)
	return filepath.Join(root, "dimensions", namespace, filepath.FromSlash(path))
}

const (
	genSettings = key.Key("minecraft:world_gen_settings")
	clocks      = key.Key("minecraft:world_clocks")
	metadata    = key.Key("paper:metadata")
	overrides   = key.Key("paper:level_overrides")
	container   = key.Key("paper:persistent_data_container")
)

// shared reports whether there is one file for all dimensions, also on Paper.
func shared(name key.Key) bool {
	switch name {
	case "minecraft:scoreboard", "minecraft:custom_boss_events", "minecraft:random_sequences", "minecraft:stopwatches":
		return true
	}
	return strings.HasPrefix(string(name), "minecraft:maps/") || strings.HasSuffix(string(name), ":command_storage")
}

// oncePerServer lists what vanilla keeps once and Paper once for each dimension.
func oncePerServer(name key.Key) bool {
	switch name {
	case genSettings, clocks, "minecraft:game_rules", "minecraft:weather", "minecraft:scheduled_events", "minecraft:wandering_trader":
		return true
	}
	return false
}

func dataPath(folder string, name key.Key) string {
	namespace, path := split(name)
	return filepath.Join(folder, "data", namespace, filepath.FromSlash(path)+".dat")
}

func (l layout) own(dim, name key.Key) string { return dataPath(l.folder(dim), name) }

// file returns where saved data is, and where else to look for it. An empty dimension means the whole server.
func (l layout) file(dim, name key.Key) (path, other string) {
	if dim == "" {
		dim = overworld
	}
	if l.old {
		folder := l.folder(dim)
		if shared(name) {
			folder = l.dir
		}
		return filepath.Join(folder, "data", oldName(dim, name)+".dat"), ""
	}
	server := dataPath(l.dir, name)
	_, added := l.added.of(dim)
	switch {
	case shared(name):
		return server, ""
	case added || !oncePerServer(name):
		return l.own(dim, name), ""
	case l.paper:
		return l.own(dim, name), server
	}
	return server, l.own(dim, name)
}

// level returns the folder of the level.dat with a certain part of the saved data.
func (l layout) level(dim, name key.Key) string {
	if shared(name) {
		return l.dir
	}
	return l.root(dim)
}

func oldName(dim, name key.Key) string {
	namespace, path := split(name)
	switch {
	case path == "chunk_tickets":
		return "chunks"
	case path == "raids" && dim == end:
		return "raids_end"
	case path == "maps/last_id":
		return "idcounts"
	case strings.HasPrefix(path, "maps/"):
		return "map_" + path[len("maps/"):]
	case path == "command_storage":
		return "command_storage_" + namespace
	}
	return path
}

// uid returns the file with the id of a world that Paper had up to 1.21.11.
func (l layout) uid(dim key.Key) string {
	if _, added := l.added.of(dim); l.old && (l.paper || added) || dim == overworld {
		return filepath.Join(l.root(dim), "uid.dat")
	}
	return filepath.Join(l.folder(dim), "uid.dat")
}

// players returns where files about players are: their "data" or their "stats".
func (l layout) players(what string) string {
	if !l.old {
		return filepath.Join(l.dir, "players", what)
	}
	if what == "data" {
		what = "playerdata"
	}
	return filepath.Join(l.dir, what)
}
