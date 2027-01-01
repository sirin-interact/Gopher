package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"github.com/sirin-interact/gopher/internal/platform/mem/memtest"
)

// compoundIn reads data as files have it, or as people write it.
func compoundIn(b []byte) *nbt.Compound {
	if c, err := parseNBT(b); err == nil {
		return c
	}
	v, _ := nbt.Parse(string(b))
	c, _ := v.(*nbt.Compound)
	return c
}

var fuzzedData = []key.Key{
	"minecraft:game_rules", "minecraft:weather", clocks, "minecraft:scheduled_events", "minecraft:wandering_trader", "minecraft:custom_boss_events", "minecraft:ender_dragon_fight",
	"minecraft:scoreboard", "minecraft:maps/last_id", border, container, "a:command_storage",
}

// FuzzLevel puts anything into the level.dat of a world and into one of its other files. A world that can be opened keeps what the server saves.
func FuzzLevel(f *testing.F) {
	const generator = `generator:{type:"minecraft:flat",settings:{layers:[]}}`
	const dimensions = `{"minecraft:overworld":{type:"minecraft:overworld",` + generator + `},"minecraft:the_nether":{type:"minecraft:the_nether",` + generator + `},"a:b/c":{type:"minecraft:the_end"}}`
	old := `{DataVersion:4671,WorldGenSettings:{seed:5L,generate_features:1b,dimensions:` + dimensions + `},game_rules:{a:1},DragonFight:{Gateways:[1]},Time:7L,DayTime:3L,raining:1b,
		ScheduledEvents:[{Name:"a",TriggerTime:5L,Callback:{Type:"b",Name:"c:d"}}],world_border:{center_x:1d,warning_time:15,lerp_time:9L},spawn:{pos:[I;1,2,3],yaw:3f},Difficulty:2b,hardcore:0b}`
	f.Add(false, uint8(3), []byte(old), []byte(`{events:[{id:"a",callback:{type:"b"}}]}`))
	f.Add(true, uint8(9), []byte(`{DataVersion:5141,spawn:{pos:[I;1,2,3]},difficulty_settings:{difficulty:"hard",hardcore:1b,locked:0b},Time:4L}`), []byte(`{seed:5L,dimensions:`+dimensions+`}`))
	f.Add(true, uint8(2), []byte(`{DataVersion:5141}`), []byte(`{}`))
	f.Fuzz(func(t *testing.T, recent bool, which uint8, level, saved []byte) {
		data, other := compoundIn(level), compoundIn(saved)
		if data == nil || other == nil {
			return
		}
		version := int32(4671)
		if recent {
			version = 5141
		}
		dir := filepath.Join(t.TempDir(), "world")
		o := Options{Dir: dir, Data: testData(t, version), New: &NewWorld{Seed: 5}, Log: log.Logger{}}
		l, _ := openLevel(t, o)
		name := fuzzedData[int(which)%len(fuzzedData)]
		path, _ := l.layout.file(overworld, name)
		if which >= 128 {
			path, _ = l.layout.file(overworld, genSettings)
		}
		must(t, l.Close())
		if version == 5141 || which < 128 {
			must(t, writeNBT(path, "", nbt.NewCompound().Put("DataVersion", version).Put("data", other)))
		}
		must(t, writeNBT(levelFile(dir), "", nbt.NewCompound().Put("Data", data.Put("DataVersion", version))))
		o.New = nil
		l = NewLevel(o)
		info, err := l.Open(background)
		if err != nil {
			return
		}
		defer func() { _ = l.Close() }()
		kept := map[key.Key][]byte{}
		for _, name := range fuzzedData {
			for _, d := range info.Dimensions {
				c, err := l.Saved(d, name)
				if err != nil {
					t.Fatalf("%s of %s: %v", name, d.Key, err)
				}
				if d.Key == overworld && c != nil {
					must(t, l.PutSaved(d, name, c))
					now, err := l.Saved(d, name)
					must(t, err)
					kept[name] = nbt.Encode(nil, "", now)
				}
			}
		}
		must(t, l.Save(info))
		must(t, l.Close())
		l = NewLevel(o)
		again, err := l.Open(background)
		if err != nil {
			t.Fatalf("the world cannot be opened again: %v", err)
		}
		if again.Seed != info.Seed || again.GameTime != info.GameTime || again.Spawn != info.Spawn || again.Difficulty != info.Difficulty || again.Hardcore != info.Hardcore || len(again.Dimensions) != len(info.Dimensions) {
			t.Errorf("saved %+v, read %+v", info, again)
		}
		for name, want := range kept {
			if c, err := l.Saved(nil, name); err != nil || c == nil || !bytes.Equal(nbt.Encode(nil, "", c), want) {
				t.Errorf("%s is %s after the start, %v", name, nbt.Format(c), err)
			}
		}
	})
}

// FuzzPlayer reads files of players that are cut or spoilt. A damaged one is never written over, unless a copy of it is there.
func FuzzPlayer(f *testing.F) {
	whole, err := PackNBT(snbt(f, `{DataVersion:5141,Dimension:"minecraft:the_nether",Pos:[1d,2d,3d],Inventory:[{Slot:1b,id:"minecraft:stone",count:3}],bukkit:{lastKnownName:"Alice"},WorldUUIDMost:5L}`))
	must(f, err)
	f.Add(whole, []byte(`{"stats":{"minecraft:custom":{"minecraft:jump":5}},"DataVersion":5141}`))
	f.Add(whole[:len(whole)/2], []byte("{"))
	f.Add([]byte{0x0A, 0, 0, 0}, []byte{})
	bomb, err := PackNBT(nbt.NewCompound().Put("a", make([]byte, 1<<20)))
	must(f, err)
	f.Add(bomb, []byte("null"))
	l, _ := openLevel(f, Options{Dir: filepath.Join(f.TempDir(), "world"), Data: testData(f, 5141), New: &NewWorld{}, Log: log.Logger{}})
	f.Fuzz(func(t *testing.T, file, stats []byte) {
		names, err := OpenNames(filepath.Join(t.TempDir(), "names.json"), 10)
		must(t, err)
		p := l.Players(names)
		id := [16]byte{1, 2, 15: 3}
		for name, content := range map[string][]byte{p.file(id): file, p.statsFile(id): stats} {
			must(t, os.RemoveAll(filepath.Dir(name)))
			must(t, os.MkdirAll(filepath.Dir(name), 0o755))
			must(t, os.WriteFile(name, content, 0o644))
		}
		if _, err := p.Names(background); err != nil {
			t.Error(err)
		}
		data, err := p.Load(background, id)
		if err != nil {
			var version *VersionError
			copies, _ := filepath.Glob(filepath.Join(p.dir, "*_corrupted_*"))
			if errors.Is(err, ErrCorrupted) && len(copies) != 1 {
				t.Errorf("%d copies after %v", len(copies), err)
			} else if !errors.Is(err, ErrCorrupted) && !errors.As(err, &version) {
				return
			}
			if now, err := filesys.Read(p.file(id)); err != nil || !bytes.Equal(now, file) {
				t.Errorf("the file was changed, %v", err)
			}
			return
		}
		if data == nil {
			return
		}
		must(t, p.Save(background, id, data))
		again, err := p.Load(background, id)
		must(t, err)
		for _, c := range []*nbt.Compound{data, again} { // the store knows the worlds better than the file
			c.Delete("WorldUUIDMost")
			c.Delete("WorldUUIDLeast")
		}
		if a, b := nbt.Sorted(data), nbt.Sorted(again); a != b {
			t.Errorf("%s became %s", a, b)
		}
	})
}

// FuzzPacked reads compressed files, which may be much larger than they look.
func FuzzPacked(f *testing.F) {
	whole, err := PackNBT(nbt.NewCompound().Put("a", nbt.NewList(nbt.String, "x", "y")).Put("b", make([]byte, 5000)))
	must(f, err)
	f.Add(whole)
	f.Add([]byte{0x1F, 0x8B})
	f.Fuzz(func(t *testing.T, file []byte) {
		var c *nbt.Compound
		var err error
		taken := memtest.Taken(func() { c, err = parseNBT(file) })
		if err == nil && taken > 1<<20+100*uint64(len(nbt.Encode(nil, "", c))) {
			t.Errorf("%d bytes for a file of %d", taken, len(file))
		}
		if err != nil {
			return
		}
		packed, err := PackNBT(c)
		must(t, err)
		again, err := parseNBT(packed)
		if err != nil || !bytes.Equal(nbt.Encode(nil, "", again), nbt.Encode(nil, "", c)) {
			t.Errorf("does not come back: %v", err)
		}
	})
}

// FuzzFiles opens lists and records of players that somebody has edited, changes them and reads them again.
func FuzzFiles(f *testing.F) {
	const id = "069a79f4-44e9-4726-a5be-fca90e38aaf5"
	for i, doc := range []string{
		`[{"uuid":"` + id + `","name":"Notch","level":4,"bypassesPlayerLimit":true}]`, `[{"uuid":"` + id + `","name":"Notch"}]`,
		`[{"uuid":"` + id + `","name":"Notch","created":"2026-01-02 03:04:05 +0000","source":"(Unknown)","expires":"forever","reason":"Banned."}]`,
		`[{"ip":"192.0.2.1","created":"2026-01-02 03:04:05 +0000","source":"(Unknown)","expires":"2027-01-02 03:04:05 +0000","reason":null}]`,
		`[{"name":"Notch","uuid":"` + id + `","expiresOn":"2027-01-02 03:04:05 +0000"}]`,
		`{"stats":{"minecraft:custom":{"minecraft:jump":5}},"DataVersion":5141}`, `{"minecraft:story/root":{"criteria":{"a":"2026-01-02 03:04:05 +0000"},"done":true},"DataVersion":5141}`,
	} {
		f.Add(uint8(i), []byte(doc))
	}
	kinds := []ListKind{Ops, Whitelist, BannedPlayers, BannedIPs}
	f.Fuzz(func(t *testing.T, kind uint8, doc []byte) {
		dir := t.TempDir()
		name := filepath.Join(dir, "a.json")
		if err := os.WriteFile(name, doc, 0o644); err != nil {
			t.Fatal(err)
		}
		if i := int(kind); i < len(kinds) {
			l, err := OpenList(name, kinds[i])
			if err != nil {
				return
			}
			before := l.All()
			who := port.Access{ID: "192.0.2.77", Name: "Alice", Level: 2}
			if kinds[i] != BannedIPs {
				who.ID = "00000000-0000-0000-0000-000000000007"
			}
			if err := l.Put(who); err != nil {
				t.Fatal(err)
			}
			again, err := OpenList(name, kinds[i])
			if err != nil {
				t.Fatalf("not readable any more: %v", err)
			}
			if _, there := again.Get(who.ID); !there {
				t.Error("what was added is gone")
			}
			for _, a := range before {
				if _, there := again.Get(a.ID); !there {
					t.Errorf("%+v is gone", a)
				}
			}
			return
		}
		if names, err := OpenNames(name, 10); err == nil {
			if err := names.Add([16]byte{1}, "Alice"); err != nil {
				t.Fatal(err)
			}
			if _, _, ok := names.Find("alice"); !ok {
				t.Error("a new name is not found")
			}
		}
		p := &Players{dir: filepath.Join(dir, "data"), stats: dir}
		_, _ = p.parseStats(t.Context(), [16]byte{1}, doc)
		_, _ = parseAdvancements(doc, 5141)
	})
}
