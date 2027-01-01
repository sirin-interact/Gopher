//go:build unix

package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// explorer flies over new land and back, and somebody puts numbered things where he is.
type explorer struct {
	bot
	dim  string
	y    int // of the things
	z    float64
	stop func()
}

var setblockAnswer = regexp.MustCompile(`Changed the block at|Could not set the block|That position is not loaded`)

func (e *estate) explorers() (all []*explorer) {
	e.Helper()
	for i, x := range []*explorer{{dim: "overworld", y: -50, z: 400}, {dim: "the_nether", y: 130, z: 200}} {
		x.bot = e.join(client.Options{Name: fmt.Sprint("Explorer", i), View: 3, Lenient: true})
		e.command(fmt.Sprintf("minecraft:gamemode creative %s", x.Name()))
		e.command(fmt.Sprintf("minecraft:execute in minecraft:%s run tp %s 200 200 %.0f", x.dim, x.Name(), x.z))
		all = append(all, x)
	}
	for _, x := range all {
		x.until("the place to begin", func() bool { return distance(x.Position(), geom.Vec3{X: 200.5, Y: 200, Z: x.z + 0.5}) < 3 })
		x.must("arrive", x.Ready(soon(e.T)))
	}
	return all
}

// depart flies away from a place, or back there.
func (x *explorer) depart(back bool) {
	x.until("creative mode", x.Creative)
	ctx, cancel := context.WithCancel(x.t.Context())
	done, to := make(chan struct{}), geom.Vec3{X: 5000, Y: 200, Z: x.z}
	if back {
		to.X = 200
	}
	go func() {
		defer close(done)
		if err := x.FlyTo(ctx, to, flySpeed); err != nil && ctx.Err() == nil {
			x.t.Errorf("%s cannot fly: %v", x.Name(), err)
		}
	}()
	x.stop = func() { cancel(); <-done }
}

// stock puts something into the land below, and notes where.
func (e *estate) stock(x *explorer, shift int, places map[int][]string) {
	e.Helper()
	at := fmt.Sprintf("%.0f %d %.0f", math.Floor(x.Position().X), x.y, x.z+float64(shift))
	e.command(fmt.Sprintf(`minecraft:execute in minecraft:%s run setblock %s barrel{Items:[{Slot:0b,id:"minecraft:paper",count:1,components:{"minecraft:custom_data":{n:%d}}}]}`, x.dim, at, e.next+1))
	if strings.HasPrefix(e.expect(setblockAnswer, patience), "Changed") {
		places[e.number()] = []string{x.dim + " " + at}
	}
}

func isLand(name string) bool {
	return slices.Contains([]string{"region", "entities", "poi"}, filepath.Base(filepath.Dir(name)))
}

// landIn returns what is in the files that a backup must not see change.
func landIn(t *testing.T, dir string) map[string][32]byte {
	t.Helper()
	found := map[string][32]byte{}
	eachFile(t, dir, func(path, name string) error {
		if !isLand(name) {
			return nil
		}
		content, err := os.ReadFile(path)
		found[name] = sha256.Sum256(content)
		return err
	})
	return found
}

func sameLand(t *testing.T, when string, before, after map[string][32]byte) {
	t.Helper()
	if !maps.Equal(before, after) {
		maps.DeleteFunc(after, func(name string, sum [32]byte) bool { return before[name] == sum })
		t.Errorf("%s: %d of %d files are not as they were: %.10v", when, len(after), len(before), slices.Sorted(maps.Keys(after)))
	}
}

// backUp copies what is wanted of a server folder while the server runs.
func backUp(t *testing.T, from, to string, wanted func(name string) bool) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		name, err := filepath.Rel(from, path)
		switch {
		case err != nil:
			return err
		case name == filepath.Join(ownDir, "cache"), name == filepath.Join(ownDir, "run"):
			return filepath.SkipDir
		case !d.Type().IsRegular() || !wanted(name):
			return nil
		}
		content, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		target := filepath.Join(to, name)
		return errors.Join(err, os.MkdirAll(filepath.Dir(target), 0o755), os.WriteFile(target, content, 0o644))
	})
	if err != nil {
		t.Fatal(err)
	}
}

func isOwn(name string) bool { return strings.HasPrefix(name, ownDir+string(filepath.Separator)) }

// aside lists the region files with chunks that wait for the world.
func aside(t *testing.T, dir string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, asideDir, "*", "region", "r.*.mca"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// quiet waits until the server has written everything of those who have gone.
func (e *estate) quiet(dir string) {
	e.Helper()
	for last, since, end := map[string]string{}, time.Now(), time.Now().Add(patience); time.Since(since) < 3*time.Second; time.Sleep(100 * time.Millisecond) {
		now := files(e.T, filepath.Join(dir, asideDir))
		eachFile(e.T, dir, func(path, name string) error {
			if !isPlayerFile(path) {
				return nil
			}
			content, err := os.ReadFile(path)
			now[name] = string(content)
			return err
		})
		if !maps.Equal(now, last) {
			last, since = now, time.Now()
		}
		if time.Now().After(end) {
			e.Fatal("the server does not stop writing")
		}
	}
}

// TestBackupWhilePlaying copies a whole server between save-off and save-on, as owners do, while players trade, die and change worlds, and
// others fly over old and new land. The copy has to start with what was there at save-all flush, and the server has to keep what came
// later, also when it is killed before save-on, and once more at its next start.
func TestBackupWhilePlaying(t *testing.T) {
	if os.Getenv(chaosVariable) != "" {
		oldestAndNewest(t, testBackupWhilePlaying)
		return
	}
	testBackupWhilePlaying(t, endToEnd(t, newest()))
}

func testBackupWhilePlaying(t *testing.T, k *kit) {
	dir := k.tidalFolder(t)
	e := &estate{running: k.startLand(t, dir), tides: true}
	e.enter(true)
	e.build()
	e.stalls("Test passed", "if items block %d %d %d container.* *", -2)
	explorers := e.explorers()
	type backup struct {
		dir string
		has map[int][]string
	}
	var backups []backup
	dice := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 3))
	var all map[int][]string // things that have to be there
	for round, killed := range []bool{false, true} {
		e.rest()
		e.command("minecraft:save-off")
		e.command("minecraft:save-all flush")
		e.says("Saved the game")
		b := backup{t.TempDir(), holdings(t, dir)}
		if backups = append(backups, b); len(b.has) != e.next {
			t.Fatalf("there are %d of %d things", len(b.has), e.next)
		}
		e.counted, all = true, maps.Clone(b.has)
		before := landIn(t, dir)
		backUp(t, dir, b.dir, func(name string) bool { return !isLand(name) && !isOwn(name) }) // what belongs to players changes when they go
		e.goOn()
		e.live()
		for _, x := range explorers {
			e.command("minecraft:gamemode creative " + x.Name())
			x.depart(killed)
		}
		explore := func(d time.Duration) {
			for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
				for _, x := range explorers {
					e.stock(x, 2*round, all)
				}
			}
		}
		explore(6 * time.Second)
		backUp(t, dir, b.dir, func(name string) bool { return isLand(name) && !isOwn(name) })
		explore(5 * time.Second)
		backUp(t, dir, b.dir, isOwn)
		for _, x := range explorers {
			x.stop()
		}
		close(e.over)
		e.busy.Wait()
		e.over = make(chan struct{})
		e.rest()
		sameLand(t, "while the players went on", before, landIn(t, dir))
		sameLand(t, "in the copy", before, landIn(t, b.dir))
		if len(aside(t, dir)) == 0 || len(aside(t, b.dir)) == 0 {
			t.Errorf("there are %d and %d files aside, so this test proves nothing", len(aside(t, dir)), len(aside(t, b.dir)))
		}
		t.Logf("round %d: %d things, %d of them new, %d files aside", round, e.next, e.next-len(b.has), len(aside(t, dir)))
		if !killed {
			e.command("minecraft:save-on")
			sameHoldings(t, "after save-on", all, e.count(dir))
			e.turn.Unlock()
			continue
		}
		e.command("minecraft:execute in minecraft:the_nether run forceload remove all")
		for _, x := range explorers {
			x.Close()
		}
		e.turn.Unlock()
		e.leave()
		e.stalls("Test failed", "if loaded %d %d %d", 0)
		e.quiet(dir)
		sameLand(t, "after everybody has gone", before, landIn(t, dir))
		_ = e.cmd.Process.Kill()
		<-e.ended
		e.quietAfterCrash()
	}
	for range 2 {
		next := k.launch(t, dir)
		time.Sleep(time.Duration(dice.IntN(8000)) * time.Millisecond)
		_ = next.cmd.Process.Kill()
		<-next.ended
	}
	e.running = k.startLand(t, dir)
	sameHoldings(t, "after the kills", all, e.count(dir))
	e.command("minecraft:stop")
	e.wantEnd(exitOK)
	e.quietAfterCrash()
	checkFiles(t, dir, false)
	if left := aside(t, dir); len(left) > 0 {
		t.Errorf("these files are still aside: %q", left)
	}
	for i, b := range backups {
		if err := link(k.cache, filepath.Join(b.dir, ownDir, "cache")); err != nil {
			t.Fatal(err)
		}
		c := &estate{running: k.startLand(t, b.dir), counted: true}
		sameHoldings(t, fmt.Sprintf("in copy %d", i), b.has, c.count(b.dir))
		c.command("minecraft:stop")
		c.wantEnd(exitOK)
		c.quietAfterCrash()
		checkFiles(t, b.dir, false)
	}
}
