// Package versionpack reads the extracted data of one Minecraft version into registry.Data.
package versionpack

import (
	"errors"
	"fmt"
	"maps"
	"math/bits"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	maxStates = 1 << 16
	// Since this data version a section has one biome per block instead of one per 4x4x4 blocks.
	blockBiomesSince = 5116
)

type Options struct {
	Pack   string // path of the .gvp file
	Bundle string // path of the .gvpd file
	// Layouts maps "component/damage" to the layout hash that the codec was written for in a protocol. nil skips the check.
	Layouts   func(protocol int32) map[string]string
	Datapacks []Datapack  // enabled datapacks besides the vanilla one, lowest priority first
	Features  []key.Key   // that the world has; without any it is new, and gets those that the datapacks need
	Warn      func(error) // receives problems of datapacks that vanilla would only log; may be nil
}

// Load builds the data of one version, or names everything that is wrong with the pack.
func Load(o Options) (*registry.Data, error) {
	s, files, err := open(o)
	if err != nil {
		return nil, err
	}
	d := s.data
	d.Features = []key.Key{registry.Vanilla}
	s.turnOn(o.Features)
	fresh, err := s.lay(files, o, d.Reg)
	if err != nil {
		return nil, err
	}
	d.Tags = fresh.Tags
	d.Renew(&registry.Fresh{Order: fresh.Order})
	d.Files, d.Dir, d.Altered = files.read, files.list, files.altered
	s.showRules()
	d.BiomeBits = indexBits(len(d.Reg["minecraft:worldgen/biome"].Keys))
	if len(o.Datapacks) > 0 {
		d.Renew(&registry.Fresh{Tags: d.Tags, Order: fresh.Order, File: d.Files, List: d.Dir, Altered: d.Altered})
		d.Tags = s.own
	}
	return d, nil
}

// Reload reads the datapacks for data that is in use, whose registries stay as they are. It fails when a datapack cannot be read.
// Warn hears of entries that count only after a restart.
func Reload(o Options, d *registry.Data) (*registry.Fresh, error) {
	s, files, err := open(o)
	if err != nil {
		return nil, err
	}
	s.live = d
	fresh, err := s.lay(files, o, d.Reg)
	if err != nil {
		return nil, err
	}
	fresh.File, fresh.List, fresh.Altered = files.read, files.list, files.altered
	return fresh, nil
}

// open reads the pack and the vanilla files.
func open(o Options) (s *static, files *fileSet, err error) {
	var (
		bundleErr error
		wg        sync.WaitGroup
	)
	wg.Go(func() {
		b, err := os.ReadFile(o.Bundle)
		if err == nil {
			files, err = parseBundle(b)
		}
		if err != nil {
			bundleErr = fmt.Errorf("data bundle %s: %w", o.Bundle, err)
		}
	})
	b, err := os.ReadFile(o.Pack)
	if err == nil {
		s, err = parseStatic(b, o.Layouts)
	}
	if err != nil {
		err = fmt.Errorf("version pack %s: %w", o.Pack, err)
	}
	wg.Wait()
	if err := errors.Join(err, bundleErr); err != nil {
		return nil, nil, err
	}
	if err := files.addDocuments(s.documents); err != nil {
		return nil, nil, fmt.Errorf("version pack %s: %w", o.Pack, err)
	}
	if err := s.checkFiles(files); err != nil {
		return nil, nil, fmt.Errorf("data bundle %s does not belong to version pack %s: %w", o.Bundle, o.Pack, err)
	}
	return s, files, nil
}

// lay puts the datapacks over the vanilla files and returns the tags of the result.
func (s *static) lay(files *fileSet, o Options, reg map[key.Key]*registry.Registry) (*registry.Fresh, error) {
	var broken problems
	tags, order := resolveTags(files.tags, s.data.Reg, func(err error) { broken = append(broken, err) })
	if len(broken) > 0 {
		return nil, fmt.Errorf("data bundle %s: %w", o.Bundle, errors.Join(broken...))
	}
	s.own = tags
	if len(o.Datapacks) > 0 || s.live != nil {
		warn := o.Warn
		if warn == nil {
			warn = func(error) {}
		}
		if err := s.addDatapacks(files, o, warn); err != nil {
			return nil, err
		}
		tags, order = resolveTags(files.tags, reg, warn)
	}
	files.seal()
	return &registry.Fresh{Tags: tags, Order: order}, nil
}

// static is the state of one load of the .gvp file.
type static struct {
	*pack
	data       *registry.Data
	own        map[key.Key]map[key.Key][]registry.ID // tags without those of datapacks
	dynamic    map[*registry.Registry]bool           // registries that datapacks may extend
	documents  map[string][]byte
	packFormat formatVersion
	live       *registry.Data // that is in use already, nil at the start
	ruled      [][]key.Key    // the features that each game rule needs
}

func parseStatic(b []byte, layouts func(int32) map[string]string) (*static, error) {
	p, err := parsePack(b)
	if err != nil {
		return nil, err
	}
	s := &static{pack: p, data: &registry.Data{}, dynamic: map[*registry.Registry]bool{}}
	s.readWarnings()
	s.readVersion()
	if layouts != nil {
		s.checkLayouts(layouts(s.data.Version.Protocol))
	}
	s.readRegistries()
	s.readNames()
	s.readShapes()
	s.readBlocks()
	s.readStates()
	s.readItems()
	s.readEntities()
	s.readRules()
	s.readDocuments()
	if len(s.problems) > 0 {
		return nil, errors.Join(s.problems...)
	}
	s.fillGaps()
	return s, errors.Join(s.problems...)
}

func (s *static) readWarnings() {
	t := s.table("warning")
	if t.rows == 0 {
		return
	}
	for _, text := range t.strings("text") {
		s.problems.addf("extractor warning: %s", text)
	}
}

// checkLayouts compares what the codec was written for with what the extractor saw in this version.
func (s *static) checkLayouts(want map[string]string) {
	t := s.table("layout")
	kinds, hashes, seen := t.strings("kind"), t.strings("hash"), make(map[string]bool, t.rows)
	for i, name := range t.strings("name") {
		name = kinds[i] + "/" + name
		seen[name] = true
		if hash, ok := want[name]; !ok {
			s.problems.addf("unknown layout: %s (%s)", name, hashes[i])
		} else if hash != hashes[i] {
			s.problems.addf("layout of %s is %s, the codec was written for %s", name, hashes[i], hash)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if !seen[name] && !t.absent {
			s.problems.addf("missing layout: %s", name)
		}
	}
}

func (s *static) readVersion() {
	t := s.table("meta")
	values, meta := t.strings("value"), map[string]string{}
	for i, name := range t.strings("key") {
		meta[name] = values[i]
	}
	number := func(name string) int32 {
		v, err := strconv.ParseInt(meta[name], 10, 32)
		if err != nil && !t.absent {
			s.problems.addf("meta value %s is %q, want a number", name, meta[name])
		}
		return int32(v)
	}
	s.data.Version = registry.Version{Name: meta["id"], Protocol: number("protocol"), Data: number("data_version"), Packs: meta["data_pack_format"]}
	if s.data.Version.Name == "" && !t.absent {
		s.problems.addf("meta value id is empty")
	}
	var err error
	if s.packFormat, err = parseFormat(meta["data_pack_format"]); err != nil && !t.absent {
		s.problems.addf("meta value data_pack_format: %w", err)
	}
	s.data.BiomeSize = 64
	if s.data.Version.Data >= blockBiomesSince {
		s.data.BiomeSize = 4096
	}
}

// readDocuments reads the trades of versions that have them in code, and gives them the registries that later versions have.
func (s *static) readDocuments() {
	var missing []string
	for _, name := range []string{"trade_set", "villager_trade"} {
		if s.data.Reg[key.MC(name)] == nil {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 && s.tables["document"] == nil {
		return
	}
	t := s.table("document")
	paths, docs := t.strings("path"), t.strings("json")
	s.documents = make(map[string][]byte, len(paths))
	for i, path := range paths {
		s.documents[path] = []byte(docs[i])
	}
	for _, name := range missing {
		var entries []string
		for _, path := range slices.Sorted(maps.Keys(s.documents)) {
			if entry, ok := strings.CutPrefix(path, "data/minecraft/"+name+"/"); ok {
				entries = append(entries, strings.TrimSuffix(entry, ".json"))
			}
		}
		if len(entries) == 0 && !t.absent {
			s.problems.addf("table document has no %s", name)
		}
		s.addRegistry(name, entries, true, false)
	}
}

// checkFiles looks for the file of every registry entry, because the bundle does not say which version it is for.
func (s *static) checkFiles(files *fileSet) error {
	missing, first := 0, ""
	for r, dynamic := range s.dynamic {
		if !dynamic {
			continue
		}
		_, dir, _ := strings.Cut(string(r.Name), ":")
		for _, k := range r.Keys {
			namespace, entry, _ := strings.Cut(string(k), ":")
			path := "data/" + namespace + "/" + dir + "/" + entry + ".json"
			if _, ok := files.files[path]; ok {
				continue
			}
			if missing++; first == "" || path < first {
				first = path
			}
		}
	}
	if missing > 0 {
		return fmt.Errorf("%d files are missing, such as %s", missing, first)
	}
	return nil
}

// indexBits returns how many bits an index below n needs.
func indexBits(n int) uint8 { return uint8(bits.Len(uint(max(n, 1) - 1))) }
