// Command missing says for each version pack what internal/domain/worldgen cannot make yet:
// missing PACK.gvp... A .gvpd beside a pack is its bundle, when there is one.
// Nothing of the game is read: only the files of the version packs, each thing by itself, so that one error does not hide the next.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/landmaker"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/terrain"
)

// seed is the seed that the readers are given. Nothing is placed here, so it has no say in what can be read.
const seed int64 = 0

// biomes is the registry of the biomes.
const biomes key.Key = "minecraft:worldgen/biome"

// setsOf is the folder of the sets of structures below a namespace.
const setsOf = "data/minecraft/worldgen/structure_set/"

// dimensionKind is one of the three dimensions that the game makes: the name of the preset of its biomes and the noise settings of its
// ground.
type dimensionKind struct{ name, biomes, settings string }

// dimensions names the three dimensions that the game makes.
var dimensions = [3]dimensionKind{
	{"overworld", "overworld", "minecraft:overworld"},
	{"nether", "nether", "minecraft:nether"},
	{"end", "the_end", "minecraft:end"},
}

// report is what one version pack holds.
type report struct {
	name string // the version of the pack, or its file name
	path string // the file, as it was given
	rows []row
}

// row is what one dimension of one pack holds.
type row struct {
	dimension                 string
	features, allFeatures     int
	structures, allStructures int
	carvers, allCarvers       int
	terrain                   string // "ok", or what stopped the ground
	reasons, structureReasons []reason
	others                    []string // the errors that wrap nothing of ours, whole
}

// reason is one kind of thing that a pack has and our readers do not know.
type reason struct {
	text  string // the text of the first error of this kind, as it was
	count int    // how many features or structures it stops
	names [2]string
}

// counts is what of one kind could be read and what stopped the rest. seen keeps the names that were counted, so that a feature that
// many biomes name is one of them.
type counts struct {
	ok, all int
	order   []string
	by      map[string]*reason
	others  []string
	seen    map[string]bool
}

func newCounts() *counts { return &counts{by: map[string]*reason{}, seen: map[string]bool{}} }

// try tells the counts of one name that was read: one more of them, and the reason when it could not be read. A name that was counted
// before is left alone, so that the same placed feature under many biomes is one.
func (c *counts) try(err error, name string) {
	if c.seen[name] {
		return
	}
	c.seen[name] = true
	c.all++
	if err == nil {
		c.ok++
		return
	}
	text, ours := reasonOf(err)
	if !ours {
		c.others = append(c.others, text)
		return
	}
	if r, ok := c.by[text]; ok {
		c.more(r, name)
		return
	}
	r := &reason{text: text}
	c.by[text] = r
	c.order = append(c.order, text)
	c.more(r, name)
}

// more counts one more name of a reason and keeps two of them as examples.
func (c *counts) more(r *reason, name string) {
	r.count++
	if r.names[0] == "" {
		r.names[0] = name
	} else if r.names[1] == "" {
		r.names[1] = name
	}
}

// reasons gives the reasons that were counted, the most common first and then by their text.
func (c *counts) reasons() []reason {
	l := make([]reason, 0, len(c.order))
	for _, text := range c.order {
		l = append(l, *c.by[text])
	}
	slices.SortFunc(l, func(a, b reason) int {
		if a.count != b.count {
			return b.count - a.count
		}
		return strings.Compare(a.text, b.text)
	})
	return l
}

// unsupported holds the errors that our readers wrap around everything that they do not know.
var unsupported = []error{feature.ErrUnsupported, building.ErrUnsupported, density.ErrUnsupported}

// reasonOf gives the text of an error without the words of the error that says that it is not supported, and tells whether such words
// are in it. The whole text of an error that holds none is given, since another version writes some files in another form.
func reasonOf(err error) (string, bool) {
	text := err.Error()
	for _, u := range unsupported {
		if !errors.Is(err, u) {
			continue
		}
		// The names of the files that were read stand before, so what follows the words of the reader is kept alone.
		if cut := strings.Index(text, u.Error()); cut >= 0 {
			text = text[cut+len(u.Error()):]
		}
		return strings.TrimSpace(strings.TrimLeft(text, ":")), true
	}
	return err.Error(), false
}

func main() {
	flag.Parse()
	if err := run(flag.Args(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "missing:", err)
		os.Exit(1)
	}
}

// run reads each pack and writes what it holds, one table of all of them at the end.
func run(packs []string, out io.Writer) error {
	if len(packs) == 0 {
		return errors.New("a version pack is needed, such as 26.4.1-806f583879ef-2f91e4e6.gvp")
	}
	var reports []*report
	for _, path := range packs {
		r, err := open(path)
		if err != nil {
			reports = append(reports, &report{name: nameOf(path), path: path, rows: []row{{dimension: "the pack", others: []string{err.Error()}}}})
			continue
		}
		reports = append(reports, r)
	}
	for _, r := range reports {
		write(out, r)
	}
	table(out, reports)
	return nil
}

// nameOf gives the name of a pack when its data says none: its file without its ending.
func nameOf(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// open reads one version pack with its bundle, when it has one, and each of its three dimensions.
func open(path string) (*report, error) {
	bundle := strings.TrimSuffix(path, filepath.Ext(path)) + ".gvpd"
	used := bundle
	if _, err := os.Stat(bundle); err != nil {
		used = ""
	}
	d, err := versionpack.Load(versionpack.Options{Pack: path, Bundle: used})
	if err != nil {
		return nil, err
	}
	name := d.Version.Name
	if name == "" {
		name = nameOf(path)
	}
	r := &report{name: name, path: path}
	files := landmaker.Files(d)
	for _, dim := range dimensions {
		r.rows = append(r.rows, dimension(d, files, dim))
	}
	return r, nil
}

// biomeFile is what a file of a biome says about the carvers and the features of its land.
type biomeFile struct {
	Carvers  json.RawMessage   `json:"carvers"`
	Features []json.RawMessage `json:"features"`
}

// dimension reads everything of one kind that the dimension has: the ground with its density functions and material rules, the placed
// features of its biomes, the structures of the sets of the pack and the carvers of its biomes. Each by itself, so that one error does
// not hide the next.
func dimension(d *registry.Data, files chunks.Files, dim dimensionKind) row {
	r := row{dimension: dim.name}
	facts, err := feature.NewFacts(d)
	if err != nil {
		return row{dimension: dim.name, others: []string{err.Error()}}
	}
	book := feature.NewBook(facts, files)
	_, used, err := chunks.Biomes(chunks.Options{Data: d, Biomes: dim.biomes})
	if err != nil {
		return row{dimension: dim.name, others: []string{err.Error()}}
	}
	names := make([]string, len(d.Reg[biomes].Keys))
	for i, k := range d.Reg[biomes].Keys {
		names[i] = string(k)
	}

	// (a) the ground: the noise settings with their density functions and material rules.
	w, err := terrain.Open(seed, dim.settings, files, chunks.Palette{Facts: facts})
	if err != nil {
		r.terrain = textOf(err)
	} else if _, err = w.Rules(names); err != nil {
		r.terrain = textOf(err)
	}
	if r.terrain == "" {
		r.terrain = "ok"
	}

	// (c) every structure that a set of the pack names. Every one of them is counted: which biomes each may be in is read with it.
	structures := newCounts()
	planner, err := building.NewPlanner(building.Options{Seed: seed, Data: d, Files: files, Book: book, Biomes: func(uint16) bool { return true }}, nil)
	if err != nil {
		structures.others = append(structures.others, err.Error())
	} else {
		for _, id := range sets(d) {
			_, err := planner.Structure(id)
			structures.try(err, id)
		}
	}

	// (b) and (d): what the biomes of the dimension name, one file of each biome by itself.
	features, carvers := newCounts(), newCounts()
	for _, at := range used {
		id := names[at]
		raw, err := files.JSON("biome", id)
		if err != nil {
			r.others = append(r.others, err.Error())
			continue
		}
		var f biomeFile
		if err := json.Unmarshal(raw, &f); err != nil {
			r.others = append(r.others, fmt.Sprintf("%s: %v", id, err))
			continue
		}
		if w != nil {
			digging, err := chunks.Names(f.Carvers)
			if err != nil {
				r.others = append(r.others, fmt.Sprintf("%s: %v", id, err))
			}
			for _, name := range digging {
				_, err := w.Carver(name)
				carvers.try(err, name)
			}
		}
		for _, step := range f.Features {
			list, err := chunks.Names(step)
			if err != nil {
				r.others = append(r.others, fmt.Sprintf("%s: %v", id, err))
				continue
			}
			for _, name := range list {
				p, err := book.Placed(json.RawMessage(`"` + name + `"`))
				if err == nil && p.ID != "" {
					name = p.ID
				}
				features.try(err, name)
			}
		}
	}

	r.features, r.allFeatures = features.ok, features.all
	r.reasons, r.others = features.reasons(), append(r.others, features.others...)
	r.structures, r.allStructures = structures.ok, structures.all
	r.structureReasons = structures.reasons()
	r.others = append(r.others, structures.others...)
	r.carvers, r.allCarvers = carvers.ok, carvers.all
	r.others = append(r.others, carvers.others...)
	return r
}

// textOf gives the text of an error: what is not supported without the words that say so, or the whole text.
func textOf(err error) string {
	text, _ := reasonOf(err)
	return text
}

// sets gives the ids of the structures that the sets of structures of the pack name, each one once, in the order of the files.
func sets(d *registry.Data) []string {
	var all []string
	seen := map[string]bool{}
	for _, path := range d.List(setsOf) {
		raw, ok := d.File(path)
		if !ok {
			continue
		}
		var f struct {
			Structures []struct {
				Structure string
				Weight    int32
			}
		}
		if err := json.Unmarshal(raw, &f); err != nil {
			continue
		}
		for _, e := range f.Structures {
			if !seen[e.Structure] {
				seen[e.Structure] = true
				all = append(all, e.Structure)
			}
		}
	}
	return all
}

// write gives one block for each pack and dimension: what could be read, and then the reasons.
func write(out io.Writer, r *report) {
	say := func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }
	say("== %s", r.name)
	say("   %s", r.path)
	for _, row := range r.rows {
		say("")
		say("-- %s", row.dimension)
		if row.terrain == "" { // the pack itself could not be read
			for _, other := range row.others {
				say("  %s", other)
			}
			continue
		}
		say("placed features: %d of %d read, each one once", row.features, row.allFeatures)
		say("structures: %d of %d read, every structure of every set (which biomes each may be in is read with it, not asked for)", row.structures, row.allStructures)
		say("carvers: %d of %d read", row.carvers, row.allCarvers)
		say("terrain: %s", row.terrain)
		if len(row.others) > 0 {
			say("errors that hold none of ours, whole:")
			for _, other := range row.others {
				say("  %s", other)
			}
		}
		for _, kind := range []struct {
			what    string
			reasons []reason
		}{{"features", row.reasons}, {"structures", row.structureReasons}} {
			if len(kind.reasons) == 0 {
				continue
			}
			say("reasons for the %s, the most common first:", kind.what)
			for _, reason := range kind.reasons {
				names := slices.DeleteFunc(slices.Clip(reason.names[:]), func(name string) bool { return name == "" })
				say("%6d  %s", reason.count, reason.text)
				say("       %s", strings.Join(names, ", "))
			}
		}
	}
	say("")
}

// table gives one line of each dimension of each pack.
func table(out io.Writer, reports []*report) {
	say := func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }
	say("%-12s %-10s %-14s %-14s %s", "version", "dimension", "features", "structures", "terrain")
	for _, r := range reports {
		for _, row := range r.rows {
			say("%-12s %-10s %8d/%-5d %8d/%-5d %s", r.name, row.dimension, row.features, row.allFeatures, row.structures, row.allStructures, row.terrain)
		}
	}
}
