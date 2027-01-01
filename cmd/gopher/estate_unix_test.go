//go:build unix

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/gzip"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const (
	estateStalls = 4
	estateBots   = 2 * estateStalls
	estateRules  = "level-type=flat\ngenerate-structures=false\ngamemode=survival\ndifficulty=peaceful\nview-distance=3\nsimulation-distance=3\n"
	estateSaves  = 40 // ticks between two saves
)

// estate is a flat world with players who move things around. Each thing has a number, so that none can be there twice or be gone without notice.
type estate struct {
	*running
	turn sync.RWMutex // held for writing while nobody may do anything
	bots []*tenant
	next int
	over chan struct{}
	busy sync.WaitGroup

	counted bool
	vaults  bool // there is a plugin with inventories of its own
	tides   bool // the land around a stall goes whenever both of its players are away, and hoppers work there
	steward bool // a plugin holds the containers there, moves things between them and opens them from afar
}

type tenant struct {
	*client.Bot
	stall geom.BlockPos
	dice  *rand.Rand
	waits bool // with an open inventory of a plugin
}

// stallAt is at the edge of a chunk, so that the barrel on one side belongs to another chunk than that on the other side.
func (e *estate) stallAt(i int) geom.BlockPos {
	apart := 1 // chunks
	if e.tides {
		apart = 12
	}
	return geom.BlockPos{X: int32(16*apart*(i-estateStalls/2) + 15), Y: -60, Z: 8}
}

func (e *estate) number() int { e.next++; return e.next }

func (e *estate) build() {
	e.Helper()
	for _, line := range []string{"gamerule spawn_mobs false", "gamerule immediate_respawn true", "gamerule random_tick_speed 0", "setworldspawn 0 -60 0", "forceload add -48 0 48 15",
		"scoreboard objectives add moves dummy", "execute in minecraft:the_nether run forceload add -16 -16 15 15"} {
		e.command("minecraft:" + line)
	}
	for _, at := range []string{"0 100 0", "-8 100 -8", "-8 100 0", "0 100 -8"} {
		for in := ""; !strings.HasPrefix(in, "Test passed"); time.Sleep(100 * time.Millisecond) {
			e.command("minecraft:execute in minecraft:the_nether if loaded " + at)
			in = e.expect(countAnswer, patience)
		}
	}
	e.command("minecraft:execute in minecraft:the_nether run fill -6 99 -6 6 106 6 glass hollow")
	if e.tides {
		e.command("minecraft:forceload remove all")
		e.command("minecraft:setworldspawn 0 -60 2000")
		e.stalls("Test passed", "if loaded %d %d %d", 0)
		for i := range estateStalls {
			p := e.stallAt(i)
			for dx, block := range map[int32]string{-1: "hopper[facing=east]", 0: "hopper[facing=east]", 1: "hopper[facing=down]"} {
				e.command(fmt.Sprintf("minecraft:setblock %d %d %d %s", p.X+dx, p.Y-1, p.Z, block))
			}
			e.command(fmt.Sprintf("minecraft:setblock %d %d %d barrel", p.X+1, p.Y-2, p.Z))
			e.command(fmt.Sprintf("minecraft:setblock %d %d %d chest[type=left] strict", p.X, p.Y, p.Z+4)) // half of it in each chunk
			e.command(fmt.Sprintf("minecraft:setblock %d %d %d chest[type=right] strict", p.X+1, p.Y, p.Z+4))
		}
	}
	for i := range estateStalls {
		p := e.stallAt(i)
		e.command(fmt.Sprintf("minecraft:setblock %d %d %d ender_chest", p.X, p.Y, p.Z+2))
		for _, x := range []int32{p.X - 1, p.X + 1} {
			e.command(fmt.Sprintf("minecraft:setblock %d %d %d barrel", x, p.Y, p.Z))
			e.command(fmt.Sprintf("minecraft:item replace block %d %d %d container.26 with %s", x, p.Y, p.Z, dataOf(e.number())))
		}
		e.command(fmt.Sprintf(`minecraft:summon oak_chest_boat %d %d %d {Tags:["boat%d"],Items:[{Slot:0b,id:"minecraft:paper",count:1,components:{"minecraft:custom_data":{n:%d}}}]}`,
			p.X, p.Y, p.Z-2, i, e.number()))
	}
}

func (k *kit) estateFolder(t *testing.T, plugins ...string) string {
	t.Helper()
	dir := k.landFolder(t, estateRules, plugins...)
	err := errors.Join(os.WriteFile(filepath.Join(dir, "bukkit.yml"), fmt.Appendf(nil, "ticks-per:\n  autosave: %d\nsettings:\n  connection-throttle: -1\n", estateSaves), 0o644),
		os.WriteFile(filepath.Join(dir, "spigot.yml"), []byte("world-settings:\n  default:\n    item-despawn-rate: 1000000\n"), 0o644))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// enter brings all players in, and gives them something at the first time.
func (e *estate) enter(first bool) {
	e.Helper()
	e.bots, e.over = make([]*tenant, estateBots), make(chan struct{})
	for i := range e.bots {
		p := e.stallAt(i % estateStalls)
		e.bots[i] = &tenant{Bot: e.join(client.Options{Name: fmt.Sprint("Bot", i), View: 3, Lenient: true}).Bot, stall: p, dice: rand.New(rand.NewPCG(rand.Uint64(), uint64(i)))}
		if first {
			for slot := range 12 {
				e.command(fmt.Sprintf("minecraft:item replace entity Bot%d inventory.%d with %s", i, slot, dataOf(e.number())))
			}
			for slot := range 4 {
				e.command(fmt.Sprintf("minecraft:item replace entity Bot%d enderchest.%d with %s", i, slot, dataOf(e.number())))
			}
			e.command(fmt.Sprintf("minecraft:give Bot%d map 9", i))
		}
		e.command(fmt.Sprintf("minecraft:tp Bot%d %d %d %d", i, p.X, p.Y, p.Z))
	}
}

// live lets the players do as they like until somebody closes over.
func (e *estate) live() {
	for _, b := range e.bots {
		e.busy.Go(func() {
			for {
				select {
				case <-e.over:
					return
				case <-time.After(time.Duration(b.dice.IntN(80)) * time.Millisecond):
				}
				e.turn.RLock()
				if b.Err() == nil && !b.waits {
					e.act(b)
				}
				e.turn.RUnlock()
			}
		})
	}
}

func (e *estate) leave() {
	close(e.over)
	e.busy.Wait()
	for _, b := range e.bots {
		b.Close()
	}
}

func (e *estate) say(line string, a ...any) {
	_, _ = io.WriteString(e.input, "minecraft:"+fmt.Sprintf(line, a...)+"\n")
}

// shuffle moves some of what is in the open window.
func (b *tenant) shuffle(untouched int) {
	for range 1 + b.dice.IntN(5) {
		slots := b.Slots()
		slot := untouched + b.dice.IntN(max(len(slots)-untouched, 1))
		switch b.dice.IntN(5) {
		case 0:
			_ = b.Click(slot, 0, client.Pickup)
			_ = b.Click(untouched+b.dice.IntN(max(len(slots)-untouched, 1)), 0, client.Pickup)
		case 1:
			_ = b.Click(slot, int8(b.dice.IntN(9)), client.Swap)
		case 2:
			_ = b.Click(slot, 1, client.Throw)
		default:
			if slot < len(slots) && slots[slot].Count == 0 {
				slot = max(slices.IndexFunc(slots[untouched:], func(s layout.Stack) bool { return s.Count > 0 })+untouched, untouched)
			}
			_ = b.Click(slot, 0, client.QuickMove)
		}
	}
}

func (e *estate) act(b *tenant) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	p, name := b.stall, b.Name()
	home := func() { e.say("execute in minecraft:overworld run tp %s %d %d %d", name, p.X, p.Y, p.Z) }
	switch b.dice.IntN(16) {
	case 0, 1, 2, 3:
		at := geom.BlockPos{X: p.X + int32(1-2*b.dice.IntN(2)), Y: p.Y, Z: p.Z}
		if e.tides {
			switch b.dice.IntN(4) {
			case 0:
				at = geom.BlockPos{X: p.X + 1, Y: p.Y - 2, Z: p.Z} // where the hoppers bring everything
			case 1:
				at = geom.BlockPos{X: p.X + int32(b.dice.IntN(2)), Y: p.Y, Z: p.Z + 4}
			}
		}
		if b.Open(ctx, at, geom.Up) == nil {
			b.shuffle(0)
		} else {
			home()
		}
		if b.dice.IntN(4) > 0 {
			_ = b.CloseWindow()
		}
	case 4, 5:
		if b.Open(ctx, geom.BlockPos{X: p.X, Y: p.Y, Z: p.Z + 2}, geom.Up) == nil {
			b.shuffle(4)
			_ = b.CloseWindow()
		}
	case 6, 7:
		_ = b.CloseWindow()
		_ = b.Hold(b.dice.IntN(9))
		_ = b.Drop(true)
	case 8:
		_ = b.CloseWindow()
		e.say("kill %s", name)
		time.Sleep(time.Duration(b.dice.IntN(1500)) * time.Millisecond)
		home()
	case 9:
		e.say("execute in minecraft:the_nether run tp %s %d 100 %d", name, b.dice.IntN(9)-4, b.dice.IntN(9)-4)
		if e.tides {
			other := e.partner(b)
			e.say("execute in minecraft:the_nether run tp %s %d 100 %d", other, b.dice.IntN(9)-4, b.dice.IntN(9)-4)
			defer e.say("execute in minecraft:overworld run tp %s %d %d %d", other, p.X, p.Y, p.Z)
			time.Sleep(time.Duration(b.dice.IntN(4000)) * time.Millisecond)
		}
		time.Sleep(time.Duration(b.dice.IntN(800)) * time.Millisecond)
		_ = b.Drop(true)
		if b.dice.IntN(3) > 0 {
			home()
		}
	case 10:
		e.say("ride %s mount @e[tag=boat%d,limit=1]", name, b.dice.IntN(estateStalls))
		time.Sleep(150 * time.Millisecond)
		if b.OpenVehicle() == nil {
			time.Sleep(100 * time.Millisecond)
			b.shuffle(0)
		}
		if b.dice.IntN(2) == 0 {
			_ = b.GetOff()
			home()
		}
	case 11: // some of them while they ride
		if !e.tides || b.dice.IntN(2) == 0 {
			b.Close()
		}
		if again, err := e.dial(client.Options{Name: name, View: 3, Lenient: true}); err == nil {
			b.Bot = again
		}
	case 12: // most have a map somewhere, and draw it
		_ = b.CloseWindow()
		_ = b.Hold(b.dice.IntN(9))
		_ = b.Use()
	case 13:
		e.say("scoreboard players add %s moves 1", name)
		e.say("advancement %s %s everything", []string{"grant", "revoke"}[b.dice.IntN(2)], name)
	default:
		switch {
		case e.vaults:
			b.openBy("vault", time.Second)
		case e.steward:
			b.openBy("reach", time.Second)
		default:
			return
		}
		b.shuffle(0)
		if b.dice.IntN(3) == 0 {
			_ = b.CloseWindow()
		}
	}
}

// partner is who shares a stall with somebody.
func (e *estate) partner(b *tenant) string {
	i, _ := strconv.Atoi(strings.TrimPrefix(b.Name(), "Bot"))
	return fmt.Sprint("Bot", (i+estateStalls)%estateBots)
}

const vaultSize = 27

func (b *tenant) openBy(command string, limit time.Duration) (open bool) {
	_ = b.CloseWindow()
	_ = b.Command(command)
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if len(b.Slots()) == vaultSize+36 {
			return true
		}
	}
	return false
}

// gift gives those who will entrust something to a plugin what they need for it, as most things lie around somewhere after a while.
func (e *estate) gift() {
	e.Helper()
	for i := range estateBots {
		e.command(fmt.Sprintf("minecraft:give Bot%d %s", i%(estateBots/2), dataOf(e.number())))
	}
}

// entrust has half of the players put what they have into inventories of a plugin and keep these open. It returns how much is in there.
func (e *estate) entrust() (things int) {
	e.Helper()
	for range 20 { // they may all be dead, or have just thrown everything away
		if things = e.handOver(); things > 0 {
			return things
		}
		time.Sleep(500 * time.Millisecond)
	}
	e.Error("nobody has put anything into the inventories of the plugin")
	return 0
}

func (e *estate) handOver() (things int) {
	e.Helper()
	e.turn.Lock()
	defer e.turn.Unlock()
	for _, b := range e.bots[:estateBots/2] {
		if b.Err() != nil || !b.openBy("vault", 3*time.Second) {
			continue // somebody is dead, or has just come back
		}
		for slot := vaultSize; slot < vaultSize+36; slot++ {
			_ = b.Click(slot, 0, client.QuickMove)
		}
		e.answers(b)
		e.answers(b) // the slots come at the end of the tick, after the first answer
		had := things
		for _, s := range b.Slots()[:min(vaultSize, len(b.Slots()))] {
			things += int(min(s.Count, 1))
		}
		b.waits = things > had
	}
	return things
}

// answers returns when the server has done what a player wants. Somebody who is on the way to another world or back to life asks once more.
func (e *estate) answers(b *tenant) {
	e.Helper()
	ctx := soon(e.T)
	for _, err := b.Ping(ctx); err != nil && b.Err() == nil; _, err = b.Ping(ctx) {
		if ctx.Err() != nil {
			e.Errorf("%s: %v", b.Name(), err)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

var gameTime = regexp.MustCompile(`ime is (\d+)`)

// pass waits for ticks, which take longer on a busy machine.
func (e *estate) pass(ticks int) {
	e.Helper()
	now := func() int {
		e.command("minecraft:time query gametime")
		n, _ := strconv.Atoi(gameTime.FindStringSubmatch(e.expect(gameTime, patience))[1])
		return n
	}
	for end := now() + ticks; now() < end; time.Sleep(50 * time.Millisecond) {
	}
}

// rest makes everybody stop, with nothing left at a mouse pointer and nothing in the air. The caller unlocks turn, unless the server ends.
func (e *estate) rest() {
	e.Helper()
	e.turn.Lock()
	if e.steward {
		e.command("steward rest")
		e.says("The steward rests")
	}
	for _, b := range e.bots {
		if err := b.Err(); err != nil {
			e.Errorf("%s was thrown out: %v", b.Name(), err)
			continue
		}
		_ = b.CloseWindow()
		_ = b.Raw("container_close", func(w *wire.Writer) { w.VarInt(0) }) // clicks may have come when the window was gone, and no file has the crafting grid
	}
	e.command("minecraft:gamemode spectator @a")
	for _, b := range e.bots {
		e.answers(b)
	}
	e.pass(30)
}

func (e *estate) goOn() {
	e.command("minecraft:gamemode survival @a")
	if e.steward {
		e.command("steward work")
	}
	e.turn.Unlock()
}

// saveOff saves everything at one moment. That takes several ticks, and a hopper at the edge of a chunk could else move something from one that
// is not saved yet into one that is.
func (e *estate) saveOff() {
	e.Helper()
	e.command("minecraft:tick freeze")
	e.command("minecraft:save-off")
	e.command("minecraft:save-all flush")
	e.says("Saved the game")
	e.command("minecraft:tick unfreeze")
}

// count saves everything while nobody moves and returns what is in the files.
func (e *estate) count(dir string) map[int][]string {
	e.Helper()
	e.saveOff()
	found := holdings(e.T, dir)
	if e.command("minecraft:save-on"); !e.counted && len(found) != e.next {
		e.Fatalf("there are %d of %d things", len(found), e.next)
	}
	e.counted = true
	return found
}

func isPlayerFile(path string) bool {
	folder := filepath.ToSlash(filepath.Dir(path))
	return filepath.Ext(path) == ".dat" && (strings.HasSuffix(folder, "/playerdata") || strings.HasSuffix(folder, "/players/data"))
}

func readFile(path string) (*nbt.Compound, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	_, c, err := nbt.Decode(raw)
	return c, err
}

func numbersIn(v any, found func(int)) {
	switch x := v.(type) {
	case *nbt.Compound:
		if data, ok := x.Compound("minecraft:custom_data"); ok {
			if n, ok := data.Int32("n"); ok {
				found(int(n))
			}
		}
		for _, inner := range x.All() {
			numbersIn(inner, found)
		}
	case *nbt.List:
		for _, inner := range x.Items {
			numbersIn(inner, found)
		}
	}
}

// holdings reads where every numbered thing is, without the code of the server. A player is one place, and so are the blocks and the beings of a chunk.
func holdings(t *testing.T, dir string) map[int][]string {
	t.Helper()
	all := map[int][]string{}
	in := func(where string, v any) {
		numbersIn(v, func(n int) { all[n] = append(all[n], where) })
	}
	eachFile(t, dir, func(path, name string) error {
		switch {
		case filepath.Ext(path) == ".mca":
			_, err := checkRegion(path, func(at string, c *nbt.Compound) { in(strings.TrimPrefix(at, dir+string(filepath.Separator)), c) })
			return err
		case isPlayerFile(path):
			c, err := readFile(path)
			in(name, c)
			return err
		}
		return nil
	})
	return all
}

// eachFile visits the files of all worlds and lists.
func eachFile(t *testing.T, dir string, visit func(path, name string) error) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // a running server has just replaced it
		}
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		switch name {
		case ".gopher", "libraries", "plugins", "logs", "cache":
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		if err := visit(path, name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %v", name, err)
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
}

var unfinishedFile = regexp.MustCompile(`\.(tmp|part|new)\b`)

// checkFiles wants every file to be whole. Those that were only begun may stay until the next start.
func checkFiles(t *testing.T, dir string, begun bool) {
	t.Helper()
	eachFile(t, dir, func(path, name string) error {
		if unfinishedFile.MatchString(name) {
			if !begun {
				t.Errorf("%s is still there", name)
			}
			return nil
		}
		if strings.Contains(name, "_corrupted_") {
			t.Errorf("%s was damaged", name)
		}
		switch filepath.Ext(strings.TrimSuffix(path, "_old")) {
		case ".dat":
			if filepath.Base(path) == "uid.dat" {
				return nil
			}
			_, err := readFile(path)
			return err
		case ".json":
			b, err := os.ReadFile(path)
			if err == nil && !json.Valid(b) {
				err = fmt.Errorf("this is no JSON: %.200q", b)
			}
			return err
		}
		return nil
	})
	checkRegions(t, dir)
}

// compare tells how much is there once more, or once less, than before.
func compare(before, after map[int][]string) (more, less []string) {
	for _, n := range slices.Sorted(maps.Keys(before)) {
		if d := len(after[n]) - len(before[n]); d != 0 {
			line := fmt.Sprintf("%d was in %q, is in %q", n, before[n], after[n])
			if d > 0 {
				more = append(more, line)
			} else {
				less = append(less, line)
			}
		}
	}
	for n := range after {
		if before[n] == nil {
			more = append(more, fmt.Sprintf("%d comes out of nothing in %q", n, after[n]))
		}
	}
	return more, less
}

// copied finds what one place has twice although it was there once. No two saves explain that, because a place is saved as a whole.
func copied(t *testing.T, before, after map[int][]string) {
	t.Helper()
	for n, places := range after {
		if len(before[n]) < 2 && len(slices.Compact(slices.Sorted(slices.Values(places)))) < len(places) {
			t.Errorf("number %d was in %q, is in %q", n, before[n], places)
		}
	}
}

func sameHoldings(t *testing.T, when string, before, after map[int][]string) {
	t.Helper()
	if more, less := compare(before, after); len(more)+len(less) > 0 {
		t.Errorf("%s: %d things are there once more, %d are gone:\n%s", when, len(more), len(less), strings.Join(append(more, less...), "\n"))
	}
}

// TestKilledWhilePlaying ends a server again and again while players trade, throw, die, ride and change worlds, and while it saves,
// starts or stops. GOPHER_CHAOS says how often, and lets every version have its turn.
func TestKilledWhilePlaying(t *testing.T) {
	versions := []string{newest()}
	if os.Getenv(chaosVariable) != "" {
		versions = provision.Versions()
	}
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			testKilledWhilePlaying(t, endToEnd(t, version))
		})
	}
}

func testKilledWhilePlaying(t *testing.T, k *kit) {
	dir := k.estateFolder(t)
	e := &estate{running: k.startLand(t, dir)}
	dice := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 2))
	var files map[int][]string // as the last server has left them
	doubled, lost := 0, 0
	ways := []string{"play", "play", "save", "stop", "stop", "autosave", "flushed", "start", "end"}
	for round := range max(chaosRounds(), 1) {
		if round > 0 {
			e.running = k.startLand(t, dir)
		}
		e.enter(round == 0)
		if round == 0 {
			e.build()
		}
		e.rest()
		now := e.count(dir)
		if files != nil {
			more, less := compare(files, now)
			if len(more) > 0 {
				t.Errorf("round %d: the start doubles %s", round, strings.Join(more, "\n"))
			}
			if len(less) > 0 {
				t.Logf("round %d: the start drops %s", round, strings.Join(less, "\n"))
			}
		}
		e.goOn()
		e.live()
		time.Sleep(time.Duration(500+dice.IntN(4000)) * time.Millisecond)
		way := ways[(round+dice.IntN(2))%len(ways)]
		kill := func() {
			_ = e.cmd.Process.Kill()
			<-e.ended
		}
		exact := true
		switch way {
		case "play":
			exact = false
		case "save":
			e.command([]string{"minecraft:save-all", "minecraft:save-all flush"}[dice.IntN(2)])
			time.Sleep(time.Duration(dice.IntN(200)) * time.Millisecond)
			exact = false
		case "stop":
			e.command("minecraft:stop")
			time.Sleep(time.Duration(dice.IntN(700)) * time.Millisecond)
			exact = false
		case "autosave": // which explains everything after two rounds of it
			e.rest()
			e.pass(3 * estateSaves)
		case "flushed":
			e.rest()
			sameHoldings(t, "after a while of play", now, e.count(dir))
		case "start":
			e.command("minecraft:stop")
			e.wantEnd(exitOK)
			next := k.launch(t, dir)
			time.Sleep(time.Duration(dice.IntN(2500)) * time.Millisecond)
			_ = next.cmd.Process.Kill()
			<-next.ended
		case "end":
			e.command("minecraft:stop")
			e.wantEnd(exitOK)
		}
		kill()
		if way == "autosave" || way == "flushed" {
			e.turn.Unlock()
		}
		e.leave()
		e.quietAfterCrash()
		checkFiles(t, dir, way != "end")
		files = holdings(t, dir)
		more, less := compare(now, files)
		copied(t, now, files)
		if exact {
			sameHoldings(t, fmt.Sprintf("round %d, %s", round, way), now, files)
		}
		doubled, lost = doubled+len(more), lost+len(less)
		t.Logf("round %d (%s): %d more, %d less", round, way, len(more), len(less))
		if t.Failed() {
			return
		}
	}
	if kept := os.Getenv(chaosFolder); kept != "" { // for other servers to look at
		worlds, _ := filepath.Glob(filepath.Join(dir, "world*"))
		kept = filepath.Join(kept, k.version)
		if out, err := exec.Command("sh", append([]string{"-c", `mkdir -p "$0" && cp -a "$@" "$0"`, kept}, worlds...)...).CombinedOutput(); err != nil {
			t.Errorf("%v: %s", err, out)
		}
	}
	e.running = k.startLand(t, dir)
	e.command("minecraft:stop")
	e.wantEnd(exitOK)
	e.quietAfterCrash()
	checkFiles(t, dir, false)
	t.Logf("%d of %d things were doubled in all these rounds, %d were lost", doubled, e.next, lost)
}

// TestNothingGoesWithTheLand lets the land around players leave and come back again and again, with things on their way through hoppers across
// the edges of its chunks. GOPHER_CHAOS says how often everything is counted.
func TestNothingGoesWithTheLand(t *testing.T) {
	oldestAndNewest(t, func(t *testing.T, k *kit) { testNothingGoesWithTheLand(t, k) })
}

// TestPluginsHoldWhatGoesWithTheLand does the same with a plugin that never lets go of the containers.
func TestPluginsHoldWhatGoesWithTheLand(t *testing.T) {
	oldestAndNewest(t, func(t *testing.T, k *kit) {
		k, jar := pluginKit(t, k.version, "steward")
		testNothingGoesWithTheLand(t, k, jar)
	})
}

// tidalFolder is a server whose land goes soon after the players.
func (k *kit) tidalFolder(t *testing.T, plugins ...string) string {
	t.Helper()
	dir := k.estateFolder(t, plugins...)
	settings := filepath.Join(dir, "config", "paper-world-defaults.yml")
	if err := errors.Join(os.MkdirAll(filepath.Dir(settings), 0o755), os.WriteFile(settings, []byte("chunks: {delay-chunk-unloads-by: 1s}\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func testNothingGoesWithTheLand(t *testing.T, k *kit, steward ...string) {
	dir := k.tidalFolder(t, steward...)
	e := &estate{running: k.startLand(t, dir), tides: true, steward: len(steward) > 0}
	e.enter(true)
	e.build()
	if e.steward {
		line := "steward hold"
		for i := range estateStalls {
			p := e.stallAt(i)
			for _, d := range [][3]int32{{-1, 0, 0}, {1, 0, 0}, {-1, -1, 0}, {0, -1, 0}, {1, -1, 0}, {1, -2, 0}, {0, 0, 4}} {
				line += fmt.Sprintf(" %d %d %d", p.X+d[0], p.Y+d[1], p.Z+d[2])
			}
		}
		e.command(line)
		e.says(fmt.Sprintf("The steward holds %d slots", (3*27+3*5+2*27+27)*estateStalls)) // the large chest and one of its halves
	}
	e.stalls("Test passed", "if items block %d %d %d container.* *", -2) // or the hoppers stand still
	e.rest()
	before := e.count(dir)
	for range 2 * chaosRounds() {
		e.goOn()
		e.live()
		time.Sleep(5 * time.Second)
		close(e.over)
		e.busy.Wait()
		e.over = make(chan struct{})
		e.rest()
		sameHoldings(t, "after a while of play", before, e.count(dir))
		e.command("minecraft:execute in minecraft:the_nether run tp @a 0 100 0")
		e.stalls("Test failed", "if loaded %d %d %d", 0)
		e.pass(60) // the test fails as soon as nothing moves there, and the chunks go later
		sameHoldings(t, "without the land", before, e.count(dir))
		if e.steward {
			e.command("steward act 20")
			if far := e.expect(regexp.MustCompile(`The steward did 20 deeds, (\d+) of them`), patience); strings.Contains(far, " 0 of") {
				t.Error("the land had come back before the plugin worked")
			}
			sameHoldings(t, "once a plugin has worked without the land", before, e.count(dir))
		}
		for i, b := range e.bots {
			p := e.stallAt(i % estateStalls)
			e.command(fmt.Sprintf("minecraft:execute in minecraft:overworld run tp %s %d %d %d", b.Name(), p.X, p.Y, p.Z))
		}
		e.stalls("Test passed", "if loaded %d %d %d", 0)
		if sameHoldings(t, "with the land again", before, e.count(dir)); t.Failed() {
			break
		}
	}
	e.turn.Unlock()
	e.leave()
	e.command("minecraft:stop")
	e.wantEnd(exitOK)
	sameHoldings(t, "after the end", before, holdings(t, dir))
	e.quietAfterCrash()
	checkFiles(t, dir, false)
}

// stalls waits until the test of a command says the same about the right barrel of every stall, or what is some blocks above it.
func (e *estate) stalls(want, test string, above int32) {
	e.Helper()
	for i := range estateStalls {
		p, end := e.stallAt(i), time.Now().Add(patience)
		for said := ""; !strings.HasPrefix(said, want); time.Sleep(100 * time.Millisecond) {
			if time.Now().After(end) {
				e.Fatalf("stall %d: %q, not %q", i, said, want)
			}
			e.command("minecraft:execute " + fmt.Sprintf(test, p.X+1, p.Y+above, p.Z))
			said = e.expect(countAnswer, patience)
		}
	}
}

// ruin is one way in which a plugin takes the process of all plugins with it, or holds it up for good.
type ruin struct{ way, moment, complaint string }

// TestPluginsFallWhilePlaying loses the plugins in every way while players are in the middle of something. The players have to come back to
// all that they had. GOPHER_CHAOS has every version go through all ways.
func TestPluginsFallWhilePlaying(t *testing.T) {
	const lost, hangs = "The plugin host is gone", "RudePlugin in .* has not returned for"
	ruins := []ruin{{"halt", "InventoryClickEvent", lost}, {"native", "", lost}, {"halt", "ItemSpawnEvent", lost}, {"exit", "Thread", lost}}
	versions := []string{newest()}
	if os.Getenv(chaosVariable) != "" {
		versions = provision.Versions()
		ruins = append(ruins, []ruin{{"halt", "PlayerDeathEvent", lost}, {"halt", "InventoryCloseEvent", lost}, {"spin", "InventoryClickEvent", hangs}, {"halt", "PlayerDropItemEvent", lost}, {"exit", "EntityPickupItemEvent", lost},
			{"halt", "PlayerQuitEvent", lost}, {"sleep", "PlayerQuitEvent", hangs}, {"sleep", "", hangs}, {"halt", "Thread", lost}, {"native", "Thread", lost}, {"exit", "", lost}, {"", "", lost}}...)
	}
	for _, version := range versions {
		t.Run(version, func(t *testing.T) { t.Parallel(); testPluginsFall(t, version, ruins) })
	}
}

func pluginKit(t *testing.T, version, name string) (*kit, string) {
	t.Helper()
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", name+".jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	return &k, jar
}

func testPluginsFall(t *testing.T, version string, ruins []ruin) {
	k, jar := pluginKit(t, version, "rude")
	dir := k.estateFolder(t, jar)
	e := &estate{vaults: true}
	dice := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 5))
	for i, x := range ruins {
		if i%2 == 0 { // the third time within ten minutes ends the server
			e.running = k.startLand(t, dir, "GOPHER_WATCHDOG=6s")
			e.enter(i == 0)
			if i == 0 {
				e.build()
			}
		} else {
			e.enter(false)
		}
		e.gift()
		e.rest()
		now := e.count(dir)
		e.goOn()
		e.live()
		time.Sleep(time.Duration(500+dice.IntN(2500)) * time.Millisecond)
		entrusted := e.entrust()
		if x.way == "" { // at any moment
			if err := e.javaWith(pluginJava).Kill(); err != nil {
				t.Fatal(err)
			}
		} else {
			e.command(strings.TrimSpace("ruin " + x.way + " " + x.moment))
		}
		e.expect(regexp.MustCompile(x.complaint), startLimit)
		begun := time.Now()
		e.expect(regexp.MustCompile("The plugins are back after .*"), startLimit)
		e.leave()
		e.enter(false)
		e.rest()
		sameHoldings(t, fmt.Sprintf("%s in %q", x.way, x.moment), now, e.count(dir))
		t.Logf("%s in %q with %d things in inventories of the plugin: back after %v", x.way, x.moment, entrusted, time.Since(begun).Round(time.Millisecond))
		e.turn.Unlock()
		e.leave()
		if i%2 == 1 || i == len(ruins)-1 {
			e.command("minecraft:stop")
			e.wantEnd(exitOK)
			checkFiles(t, dir, false)
		}
		if t.Failed() {
			return
		}
	}
}

// TestPluginsFallAtTheEdges loses the plugins while they start and while they stop.
func TestPluginsFallAtTheEdges(t *testing.T) {
	versions := []string{newest()}
	if os.Getenv(chaosVariable) != "" {
		versions = provision.Versions()
	}
	for _, version := range versions {
		t.Run(version, func(t *testing.T) { t.Parallel(); testPluginsFallAtTheEdges(t, version) })
	}
}

func testPluginsFallAtTheEdges(t *testing.T, version string) {
	k, jar := pluginKit(t, version, "rude")
	dir := k.estateFolder(t, jar)
	e := &estate{vaults: true}
	early := filepath.Join(dir, "plugins", "RudePlugin", "enable")
	for i, way := range []string{"halt", "native", "exit"} {
		e.running = k.startLand(t, dir)
		e.enter(i == 0)
		if i == 0 {
			e.build()
		}
		e.gift()
		e.rest()
		now := e.count(dir)
		e.goOn()
		e.live()
		time.Sleep(2 * time.Second)
		e.entrust()
		e.command("ruin " + way + " disable")
		e.command("minecraft:stop")
		e.says("Not all plugins were disabled")
		e.wantEnd(exitOK)
		e.leave()
		sameHoldings(t, way+" at the stop", now, holdings(t, dir))
		checkFiles(t, dir, false)

		if err := errors.Join(os.MkdirAll(filepath.Dir(early), 0o755), os.WriteFile(early, []byte(way), 0o644)); err != nil {
			t.Fatal(err)
		}
		e.running = k.launch(t, dir)
		e.wantEnd(exitFailed)
		if said := e.output(); !strings.Contains(said, "The server could not start: ") || !strings.Contains(said, "during RudePlugin in enable") {
			t.Errorf("the owner does not hear what happened: %s", lastLines(said, 5))
		}
		if err := os.Remove(early); err != nil {
			t.Fatal(err)
		}
		sameHoldings(t, way+" at the start", now, holdings(t, dir))
		checkFiles(t, dir, false)
	}
}

// untilKilled starts a server in a folder and ends it before it is ready, several times.
func (k *kit) untilKilled(t *testing.T, dir string, usual time.Duration, dice *rand.Rand) {
	t.Helper()
	for range 1 + dice.IntN(4) {
		r := k.launch(t, dir)
		after := time.Duration(dice.Int64N(int64(usual)))
		select {
		case <-r.ended:
			t.Fatalf("the server ended by itself: %s", lastLines(r.output(), 5))
		case <-time.After(after):
		}
		_ = r.cmd.Process.Kill()
		<-r.ended
		t.Logf("killed after %v, when it said %q", after.Round(time.Millisecond), lastLines(r.output(), 1))
	}
}

func (k *kit) readyIn(t *testing.T, dir string) (*running, time.Duration) {
	t.Helper()
	begun := time.Now()
	r := k.launch(t, dir)
	r.expect(ready, startLimit)
	r.addr = place.FindStringSubmatch(r.output())[1]
	return r, time.Since(begun)
}

// leftovers wants nothing to stay of what was only begun.
func leftovers(t *testing.T, dir string) {
	t.Helper()
	checkFiles(t, dir, false)
	for name := range files(t, dir) {
		if unfinishedFile.MatchString(name) || strings.Contains(name, "cache/tmp/") || strings.Contains(name, ".gopher-upgrade/") {
			t.Errorf("%s is still there", name)
		}
	}
}

// preparations is how often a test prepares a server, which takes a while.
func preparations() int {
	n, _ := strconv.Atoi(os.Getenv(chaosVariable))
	return max(n, 1)
}

// TestKilledWhilePreparing ends a server while it reads the version, makes its first world, or takes over the world of another server.
func TestKilledWhilePreparing(t *testing.T) {
	versions := provision.Versions()
	each := func(name string, test func(t *testing.T, i int, dice *rand.Rand)) {
		for i, version := range versions {
			if os.Getenv(chaosVariable) == "" && i < len(versions)-1 {
				continue
			}
			t.Run(name+" "+version, func(t *testing.T) {
				t.Parallel()
				test(t, i, rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), uint64(i))))
			})
		}
	}
	each("first start of", func(t *testing.T, i int, dice *rand.Rand) {
		k, jars := endToEnd(t, versions[i]), os.Getenv("GOPHER_MOJANG")
		if jars == "" {
			t.Skip("GOPHER_MOJANG is not set")
		}
		fresh := func() string {
			dir := t.TempDir()
			err := copyDownloads(dir, filepath.Join(jars, k.version), k.version)
			if err == nil {
				err = os.WriteFile(filepath.Join(dir, "server.properties"), []byte(testRules+landRules), 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
			return dir
		}
		r, usual := k.readyIn(t, fresh())
		r.stop()
		t.Logf("a first start takes %v", usual.Round(time.Millisecond))
		for range preparations() {
			dir := fresh()
			k.untilKilled(t, dir, usual, dice)
			r, _ := k.readyIn(t, dir)
			r.join(client.Options{Name: "Alice"})
			r.stop()
			leftovers(t, dir)
		}
	})
	each("takeover for", func(t *testing.T, i int, dice *rand.Rand) {
		older, newer := endToEnd(t, versions[max(i-1, 0)]), endToEnd(t, versions[i])
		usual := time.Duration(0)
		for range preparations() + 1 { // the first one tells how long it takes
			dir, blocks := older.existing(t, i <= 1)
			before := without(files(t, dir), ".gopher", "server.properties", "plugins")
			newer.copyPack(t, dir)
			newer.linkServer(t, dir)
			if usual > 0 {
				newer.untilKilled(t, dir, usual, dice)
			}
			r, took := newer.readyIn(t, dir)
			usual = max(usual, took)
			changed := changedBlocks(newer, older, r.join(client.Options{Name: "Alice"}), blocks)
			if changed > len(blocks)/100 { // water flows and leaves decay
				t.Errorf("Alice sees other blocks in %d of %d places", changed, len(blocks))
			}
			r.stop()
			if kept := backups(t, dir); len(kept) != 1 || !maps.Equal(without(files(t, kept[0])), before) {
				t.Errorf("the backups are %v", kept)
			}
			leftovers(t, dir)
		}
	})
}
