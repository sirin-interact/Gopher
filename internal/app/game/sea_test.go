package game

import (
	"errors"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// overlay is a store of datapacks that change some files.
type overlay struct {
	data  *registry.Data
	files map[string]string
	fail  error
}

func (s *overlay) Datapacks() ([]port.Datapack, error) {
	return []port.Datapack{{Name: "vanilla", Source: port.OfGame}}, nil
}

func (s *overlay) ReadDatapacks([]string, func(error)) (*registry.Fresh, error) {
	files := s.files
	return &registry.Fresh{Tags: s.data.Tags, List: s.data.Dir, File: func(path string) ([]byte, bool) {
		if doc, ok := files[path]; ok {
			return []byte(doc), true
		}
		return s.data.Files(path)
	}}, s.fail
}

func (s *overlay) Bundle(*registry.Data) []byte         { return nil }
func (s *overlay) MakeDatapack(string, text.Text) error { return errors.New("no room") }

// Clients hear where the sea is as the datapacks say now, although nobody reads the long file each time.
func TestSeaOfDatapacks(t *testing.T) {
	const file = "data/minecraft/worldgen/noise_settings/nether.json"
	d := newDisk(testData())
	store := &overlay{data: d.data}
	r := start(t, d, func(o *Options) { o.Datapacks = store })
	nether := func() (level int32) {
		r.do(func() {
			if level = (scenery{r.Game}).Login(r.lands[1].level).Spawn.SeaLevel; level != r.readSea("minecraft:nether") || level != r.seaLevel(r.lands[1]) {
				t.Errorf("the sea is at %d", level)
			}
		})
		return level
	}
	reload := func() {
		t.Helper()
		done := make(chan error, 1)
		r.do(func() { r.packs.Use(nil, func(err error) { done <- err }) })
		if err := <-done; !errors.Is(err, store.fail) {
			t.Fatal(err)
		}
	}
	if got := nether(); got != 32 {
		t.Errorf("the sea is at %d", got)
	}
	for _, x := range []struct {
		doc  string
		want int32
	}{{`{"sea_level":40}`, 40}, {`{"sea_level":"high"}`, 0}, {`{`, 0}, {`{"sea_level":-7}`, -7}} {
		store.files = map[string]string{file: x.doc}
		if reload(); nether() != x.want {
			t.Errorf("with %s the sea is not at %d", x.doc, x.want)
		}
	}
	store.files, store.fail = map[string]string{file: `{"sea_level":99}`}, errors.New("a damaged pack")
	if reload(); nether() != -7 {
		t.Error("a reload that failed moves the sea")
	}
	store.files, store.fail = nil, nil
	if reload(); nether() != 32 {
		t.Error("the sea stays where a pack had it that is gone")
	}
	r.do(func() {
		if got := r.seaLevel(r.lands[0]); got != flatSeaLevel {
			t.Errorf("the sea of a flat world is at %d", got)
		}
	})
}
