package codec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestRealPacks starts the codec with the packs in GOPHER_PACK_DIR. Versions without all layouts must be refused for that reason alone.
func TestRealPacks(t *testing.T) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	for _, v := range []struct {
		name             string
		complete         bool
		critical, wakeUp byte
	}{
		{"1.21.11", false, 4, 2}, {"26.1.2", false, 4, 2}, {"26.2", false, 4, 2}, {"26.3", false, 1, 0}, {"26.4.1", true, 1, 0},
	} {
		t.Run(v.name, func(t *testing.T) {
			pack := filepath.Join(dir, v.name+".gvp")
			load := func(layouts map[string]string) (*registry.Data, error) {
				return versionpack.Load(versionpack.Options{Pack: pack, Bundle: pack + "d", Layouts: layouts})
			}
			d, err := load(nil)
			if err != nil {
				t.Fatal(err)
			}
			_, mismatch := load(Layouts(d.Version.Protocol))
			c, err := New(Config{Table: NewTable(), Data: d, Packets: d.Packets})
			if !v.complete {
				if mismatch == nil || !strings.Contains(mismatch.Error(), "unknown layout: packet/play/clientbound/login (") {
					t.Errorf("the pack was accepted: %v", mismatch)
				}
				if err == nil || !strings.HasPrefix(err.Error(), "codec: version "+v.name+": no layout of ") {
					t.Fatalf("got %v, want the layouts that are missing", err)
				}
				for _, line := range strings.Split(err.Error(), "\n")[1:] {
					if !strings.HasPrefix(line, "no layout of ") {
						t.Error(line)
					}
				}
				c = &Codec{data: d}
				if problems := c.bindEnums(); len(problems) > 0 {
					t.Fatal(problems)
				}
			} else if mismatch != nil || err != nil {
				t.Fatal(mismatch, err)
			}

			for code, want := range map[uint8]byte{out.CriticalHit: v.critical, out.WakeUp: v.wakeUp} {
				b, err := encoded(c, func(e *Encoder) { e.U8(e.Ordinal(animations, code)) })
				if err != nil || b[0] != want {
					t.Errorf("animation %d is %v, %v, want %d", code, b, err, want)
				}
			}
		})
	}
}
