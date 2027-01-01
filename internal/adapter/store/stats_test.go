package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestStatistics(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}})
		p, id := l.Players(nil), [16]byte{1}
		must(t, p.Save(background, id, snbt(t, `{Pos:[1.0d,2.0d,3.0d]}`)))
		if data, err := p.Load(background, id); err != nil || data.Has(savedStats) {
			t.Errorf("version %d: nothing was counted, but there is %s, %v", version, nbt.Format(data), err)
		}
		data := snbt(t, `{Pos:[1.0d,2.0d,3.0d],stats:{"minecraft:custom":{"minecraft:play_time":70000,"minecraft:deaths":2},"minecraft:mined":{"minecraft:stone":5}}}`)
		must(t, p.Save(background, id, data))
		file := filepath.Join(l.o.Dir, map[int32]string{4671: "stats", 5141: "players/stats"}[version], entity.UUID(id).String()+".json")
		content, err := os.ReadFile(file)
		must(t, err)
		want := `{"stats":{"minecraft:custom":{"minecraft:deaths":2,"minecraft:play_time":70000},"minecraft:mined":{"minecraft:stone":5}},"DataVersion":` + map[int32]string{4671: "4671", 5141: "5141"}[version] + `}`
		if string(content) != want {
			t.Errorf("version %d: the file has %s", version, content)
		}
		if own, err := readNBT(p.file(id), ""); err != nil || own.Has(savedStats) {
			t.Errorf("version %d: the player file has %s, %v", version, nbt.Format(own), err)
		}
		got, err := p.Load(background, id)
		must(t, err)
		stats, _ := got.Compound(savedStats)
		if before, _ := data.Compound(savedStats); !nbt.Equal(stats, before) {
			t.Errorf("version %d: read %s", version, nbt.Format(stats))
		}
		must(t, os.WriteFile(file, []byte(`{"stats":{"minecraft:custom":[`), 0o644))
		if got, err = p.Load(background, id); err != nil || got.Has(savedStats) {
			t.Errorf("version %d: damaged statistics give %v, %v", version, got, err)
		}
		if copies, _ := filepath.Glob(filepath.Join(filepath.Dir(file), "*_corrupted_*")); len(copies) != 1 {
			t.Errorf("version %d: %d copies of the damaged file", version, len(copies))
		}
	}
}

// TestWhatOutlivesThePlayerFile: owners delete the player data to give everybody an empty inventory.
func TestWhatOutlivesThePlayerFile(t *testing.T) {
	a, file := openAdvancements(t, 5141, true)
	id := [16]byte{1}
	data := snbt(t, `{Pos:[1.0d,2.0d,3.0d],stats:{"minecraft:custom":{"minecraft:play_time":70000}},advancements:{"minecraft:story/root":{criteria:{crafting_table:1715788781000L},done:1b}}}`)
	must(t, a.Save(background, id, data))
	must(t, errors.Join(os.Remove(a.file(id)), os.RemoveAll(a.file(id)+"_old")))
	got, err := a.Load(background, id)
	must(t, err)
	if data.Delete("Pos"); !nbt.Equal(got, data) || port.HasPlayed(got) {
		t.Errorf("got %s", nbt.Format(got))
	}
	must(t, a.Save(background, id, got.Clone().Put("Pos", nbt.NewList(nbt.Double))))
	if got, err = a.Load(background, id); err != nil || !port.HasPlayed(got) || !got.Has(savedStats) || !got.Has(savedAdvancements) || len(copiesOf(t, file)) != 0 {
		t.Errorf("then %s, %v", nbt.Format(got), err)
	}
	if got, err = a.Load(background, [16]byte{2}); err != nil || got != nil {
		t.Errorf("somebody new has %s, %v", nbt.Format(got), err)
	}
}

// TestPlayersWithoutSaving: with players.disable-saving everybody begins anew, or as the file says that was there before.
func TestPlayersWithoutSaving(t *testing.T) {
	a, _ := openAdvancements(t, 5141, true)
	id := [16]byte{1}
	before := snbt(t, `{Pos:[1.0d,2.0d,3.0d]}`)
	played := snbt(t, `{Pos:[7.0d,8.0d,9.0d],stats:{"minecraft:custom":{"minecraft:play_time":70000}},advancements:{"minecraft:story/root":{criteria:{crafting_table:1715788781000L},done:1b}}}`)
	for _, known := range []bool{false, true} {
		if known {
			must(t, a.WithData(true).WithAdvancements(true).Save(background, id, before))
		}
		a.WithData(false)
		must(t, a.Save(background, id, played))
		got, err := a.Load(background, id)
		must(t, err)
		if port.HasPlayed(got) != known || !got.Has(savedStats) || !got.Has(savedAdvancements) {
			t.Errorf("known %v: got %s", known, nbt.Format(got))
		}
		at, _ := got.Get("Pos")
		if want, _ := before.Get("Pos"); known && !reflect.DeepEqual(at, want) {
			t.Errorf("the file from before now has the place %v", at)
		}
	}
}

// TestStatisticsOfOlderVersions: players come back after years, and the first save replaces their file.
func TestStatisticsOfOlderVersions(t *testing.T) {
	const flat = `{"stat.jump":7,"achievement.openInventory":1}`
	for _, c := range []struct {
		name, saved string
		broken      error
		want        string // nothing when they start again
		copies      int
	}{
		{"1.12", flat, nil, `{"minecraft:custom":{"minecraft:jump":7}}`, 0},
		{"1.12 that cannot be upgraded", flat, errors.New("wanted by the test"), "", 1},
		{"1.20 that cannot be upgraded", `{"stats":{"minecraft:mined":{"minecraft:grass":3}},"DataVersion":3700}`, errors.New("wanted by the test"), `{"minecraft:mined":{"minecraft:grass":3}}`, 1},
		{"damaged", `{"stats":`, nil, "", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{}, Upgrader: playerUpgrader{c.broken}})
			p, id := l.Players(nil), [16]byte{1}
			must(t, p.Save(background, id, snbt(t, `{Pos:[1.0d,2.0d,3.0d]}`)))
			must(t, errors.Join(os.MkdirAll(p.stats, 0o755), os.WriteFile(p.statsFile(id), []byte(c.saved), 0o644)))
			data, err := p.Load(background, id)
			must(t, err)
			stats, ok := data.Compound(savedStats)
			if ok != (c.want != "") || ok && !nbt.Equal(stats, snbt(t, c.want)) {
				t.Errorf("the player has %s", nbt.Format(data))
			}
			copies, _ := filepath.Glob(filepath.Join(p.stats, "*_corrupted_*"))
			if len(copies) != c.copies {
				t.Fatalf("there are %d copies", len(copies))
			}
			for _, name := range copies {
				if content, err := os.ReadFile(name); err != nil || string(content) != c.saved {
					t.Errorf("the copy has %s, %v", content, err)
				}
			}
		})
	}
}
