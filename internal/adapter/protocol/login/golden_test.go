package login

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// goldenPackets returns packets that Mojang's codecs encoded, without their id.
func goldenPackets(t testing.TB, version, file string) (packets [][]byte) {
	t.Helper()
	dir := os.Getenv("GOPHER_GOLDEN")
	if dir == "" {
		t.Skip("GOPHER_GOLDEN is not set")
	}
	b, err := os.ReadFile(filepath.Join(dir, version, "core", file))
	if err != nil {
		t.Fatal(err)
	}
	var f struct{ Vectors []struct{ Hex string } }
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	for _, v := range f.Vectors {
		p, err := hex.DecodeString(v.Hex)
		if err != nil {
			t.Fatal(err)
		}
		packets = append(packets, p[1:])
	}
	return packets
}

func readTags(t testing.TB, packet []byte) map[key.Key]map[key.Key][]registry.ID {
	t.Helper()
	all := map[key.Key]map[key.Key][]registry.ID{}
	r := wire.NewReader(packet)
	for range r.Count(1000, 2) {
		tags := map[key.Key][]registry.ID{}
		all[key.Key(r.Identifier())] = tags
		for range r.Count(10000, 2) {
			name := key.Key(r.Identifier())
			ids := make([]registry.ID, r.Count(100000, 1))
			for i := range ids {
				ids[i] = registry.ID(r.VarInt())
			}
			tags[name] = ids
		}
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	return all
}

// goldenOptions rebuilds the registries and tags of a version from the packets of a vanilla server.
func goldenOptions(t testing.TB, v registry.Version) Options {
	t.Helper()
	type entry struct{ registry, key key.Key }
	values := map[entry]any{}
	d := &registry.Data{Version: v, Reg: map[key.Key]*registry.Registry{}}
	for _, p := range goldenPackets(t, v.Name, "registries_full.json") {
		r := wire.NewReader(p)
		reg := &registry.Registry{Name: key.Key(r.Identifier()), Synced: true}
		for range r.Count(10000, 3) {
			reg.Keys = append(reg.Keys, key.Key(r.Identifier()))
			if !r.Bool() {
				t.Fatalf("%s: entry without data", reg.Name)
			}
			values[entry{reg.Name, reg.Keys[len(reg.Keys)-1]}] = r.NBT()
		}
		if err := r.Close(); err != nil {
			t.Fatal(reg.Name, err)
		}
		d.Reg[reg.Name] = reg
	}
	d.Tags = readTags(t, goldenPackets(t, v.Name, "tags_full.json")[0])
	for name := range d.Tags {
		if d.Reg[name] == nil {
			d.Reg[name] = &registry.Registry{Name: name}
		}
	}
	o := options(v)
	o.Data = d
	o.Value = func(registry, key key.Key) any { return values[entry{registry, key}] }
	return o
}

// unframe splits prepared frames into packets without their id.
func unframe(t testing.TB, frames []byte, threshold int) (packets [][]byte) {
	t.Helper()
	r := frame.NewReader(bytes.NewReader(frames), frame.MaxPacket)
	r.SetCompression(threshold)
	for {
		p, err := r.Next()
		if err == io.EOF {
			return packets
		}
		if err != nil {
			t.Fatal(err)
		}
		packets = append(packets, bytes.Clone(p[1:]))
	}
}

func TestGoldenRegistries(t *testing.T) {
	for _, v := range versions {
		t.Run(v.Name, func(t *testing.T) {
			o := goldenOptions(t, v)
			s := newServer(t, o)
			for file, frames := range map[string][]byte{"registries_full.json": s.full, "registries_known_packs.json": s.vanilla} {
				got := unframe(t, frames, o.Threshold)
				tags := got[len(got)-1]
				got = got[:len(got)-1]
				want := goldenPackets(t, v.Name, file)
				if len(got) != len(want) {
					t.Fatalf("%s: %d registries, want %d", file, len(got), len(want))
				}
				size := len(tags)
				for _, w := range want {
					size += len(w)
					if !slices.ContainsFunc(got, func(g []byte) bool { return bytes.Equal(g, w) }) {
						name := wire.NewReader(w).Identifier()
						t.Errorf("%s: %s differs", file, name)
					}
				}
				golden := goldenPackets(t, v.Name, "tags_full.json")[0]
				if len(tags) != len(golden) || !equalTags(readTags(t, tags), readTags(t, golden)) {
					t.Errorf("%s: tags differ", file)
				}
				t.Logf("%s: %d bytes, %d compressed", file, size, len(frames))
			}
		})
	}
}

func equalTags(a, b map[key.Key]map[key.Key][]registry.ID) bool {
	if len(a) != len(b) {
		return false
	}
	for name, tags := range a {
		if len(tags) != len(b[name]) {
			return false
		}
		for tag, ids := range tags {
			if other, ok := b[name][tag]; !ok || !slices.Equal(ids, other) {
				return false
			}
		}
	}
	return true
}

func TestGoldenPacketNames(t *testing.T) {
	dir := os.Getenv("GOPHER_GOLDEN")
	if dir == "" {
		t.Skip("GOPHER_GOLDEN is not set")
	}
	for _, v := range versions {
		b, err := os.ReadFile(filepath.Join(dir, v.Name, "derived", "ids.json"))
		if err != nil {
			t.Fatal(err)
		}
		var f struct{ Packets map[string][]string }
		if err := json.Unmarshal(b, &f); err != nil {
			t.Fatal(err)
		}
		names := packetNames(v.Protocol)
		for short, long := range map[string]string{"cb": "clientbound", "sb": "serverbound"} {
			for _, state := range []string{"login", "configuration"} {
				if want := f.Packets[state+"."+short]; !slices.Equal(names[state+" "+long], want) {
					t.Errorf("%s %s %s: want %q", v.Name, state, long, want)
				}
			}
		}
	}
}
