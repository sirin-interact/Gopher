package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

// folders has the data version of every version of the game and where its advancements are.
var folders = map[int32]string{4671: "advancements", 4790: "players/advancements", 4903: "players/advancements", 5023: "players/advancements", 5141: "players/advancements"}

const someAdvancements = `{Pos:[1.0d,2.0d,3.0d],advancements:{
	"minecraft:story/root":{criteria:{crafting_table:1715788781000L},done:1b},
	"minecraft:adventure/kill_all_mobs":{criteria:{"minecraft:zombie":1715788782000L,"with <spaces> & \"quotes\"":1000L},done:0b},
	"gone:from/the_data":{criteria:{x:1715788783000L},done:1b}}}`

func openAdvancements(t *testing.T, version int32, write bool) (a *Advancements, file string) {
	l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}})
	return l.Players(nil).WithAdvancements(write), filepath.Join(l.o.Dir, folders[version], "01000000-0000-0000-0000-000000000000.json")
}

func putFile(t *testing.T, name, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(name), 0o755))
	must(t, os.WriteFile(name, []byte(content), 0o644))
}

func content(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	must(t, err)
	return string(b)
}

func copiesOf(t *testing.T, file string) (list []string) {
	t.Helper()
	names, err := filepath.Glob(strings.TrimSuffix(file, ".json") + "_corrupted_*.json")
	must(t, err)
	for _, name := range names {
		list = append(list, content(t, name))
	}
	return list
}

func TestAdvancementsComeBack(t *testing.T) {
	id := [16]byte{1}
	for version := range folders {
		a, file := openAdvancements(t, version, true)
		data := snbt(t, someAdvancements)
		must(t, a.Save(background, id, data))
		if !nbt.Equal(data, snbt(t, someAdvancements)) {
			t.Errorf("version %d: the caller's data was changed", version)
		}
		if own, err := readNBT(a.file(id), ""); err != nil || own.Has(savedAdvancements) || !own.Has("Pos") {
			t.Errorf("version %d: the player file has %s, %v", version, nbt.Format(own), err)
		}
		got, err := a.Load(background, id)
		must(t, err)
		if !nbt.Equal(got, data.Put("DataVersion", version)) {
			t.Errorf("version %d: player is %s", version, nbt.Format(got))
		}
		before := content(t, file)
		must(t, a.Save(background, id, got))
		if after := content(t, file); after != before {
			t.Errorf("version %d: the file changed from %s to %s", version, before, after)
		}
		if plain, err := a.Players.Load(background, id); err != nil || plain.Has(savedAdvancements) {
			t.Errorf("version %d: without the files there is %s, %v", version, nbt.Format(plain), err)
		}
	}
}

func TestAdvancementsFile(t *testing.T) {
	a, file := openAdvancements(t, 4671, true)
	at := time.Date(2024, 5, 15, 15, 59, 41, 987e6, time.Local)
	criteria := nbt.NewCompound().Put("crafting_table", at.UnixMilli())
	root := nbt.NewCompound().Put("criteria", criteria).PutBool("done", true)
	must(t, a.Save(background, [16]byte{1}, nbt.NewCompound().Put(savedAdvancements, nbt.NewCompound().Put("minecraft:story/root", root))))
	want := `{"DataVersion":4671,"minecraft:story/root":{"criteria":{"crafting_table":"2024-05-15 15:59:41 ` + at.Format("-0700") + `"},"done":true}}`
	if got := content(t, file); got != want {
		t.Errorf("the file has %s, want %s", got, want)
	}
}

func TestReadingAdvancements(t *testing.T) {
	now := time.Now().UnixMilli()
	for _, c := range []struct {
		name, file, want string
		present          bool // the date in it cannot be read
	}{
		{name: "nothing", file: `{"DataVersion":4671}`, want: `{}`},
		{name: "compact", file: `{"a:b":{"criteria":{"x":"2024-05-15 15:59:41 +0000"},"done":true},"DataVersion":4671}`, want: `{"a:b":{criteria:{x:1715788781000L},done:1b}}`},
		{name: "written by vanilla", file: "{\n  \"a:b\": {\n    \"criteria\": {\n      \"x\": \"2024-05-15 17:59:41 +0200\"\n    },\n    \"done\": false\n  },\n  \"DataVersion\": 4671\n}", want: `{"a:b":{criteria:{x:1715788781000L},done:0b}}`},
		{name: "of an old version", file: `{"a:b":{"done":false},"DataVersion":4670}`, want: `{"a:b":{criteria:{},done:0b},DataVersion:4670}`},
		{name: "without a version", file: `{"a:b":{"done":false}}`, want: `{"a:b":{criteria:{},done:0b},DataVersion:1343}`},
		{name: "the first second", file: `{"a:b":{"criteria":{"x":"1970-01-01 00:00:00 +0000"}},"DataVersion":4671}`, want: `{"a:b":{criteria:{x:1L},done:0b}}`},
		{name: "no date", file: `{"a:b":{"criteria":{"x":"yesterday"},"done":true}}`, present: true},
		{name: "a number", file: `{"a:b":{"criteria":{"x":5},"done":true}}`, present: true},
	} {
		got, err := parseAdvancements([]byte(c.file), 4671)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if c.present {
			of, _ := got.Compound("a:b")
			criteria, _ := of.Compound("criteria")
			if at, _ := criteria.Int64("x"); at < now || at > time.Now().UnixMilli() {
				t.Errorf("%s: read as %d", c.name, at)
			}
		} else if !nbt.Equal(got, snbt(t, c.want)) {
			t.Errorf("%s: read %s", c.name, nbt.Format(got))
		}
	}
}

// Nobody has upgraded the names in an old file, so it must not look like a new one after the first save.
func TestOldAdvancementsStayOld(t *testing.T) {
	const criteria = `{"criteria":{"minecraft:mountains":"2021-05-15 15:59:41 +0000"},"done":false}`
	id := [16]byte{1}
	for version := range folders {
		a, file := openAdvancements(t, version, true)
		must(t, a.Save(background, id, snbt(t, `{Pos:[]}`)))
		putFile(t, file, `{"minecraft:adventure/adventuring_time":`+criteria+`,"DataVersion":2730}`)
		for range 2 {
			data, err := a.Load(background, id)
			must(t, err)
			must(t, a.Save(background, id, data))
			var saved map[string]any
			must(t, json.Unmarshal([]byte(content(t, file)), &saved))
			if saved["DataVersion"] != 2730.0 || len(saved) != 2 || !strings.Contains(content(t, file), "minecraft:mountains") {
				t.Errorf("version %d: the file has %s", version, content(t, file))
			}
		}
	}
}

func TestAdvancementsThatAreNotWritten(t *testing.T) {
	const old = `{"minecraft:story/root":{"criteria":{"crafting_table":"2024-05-15 15:59:41 +0000"},"done":true},"DataVersion":4671}`
	id := [16]byte{1}
	for _, c := range []struct {
		name, data string
		write      bool
	}{
		{"no key", `{Pos:[]}`, true},
		{"another type", `{Pos:[],advancements:5}`, true},
		{"switched off", `{Pos:[],advancements:{}}`, false},
	} {
		a, file := openAdvancements(t, 5141, c.write)
		must(t, a.Save(background, id, snbt(t, c.data)))
		if filesys.Exists(file) {
			t.Errorf("%s: there is a file", c.name)
		}
		putFile(t, file, old)
		must(t, a.Save(background, id, snbt(t, c.data)))
		if got := content(t, file); got != old {
			t.Errorf("%s: the file has %s", c.name, got)
		}
		got, err := a.Load(background, id)
		must(t, err)
		if earned, _ := got.Compound(savedAdvancements); !got.Has("Pos") || !earned.Has("minecraft:story/root") {
			t.Errorf("%s: player is %s", c.name, nbt.Format(got))
		}
	}
}

func TestAdvancementsThatStartAgain(t *testing.T) {
	const good = `{"minecraft:story/root":{"criteria":{"crafting_table":"2024-05-15 15:59:41 +0000"},"done":true}}`
	id := [16]byte{1}
	for _, c := range []struct {
		name, file string
		known      bool // there is a player file
	}{
		{"cut off", good[:40], true},
		{"empty", "", true},
		{"zeros", "\x00\x00\x00", true},
		{"a list", "[]", true},
		{"damaged without player file", good[:40], false},
	} {
		a, file := openAdvancements(t, 5141, true)
		if c.known {
			must(t, a.Save(background, id, snbt(t, `{Pos:[]}`)))
		}
		putFile(t, file, c.file)
		for range 2 {
			if data, err := a.Load(background, id); err != nil || (data != nil) != c.known || data.Has(savedAdvancements) {
				t.Errorf("%s: player is %s, %v", c.name, nbt.Format(data), err)
			}
		}
		must(t, a.Save(background, id, snbt(t, someAdvancements)))
		if copies := copiesOf(t, file); len(copies) != 1 || copies[0] != c.file {
			t.Errorf("%s: copies are %q", c.name, copies)
		}
		if got, err := a.Load(background, id); err != nil || !got.Has(savedAdvancements) {
			t.Errorf("%s: after the save the player is %s, %v", c.name, nbt.Format(got), err)
		}
	}
}

func TestAdvancementsThatCannotBeReadStay(t *testing.T) {
	a, file := openAdvancements(t, 5141, true)
	id := [16]byte{1}
	must(t, a.Save(background, id, snbt(t, someAdvancements)))
	linkToItself(t, file)
	if data, err := a.Load(background, id); err == nil {
		t.Errorf("the next save would replace the file: %s", nbt.Format(data))
	}
	a, _ = openAdvancements(t, 5141, true)
	must(t, a.Save(background, id, snbt(t, someAdvancements)))
	linkToItself(t, a.file(id))
	if data, err := a.Load(background, id); err == nil {
		t.Errorf("the next save would replace the player: %s", nbt.Format(data))
	}
}

func TestAdvancementsAndPlayerAreSavedAlone(t *testing.T) {
	id := [16]byte{1}
	for _, version := range []int32{4671, 5141} {
		a, file := openAdvancements(t, version, true)
		putFile(t, filepath.Dir(file), "a file in place of the folder")
		if err := a.Save(background, id, snbt(t, someAdvancements)); err == nil {
			t.Errorf("version %d: no error without the advancements", version)
		}
		if own, err := readNBT(a.file(id), ""); err != nil || !own.Has("Pos") {
			t.Errorf("version %d: the player file has %s, %v", version, nbt.Format(own), err)
		}

		a, file = openAdvancements(t, version, true)
		must(t, os.RemoveAll(a.dir))
		putFile(t, a.dir, "a file in place of the folder")
		if err := a.Save(background, id, snbt(t, someAdvancements)); err == nil {
			t.Errorf("version %d: no error without the player", version)
		}
		if !filesys.Exists(file) {
			t.Errorf("version %d: rewards could be earned twice", version)
		}
	}
}

func TestAdvancementsAreWrittenFirst(t *testing.T) {
	a, file := openAdvancements(t, 5141, true)
	id := [16]byte{1}
	must(t, a.Save(background, id, snbt(t, someAdvancements)))
	earned, err := os.Stat(file)
	must(t, err)
	player, err := os.Stat(a.file(id))
	must(t, err)
	if earned.ModTime().After(player.ModTime()) {
		t.Error("a server that dies in between would pay rewards twice")
	}
}

func TestAdvancementsWithoutWorldOrTime(t *testing.T) {
	a, file := openAdvancements(t, 5141, true)
	stopped, cancel := context.WithCancel(background)
	cancel()
	if err := a.Save(stopped, [16]byte{1}, snbt(t, someAdvancements)); !errors.Is(err, context.Canceled) || filesys.Exists(file) {
		t.Errorf("error is %v", err)
	}
	must(t, a.level.Close())
	if err := a.Save(background, [16]byte{1}, snbt(t, someAdvancements)); !errors.Is(err, ErrClosed) || filesys.Exists(file) {
		t.Errorf("advancements were written into a world that others may use by now: %v", err)
	}
	if _, err := a.Load(background, [16]byte{1}); !errors.Is(err, ErrClosed) {
		t.Errorf("error is %v", err)
	}
}

func TestAdvancementsAtOnce(t *testing.T) {
	a, file := openAdvancements(t, 5141, true)
	data := snbt(t, someAdvancements) // shared, as it is with the tick goroutine
	var all sync.WaitGroup
	for i := range 8 {
		id := [16]byte{byte(i%2 + 1)}
		must(t, a.Save(background, id, data))
		all.Go(func() {
			for range 10 {
				if err := a.Save(background, id, data); err != nil {
					t.Error(err)
				}
			}
		})
		all.Go(func() {
			for range 10 {
				if got, err := a.Load(background, id); err != nil || !got.Has(savedAdvancements) {
					t.Errorf("player is %s, %v", nbt.Format(got), err)
				}
			}
		})
	}
	all.Wait()
	if !json.Valid([]byte(content(t, file))) || len(copiesOf(t, file)) != 0 {
		t.Error("the file was damaged")
	}
}

func TestAdvancementsOfThePacks(t *testing.T) {
	load := func(pack, bundle string) (*registry.Data, error) {
		return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
	}
	itemtest.EachPack(t, load, func(t *testing.T, d *registry.Data) {
		all, at := nbt.NewCompound(), int64(0)
		for _, path := range d.Dir("data/minecraft/advancement/") {
			doc, _ := d.Files(path)
			var file struct{ Criteria map[string]any }
			must(t, json.Unmarshal(doc, &file))
			criteria := nbt.NewCompound()
			for name := range file.Criteria {
				at += 86_399_000
				criteria.Put(name, at)
			}
			name := strings.TrimSuffix(strings.TrimPrefix(path, "data/minecraft/advancement/"), ".json")
			all.Put("minecraft:"+name, nbt.NewCompound().Put("criteria", criteria).PutBool("done", len(name)%2 == 0))
		}
		if all.Len() < 1500 {
			t.Fatalf("only %d advancements", all.Len())
		}
		l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: d, New: &NewWorld{}})
		a, id := l.Players(nil).WithAdvancements(true), [16]byte{1}
		must(t, a.Save(background, id, nbt.NewCompound().Put(savedAdvancements, all)))
		if file := filepath.Join(l.o.Dir, folders[d.Version.Data], entity.UUID(id).String()+".json"); !filesys.Exists(file) {
			t.Errorf("there is no %s", file)
		}
		got, err := a.Load(background, id)
		must(t, err)
		if earned, _ := got.Compound(savedAdvancements); !nbt.Equal(earned, all) {
			t.Error("the advancements are not the same any more")
		}
	})
}
