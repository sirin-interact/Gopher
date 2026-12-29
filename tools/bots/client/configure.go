package client

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const (
	maxCookie = 5120
	maxHeight = 4064 // of a world
)

// Answers to a resource pack, in the order in which a client that accepts it sends them.
var packAnswers = []int32{3, 4, 0}

// configuration is what one pass through the configuration state has brought so far.
type configuration struct {
	registries map[key.Key][]key.Key // entries in the order of their ids
	given      map[key.Key]any       // what the server has sent of entries, by registry and name with a slash between
	dimensions []layout.Dimension
	tags       map[key.Key]map[key.Key]bool
	hasPack    bool // the client may take entries from its own copy of the game
	conduct    bool
}

// enterConfiguration forgets the world but not the registries, which a server may leave out the second time.
func (b *Bot) enterConfiguration() {
	b.state = layout.Configuration
	b.config = configuration{registries: map[key.Key][]key.Key{}, given: map[key.Key]any{}}
	b.resetPlay()
}

// configure goes on until the play state.
func (b *Bot) configure() error {
	for b.state == layout.Configuration {
		if err := b.flush(); err != nil {
			return fmt.Errorf("write: %w", err)
		}
		id, err := b.next()
		if err != nil {
			return err
		}
		if err := b.configuring(b.game.version.Name(layout.Configuration, id)); err != nil {
			return err
		}
	}
	if err := b.flush(); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}

func (b *Bot) configuring(packet string) error {
	r := b.reader
	switch packet {
	case "select_known_packs":
		b.selectPacks(r)
	case "registry_data":
		return b.addRegistry(r)
	case "update_tags":
		return b.addTags(r)
	case "code_of_conduct":
		if b.config.conduct {
			return unexpected(packet, "twice")
		}
		b.config.conduct = true
		b.send("accept_code_of_conduct", nil)
	case "post_effects":
		if !b.playedBefore {
			return unexpected(packet, "before the first login")
		}
	case "finish_configuration":
		if err := b.finishConfiguration(); err != nil {
			return err
		}
		b.send("finish_configuration", nil)
		b.state = layout.Play
	default:
		return b.common(packet, r)
	}
	return nil
}

// common handles the packets that mean the same in the configuration and play states.
func (b *Bot) common(packet string, r *layout.Reader) error {
	switch packet {
	case "disconnect":
		return &Kicked{r.Text()}
	case "keep_alive":
		id := r.I64()
		b.send("keep_alive", func(w *wire.Writer) { w.I64(id) })
	case "ping":
		id := r.I32()
		b.send("pong", func(w *wire.Writer) { w.I32(id) })
	case "cookie_request":
		b.answerCookie(r.Identifier())
	case "store_cookie":
		if b.cookies == nil {
			b.cookies = map[string][]byte{}
		}
		name := r.Identifier()
		b.cookies[name] = slices.Clone(r.Bytes(maxCookie))
	case "resource_pack_push":
		id := r.UUID()
		for _, answer := range packAnswers {
			b.send("resource_pack", func(w *wire.Writer) {
				w.UUID(id)
				w.VarInt(answer)
			})
		}
	case "custom_payload":
		channel := r.Identifier()
		if data := slices.Clone(r.Rest()); b.options.Reply != nil && slices.Contains(b.options.Channels, channel) {
			if answer := b.options.Reply(channel, data); answer != nil {
				b.send("custom_payload", func(w *wire.Writer) {
					w.String(channel)
					w.Raw(answer)
				})
			}
		}
	case "show_dialog":
		if b.state == layout.Play && r.VarInt() != 0 {
			return nil // one that the bot would have to look up
		}
		if d, ok := r.NBT().(*nbt.Compound); ok {
			b.shown(d)
		}
	case "transfer":
		return &Transferred{Host: r.String(wire.MaxString), Port: r.VarInt()}
	}
	return nil
}

// selectPacks answers with the offered packs that a client of this version has itself.
func (b *Bot) selectPacks(r *layout.Reader) {
	type pack struct{ namespace, id, version string }
	own := pack{"minecraft", "core", b.game.data.Version.Name}
	var known []pack
	for range r.VarInt() {
		offered := pack{r.String(wire.MaxString), r.String(wire.MaxString), r.String(wire.MaxString)}
		if offered == own {
			known = append(known, offered)
		}
	}
	b.config.hasPack = len(known) > 0
	b.send("select_known_packs", func(w *wire.Writer) {
		w.VarInt(int32(len(known)))
		for _, p := range known {
			w.String(p.namespace)
			w.String(p.id)
			w.String(p.version)
		}
	})
}

const dimensionTypes = "minecraft:dimension_type"

func (b *Bot) addRegistry(r *layout.Reader) error {
	name := key.Key(r.Identifier())
	own := b.game.data.Reg[name]
	if own == nil || !own.Synced {
		return fmt.Errorf("registry %s is not one that servers send", name)
	}
	entries := b.config.registries[name]
	for range r.VarInt() {
		entry := key.Key(r.Identifier())
		if slices.Contains(entries, entry) {
			return fmt.Errorf("registry %s has the entry %s twice", name, entry)
		}
		entries = append(entries, entry)
		var value any
		id := own.ID(entry)
		switch {
		case r.Bool():
			value = r.NBT()
			b.config.given[name+"/"+entry] = value
		case !b.config.hasPack:
			return fmt.Errorf("registry %s has no data for %s, although the client has no pack to take it from", name, entry)
		case id < 0:
			return fmt.Errorf("registry %s has no data for %s, which the client does not know", name, entry)
		case int(id) < len(own.Values):
			value = own.Values[id]
		}
		if name == dimensionTypes {
			dim, err := readDimension(value)
			if err != nil {
				return fmt.Errorf("dimension type %s: %w", entry, err)
			}
			b.config.dimensions = append(b.config.dimensions, dim)
		}
	}
	b.config.registries[name] = entries
	return nil
}

func readDimension(value any) (d layout.Dimension, err error) {
	c, _ := value.(*nbt.Compound)
	bottom, ok := c.Int32("min_y")
	height, tall := c.Int32("height")
	if !ok || !tall || height <= 0 || height > maxHeight || height%16 != 0 || bottom%16 != 0 {
		return d, fmt.Errorf("from %d with a height of %d", bottom, height)
	}
	return layout.Dimension{MinY: bottom, Sections: height / 16}, nil
}

// Entries returns the names in a registry as the server has sent them.
func (b *Bot) Entries(registry key.Key) []key.Key {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.registries[registry]
}

// Given returns what the server has sent about an entry, or nil when the client has to know it.
func (b *Bot) Given(registry, entry key.Key) any {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.given[registry+"/"+entry]
}

// registrySize also reports whether clients know the registry at all.
func (b *Bot) registrySize(name key.Key) (int, bool) {
	own := b.game.data.Reg[name]
	if own == nil {
		return 0, false
	}
	if !own.Synced {
		return len(own.Keys), own.Values == nil
	}
	entries, ok := b.registries[name]
	if b.state == layout.Configuration && len(b.config.registries) > 0 {
		entries, ok = b.config.registries[name]
	}
	return len(entries), ok
}

// addTags checks that every tag belongs to a known registry and holds only entries of it.
func (b *Bot) addTags(r *layout.Reader) error {
	all := map[key.Key]map[key.Key]bool{}
	for range r.VarInt() {
		name := key.Key(r.Identifier())
		size, ok := b.registrySize(name)
		if !ok || all[name] != nil {
			return fmt.Errorf("tags of the unknown or repeated registry %s", name)
		}
		tags := map[key.Key]bool{}
		all[name] = tags
		for range r.VarInt() {
			tag := key.Key(r.Identifier())
			if tags[tag] {
				return fmt.Errorf("tag %s of %s twice", tag, name)
			}
			tags[tag] = true
			for range r.VarInt() {
				if id := r.VarInt(); int(id) >= size {
					return fmt.Errorf("tag %s holds entry %d of %s, which has %d", tag, id, name, size)
				}
			}
		}
	}
	b.config.tags = all
	return nil
}

// finishConfiguration checks what a client needs to build its registries.
func (b *Bot) finishConfiguration() error {
	if len(b.config.registries) == 0 {
		if !b.playedBefore {
			return unexpected("finish_configuration", "before any registry")
		}
		return nil
	}
	for name, own := range b.game.data.Reg {
		if !own.Synced {
			continue
		}
		n := len(b.config.registries[name])
		if n == 0 {
			return fmt.Errorf("registry %s is missing or empty", name)
		}
		b.reader.Learn(name, n)
	}
	b.registries, b.given, b.dimensions = b.config.registries, b.config.given, b.config.dimensions
	for name, tags := range b.game.data.Tags {
		if _, ok := b.registrySize(name); !ok {
			continue
		}
		for tag := range tags {
			if !b.config.tags[name][tag] && !b.options.Lenient {
				return fmt.Errorf("tag %s of %s is missing", tag, name)
			}
		}
	}
	return nil
}
