package versionpack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

type tagFile struct {
	Replace bool       `json:"replace,omitempty"`
	Values  []tagEntry `json:"values"`
}

type tagEntry struct {
	id       key.Key
	tag      bool
	optional bool
}

func (e *tagEntry) UnmarshalJSON(b []byte) error {
	var id string
	if len(b) > 0 && b[0] == '{' {
		long := struct {
			ID       string `json:"id"`
			Required *bool  `json:"required"`
		}{}
		if err := json.Unmarshal(b, &long); err != nil {
			return err
		}
		id = long.ID
		e.optional = long.Required != nil && !*long.Required
	} else if len(b) >= 2 && b[0] == '"' && b[len(b)-1] == '"' && bytes.IndexByte(b, '\\') < 0 && utf8.Valid(b) {
		// The enclosing decoder already checked the JSON. Plain names need
		// no second unmarshal. Let it handle escapes and invalid UTF-8.
		id = string(b[1 : len(b)-1])
	} else if err := json.Unmarshal(b, &id); err != nil {
		return err
	}
	id, e.tag = strings.CutPrefix(id, "#")
	if id == "" {
		return errors.New("tag entry without id")
	}
	e.id = key.Full(id)
	return nil
}

func (e tagEntry) MarshalJSON() ([]byte, error) {
	id := string(e.id)
	if e.tag {
		id = "#" + id
	}
	if !e.optional {
		return json.Marshal(id)
	}
	return json.Marshal(struct {
		ID       string `json:"id"`
		Required bool   `json:"required"`
	}{id, false})
}

// visible drops the layers below the last one that replaces them.
func visible(layers []tagFile) []tagFile {
	for i := len(layers) - 1; i > 0; i-- {
		if layers[i].Replace {
			return layers[i:]
		}
	}
	return layers
}

// mergeTag writes the layers of a tag as one file.
func mergeTag(layers []tagFile) ([]byte, error) {
	merged := tagFile{Values: []tagEntry{}}
	for _, layer := range visible(layers) {
		merged.Values = append(merged.Values, layer.Values...)
	}
	return json.Marshal(merged)
}

func parseTag(doc []byte) (tagFile, error) {
	var t tagFile
	err := json.Unmarshal(doc, &t)
	return t, err
}

func isTag(path string) bool {
	_, rest := splitPath(path)
	return strings.HasPrefix(rest, "tags/") && strings.HasSuffix(rest, ".json")
}

// splitPath takes "data/<namespace>/<rest>" apart. Other paths have no namespace.
func splitPath(path string) (namespace, rest string) {
	rest, ok := strings.CutPrefix(path, "data/")
	if !ok {
		return "", ""
	}
	namespace, rest, _ = strings.Cut(rest, "/")
	return namespace, rest
}

// ownerOf finds the registry whose directory holds path, for example "worldgen/biome" for "worldgen/biome/plains.json".
func ownerOf(reg map[key.Key]*registry.Registry, path string) (*registry.Registry, string) {
	for end := strings.LastIndexByte(path, '/'); end > 0; end = strings.LastIndexByte(path[:end], '/') {
		if r := reg[key.MC(path[:end])]; r != nil {
			return r, path[end+1:]
		}
	}
	return nil, ""
}

const (
	tagUnseen = iota
	tagOpen
	tagDone
	tagBroken
)

type tagResolver struct {
	reg    *registry.Registry
	files  map[key.Key][]tagFile
	state  map[key.Key]uint8
	out    map[key.Key][]registry.ID // sorted
	listed map[key.Key][]registry.ID // those that are in another order in the files
	broken func(tag, entry key.Key)
}

func (r *tagResolver) resolve(name key.Key) ([]registry.ID, bool) {
	switch r.state[name] {
	case tagDone:
		return r.out[name], true
	case tagOpen, tagBroken:
		return nil, false
	}
	layers, ok := r.files[name]
	if !ok {
		return nil, false
	}
	r.state[name] = tagOpen
	var ids []registry.ID
	for _, layer := range visible(layers) {
		for _, e := range layer.Values {
			if e.tag {
				inner, ok := r.resolve(e.id)
				if !ok && !e.optional {
					return r.fail(name, "#"+e.id)
				}
				if listed := r.listed[e.id]; listed != nil {
					inner = listed
				}
				ids = append(ids, inner...)
			} else if id := r.reg.ID(e.id); id != registry.None {
				ids = append(ids, id)
			} else if !e.optional {
				return r.fail(name, e.id)
			}
		}
	}
	if !ascends(ids) {
		ids = unique(ids)
		if !ascends(ids) {
			r.listed[name] = ids
			ids = slices.Sorted(slices.Values(ids))
		}
	}
	ids = slices.Clip(ids)
	r.state[name], r.out[name] = tagDone, ids
	return ids, true
}

// ascends reports whether ids are sorted and each of them is there once.
func ascends(ids []registry.ID) bool {
	for i := 1; i < len(ids); i++ {
		if ids[i] <= ids[i-1] {
			return false
		}
	}
	return true
}

// unique keeps the first of equal ids.
func unique(ids []registry.ID) []registry.ID {
	seen, kept := make(map[registry.ID]bool, len(ids)), make([]registry.ID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			kept = append(kept, id)
		}
	}
	return kept
}

func (r *tagResolver) fail(tag, entry key.Key) ([]registry.ID, bool) {
	r.state[tag] = tagBroken
	r.broken(tag, entry)
	return nil, false
}

func byName(a, b *registry.Registry) int { return strings.Compare(string(a.Name), string(b.Name)) }

// resolveTags turns the tag files into ids: sorted, and in the order of the files where that is another one. A tag with a missing entry is
// left out and reported, as vanilla does.
func resolveTags(files map[string][]tagFile, reg map[key.Key]*registry.Registry, report func(error)) (sorted, listed map[key.Key]map[key.Key][]registry.ID) {
	byRegistry := map[*registry.Registry]map[key.Key][]tagFile{}
	for path, layers := range files {
		namespace, rest := splitPath(path)
		owner, name := ownerOf(reg, strings.TrimPrefix(rest, "tags/"))
		if owner == nil {
			continue
		}
		if byRegistry[owner] == nil {
			byRegistry[owner] = map[key.Key][]tagFile{}
		}
		byRegistry[owner][key.Key(namespace+":"+strings.TrimSuffix(name, ".json"))] = layers
	}
	sorted, listed = make(map[key.Key]map[key.Key][]registry.ID, len(byRegistry)), map[key.Key]map[key.Key][]registry.ID{}
	for _, owner := range slices.SortedFunc(maps.Keys(byRegistry), byName) {
		tags := byRegistry[owner]
		r := tagResolver{reg: owner, files: tags, state: map[key.Key]uint8{}, out: make(map[key.Key][]registry.ID, len(tags)), listed: map[key.Key][]registry.ID{}}
		r.broken = func(tag, entry key.Key) {
			report(fmt.Errorf("tag %s of %s: missing entry %s", tag, owner.Name, entry))
		}
		for _, name := range slices.Sorted(maps.Keys(tags)) {
			r.resolve(name)
		}
		sorted[owner.Name], listed[owner.Name] = r.out, r.listed
	}
	return sorted, listed
}
