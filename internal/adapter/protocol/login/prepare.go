package login

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	brandChannel    = "minecraft:brand"
	vanillaFeatures = "minecraft:vanilla"
	packNamespace   = "minecraft"
	packName        = "core"
)

// prepare encodes everything that is the same for all connections.
func (s *Server) prepare() error {
	opening := s.newWriter()
	w := opening.begin(s.ids.config.out.payload)
	w.String(brandChannel)
	w.String(s.Brand)
	opening.end()
	w = opening.begin(s.ids.config.out.features)
	features := s.Data.Features
	if len(features) == 0 {
		features = []key.Key{vanillaFeatures}
	}
	w.VarInt(int32(len(features)))
	for _, name := range features {
		w.String(string(name))
	}
	opening.end()
	w = opening.begin(s.ids.config.out.known)
	w.VarInt(int32(len(s.layout.packs)))
	for _, version := range s.layout.packs {
		w.String(packNamespace)
		w.String(packName)
		w.String(version)
	}
	opening.end()
	if opening.err != nil {
		return opening.err
	}
	s.opening = opening.out

	var err error
	if s.vanilla, err = s.registries(true); err != nil {
		return err
	}
	if s.full, err = s.registries(false); err != nil {
		return err
	}
	if p := s.Pack; p != nil {
		pack := s.newWriter()
		w := pack.begin(s.ids.config.out.pack)
		w.UUID(p.ID)
		w.String(p.URL)
		w.String(p.SHA1)
		w.Bool(p.Required)
		w.Bool(p.Prompt != nil)
		if p.Prompt != nil {
			w.NBT(p.Prompt.Value)
		}
		pack.end()
		s.pack, err = pack.out, pack.err
	}
	return err
}

func (s *Server) newWriter() *writer { return &writer{frames: s.frames, threshold: s.Threshold} }

// registries encodes all synchronized registries and all tags. The position of an entry is its network id.
func (s *Server) registries(clientHasVanilla bool) ([]byte, error) {
	out := s.newWriter()
	for _, name := range slices.Sorted(maps.Keys(s.Data.Reg)) {
		r := s.Data.Reg[name]
		if !r.Synced {
			continue
		}
		w := out.begin(s.ids.config.out.registry)
		w.String(string(name))
		w.VarInt(int32(len(r.Keys)))
		for i, entry := range r.Keys {
			known := clientHasVanilla && strings.HasPrefix(string(entry), packNamespace+":") &&
				(s.Custom == nil || !s.Custom(name, entry))
			w.String(string(entry))
			w.Bool(!known)
			if known {
				continue
			}
			value := s.value(name, r, i)
			if _, ok := nbt.KindOf(value); !ok {
				return nil, fmt.Errorf("registry %s: %s has no value", name, entry)
			}
			w.NBT(value)
		}
		if out.end(); out.err != nil {
			return nil, fmt.Errorf("registry %s: %w", name, out.err)
		}
	}
	w := out.begin(s.ids.config.out.tags)
	var tagged []key.Key
	for _, name := range slices.Sorted(maps.Keys(s.Data.Tags)) {
		if len(s.Data.TagsOf(name)) > 0 && clientHas(s.Data.Reg[name]) {
			tagged = append(tagged, name)
		}
	}
	w.VarInt(int32(len(tagged)))
	for _, name := range tagged {
		tags := s.Data.TagsOf(name)
		w.String(string(name))
		w.VarInt(int32(len(tags)))
		for _, tag := range slices.Sorted(maps.Keys(tags)) {
			w.String(string(tag))
			w.VarInt(int32(len(tags[tag])))
			for _, id := range tags[tag] {
				w.VarInt(int32(id))
			}
		}
	}
	if out.end(); out.err != nil {
		return nil, fmt.Errorf("tags: %w", out.err)
	}
	return out.out, nil
}

// value returns the NBT of an entry, or nil when it has none.
func (s *Server) value(name key.Key, r *registry.Registry, i int) any {
	switch {
	case s.Value != nil:
		return s.Value(name, r.Keys[i])
	case i < len(r.Values) && r.Values[i] != nil:
		return r.Values[i]
	}
	return nil
}

// clientHas is false for data pack registries that stay on the server. A client refuses tags of a registry that it does not know.
func clientHas(r *registry.Registry) bool { return r != nil && (r.Synced || r.Values == nil) }
