package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

var reported = regexp.MustCompile(`(?m)^.*Everything about the change to Gopher, and how to go back, is in .*$`)

func TestDataVersions(t *testing.T) {
	eachVersion(t, func(t *testing.T, k *kit) {
		if got := dataVersions[k.version]; got != k.data.Version.Data {
			t.Errorf("got %d instead of %d", got, k.data.Version.Data)
		}
	})
}

// linkServer gives a server folder Minecraft's own code, which conversions need.
func (k *kit) linkServer(t *testing.T, dir string) {
	t.Helper()
	servers, err := filepath.Glob(filepath.Join(k.cache, "server", k.version+"*"))
	if err != nil || len(servers) == 0 {
		t.Skipf("the cache has no server of Minecraft %s, %v", k.version, err)
	}
	for _, server := range servers {
		if err := link(server, filepath.Join(dir, ".gopher", "cache", "server", filepath.Base(server))); err != nil {
			t.Fatal(err)
		}
	}
}

// existing makes the folder of a server that Mojang's own classes have written the world of, with the blocks around its spawn.
func (k *kit) existing(t *testing.T, bukkit bool) (dir string, blocks map[geom.BlockPos]registry.State) {
	t.Helper()
	reference := os.Getenv("GOPHER_REFERENCE")
	if reference == "" {
		t.Skip("GOPHER_REFERENCE is not set")
	}
	dir = k.landFolder(t, "gamemode=creative\n")
	level := filepath.Join(dir, "world")
	if err := os.CopyFS(level, os.DirFS(filepath.Join(reference, "world", k.version, "universe", "world"))); err != nil {
		t.Fatal(err)
	}
	blocks = repair(t, k, level, geom.BlockPos{X: 8, Y: 120, Z: 8})
	if !bukkit {
		return dir, blocks
	}
	content, err := os.ReadFile(filepath.Join(level, "level.dat"))
	for from, to := range map[string]string{"DIM-1": level + "_nether", "DIM1": level + "_the_end"} {
		err = errors.Join(err, os.MkdirAll(to, 0o755), os.Rename(filepath.Join(level, from), filepath.Join(to, from)), os.WriteFile(filepath.Join(to, "level.dat"), content, 0o644))
	}
	if err != nil {
		t.Fatal(err)
	}
	return dir, blocks
}

// backups returns the copies of the world.
func backups(t *testing.T, dir string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, ".gopher", "backups", "world_*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// without drops what the server rewrites while nobody plays, and what the cache of the tests puts beside the worlds.
func without(files map[string]string, prefixes ...string) map[string]string {
	maps.DeleteFunc(files, func(name, _ string) bool {
		for _, p := range prefixes {
			if strings.HasPrefix(name, p) {
				return true
			}
		}
		return strings.HasSuffix(name, "session.lock") || strings.HasPrefix(name, "libraries/")
	})
	return files
}

// TestTakeover starts Gopher in the folder of a server of the same version.
func TestTakeover(t *testing.T) {
	eachVersion(t, func(t *testing.T, k *kit) {
		dir, _ := k.existing(t, k.version == provision.Versions()[0])
		before := without(files(t, dir), ".gopher", "server.properties", "plugins")
		r := k.start(t, dir)
		r.join(client.Options{Name: "Alice"})
		r.stop()
		kept := backups(t, dir)
		if len(kept) != 1 || !maps.Equal(without(files(t, kept[0])), before) {
			t.Errorf("the backups are %v", kept)
		}
		k.start(t, dir).stop()
		if again := backups(t, dir); len(again) != len(kept) {
			t.Errorf("the second start made %v", again)
		}
	})
}

// TestOlderWorld converts the world of the version before, and is killed once on the way.
func TestOlderWorld(t *testing.T) {
	for i, version := range provision.Versions()[1:] {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			older, newer := endToEnd(t, provision.Versions()[i]), endToEnd(t, version)
			dir, blocks := older.existing(t, i == 0)
			before := without(files(t, dir), ".gopher", "server.properties", "plugins")
			newer.copyPack(t, dir)
			newer.linkServer(t, dir)
			r := newer.launch(t, dir)
			r.expect(regexp.MustCompile(`(?m)^.*Converting the world to Minecraft .*$`), startLimit)
			if err := r.cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			<-r.ended
			r = newer.launch(t, dir)
			r.expect(reported, startLimit)
			r.expect(ready, startLimit)
			r.addr = place.FindStringSubmatch(r.output())[1]
			alice := r.join(client.Options{Name: "Alice"})
			at, changed := alice.feet(), changedBlocks(newer, older, alice, blocks)
			if changed > len(blocks)/100 { // water flows and leaves decay
				t.Errorf("Alice sees other blocks in %d of %d places", changed, len(blocks))
			}
			r.clean()
			r.stop()
			if kept := backups(t, dir); len(kept) != 1 || !maps.Equal(without(files(t, kept[0])), before) {
				t.Errorf("the backups are %v", kept)
			}
			r = newer.start(t, dir)
			r.join(client.Options{Name: "Alice"}).seesPlace(at)
			r.stop()
		})
	}
}

// TestNewerWorld: no version can open what a newer one has saved.
func TestNewerWorld(t *testing.T) {
	older, newer := endToEnd(t, provision.Versions()[0]), endToEnd(t, newest())
	dir := newer.folder(t, "")
	newer.start(t, dir).stop()
	level := filepath.Join(dir, "world", "level.dat")
	before, err := os.ReadFile(level)
	if err != nil {
		t.Fatal(err)
	}
	older.copyPack(t, dir)
	cmd := exec.Command(older.program, "--minecraft", older.version)
	cmd.Dir = dir
	out, _ := cmd.Output()
	if cmd.ProcessState.ExitCode() != exitFailed || !strings.Contains(string(out), "the world was saved by Minecraft "+newer.version) {
		t.Errorf("got exit code %d and %s", cmd.ProcessState.ExitCode(), out)
	}
	if after, err := os.ReadFile(level); err != nil || !bytes.Equal(after, before) {
		t.Errorf("the world has changed, %v", err)
	}
	r := newer.start(t, dir)
	r.join(client.Options{Name: "Alice"})
	r.stop()
	if kept := backups(t, dir); len(kept) != 0 {
		t.Errorf("a world that Gopher has made got the backups %v", kept)
	}
}

// writeOldFiles adds what players, plugins and accidents leave behind in the world of a server over the years. It returns the files that
// have to be somewhere in the converted world with the same content.
func writeOldFiles(t *testing.T, level string, version int32) (kept map[string]string) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, content string) {
		t.Helper()
		name = filepath.Join(level, name)
		must(errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(content), 0o644)))
	}
	writeNBT := func(name string, root *nbt.Compound) {
		t.Helper()
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		_, err := w.Write(nbt.Encode(nil, "", root))
		must(errors.Join(err, w.Close()))
		write(name, b.String())
	}
	root, err := store.ReadNBT(filepath.Join(level, "level.dat"))
	must(err)
	data, _ := root.Compound("Data")
	data.Put("of a plugin", "kept").Put("BukkitValues", nbt.NewCompound().Put("myplugin:key", "value"))
	writeNBT("level.dat", root)

	profile, err := auth.Offline{}.Verify(t.Context(), "Alice", "", netip.Addr{})
	must(err)
	alice := entity.UUID(profile.ID).String()
	parse := func(text string) *nbt.Compound {
		t.Helper()
		v, err := nbt.Parse(text)
		must(err)
		return v.(*nbt.Compound)
	}
	writeNBT("playerdata/"+alice+".dat", parse(fmt.Sprintf(`{DataVersion:%d,Pos:[20.5d,130.0d,20.5d],Rotation:[0f,0f],Dimension:"minecraft:overworld",playerGameType:1,
		Health:20f,abilities:{flying:1b,mayfly:1b,instabuild:1b,invulnerable:1b,mayBuild:1b},Inventory:[{Slot:0b,id:"minecraft:diamond",count:17}]}`, version)))
	colors := parse(fmt.Sprintf(`{DataVersion:%d,data:{scale:0b,dimension:"minecraft:overworld",locked:1b,xCenter:0,zCenter:0,banners:[],frames:[]}}`, version))
	content, _ := colors.Compound("data")
	content.Put("colors", bytes.Repeat([]byte{34}, 128*128))
	writeNBT("data/map_0.dat", colors)
	writeNBT("data/idcounts.dat", parse(fmt.Sprintf(`{DataVersion:%d,data:{map:0}}`, version)))

	kept = map[string]string{
		"data/map_1.dat": "damaged map",
		"playerdata/" + strings.Repeat("0", 8) + "-0000-4000-8000-00000000beef.dat": "damaged player",
		"stats/" + alice + ".json":                  fmt.Sprintf(`{"stats":{"minecraft:custom":{"minecraft:jump":4321}},"DataVersion":%d}`, version),
		"datapacks/우리 팩/pack.mcmeta":                `{"pack":{"pack_format":88,"description":"ours"}}`,
		"datapacks/우리 팩/data/ours/tags/item/a.json": `{"values":[]}`,
		"region/r.9.9.mca":                          strings.Repeat("no region file ", 1000),
		"region/r.8.8.mca":                          "",
		"지도/notes.txt":                              "of a plugin",
	}
	for name, content := range kept {
		write(name, content)
	}
	return kept
}

// damage destroys a chunk of a region file and nothing around it.
func damage(t *testing.T, file string, p geom.ChunkPos) {
	t.Helper()
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	at := binary.BigEndian.Uint32(content[4*(p.X&31+p.Z&31*32):]) >> 8 * 4096
	if at == 0 {
		t.Fatalf("%s has no chunk %v", file, p)
	}
	for i := range content[at+100 : at+400] {
		content[at+100+uint32(i)] = 0xFF
	}
	if err := os.WriteFile(file, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestOldServer takes over the folder of a Paper server that has been played on for years, and players go beyond the land that is explored.
func TestOldServer(t *testing.T) {
	older := endToEnd(t, provision.Versions()[0])
	k, jars := gateFolder(t, newest())
	made, blocks := older.existing(t, true)
	dir := filepath.Join(filepath.Dir(made), "마인크래프트 서버")
	level := filepath.Join(dir, "world")
	if err := errors.Join(os.Rename(made, dir), os.MkdirAll(filepath.Join(dir, "plugins"), 0o755)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"luckperms.jar", "essentialsx.jar"} {
		content, err := os.ReadFile(filepath.Join(jars, name))
		if err = errors.Join(err, os.WriteFile(filepath.Join(dir, "plugins", name), content, 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	old := writeOldFiles(t, level, older.data.Version.Data)
	damage(t, filepath.Join(level, "region", "r.0.0.mca"), geom.ChunkPos{X: 3, Z: 3})
	before := without(files(t, dir), ".gopher", "server.properties", "plugins")
	k.copyPack(t, dir)
	k.linkServer(t, dir)

	visit := func(r *running) {
		t.Helper()
		alice, bob := r.join(client.Options{Name: "Alice", View: 6}), r.join(client.Options{Name: "Bob", View: 6})
		alice.until("17 diamonds", func() bool { return alice.carries("minecraft:diamond") == 17 })
		if saw := changedBlocks(k, older, alice, blocks); saw > len(blocks)/100 { // leaves decay
			t.Errorf("Alice sees other blocks in %d of %d places", saw, len(blocks))
		}
		alice.fly(alice.above(500, 24), landLimit)
		bob.fly(bob.above(8, -400), landLimit)
		alice.must("see everything", alice.Settle(soon(t)))
		if s, ok := alice.Block(geom.BlockPos{X: 500, Y: -64, Z: 24}); !ok || k.data.BlockOf(s).Key != "minecraft:bedrock" {
			t.Errorf("there is no land beyond the old one")
		}
		alice.fly(alice.above(20, 20), landLimit)
	}
	r := k.launch(t, dir)
	r.expect(reported, 4*landLimit)
	r.expect(ready, 4*landLimit)
	r.addr = place.FindStringSubmatch(r.output())[1]
	visit(r)
	r.command("stop")
	r.wantEnd(exitOK)

	kept := backups(t, dir)
	if len(kept) != 1 || !maps.Equal(without(files(t, kept[0])), before) {
		t.Errorf("the backups are %v", kept)
	}
	check := func() {
		t.Helper()
		after := without(files(t, level))
		for name, content := range old {
			if strings.HasPrefix(name, "stats/") {
				if !strings.Contains(strings.Join(slices.Collect(maps.Values(after)), ""), `"minecraft:jump":4321`) {
					t.Error("the statistics start again")
				}
			} else if content != "" && !slices.Contains(slices.Collect(maps.Values(after)), content) {
				t.Errorf("%s is lost", name)
			}
		}
		root, err := store.ReadNBT(filepath.Join(level, "level.dat"))
		if err != nil {
			t.Fatal(err)
		}
		data, _ := root.Compound("Data")
		if v, _ := data.String("of a plugin"); v != "kept" {
			t.Error("level.dat has lost an unknown key")
		}
		m, err := store.ReadNBT(filepath.Join(level, "data", "minecraft", "maps", "0.dat"))
		if err != nil {
			t.Fatal(err)
		}
		picture, _ := m.Compound("data")
		if colors, _ := picture.Get("colors"); colors == nil {
			t.Error("the map has lost its picture")
		}
		for _, name := range []string{"world_nether", "world_the_end"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				t.Errorf("%s is left", name)
			}
		}
	}
	check()
	r = k.launch(t, dir)
	r.expect(ready, 2*landLimit)
	r.addr = place.FindStringSubmatch(r.output())[1]
	visit(r)
	r.command("stop")
	r.wantEnd(exitOK)
	if strings.Contains(r.output(), "Everything about the change") || len(backups(t, dir)) != 1 {
		t.Error("the second start takes the world over again")
	}
	check()
}

// changedBlocks counts the places where a player sees something else than the server before has saved, except for water that has flowed there.
func changedBlocks(k, older *kit, b bot, blocks map[geom.BlockPos]registry.State) (changed int) {
	for p, state := range blocks {
		got, ok := b.Block(p)
		was, is := string(older.data.AppendState(nil, state)), string(k.data.AppendState(nil, got))
		if !ok || was != is && !(was == "minecraft:air" && strings.HasPrefix(is, "minecraft:water[")) {
			changed++
		}
	}
	return changed
}
