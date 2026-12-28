package chunks

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// withTerrain gives the fixture a new world on disk with the terrain of Minecraft. It needs <version>/server.jar below GOPHER_MOJANG, and
// GOPHER_CACHE may name a folder that keeps what is made of it.
func withTerrain(t *testing.T, version string) func(*fixture) {
	t.Helper()
	jars := os.Getenv("GOPHER_MOJANG")
	if jars == "" {
		t.Skip("GOPHER_MOJANG is not set")
	}
	server := t.TempDir()
	content, err := os.ReadFile(filepath.Join(jars, version, "server.jar"))
	must(t, err)
	must(t, os.Mkdir(filepath.Join(server, "cache"), 0o755))
	must(t, os.WriteFile(filepath.Join(server, "cache", "mojang_"+version+".jar"), content, 0o644))
	p, err := provision.New(provision.Options{ServerDir: server, CacheDir: os.Getenv("GOPHER_CACHE"), Offline: true})
	must(t, err)
	pack, err := p.Pack(t.Context(), version)
	must(t, err)
	data, err := versionpack.Load(versionpack.Options{Pack: pack.Static, Bundle: pack.Datapack})
	must(t, err)
	h := helper.New(helper.Options{EULAAccepted: true, Data: data, Dir: filepath.Join(server, "helper"), Runtime: func(ctx context.Context) (helper.Runtime, error) {
		path, err := p.ServerJars(ctx, version)
		if err != nil {
			return helper.Runtime{}, err
		}
		java, err := provision.FindJava(ctx, "")
		return helper.Runtime{Java: java.Path, Major: java.Major, ClassPath: path}, err
	}})
	t.Cleanup(func() { must(t, h.Close()) })
	level := store.NewLevel(store.Options{Dir: filepath.Join(server, "world"), Data: data, New: &store.NewWorld{Seed: 1234, Structures: true}})
	info, err := level.Open(t.Context())
	must(t, err)
	t.Cleanup(func() { must(t, level.Close()) })
	settings, err := level.Saved(nil, "minecraft:world_gen_settings")
	must(t, err)
	must(t, h.Open(helper.World{Dir: info.Root, Folder: level.Folder, Settings: settings, Level: info.Raw}))
	chunks, err := anvil.New(anvil.Options{Data: data, Folder: level.Folder, Upgrader: h})
	must(t, err)
	return func(f *fixture) {
		f.data, f.store, f.levelStore, f.generator, f.memory = data, chunks, level, h, 2<<30
		f.info = *info
	}
}

// TestWalkingInTheTerrainOfMinecraft has players run into land that nobody has seen, stops, and looks at what is on the disk.
func TestWalkingInTheTerrainOfMinecraft(t *testing.T) {
	w := newWalker(t, withTerrain(t, "26.4.1"))
	const players, seconds = 2, 10
	w.enter(players)
	started := time.Now()
	w.until("the start", func() bool {
		ready := true
		for i := range players {
			ready = ready && w.allIn(w.at(i).Chunk(), viewDistance+1)
		}
		return ready
	})
	t.Logf("%d chunks to start with in %v", w.levels[0].world.Len(), time.Since(started))
	w.took, w.gaps = nil, nil
	before := w.heard.count("load")
	w.run(seconds * 20)
	t.Logf("%d players at 20 blocks/s, %d chunks came: tick p50 %v, p99 %v, max %v; %d ticks skipped; %d ticks in a missing chunk", players,
		w.heard.count("load")-before, quantile(w.took, 0.5), quantile(w.took, 0.99), quantile(w.took, 1), w.engine.Stats().Skipped, w.holes)
	must(t, w.save())
	d := w.levels[0].Dim
	p := geom.ChunkPos{X: 3, Z: 1}
	c, _, err := w.store.Load(t.Context(), d, p)
	must(t, err)
	if c == nil || c.Status != world.Full || !c.LightValid || c.Height(world.MotionBlocking, 48, 16) < 0 {
		t.Errorf("chunk %v on the disk is %+v", p, c)
	}
	c.Release()
	must(t, w.Close())
}
