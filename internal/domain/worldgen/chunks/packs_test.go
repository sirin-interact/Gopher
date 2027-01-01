package chunks_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
)

// packs are the version packs by their version, read once each.
var packs sync.Map // string -> func() (*registry.Data, error)

var errNoPacks = errors.New("none of GOPHER_WORLDGEN_ORACLE, GOPHER_PACK_DIR, GOPHER_CACHE and GOPHER_MOJANG is set")

// sealedPack returns the data of a version, with all files of the game that the land needs. See packOf for where it comes from.
func sealedPack(tb testing.TB, v string) *registry.Data {
	tb.Helper()
	once, _ := packs.LoadOrStore(v, sync.OnceValues(func() (*registry.Data, error) {
		static, bundle, err := packOf(tb, v)
		if err != nil {
			return nil, err
		}
		return versionpack.Load(versionpack.Options{Pack: static, Bundle: bundle})
	}))
	d, err := once.(func() (*registry.Data, error))()
	if errors.Is(err, errNoPacks) {
		tb.Skip(err)
	}
	if err != nil {
		tb.Fatal(err)
	}
	return d
}

// packOf finds the version pack of a version: in the folder gvp of the oracle, in GOPHER_PACK_DIR, or in GOPHER_CACHE, a .gopher/cache folder with the
// prepared version. Without them it is made of <version>/server.jar below GOPHER_MOJANG, which takes Java 25.
func packOf(tb testing.TB, v string) (static, bundle string, err error) {
	for _, dir := range []string{os.Getenv("GOPHER_WORLDGEN_ORACLE"), os.Getenv("GOPHER_PACK_DIR")} {
		if dir == "" {
			continue
		}
		if dir == os.Getenv("GOPHER_WORLDGEN_ORACLE") {
			dir = filepath.Join(dir, "gvp")
		}
		static = filepath.Join(dir, v+".gvp")
		if _, err := os.Stat(static + "d"); err == nil { // some folders have the small file only
			return static, static + "d", nil
		}
	}
	o := provision.Options{CacheDir: os.Getenv("GOPHER_CACHE"), Offline: true}
	mojang := os.Getenv("GOPHER_MOJANG")
	if o.CacheDir == "" && mojang == "" {
		return "", "", errNoPacks
	}
	if o.ServerDir = tb.TempDir(); mojang != "" {
		if err := os.Mkdir(filepath.Join(o.ServerDir, "cache"), 0o755); err != nil {
			return "", "", err
		}
		for from, to := range map[string]string{"server.jar": ".jar", "server_mappings.txt": "_mappings.txt"} {
			content, err := os.ReadFile(filepath.Join(mojang, v, from))
			if errors.Is(err, os.ErrNotExist) {
				continue // only 1.21.11 has names to be put back
			}
			if err == nil {
				err = os.WriteFile(filepath.Join(o.ServerDir, "cache", "mojang_"+v+to), content, 0o644)
			}
			if err != nil {
				return "", "", err
			}
		}
	}
	p, err := provision.New(o)
	if err != nil {
		return "", "", err
	}
	pack, err := p.Pack(tb.Context(), v)
	return pack.Static, pack.Datapack, err
}

// bareFiles are files of the game in which nothing grows.
type bareFiles struct{ chunks.Files }

func (f bareFiles) JSON(kind, id string) ([]byte, error) {
	raw, err := f.Files.JSON(kind, id)
	if kind != "biome" || err != nil {
		return raw, err
	}
	var b map[string]json.RawMessage
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, err
	}
	b["features"] = json.RawMessage("[]")
	return json.Marshal(b)
}
