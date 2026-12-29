package game

import (
	"bytes"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var (
	spoilRounds = flag.Int("spoil-rounds", 1, "how often each version gets spoilt data")
	spoilSeed   = flag.Uint64("spoil-seed", 1, "where the random numbers of spoilt data begin")
)

// TestSpoiltDatapacks has datapacks in which somebody has changed files of the game at random. They may do nothing, but the server goes on.
func TestSpoiltDatapacks(t *testing.T) {
	var shelves sync.Map
	withPacks(t, 5, func(pack string, d *registry.Data) port.DatapackStore {
		s := &cupboard{pack: pack, data: d, files: map[string]map[string]string{}}
		shelves.Store(d, s)
		return s
	}, func(t *testing.T, r *rig, _ *host) {
		v, _ := shelves.Load(r.data)
		packs := v.(*cupboard)
		folders := map[string][]string{}
		var names []string
		for _, path := range r.data.Dir("data/minecraft/") {
			folder, _, _ := strings.Cut(strings.TrimPrefix(path, "data/minecraft/"), "/")
			if !strings.HasSuffix(path, ".json") && folder != "structure" {
				continue
			}
			if folders[folder] == nil {
				names = append(names, folder)
			}
			folders[folder] = append(folders[folder], path)
		}
		t.Logf("folders: %q", names)
		r.until("the list of datapacks", func() (ok bool) { r.do(func() { ok = len(r.packs.known) > 0 }); return ok })
		c := &chaos{Rand: rand.New(rand.NewPCG(5, 6)), data: r.disk.data}
		p := r.join("Alice")
		for round := range *spoilRounds {
			s := &itemtest.Spoiler{Rand: rand.New(rand.NewPCG(*spoilSeed, uint64(round)))}
			files := map[string]string{}
			for _, folder := range names {
				list := folders[folder]
				doc := func(path string) []byte { b, _ := r.data.Files(path); return b }
				for range 3 {
					s.Learn(doc(list[s.IntN(len(list))]))
				}
				for range 1 + len(list)/20 {
					path := list[s.IntN(len(list))]
					if folder != "structure" {
						files[path] = string(s.Spoil(doc(path)))
					} else if len(files) < 40 {
						files[path] = spoilStructure(t, s, doc(path))
					}
				}
			}
			packs.put("file/spoilt", files)
			start := time.Now()
			r.run("reload")
			r.until("the end of reading", func() (over bool) { r.do(func() { over = !r.packs.busy }); return over })
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("round %d: reading takes %v", round, took)
			}
			r.log.mu.Lock()
			r.log.lines = r.log.lines[:0]
			r.log.mu.Unlock()
			lines := []string{"gamemode survival Alice", "recipe give Alice *", "advancement grant Alice everything", "advancement revoke Alice everything", "setblock 8 4 9 chest", "setblock 9 3 8 grass_block", "xp add Alice 100 levels"}
			for path := range files {
				folder, name, _ := strings.Cut(strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(path, "data/minecraft/"), ".json"), ".nbt"), "/")
				switch folder {
				case "structure":
					lines = append(lines, "place template "+name+" 1 4 1", "place template "+name+" 1 4 1 clockwise_90 left_right 0.5")
				case "loot_table":
					lines = append(lines, "loot give Alice loot "+name, "loot spawn 8 5 8 loot "+name)
				case "predicate":
					lines = append(lines, "execute if predicate "+name)
				case "item_modifier":
					lines = append(lines, "item modify entity Alice weapon.mainhand "+name)
				case "enchantment":
					lines = append(lines, "item replace entity Alice weapon.mainhand with iron_sword", "enchant Alice "+name)
				case "advancement":
					lines = append(lines, "advancement grant Alice only "+name)
				case "damage_type":
					lines = append(lines, "damage Alice 1 "+name)
				case "tags":
					if kind, tag, _ := strings.Cut(name, "/"); kind == "block" {
						lines = append(lines, "execute if block 8 3 8 #"+tag, "fill 1 4 1 2 4 2 stone replace #"+tag)
					}
				case "worldgen":
					if kind, feature, _ := strings.Cut(name, "/"); kind == "configured_feature" {
						lines = append(lines, "place feature "+feature+" 8 4 8")
					}
				}
			}
			for i, line := range lines {
				begun := time.Now()
				r.run(line)
				if took := time.Since(begun); took > 10*time.Second {
					path := ""
					for name := range files {
						if strings.HasSuffix(line, strings.TrimSuffix(name[strings.LastIndex(name, "/")+1:], ".json")) {
							path += files[name]
						}
					}
					t.Errorf("round %d: %s takes %v with %.3000s", round, line, took, path)
				}
				if i%10 == 0 {
					p.wait(1)
					p.read()
					p.got = nil
				}
			}
			for range 20 {
				c.follow(r, p.name)
				if !c.play(p) {
					p = r.join(p.name)
				}
				r.Execute(c.command(p.name))
				p.wait(2)
			}
			r.run("kill @e[type=!player]")
			if n := r.log.count("ERROR "); n > 0 {
				r.log.mu.Lock()
				t.Errorf("round %d: %d errors: %.4000s", round, n, fmt.Sprint(r.log.lines))
				r.log.mu.Unlock()
			}
			if t.Failed() {
				return
			}
		}
		r.stop(server.ExitOK)
	})
}

func spoilStructure(t *testing.T, s *itemtest.Spoiler, doc []byte) string {
	t.Helper()
	from, err := gzip.NewReader(bytes.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(from)
	if err != nil {
		t.Fatal(err)
	}
	name, c, err := nbt.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	s.LearnNBT(c)
	for range 1 + s.IntN(4) {
		if spoilt, ok := s.SpoilNBT(c).(*nbt.Compound); ok {
			c = spoilt
		}
	}
	var to bytes.Buffer
	w := gzip.NewWriter(&to)
	_, _ = w.Write(nbt.Encode(nil, name, c))
	_ = w.Close()
	return to.String()
}
