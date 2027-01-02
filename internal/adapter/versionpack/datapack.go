package versionpack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

// Datapack is one datapack folder or archive.
type Datapack struct {
	Name string
	FS   fs.FS

	files      map[string][]byte // instead of FS, by path
	experiment bool              // it is inside of the bundle
}

const (
	experiments = "data/minecraft/datapacks/"
	metaFile    = "pack.mcmeta"
)

// Experiment is a datapack that comes with the game but is off as long as nobody asks for it.
func Experiment(name string) Datapack { return Datapack{Name: name, experiment: true} }

// Experiments lists the datapacks of a version for Experiment, with the contents of their pack.mcmeta.
func Experiments(d *registry.Data) (names []string, metas [][]byte) {
	for _, path := range d.List(experiments) {
		if name, ok := strings.CutSuffix(strings.TrimPrefix(path, experiments), "/"+metaFile); ok {
			doc, _ := d.File(path)
			names, metas = append(names, name), append(metas, doc)
		}
	}
	return names, metas
}

// FeaturesOf returns the features that a pack.mcmeta turns on.
func FeaturesOf(meta []byte) []key.Key {
	var m packMeta
	_ = json.Unmarshal(meta, &m)
	return m.features()
}

func (m *packMeta) features() (list []key.Key) {
	for _, name := range m.Features.Enabled {
		list = append(list, key.Full(name))
	}
	return list
}

// Unbundle turns what Bundle has written, or a plugin host in the same form, into a datapack.
func Unbundle(name string, bundle []byte) (Datapack, error) {
	set, err := parseBundle(bundle)
	if err != nil {
		return Datapack{}, fmt.Errorf("%s: %w", name, err)
	}
	return Datapack{Name: name, files: set.files}, nil
}

type packMeta struct {
	Features struct {
		Enabled []string `json:"enabled"`
	} `json:"features"`
	Filter struct {
		Block []struct {
			Namespace string `json:"namespace"`
			Path      string `json:"path"`
		} `json:"block"`
	} `json:"filter"`
	Overlays struct {
		Entries []overlay `json:"entries"`
	} `json:"overlays"`
}

type overlay struct {
	Directory string       `json:"directory"`
	Formats   *formatRange `json:"formats"`
	Min       *formatBound `json:"min_format"`
	Max       *formatBound `json:"max_format"`
}

type formatVersion struct{ major, minor int }

func (v formatVersion) less(w formatVersion) bool {
	return v.major < w.major || v.major == w.major && v.minor < w.minor
}

func parseFormat(s string) (formatVersion, error) {
	major, minor, _ := strings.Cut(s, ".")
	a, errA := strconv.Atoi(major)
	b, errB := strconv.Atoi(minor)
	if minor == "" {
		b, errB = 0, nil
	}
	if errA != nil || errB != nil {
		return formatVersion{}, fmt.Errorf("pack format %q is not a version", s)
	}
	return formatVersion{a, b}, nil
}

// whole is a number without its fraction, which the game drops, too. Some datapacks write a minor version like that.
type whole int

func (w *whole) UnmarshalJSON(b []byte) error {
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*w = whole(min(max(v, 0), math.MaxInt32))
	return nil
}

// formatRange is the older notation: a number, a pair or an object, all without minor versions.
type formatRange struct{ min, max int }

func (r *formatRange) UnmarshalJSON(b []byte) error {
	var pair [2]whole
	switch b[0] {
	case '[':
		if err := json.Unmarshal(b, &pair); err != nil {
			return err
		}
	case '{':
		v := struct {
			Min *whole `json:"min_inclusive"`
			Max *whole `json:"max_inclusive"`
		}{&pair[0], &pair[1]}
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
	default:
		if err := json.Unmarshal(b, &pair[0]); err != nil {
			return err
		}
		pair[1] = pair[0]
	}
	r.min, r.max = int(pair[0]), int(pair[1])
	return nil
}

// formatBound is a number, or a pair of major and minor version.
type formatBound struct {
	major int
	minor *int
}

func (f *formatBound) UnmarshalJSON(b []byte) error {
	var major whole
	if b[0] != '[' {
		err := json.Unmarshal(b, &major)
		f.major = int(major)
		return err
	}
	var parts []whole
	if err := json.Unmarshal(b, &parts); err != nil {
		return err
	}
	if len(parts) == 0 || len(parts) > 2 {
		return errors.New("pack format must have one or two numbers")
	}
	if f.major = int(parts[0]); len(parts) == 2 {
		minor := int(parts[1])
		f.minor = &minor
	}
	return nil
}

func (f *formatBound) version(anyMinor int) formatVersion {
	if f.minor != nil {
		return formatVersion{f.major, *f.minor}
	}
	return formatVersion{f.major, anyMinor}
}

func (o *overlay) applies(v formatVersion) bool {
	if o.Min != nil && o.Max != nil {
		return !v.less(o.Min.version(0)) && !o.Max.version(math.MaxInt).less(v)
	}
	return o.Formats != nil && o.Formats.min <= v.major && v.major <= o.Formats.max
}

// turnOn gives the world features, and returns those that nobody knows.
func (s *static) turnOn(features []key.Key) (unknown []key.Key) {
	for _, feature := range features {
		switch {
		case feature == registry.Vanilla || slices.Contains(s.data.Features, feature):
		case slices.Contains(registry.Experiments, feature):
			s.data.Features = append(s.data.Features, feature)
		default:
			unknown = append(unknown, feature)
		}
	}
	return unknown
}

// missing returns the features without which a datapack stays out. A new world gets what its datapacks need.
func (s *static) missing(needs []key.Key, newWorld bool) []key.Key {
	if s.live != nil {
		return s.live.Lacks(needs)
	}
	missing := s.data.Lacks(needs)
	if !newWorld || slices.ContainsFunc(missing, func(name key.Key) bool { return !slices.Contains(registry.Experiments, name) }) {
		return missing
	}
	return s.turnOn(missing)
}

// addDatapacks lays the datapacks over the vanilla files. Entries they add to registries get ids after the vanilla ones,
// because the component data of the pack refers to vanilla ids.
func (s *static) addDatapacks(files *fileSet, o Options, warn func(error)) error {
	added, vanilla, own := map[string]string{}, map[string][]byte{}, map[string]bool{}
	for _, p := range o.Datapacks {
		report := func(err error) { warn(fmt.Errorf("datapack %s: %w", p.Name, err)) }
		docs := p.files
		if p.experiment {
			prefix := experiments + p.Name + "/"
			doc, ok := files.files[prefix+metaFile]
			if !ok {
				report(errors.New("skipped, there is no such datapack"))
				continue
			}
			docs = map[string][]byte{}
			for name, file := range files.files {
				if rest, ok := strings.CutPrefix(name, prefix); ok && rest != metaFile {
					docs[rest] = file
				}
			}
			for _, feature := range s.turnOn(FeaturesOf(doc)) {
				report(fmt.Errorf("Gopher does not have the feature %s yet, so it changes nothing", feature))
			}
		}
		if docs == nil {
			var meta packMeta
			b, err := filesys.ReadPacked(p.FS, metaFile)
			if err == nil {
				err = json.Unmarshal(b, &meta)
			}
			if err != nil {
				if s.live != nil {
					return fmt.Errorf("datapack %s: pack.mcmeta: %w", p.Name, err)
				}
				report(fmt.Errorf("skipped, pack.mcmeta: %w", err))
				continue
			}
			if missing := s.missing(meta.features(), o.Features == nil); len(missing) > 0 {
				report(fmt.Errorf("skipped, it needs features that this world does not have: %v", missing))
				continue
			}
			if docs, err = readDatapack(p.FS, &meta, s.packFormat, report); err != nil {
				return fmt.Errorf("datapack %s: %w", p.Name, err)
			}
			s.hide(files, &meta, own, docs, report)
		}
		for name, doc := range docs {
			if isTag(name) {
				tag, err := parseTag(doc)
				if err != nil {
					report(fmt.Errorf("%s: %w", name, err))
					continue
				}
				files.tags[name] = append(files.tags[name], tag)
				if doc, err = mergeTag(files.tags[name]); err != nil {
					return fmt.Errorf("datapack %s: %s: %w", p.Name, name, err)
				}
			}
			if _, rest := splitPath(name); strings.HasPrefix(rest, soundSets) && added[name] == "" && files.files[name] != nil {
				vanilla[name] = files.files[name]
			}
			own[name] = own[name] || files.files[name] == nil
			files.files[name] = doc
			added[name] = p.Name
		}
	}
	files.altered = slices.Sorted(maps.Keys(added))
	if s.live != nil {
		s.reportEntries(files, added, warn)
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(added)) {
		if files.files[name] == nil { // the filter of a later one took it away
			continue
		}
		if err := s.addEntry(name, files.files[name]); err != nil {
			return fmt.Errorf("datapack %s: %s: %w", added[name], name, err)
		}
	}
	s.changeSounds(vanilla, files.files, func(name string, err error) { warn(fmt.Errorf("datapack %s: %s: %w", added[name], name, err)) })
	return nil
}

// reportEntries names the datapacks that have changed entries of registries since the start.
func (s *static) reportEntries(files *fileSet, added map[string]string, warn func(error)) {
	late := map[string]int{}
	for name, pack := range added {
		_, rest := splitPath(name)
		r, _ := ownerOf(s.data.Reg, rest)
		if r == nil || !s.dynamic[r] || !strings.HasSuffix(rest, ".json") {
			continue
		}
		if now, _ := s.live.File(name); !bytes.Equal(now, files.files[name]) {
			late[pack]++
		}
	}
	for _, pack := range slices.Sorted(maps.Keys(late)) {
		warn(fmt.Errorf("datapack %s: %d entries of registries are new or different and count only after a restart", pack, late[pack]))
	}
}

// hide removes the files of lower datapacks that the filter of a datapack blocks. Of the registries it leaves the entries of the
// game, without which the official server does not even start, and removes only what own says comes from datapacks alone.
func (s *static) hide(files *fileSet, meta *packMeta, own map[string]bool, docs map[string][]byte, report func(error)) {
	for _, rule := range meta.Filter.Block {
		namespace, errN := regexp.Compile(rule.Namespace)
		rest, errP := regexp.Compile(rule.Path)
		if err := errors.Join(errN, errP); err != nil {
			report(fmt.Errorf("filter ignored: %w", err))
			continue
		}
		kept := 0
		for name := range files.files {
			ns, sub := splitPath(name)
			if ns == "" || !namespace.MatchString(ns) || !rest.MatchString(sub) {
				continue
			}
			if owner, _ := ownerOf(s.data.Reg, sub); owner != nil && s.dynamic[owner] && !own[name] {
				if docs[name] == nil {
					kept++
				}
				continue
			}
			files.remove(name)
		}
		if kept > 0 {
			report(fmt.Errorf("filter %q cannot remove %d registry entries", rule.Path, kept))
		}
	}
}

// readDatapack returns the data files of a datapack, with the overlays for this pack format applied.
func readDatapack(fsys fs.FS, meta *packMeta, format formatVersion, report func(error)) (map[string][]byte, error) {
	roots := []string{"."}
	for i := range meta.Overlays.Entries {
		if o := &meta.Overlays.Entries[i]; o.applies(format) {
			roots = append(roots, o.Directory)
		}
	}
	docs := map[string][]byte{}
	for _, root := range roots {
		dir := path.Join(root, "data")
		if !fs.ValidPath(dir) {
			report(fmt.Errorf("overlay directory %q ignored", root))
			continue
		}
		err := fs.WalkDir(fsys, dir, func(name string, entry fs.DirEntry, err error) error {
			if name == dir && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipDir
			}
			if err != nil || entry.IsDir() {
				return err
			}
			rel := "data" + strings.TrimPrefix(name, dir)
			if ns, sub := splitPath(rel); sub == "" || !validID(ns, sub) {
				report(fmt.Errorf("file %s ignored, its name is not a valid id", name))
				return nil
			}
			if docs[rel], err = filesys.ReadPacked(fsys, name); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return docs, nil
}

func validID(namespace, rest string) bool {
	const plain = "abcdefghijklmnopqrstuvwxyz0123456789_-."
	return strings.Trim(namespace, plain) == "" && strings.Trim(rest, plain+"/") == ""
}

// addEntry puts a datapack file into the registry it belongs to. Files of other kinds are only served by Files.
func (s *static) addEntry(name string, doc []byte) error {
	namespace, rest := splitPath(name)
	r, entry := ownerOf(s.data.Reg, rest)
	entry, isJSON := strings.CutSuffix(entry, ".json")
	if r == nil || !s.dynamic[r] || !isJSON {
		return nil
	}
	v, err := NBT(doc)
	if err != nil {
		return err
	}
	k := key.Key(namespace + ":" + entry)
	id := r.ID(k)
	if id == registry.None {
		id = registry.ID(len(r.Keys))
		r.Keys, r.ByKey[k] = append(r.Keys, k), id
		r.Values = append(r.Values, nil)
		if r.Synced {
			r.Wire = append(r.Wire, nil)
		}
	}
	if !r.Synced {
		return nil
	}
	r.Custom = append(r.Custom, make([]bool, len(r.Keys)-len(r.Custom))...)
	r.Custom[id] = true
	return setValue(r, id, nbt.EncodeNetwork(nil, v))
}
