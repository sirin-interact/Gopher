package chunks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// unreliable is a chunk store that can stop writing.
type unreliable struct {
	port.ChunkStore
	fail atomic.Bool
}

func (u *unreliable) Save(ctx context.Context, images []*world.Image) error {
	if u.fail.Load() {
		return errors.New("disk full")
	}
	return u.ChunkStore.Save(ctx, images)
}

// TestRegionFiles keeps a world in real region files over several starts of the server, for every pack in GOPHER_PACK_DIR.
func TestRegionFiles(t *testing.T) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	packs, err := filepath.Glob(filepath.Join(dir, "*.gvp"))
	must(t, err)
	for _, pack := range packs {
		t.Run(filepath.Base(pack), func(t *testing.T) {
			d, err := versionpack.Load(versionpack.Options{Pack: pack, Bundle: pack + "d"})
			must(t, err)
			keepInRegionFiles(t, d)
		})
	}
}

func keepInRegionFiles(t *testing.T, d *registry.Data) {
	dir := filepath.Join(t.TempDir(), "world")
	m := &model{r: seeded(9, 9), blocks: map[geom.ChunkPos]map[geom.BlockPos]registry.State{}, mobs: map[geom.ChunkPos]int{}, edits: map[geom.ChunkPos]int{}}
	for start := range 3 {
		levels := store.NewLevel(store.Options{Dir: dir, Data: d, New: &store.NewWorld{}})
		info, err := levels.Open(t.Context())
		must(t, err)
		files, err := anvil.New(anvil.Options{Data: d, Folder: levels.Folder, Aside: filepath.Join(filepath.Dir(dir), "aside"), WorldID: levels.WorldID})
		must(t, err)
		disk := &unreliable{ChunkStore: files}
		m.fixture = newFixture(t, func(f *fixture) {
			f.data, f.store, f.levelStore, f.info, f.interval = d, disk, levels, *info, 50
			f.generator, err = ParseFlat(d, "")
			must(t, err)
		})
		m.heard.onLoad = m.check
		must(t, m.Open(t.Context(), &m.info))
		if want := (geom.BlockPos{Y: -60}); m.info.Spawn != want {
			t.Errorf("start %d: the spawn is at %v", start, m.info.Spawn)
		}
		l := m.level(0)
		for p := range m.edits {
			_, err := m.Load(t.Context(), l, p, false)
			must(t, err)
		}
		tickets := []*Ticket{m.Ticket(l, m.place(), 3, 2), m.Ticket(l, m.place(), 2, 0)}
		for range 1500 {
			switch k := m.r.IntN(100); {
			case k < 10:
				tickets[m.r.IntN(2)].Move(m.place())
			case k < 15:
				m.Unload(l, m.place())
			case k < 20:
				if _, err := m.Load(t.Context(), l, m.place(), true); err != nil && !errors.Is(err, ErrStorage) {
					t.Fatal(err)
				}
			case k < 22:
				disk.fail.Store(true)
			case k < 30:
				disk.fail.Store(false)
			case k < 32:
				m.SetAutoSave(!m.AutoSave())
			}
			m.tick(m.edit, m.edit, m.edit)
			time.Sleep(50 * time.Microsecond)
		}
		disk.fail.Store(false)
		m.SetAutoSave(false) // which begins again before a slow disk has everything
		m.until("everything is written", func() bool { return len(m.failing) == 0 && m.writes.bytes.Load() == 0 })
		must(t, m.save())
		must(t, m.Close())
		must(t, levels.Save(&m.info))
		must(t, levels.Close())
	}
	t.Logf("%d chunks were changed", len(m.edits))
}
