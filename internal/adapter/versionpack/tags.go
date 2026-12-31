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
	out    map[key.Key][]registry.ID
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
				ids = append(ids, inner...)
			} else if id := r.reg.ID(e.id); id != registry.None {
				ids = append(ids, id)
			} else if !e.optional {
				return r.fail(name, e.id)
			}
		}
	}
	slices.Sort(ids)
	ids = slices.Clip(slices.Compact(ids))
	r.state[name], r.out[name] = tagDone, ids
	return ids, true
}

func (r *tagResolver) fail(tag, entry key.Key) ([]registry.ID, bool) {
	r.state[tag] = tagBroken
	r.broken(tag, entry)
	return nil, false
}

func byName(a, b *registry.Registry) int { return strings.Compare(string(a.Name), string(b.Name)) }

// resolveTags turns the tag files into ids. A tag with a missing entry is left out and reported, as vanilla does.
func resolveTags(files map[string][]tagFile, reg map[key.Key]*registry.Registry, report func(error)) map[key.Key]map[key.Key][]registry.ID {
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
	out := make(map[key.Key]map[key.Key][]registry.ID, len(byRegistry))
	for _, owner := range slices.SortedFunc(maps.Keys(byRegistry), byName) {
		tags := byRegistry[owner]
		r := tagResolver{reg: owner, files: tags, state: map[key.Key]uint8{}, out: make(map[key.Key][]registry.ID, len(tags))}
		r.broken = func(tag, entry key.Key) {
			report(fmt.Errorf("tag %s of %s: missing entry %s", tag, owner.Name, entry))
		}
		for _, name := range slices.Sorted(maps.Keys(tags)) {
			r.resolve(name)
		}
		out[owner.Name] = r.out
	}
	return out
}
