package store

import (
	"bufio"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

const killedEnv = "GOPHER_TEST_STORE_UNTIL_KILLED"

// TestStoreUntilKilled is the other process of TestKilledProcessLosesNothing. Everything it saves carries a number.
func TestStoreUntilKilled(t *testing.T) {
	dir := os.Getenv(killedEnv)
	if dir == "" {
		t.Skip("only runs as a child process")
	}
	l, info := openLevel(t, Options{Dir: filepath.Join(dir, "world"), Data: testData(t, 5141), New: &NewWorld{}})
	players := l.Players(nil)
	number, _ := info.Raw.Int32("number")
	for {
		number++
		data := func() *nbt.Compound { return nbt.NewCompound().Put("number", number) }
		must(t, players.Save(background, [16]byte{1}, data()))
		must(t, l.PutSaved(info.Dimensions[1], "minecraft:raids", data()))
		info.Raw.Put("number", number)
		must(t, l.Save(info))
		fmt.Println("saved", number)
	}
}

const worldsEnv = "GOPHER_TEST_WORLDS_UNTIL_KILLED"

// TestWorldsUntilKilled is the other process of TestKilledProcessKeepsItsWorlds. It makes, changes and closes worlds.
func TestWorldsUntilKilled(t *testing.T) {
	dir := os.Getenv(worldsEnv)
	if dir == "" {
		t.Skip("only runs as a child process")
	}
	var version int32
	if _, err := fmt.Sscan(filepath.Base(dir), &version); err != nil {
		t.Fatal(err)
	}
	l, _ := openLevel(t, Options{Dir: filepath.Join(dir, "world"), Data: testData(t, version), New: &NewWorld{}})
	for seed := rand.Int32(); ; seed++ {
		w := arena(t, int64(seed))
		w.Name = fmt.Sprint("w", seed%200)
		w.Key = key.Key("minecraft:" + w.Name)
		s, err := l.AddWorld(w)
		must(t, err)
		if seed%2 == 0 { // chunks may be faster than everything else
			must(t, l.Settle(w.Key))
			must(t, os.MkdirAll(filepath.Join(l.Folder(w.Key), "region"), 0o755))
		}
		must(t, l.PutWorld(s.Dimension, port.WorldState{Spawn: geom.BlockPos{X: int32(s.Seed), Y: 70}, Begun: true}))
		must(t, l.DropWorld(s.Dimension))
		fmt.Println("saved", w.Name)
	}
}

// TestKilledProcessKeepsItsWorlds ends the server somewhere between making a world and closing it.
func TestKilledProcessKeepsItsWorlds(t *testing.T) {
	if testing.Short() {
		t.Skip("starts processes")
	}
	for _, version := range []int32{4671, 5141} {
		dir := filepath.Join(t.TempDir(), fmt.Sprint(version))
		for round := range 6 {
			cmd := exec.Command(os.Args[0], "-test.run=^TestWorldsUntilKilled$")
			cmd.Env = append(os.Environ(), worldsEnv+"="+dir)
			out, err := cmd.StdoutPipe()
			must(t, err)
			must(t, cmd.Start())
			done, lines := map[string]bool{}, bufio.NewScanner(out)
			for lines.Scan() {
				name, ok := strings.CutPrefix(lines.Text(), "saved ")
				if !ok {
					t.Fatalf("the child says %q", lines.Text())
				}
				if len(done) == 0 {
					time.AfterFunc(time.Duration(5+rand.IntN(80))*time.Millisecond, func() { _ = cmd.Process.Kill() })
				}
				done[name] = true
			}
			if err := cmd.Wait(); err == nil || len(done) == 0 {
				t.Fatalf("the child ended by itself: %v", err)
			}
			l, _ := openLevel(t, Options{Dir: filepath.Join(dir, "world"), Data: testData(t, version)})
			for i := range len(done) + 5 {
				unknown := int64(-1 - round) // the seed of a world that is made now
				w := arena(t, unknown)
				w.Name = fmt.Sprint("w", i)
				w.Key = key.Key("minecraft:" + w.Name)
				s, err := l.AddWorld(w)
				if err != nil {
					t.Fatalf("round %d: %v", round, err)
				}
				if s.Seed == unknown && filesys.Exists(filepath.Join(l.Folder(w.Key), "region")) {
					t.Errorf("round %d: %s has chunks but no seed", round, w.Name)
				}
				if done[w.Name] && !s.State.Begun || s.State.Begun && s.State.Spawn.X != int32(s.Seed) {
					t.Errorf("round %d: %s came back as %+v", round, w.Name, s)
				}
				must(t, l.PutWorld(s.Dimension, port.WorldState{Spawn: geom.BlockPos{X: int32(s.Seed)}, Begun: true}))
				must(t, l.DropWorld(s.Dimension))
			}
			must(t, l.Close())
		}
	}
}

func TestKilledProcessLosesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("starts processes")
	}
	dir := t.TempDir()
	number := int32(0)
	for round := range 12 {
		cmd := exec.Command(os.Args[0], "-test.run=^TestStoreUntilKilled$")
		cmd.Env = append(os.Environ(), killedEnv+"="+dir)
		out, err := cmd.StdoutPipe()
		must(t, err)
		must(t, cmd.Start())
		first, lines := true, bufio.NewScanner(out)
		for lines.Scan() {
			if first {
				time.AfterFunc(time.Duration(5+rand.IntN(80))*time.Millisecond, func() { _ = cmd.Process.Kill() })
				first = false
			}
			text, ok := strings.CutPrefix(lines.Text(), "saved ")
			if !ok {
				t.Fatalf("the child says %q", lines.Text())
			}
			if _, err := fmt.Sscan(text, &number); err != nil {
				t.Fatal(err)
			}
		}
		if err := cmd.Wait(); err == nil || first {
			t.Fatalf("the child ended by itself: %v", err)
		}
		l, info := openLevel(t, Options{Dir: filepath.Join(dir, "world"), Data: testData(t, 5141)})
		player, err := l.Players(nil).Load(background, [16]byte{1})
		must(t, err)
		raids, err := l.Saved(info.Dimensions[1], key.Key("minecraft:raids"))
		must(t, err)
		for what, c := range map[string]*nbt.Compound{"player": player, "saved data": raids, "level": info.Raw} {
			if n, _ := c.Int32("number"); n != number && n != number+1 {
				t.Fatalf("round %d: %s has number %d, %d was saved", round, what, n, number)
			}
		}
		if _, err := os.Stat(levelFile(l.o.Dir)); err != nil {
			t.Fatal(err)
		}
		must(t, l.Close())
	}
	for _, name := range filesBelow(t, dir) {
		if strings.Contains(name, "_corrupted_") {
			t.Errorf("found a damaged file: %s", name)
		}
	}
}
