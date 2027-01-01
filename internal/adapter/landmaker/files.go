package landmaker

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
)

// Files gives the files of a version pack, as the readers of worldgen ask for them.
func Files(data *registry.Data) chunks.Files { return packFiles{data} }

// structureSets is the registry of the sets of structures.
const structureSets key.Key = "minecraft:worldgen/structure_set"

// worldgen is the part of a file path below a namespace.
const worldgen = "/worldgen/"

// largest is the most a file of a structure may grow to when it is packed. It is the bound of structure.Unpack.
const largest = 16 << 20

// packFiles reads the files of the version pack of the server, as chunks.Files does.
type packFiles struct{ data *registry.Data }

var _ chunks.Files = packFiles{}

// JSON returns the file of one entry of the version pack.
func (p packFiles) JSON(kind, id string) ([]byte, error) {
	ns, path := split(kind, id)
	raw, err := p.read("data/" + ns + worldgen + kind + "/" + path + ".json")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	return raw, nil
}

// Structure returns the file with the blocks of a structure, unpacked when the version pack holds it packed.
func (p packFiles) Structure(id string) ([]byte, error) {
	ns, path := split("structure", id)
	raw, err := p.read("data/" + ns + "/structure/" + path + ".nbt")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	if !packed(raw) {
		return raw, nil // a datapack may bring it unpacked
	}
	return gunzip(raw)
}

// read returns a file of the version pack. The error wraps fs.ErrNotExist when there is none.
func (p packFiles) read(path string) ([]byte, error) {
	if raw, ok := p.data.File(path); ok {
		return raw, nil
	}
	return nil, fs.ErrNotExist
}

// packed says whether a file of a structure starts with the two bytes of a gzip stream.
func packed(raw []byte) bool { return len(raw) > 1 && raw[0] == 0x1F && raw[1] == 0x8B }

// gunzip unpacks a file of a structure.
func gunzip(raw []byte) ([]byte, error) {
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer z.Close()
	plain, err := io.ReadAll(io.LimitReader(z, largest+1))
	if err != nil {
		return nil, err
	}
	if len(plain) > largest {
		return nil, errors.New("the file is too large")
	}
	return plain, nil
}

// split returns the namespace and the path of an id, both left as they are.
func split(kind, id string) (ns, path string) {
	if i := strings.IndexByte(id, ':'); i > 0 {
		return id[:i], id[i+1:]
	}
	return "minecraft", id
}

// dimensionOptions returns what makes the chunks of one dimension. Structures names every set of the version pack when it is true.
func dimensionOptions(data *registry.Data, seed int64, settings, biomes string, bottom, height int32, structures bool) chunks.Options {
	o := chunks.Options{Seed: seed, Data: data, Files: packFiles{data}, Settings: settings, Biomes: biomes, Bottom: bottom, Height: height}
	if structures {
		if set := data.Reg[structureSets]; set != nil {
			o.Structures = make([]string, len(set.Keys))
			for i, k := range set.Keys {
				o.Structures[i] = string(k)
			}
		}
	}
	return o
}
