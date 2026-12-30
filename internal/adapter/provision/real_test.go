package provision

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestRealVersions reads <version>/server.jar and <version>/server_mappings.txt below GOPHER_MOJANG and serves them locally.
func TestRealVersions(t *testing.T) {
	dir := os.Getenv("GOPHER_MOJANG")
	if dir == "" {
		t.Skip("GOPHER_MOJANG is not set")
	}
	for _, rel := range releases {
		t.Run(rel.version, func(t *testing.T) {
			t.Parallel()
			files := map[string][]byte{"server": readTestFile(t, filepath.Join(dir, rel.version, "server.jar"))}
			if rel.mappings != nil {
				files["server_mappings"] = readTestFile(t, filepath.Join(dir, rel.version, "server_mappings.txt"))
			}
			server := newMojang(t, rel.version, files)
			provide := func() (*Provisioner, Pack) {
				p, err := New(Options{ServerDir: t.TempDir(), EULAAccepted: true, ManifestURL: server.URL + "/manifest.json", Log: slog.New(slog.NewTextHandler(t.Output(), nil))})
				if err != nil {
					t.Fatal(err)
				}
				pack, err := p.Pack(t.Context(), rel.version)
				if err != nil {
					t.Fatal(err)
				}
				return p, pack
			}
			p, first := provide()
			_, second := provide()
			for _, paths := range [][2]string{{first.Static, second.Static}, {first.Datapack, second.Datapack}} {
				if !bytes.Equal(readTestFile(t, paths[0]), readTestFile(t, paths[1])) {
					t.Errorf("two runs give different %s files", filepath.Ext(paths[0]))
				}
			}
			checkRealPack(t, first, rel)
			downloads := server.downloads.Load()
			jars, err := p.ServerJars(t.Context(), rel.version)
			if err != nil || len(jars) < 30 || server.downloads.Load() != downloads {
				t.Errorf("%d server jars, %d more downloads, %v", len(jars), server.downloads.Load()-downloads, err)
			}
		})
	}
}

// TestPinsMatchTheMetadata compares the pins with the version files that Mojang serves.
func TestPinsMatchTheMetadata(t *testing.T) {
	dir := os.Getenv("GOPHER_MOJANG")
	if dir == "" {
		t.Skip("GOPHER_MOJANG is not set")
	}
	for _, rel := range releases {
		var details versionDownloads
		if err := json.Unmarshal(readTestFile(t, filepath.Join(dir, rel.version, "version.json")), &details); err != nil {
			t.Fatal(err)
		}
		if got := details.Downloads["server"]; got.SHA1 != rel.bundle.sha1 || got.URL == "" {
			t.Errorf("%s: server is %+v", rel.version, got)
		}
		if got := details.Downloads["server_mappings"]; (got.SHA1 != "") != (rel.mappings != nil) || rel.mappings != nil && got.SHA1 != rel.mappings.sha1 {
			t.Errorf("%s: mappings are %+v", rel.version, got)
		}
	}
}

func readTestFile(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func checkRealPack(t *testing.T, files Pack, rel release) {
	t.Helper()
	pack, err := openPack(files.Static)
	if err != nil {
		t.Fatal(err)
	}
	protocols := map[string]int{"1.21.11": 774, "26.1.2": 775, "26.2": 776, "26.3": 777, "26.4.1": 779}
	meta := pack.pairs("meta", "key", "value")
	if meta["id"] != rel.version || meta["protocol"] != strconv.Itoa(protocols[rel.version]) || meta["extractor"] == "" {
		t.Errorf("meta is %v", meta)
	}
	layouts := map[string]int{}
	for _, kind := range pack.column("layout", "kind") {
		layouts[kind]++
	}
	if layouts["packet"] < 250 || layouts["component"] < 100 || layouts["particle"] < 100 || layouts["serializer"] < 35 {
		t.Errorf("layouts: %v", layouts)
	}
	for _, column := range [][2]string{{"block", "name"}, {"item", "name"}, {"entity_type", "name"}, {"packet", "name"}, {"registry_data", "entry"}, {"enum", "name"}, {"constant", "name"}} {
		if len(pack.column(column[0], column[1])) == 0 {
			t.Errorf("the pack has no %s.%s", column[0], column[1])
		}
	}
	datapack := readTestFile(t, files.Datapack)
	for _, name := range []string{"data/minecraft/recipe/", "data/minecraft/villager_trade/farmer/", "data/minecraft/structure/", "assets/minecraft/lang/en_us.json", "version.json"} {
		if !bytes.Contains(datapack, []byte(name)) {
			t.Errorf("the datapack has no %s", name)
		}
	}
}
