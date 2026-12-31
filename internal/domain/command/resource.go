package command

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// readKey reads a namespaced key and adds the default namespace. An empty word gives "minecraft:".
func readKey(r *Reader) (key.Key, *Error) {
	start := r.pos
	k, ok := completeKey(r.while(inKey))
	if !ok {
		return "", r.failAt(start, "argument.id.invalid")
	}
	return k, nil
}

// ParseKey adds the default namespace to a name. It is false for a name with other characters than a key may have.
func ParseKey(s string) (key.Key, bool) {
	r := &Reader{line: s}
	if r.while(inKey) != s {
		return "", false
	}
	return completeKey(s)
}

func completeKey(s string) (key.Key, bool) {
	space, path, colon := strings.Cut(s, ":")
	switch {
	case !colon:
		return key.MC(s), true
	case strings.Contains(path, ":") || strings.Contains(space, "/"):
		return "", false
	case space == "":
		return key.MC(path), true
	}
	return key.Key(s), true
}

func lookup(d *registry.Data, name, entry key.Key) registry.ID {
	if r := d.Reg[name]; r != nil {
		if id, ok := r.ByKey[entry]; ok {
			return id
		}
	}
	return registry.None
}

func entries(d *registry.Data, name key.Key) []key.Key {
	if r := d.Reg[name]; r != nil {
		return r.Keys
	}
	return nil
}

func tagNames(d *registry.Data, name key.Key) []key.Key {
	names := make([]key.Key, 0, len(d.TagsOf(name)))
	for tag := range d.TagsOf(name) {
		names = append(names, tag)
	}
	return names
}

type identifier struct {
	registry key.Key
	has      func(key.Key) bool // nil when everything is accepted
}

// Key accepts a namespaced key without checking what it stands for.
func Key() Type { return identifier{} }

// Known accepts the key of something that is there, as in a registry of the server that clients do not know.
func Known(registry key.Key, has func(key.Key) bool) Type { return identifier{registry, has} }

func (identifier) Spec() Spec { return Spec{Type: "minecraft:resource_location"} }

func (t identifier) parse(r *Reader, _ Source) (any, *Error) {
	k, failure := readKey(r)
	if failure == nil && t.has != nil && !t.has(k) {
		failure = r.fail("argument.resource.not_found", k, t.registry)
	}
	return k, failure
}

func (identifier) suggest(*Completion) {}

type entry struct {
	data     *registry.Data
	registry key.Key
	tags     bool
}

// Entry accepts one entry of a registry. The value is its registry.ID.
func Entry(d *registry.Data, name key.Key) Type { return entry{data: d, registry: name} }

// Entries accepts one entry or a tag. The value is a []registry.ID.
func Entries(d *registry.Data, name key.Key) Type { return entry{data: d, registry: name, tags: true} }

func (e entry) Spec() Spec {
	if e.tags {
		return Spec{Type: "minecraft:resource_or_tag", Registry: e.registry}
	}
	return Spec{Type: "minecraft:resource", Registry: e.registry}
}

func (e entry) parse(r *Reader, _ Source) (any, *Error) {
	if e.tags && r.next('#') {
		tag, failure := readKey(r)
		if failure != nil {
			return nil, failure
		}
		ids, ok := e.data.TagsOf(e.registry)[tag]
		if !ok {
			return nil, r.fail("argument.resource_tag.not_found", tag, e.registry)
		}
		return ids, nil
	}
	k, failure := readKey(r)
	if failure != nil {
		return nil, failure
	}
	id := lookup(e.data, e.registry, k)
	switch {
	case id == registry.None:
		return nil, r.fail("argument.resource.not_found", k, e.registry)
	case e.tags:
		return []registry.ID{id}, nil
	}
	return id, nil
}

func (e entry) suggest(c *Completion) {
	if e.tags {
		c.keys(c.start, "#", tagNames(e.data, e.registry), nil)
	}
	c.Keys(entries(e.data, e.registry))
}

// listed is an entry of a registry that only the files know, or a tag of such entries.
type listed struct {
	registry   key.Key
	keys, tags func() []key.Key
	unknown    string // the message of older versions for an entry that is not there, which gets its name
}

// Listed accepts one of some names or tags. The value is a string, with a # in front of a tag.
func Listed(registry key.Key, unknown string, keys, tags func() []key.Key) Type {
	return listed{registry, keys, tags, unknown}
}

func (l listed) Spec() Spec {
	if l.unknown != "" {
		return Spec{Type: "minecraft:resource_or_tag_key", Registry: l.registry}
	}
	return Spec{Type: "minecraft:resource_or_tag", Registry: l.registry}
}

func (l listed) parse(r *Reader, _ Source) (any, *Error) {
	from, prefix := l.keys, ""
	if r.next('#') {
		from, prefix = l.tags, "#"
	}
	k, failure := readKey(r)
	if failure != nil {
		return nil, failure
	}
	name := prefix + string(k)
	switch {
	case slices.Contains(from(), k):
		return name, nil
	case l.unknown != "":
		return nil, r.fail(l.unknown, name)
	case prefix != "":
		return nil, r.fail("argument.resource_tag.not_found", k, l.registry)
	}
	return nil, r.fail("argument.resource.not_found", k, l.registry)
}

func (l listed) suggest(c *Completion) {
	c.keys(c.start, "#", l.tags(), nil)
	c.Keys(l.keys())
}

// Summonable suggests the entity types that can be summoned, with their names.
func Summonable(d *registry.Data) func(*Completion) {
	var keys []key.Key
	for i := range d.Entities {
		if d.Entities[i].Summon {
			keys = append(keys, d.Entities[i].Key)
		}
	}
	return func(c *Completion) {
		c.keys(c.start, "", keys, func(k key.Key) *text.Text {
			t := Translate(DescriptionKey("entity", k))
			return &t
		})
	}
}

// DescriptionKey is the translation key of a thing, such as entity.minecraft.cow.
func DescriptionKey(kind string, k key.Key) string {
	return kind + "." + strings.NewReplacer(":", ".", "/", ".").Replace(string(k))
}

// Filed accepts the name of something that only the files know, such as a feature. The value is a key.Key. unknown is the message of
// older versions for one that is not there.
func Filed(kind string, registry key.Key, unknown string, names func() []key.Key) Type {
	spec := Spec{Type: key.MC(kind), Registry: registry}
	return simple{spec, func(r *Reader) (any, *Error) {
		k, failure := readKey(r)
		switch {
		case failure != nil:
			return nil, failure
		case slices.Contains(names(), k):
			return k, nil
		case unknown != "":
			return nil, r.fail(unknown, k)
		}
		return nil, r.fail("argument.resource.not_found", k, registry)
	}, func(c *Completion) { c.Keys(names()) }}
}
