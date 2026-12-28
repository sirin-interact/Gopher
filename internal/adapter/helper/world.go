package helper

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// describe makes the request that opens a world.
func (h *Helper) describe(w World) ([]byte, error) {
	dimensions, ok := w.Settings.Compound("dimensions")
	if !ok || !w.Settings.Has("seed") {
		return nil, errors.New("the seed or the dimensions of the world are missing")
	}
	settings := w.Settings.Clone()
	if structures, ok := settings.Get("generate_structures"); ok {
		settings.Put("generate_features", structures) // its name up to 1.21.11
	}
	level := nbt.NewCompound()
	for _, name := range [...]string{"DataPacks", "enabled_features"} {
		if v, ok := w.Level.Get(name); ok {
			level.Put(name, v)
		}
	}
	dir, err := filepath.Abs(w.Dir)
	if err != nil {
		return nil, err
	}
	begun, err := h.begunChunks(dir, settings)
	if err != nil {
		return nil, err
	}
	request := appendCompound(nil, settings)
	request = appendCompound(request, level)
	request = appendText(request, filepath.Join(dir, "datapacks"))
	request = appendText(request, begun)
	request = binary.BigEndian.AppendUint32(request, uint32(dimensions.Len()))
	for name := range dimensions.All() {
		folder, err := filepath.Abs(w.Folder(key.Key(name)))
		if err != nil {
			return nil, err
		}
		request = appendText(appendText(request, name), folder)
	}
	return request, nil
}

// begunChunks returns the folder for chunks that are only begun. They fit no other world, so those of another one are removed.
func (h *Helper) begunChunks(dir string, settings *nbt.Compound) (string, error) {
	root, err := filepath.Abs(h.o.Dir)
	if err != nil {
		return "", err
	}
	if short, err := filepath.Rel(root, dir); err == nil {
		dir = short // the server may move as a whole
	}
	sum := sha256.Sum256(nbt.Encode([]byte(filepath.ToSlash(dir)), "", sorted(settings).(*nbt.Compound)))
	folder := filepath.Join(root, fmt.Sprintf("terrain-%x", sum[:6]))
	others, err := filepath.Glob(filepath.Join(root, "terrain-*"))
	if err != nil {
		return "", err
	}
	for _, other := range others {
		if other != folder {
			if err := os.RemoveAll(other); err != nil {
				h.o.Log.Warn("Cannot remove the begun chunks of another world", "error", err)
			}
		}
	}
	return folder, nil
}

// sorted returns a copy with all keys in order, because every server saves them in another one.
func sorted(v any) any {
	switch v := v.(type) {
	case *nbt.Compound:
		c, values := nbt.NewCompound(), maps.Collect(v.All())
		for _, name := range slices.Sorted(maps.Keys(values)) {
			c.Put(name, sorted(values[name]))
		}
		return c
	case *nbt.List:
		l := nbt.NewList(v.Kind)
		for _, item := range v.Items {
			l.Items = append(l.Items, sorted(item))
		}
		return l
	}
	return v
}

func appendText(b []byte, text string) []byte {
	return append(binary.BigEndian.AppendUint32(b, uint32(len(text))), text...)
}

func appendCompound(b []byte, c *nbt.Compound) []byte {
	at := len(b)
	b = nbt.Encode(append(b, 0, 0, 0, 0), "", c)
	binary.BigEndian.PutUint32(b[at:], uint32(len(b)-at-4))
	return b
}
