package codec

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestRealPacks starts the codec of every version with its pack in GOPHER_PACK_DIR.
func TestRealPacks(t *testing.T) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	for _, r := range releases {
		t.Run(r.name, func(t *testing.T) {
			pack := filepath.Join(dir, r.name+".gvp")
			d, err := versionpack.Load(versionpack.Options{Pack: pack, Bundle: pack + "d", Layouts: Layouts})
			if err != nil {
				t.Fatal(err)
			}
			c, err := New(Config{Table: NewTable(), Data: d, Packets: d.Packets})
			if err != nil {
				t.Fatal(err)
			}
			if d.Version.Protocol != r.protocol || d.StateBits != r.stateBits || d.BiomeSize != r.biomeCells {
				t.Errorf("protocol %d, %d bits, %d biomes", d.Version.Protocol, d.StateBits, d.BiomeSize)
			}

			invented, packets := smallDataOf(r)
			for flow, names := range packets {
				if !slices.Equal(d.Packets[flow], names) {
					t.Errorf("the tests give other ids to the packets of %s", flow)
				}
			}
			for name := range neutral {
				if !slices.Equal(d.Enums[name], invented.Enums[name]) {
					t.Errorf("the tests have another order of %s than %q", name, d.Enums[name])
				}
			}
			checkDefaults(t, c)
		})
	}
}

// checkDefaults decodes the components that the official items have.
func checkDefaults(t *testing.T, c *Codec) {
	t.Helper()
	seen := map[string]bool{}
	for i := range c.data.Items {
		for _, v := range c.data.Items[i].Components {
			name := string(c.data.Reg[componentTypes].Keys[v.Type]) + " " + hex.EncodeToString(v.Wire)
			if seen[name] {
				continue
			}
			seen[name] = true
			if _, err := c.Component(v.Type, v.Wire); err != nil {
				t.Error(err)
			}
			s, d := c.components[v.Type], decoder(c, v.Wire)
			value := s.Read(d)
			if err := d.Close(); err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			b, err := encoded(c, func(e *Encoder) { s.Write(e, value) })
			if again := s.Read(decoder(c, b)); err != nil || !nbt.Equal(item.Plain(again), item.Plain(value)) {
				t.Errorf("%s came back as %x, %v", name, b, err)
			}
		}
	}
	if len(seen) < 1000 {
		t.Errorf("only %d components", len(seen))
	}
}
