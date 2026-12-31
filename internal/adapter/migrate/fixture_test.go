package migrate

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

var (
	v1211 = registry.Version{Name: "1.21.11", Data: 4671}
	v263  = registry.Version{Name: "26.3", Data: 5023}
	v2641 = registry.Version{Name: "26.4.1", Data: 5141}
)

const player = "11111111-2222-3333-4444-555555555555"

func must(tb testing.TB, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
}

func snbt(tb testing.TB, text string) *nbt.Compound {
	tb.Helper()
	v, err := nbt.Parse(text)
	must(tb, err)
	return v.(*nbt.Compound)
}

func write(tb testing.TB, name, content string) {
	tb.Helper()
	must(tb, os.MkdirAll(filepath.Dir(name), 0o755))
	must(tb, os.WriteFile(name, []byte(content), 0o644))
}

func writeSNBT(tb testing.TB, name, text string) {
	tb.Helper()
	must(tb, writeNBT(name, snbt(tb, text)))
}

func readData(tb testing.TB, name string) *nbt.Compound {
	tb.Helper()
	root, err := store.ReadNBT(name)
	must(tb, err)
	return root
}

// dimensionsOf is part of world_gen_settings, in all versions.
const dimensionsOf = `dimensions:{"minecraft:overworld":{type:"minecraft:overworld"},"minecraft:the_nether":{type:"minecraft:the_nether"},"minecraft:the_end":{type:"minecraft:the_end"}}`

// levelOf writes a level.dat. The number shows up in everything that a world folder has of its own.
func levelOf(tb testing.TB, dir string, version registry.Version, number int, more string) {
	tb.Helper()
	text := fmt.Sprintf(`{DataVersion:%d,version:19133,Version:{Id:%d,Name:"%s"},Time:%dL,GameType:0,initialized:1b,spawn:{dimension:"minecraft:overworld",pos:[I;%d,70,0],yaw:0f,pitch:0f}%s}`,
		version.Data, version.Data, version.Name, number, number, more)
	must(tb, writeNBT(filepath.Join(dir, "level.dat"), nbt.NewCompound().Put("Data", snbt(tb, text))))
	write(tb, filepath.Join(dir, "level.dat_old"), "the save before")
	write(tb, filepath.Join(dir, lockFile), "\u2603")
}

const oldSettings = `,WorldGenSettings:{seed:77L,` + dimensionsOf + `},BukkitValues:{"myplugin:key":"value"},Bukkit.Version:"Paper/git/1.21"`

// region stands for a file with chunks, which no test here opens.
func region(tb testing.TB, folder, content string) {
	tb.Helper()
	write(tb, filepath.Join(folder, "region", "r.0.0.mca"), content+strings.Repeat("x", 9000))
	write(tb, filepath.Join(folder, "entities", "r.0.0.mca"), "entities of "+content)
}

func playersOf(tb testing.TB, folder string, version registry.Version) {
	tb.Helper()
	writeSNBT(tb, filepath.Join(folder, player+".dat"), fmt.Sprintf(`{DataVersion:%d,Health:17f}`, version.Data))
	write(tb, filepath.Join(folder, "33333333-2222-3333-4444-555555555555.dat"), "damaged")
}

func uid(number byte) string { return strings.Repeat(string(rune(number)), 16) }

// oldVanilla is a folder of vanilla up to 1.21.11.
func oldVanilla(tb testing.TB, dir string, version registry.Version) {
	tb.Helper()
	levelOf(tb, dir, version, 1, `,WorldGenSettings:{seed:77L,`+dimensionsOf+`},ServerBrands:["vanilla"]`)
	region(tb, dir, "overworld")
	region(tb, filepath.Join(dir, "DIM-1"), "nether")
	region(tb, filepath.Join(dir, "DIM1"), "end")
	playersOf(tb, filepath.Join(dir, "playerdata"), version)
	write(tb, filepath.Join(dir, "datapacks", "mine", "pack.mcmeta"), "{}")
}

// oldBukkit is a folder of Paper, Spigot and CraftBukkit up to 1.21.11.
func oldBukkit(tb testing.TB, dir string, version registry.Version) {
	tb.Helper()
	levelOf(tb, dir, version, 1, oldSettings)
	levelOf(tb, dir+"_nether", version, 2, oldSettings)
	levelOf(tb, dir+"_the_end", version, 3, oldSettings)
	region(tb, dir, "overworld")
	region(tb, filepath.Join(dir+"_nether", "DIM-1"), "nether")
	region(tb, filepath.Join(dir+"_the_end", "DIM1"), "end")
	for i, folder := range []string{dir, dir + "_nether", dir + "_the_end"} {
		write(tb, filepath.Join(folder, "uid.dat"), uid(byte('a'+i)))
		write(tb, filepath.Join(folder, "paper-world.yml"), fmt.Sprintf("number: %d\n", i))
		write(tb, filepath.Join(folder, "of a plugin", "notes.txt"), fmt.Sprintf("notes %d", i))
	}
	playersOf(tb, filepath.Join(dir, "playerdata"), version)
	writeSNBT(tb, filepath.Join(dir, "data", "scoreboard.dat"), fmt.Sprintf(`{DataVersion:%d,data:{score:9}}`, version.Data))
}

// newVanilla is a folder of vanilla since 26.1.
func newVanilla(tb testing.TB, dir string, version registry.Version) {
	tb.Helper()
	levelOf(tb, dir, version, 1, `,ServerBrands:["vanilla"]`)
	savedData(tb, dir, version, 1)
	for _, name := range []string{"overworld", "the_nether", "the_end"} {
		region(tb, filepath.Join(dir, "dimensions", "minecraft", name), name)
	}
	playersOf(tb, filepath.Join(dir, "players", "data"), version)
}

func savedData(tb testing.TB, dir string, version registry.Version, number int) {
	tb.Helper()
	for _, name := range perDimension {
		text := fmt.Sprintf(`{DataVersion:%d,data:{number:%d}}`, version.Data, number)
		if name == "world_gen_settings" {
			text = fmt.Sprintf(`{DataVersion:%d,data:{number:%d,seed:77L,%s}}`, version.Data, number, dimensionsOf)
		}
		writeSNBT(tb, filepath.Join(dir, savedFile(name)), text)
	}
}

// newBukkit is a folder of Spigot and CraftBukkit since 26.1.
func newBukkit(tb testing.TB, dir string, version registry.Version) {
	tb.Helper()
	for i, s := range []side{{dim: "minecraft:overworld", folder: overworld}, nether, theEnd} {
		folder := dir + s.suffix
		levelOf(tb, folder, version, i+1, `,Bukkit.Version:"CraftBukkit/git/26",BukkitValues:{"myplugin:key":"value"}`)
		savedData(tb, folder, version, i+1)
		region(tb, filepath.Join(folder, s.folder), []string{"overworld", "nether", "end"}[i])
		write(tb, filepath.Join(folder, "uid.dat"), uid(byte('a'+i)))
		write(tb, filepath.Join(folder, "of a plugin", "notes.txt"), fmt.Sprintf("notes %d", i))
	}
	playersOf(tb, filepath.Join(dir, "players", "data"), version)
}

// newPaper is a folder of Paper since 26.1.
func newPaper(tb testing.TB, dir string, version registry.Version) {
	tb.Helper()
	newBukkit(tb, dir, version)
	files := roots{"": nil, "_nether": nil, "_the_end": nil}
	w, err := look(dir)
	must(tb, err)
	must(tb, paperWorld{dir, version.Data}.arrange(w, files, map[string]string{"": dir, "_nether": dir + "_nether", "_the_end": dir + "_the_end"}))
	must(tb, os.RemoveAll(dir+"_nether"))
	must(tb, os.RemoveAll(dir+"_the_end"))
}

// fakeUpgrader moves the files of a level in the way of Minecraft.
type fakeUpgrader struct {
	version registry.Version
	broken  error
}

func (fakeUpgrader) Chunk(context.Context, key.Key, int32, []byte) ([]byte, error) {
	return nil, errors.New("chunks are upgraded when they are loaded")
}

func (f fakeUpgrader) Player(_ context.Context, _ int32, data []byte) ([]byte, error) {
	_, c, err := nbt.Decode(data)
	if err != nil {
		return nil, err
	}
	return nbt.Encode(nil, "", c.PutBool("upgraded", true)), nil
}

func (f fakeUpgrader) Folder(ctx context.Context, dir string) error {
	if f.broken != nil {
		return f.broken
	}
	if _, err := store.ReadNBT(filepath.Join(dir, "data", "Fortress.dat")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err // as Minecraft does
	}
	root, err := store.ReadNBT(filepath.Join(dir, "level.dat"))
	if err != nil {
		return err
	}
	level, _ := root.Compound("Data")
	from, _ := level.Int32("DataVersion")
	if from < store.NewFolders && f.version.Data >= store.NewFolders {
		for old, now := range map[string]string{
			"region": overworld + "/region", "entities": overworld + "/entities", "DIM-1": nether.folder, "DIM1": theEnd.folder,
			"playerdata": "players/data", "data": "data/minecraft",
		} {
			if filesys.Exists(filepath.Join(dir, old)) {
				if err := errors.Join(os.Rename(filepath.Join(dir, old), filepath.Join(dir, "moving")), os.MkdirAll(filepath.Dir(filepath.Join(dir, now)), 0o755),
					os.Rename(filepath.Join(dir, "moving"), filepath.Join(dir, now))); err != nil {
					return err
				}
			}
		}
		number, _ := level.Int64("Time")
		settings, _ := level.Compound("WorldGenSettings")
		level.Delete("WorldGenSettings")
		for _, name := range perDimension {
			data := nbt.NewCompound().Put("number", number)
			if name == "world_gen_settings" {
				data = settings.Clone().Put("number", number)
			}
			if err := writeNBT(filepath.Join(dir, savedFile(name)), nbt.NewCompound().Put("DataVersion", f.version.Data).Put("data", data)); err != nil {
				return err
			}
		}
	}
	level.Put("DataVersion", f.version.Data).Put("Version", nbt.NewCompound().Put("Id", f.version.Data).Put("Name", f.version.Name))
	return writeNBT(filepath.Join(dir, "level.dat"), root)
}

// jar writes a plugin whose classes refer to the given names.
func jar(tb testing.TB, name, description string, classes ...[]byte) {
	tb.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	add := func(name string, content []byte) {
		f, err := w.Create(name)
		must(tb, err)
		_, err = f.Write(content)
		must(tb, err)
	}
	if description != "" {
		add("plugin.yml", []byte(description))
	}
	for i, c := range classes {
		add(fmt.Sprintf("me/C%d.class", i), c)
	}
	must(tb, w.Close())
	write(tb, name, b.String())
}

// contentOf returns all files below a folder except those of Gopher and locks, with their content.
func contentOf(tb testing.TB, dir string) map[string]string {
	tb.Helper()
	all := map[string]string{}
	must(tb, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		if d.IsDir() && name == ".gopher" {
			return filepath.SkipDir
		}
		if !d.IsDir() && d.Name() != lockFile {
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			all[filepath.ToSlash(name)] = string(content)
		}
		return nil
	}))
	return all
}

func namesOf(files map[string]string) []string {
	var names []string
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// longAgo gives all files the time that they would have on a server that was stopped before.
func longAgo(tb testing.TB, dir string) {
	tb.Helper()
	at := time.Now().Add(-time.Hour)
	files, err := list(dir)
	must(tb, err)
	for _, f := range files {
		must(tb, os.Chtimes(f.path, at, at))
	}
}
