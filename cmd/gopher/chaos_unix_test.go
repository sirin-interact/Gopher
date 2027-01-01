//go:build unix

package main

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const (
	chaosVariable = "GOPHER_CHAOS"     // how many rounds a test takes, 2 without it
	chaosFolder   = "GOPHER_CHAOS_DIR" // keeps the server for the next run
	ledgerSites   = 12
	ledgerHeight  = 250
	travellers    = 20
)

func chaosRounds() int {
	n, _ := strconv.Atoi(os.Getenv(chaosVariable))
	return cmp.Or(n, 2)
}

// ledger writes numbers down in every place where a server keeps something, and knows which of them have to be there after a crash.
type ledger struct {
	*running
	written, safe map[string]int // the last number, and the last one of which the server said that it is saved
	next          int
}

func siteOf(i int) geom.BlockPos {
	return geom.BlockPos{X: int32(16*(i-ledgerSites/2) + 8), Y: ledgerHeight, Z: 8}
}

func (l *ledger) prepare() {
	l.arrive()
	for i := range ledgerSites {
		p := siteOf(i)
		l.command(fmt.Sprintf("minecraft:setblock %d %d %d minecraft:barrel", p.X, p.Y, p.Z))
		l.command(fmt.Sprintf(`minecraft:summon minecraft:armor_stand %d %d %d {NoGravity:1b,Invulnerable:1b,Tags:["ledger%d"]}`, p.X, p.Y+2, p.Z+2, i))
	}
	for i := range travellers {
		p := siteOf(i % ledgerSites)
		l.command(fmt.Sprintf(`minecraft:summon minecraft:armor_stand %d %d %d {NoGravity:1b,Invulnerable:1b,Tags:["traveller","traveller%d"]}`, p.X, p.Y+3, p.Z-3, i))
	}
	l.command("minecraft:scoreboard objectives add ledger dummy")
	l.says("Created new objective")
	l.save() // or a server that is killed soon has none of the places
}

// arrive waits for the land of all places. After a start only that around the spawn is there, and a crash may have taken the order for the rest.
func (l *ledger) arrive() {
	l.Helper()
	l.command(fmt.Sprintf("minecraft:forceload add %d 0 %d 15", siteOf(0).X, siteOf(ledgerSites-1).X))
	for i := range ledgerSites {
		p := siteOf(i)
		for loaded := ""; !strings.HasPrefix(loaded, "Test passed"); time.Sleep(50 * time.Millisecond) {
			l.command(fmt.Sprintf("minecraft:execute if loaded %d %d %d", p.X, p.Y, p.Z))
			loaded = l.expect(countAnswer, patience)
		}
	}
}

func dataOf(n int) string {
	return fmt.Sprintf(`minecraft:paper[minecraft:custom_data={n:%d}]`, n)
}

// write puts the next number into one of the places.
func (l *ledger) write(r *rand.Rand) {
	l.next++
	i, n := r.IntN(ledgerSites), l.next
	p := siteOf(i)
	var what, line string
	switch r.IntN(6) {
	case 0, 1:
		what, line = fmt.Sprintf("block %d", i), fmt.Sprintf("minecraft:item replace block %d %d %d container.0 with %s", p.X, p.Y, p.Z, dataOf(n))
	case 2:
		what, line = fmt.Sprintf("entity %d", i), fmt.Sprintf("minecraft:item replace entity @e[tag=ledger%d] weapon.mainhand with %s", i, dataOf(n))
	case 3:
		what, line = "player", "minecraft:item replace entity Clerk inventory.0 with "+dataOf(n)
	case 4:
		what, line = "storage", fmt.Sprintf("minecraft:data modify storage chaos:ledger n set value %d", n)
	case 5:
		what, line = "score", fmt.Sprintf("minecraft:scoreboard players set ledger ledger %d", n)
	}
	l.command(line)
	l.written[what] = n
	to := siteOf(r.IntN(ledgerSites))
	l.command(fmt.Sprintf("minecraft:tp @e[tag=traveller%d] %d %d %d", r.IntN(travellers), to.X, to.Y+3, to.Z-3))
}

func (l *ledger) save() {
	l.Helper()
	before := make(map[string]int, len(l.written))
	for what, n := range l.written {
		before[what] = n
	}
	l.command("minecraft:save-all flush")
	l.says("Saved the game")
	l.safe = before
}

var ledgerAnswer = regexp.MustCompile(`has the following (?:block|entity) data: (\d+)|has the following contents: (\d+)|ledger has (\d+)|Found no elements|No entity was found|is not a block entity|Can't get value|No player was found`)

// check wants the last saved numbers or newer ones.
func (l *ledger) check() {
	l.Helper()
	l.arrive()
	const path = `components."minecraft:custom_data".n`
	for what, safe := range l.safe {
		kind, number, _ := strings.Cut(what, " ")
		i, _ := strconv.Atoi(number)
		p := siteOf(i)
		l.command(map[string]string{
			"block": fmt.Sprintf("minecraft:data get block %d %d %d Items[{Slot:0b}].%s", p.X, p.Y, p.Z, path), "entity": fmt.Sprintf("minecraft:data get entity @e[tag=ledger%d,limit=1] equipment.mainhand.%s", i, path),
			"player": "minecraft:data get entity Clerk Inventory[{Slot:9b}]." + path, "storage": "minecraft:data get storage chaos:ledger n", "score": "minecraft:scoreboard players get ledger ledger",
		}[kind])
		said := l.expect(ledgerAnswer, patience)
		got, _ := strconv.Atoi(strings.Join(ledgerAnswer.FindStringSubmatch(said)[1:], ""))
		if got < safe || got > l.written[what] {
			l.Errorf("%s has %d (%q), saved was %d and written %d", what, got, said, safe, l.written[what])
		}
		l.written[what] = got
	}
	maps.DeleteFunc(l.written, func(what string, _ int) bool { // or the next save would vouch for what the crash has taken
		_, saved := l.safe[what]
		return !saved
	})
}

var countAnswer = regexp.MustCompile(`Test passed[^\n]*?(?:count: (\d+))?\n|Test failed`)

// countTravellers tells how many of them are gone. None may be there twice.
func (l *ledger) countTravellers() (gone int) {
	l.Helper()
	for i := range travellers {
		l.command(fmt.Sprintf("minecraft:execute if entity @e[tag=traveller%d]", i))
		said := l.expect(countAnswer, patience)
		switch m := countAnswer.FindStringSubmatch(said); {
		case strings.HasPrefix(said, "Test failed"):
			gone++
			p := siteOf(i % ledgerSites)
			l.command(fmt.Sprintf(`minecraft:summon minecraft:armor_stand %d %d %d {NoGravity:1b,Invulnerable:1b,Tags:["traveller","traveller%d"]}`, p.X, p.Y+3, p.Z-3, i))
		case m[1] != "" && m[1] != "1":
			l.Errorf("traveller %d is there %s times", i, m[1])
		}
	}
	return gone
}

// crowd are players of the program tools/bots, who play until the server ends.
func (r *running) crowd(program string, players int) {
	r.Helper()
	bots := exec.Command(program, "-pack", r.kit.pack(), "-addr", r.addr, "-count", strconv.Itoa(players), "-radius", "40", "-rate", "50", "-time", "1h", "-view", "6")
	if err := bots.Start(); err != nil {
		r.Fatal(err)
	}
	over := make(chan struct{})
	go func() {
		_ = bots.Wait()
		close(over)
	}()
	r.Cleanup(func() {
		_ = bots.Process.Kill()
		<-over
	})
	go func() {
		<-r.ended
		_ = bots.Process.Kill()
	}()
}

func buildBots(t *testing.T) string {
	t.Helper()
	program := filepath.Join(t.TempDir(), "bots")
	if out, err := exec.Command("go", "build", "-o", program, "../../tools/bots").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return program
}

// chaosServer is a server with land and plugins, or the one that an earlier run has left.
func chaosServer(t *testing.T, version, properties string) (*kit, string) {
	t.Helper()
	k, jars := gateFolder(t, version)
	kept := os.Getenv(chaosFolder)
	if _, err := os.Stat(kept); kept != "" && err == nil {
		return k, kept
	}
	var files []string
	for _, p := range gate {
		files = append(files, filepath.Join(jars, p.jar+".jar"))
	}
	dir := k.landFolder(t, properties, files...)
	if kept != "" {
		if out, err := exec.Command("mv", dir, kept).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		dir = kept
	}
	return k, dir
}

// atFirst is soon for the first player after a start, who may have to wait until the program that makes land has started as well.
func atFirst(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), startLimit)
	t.Cleanup(cancel)
	return ctx
}

// TestKilledUnderLoad ends a server at any moment with land, plugins and players, and looks for everything that was saved.
func TestKilledUnderLoad(t *testing.T) {
	k, dir := chaosServer(t, newest(), "max-players=200\nview-distance=6\n")
	bots := buildBots(t)
	random := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 1))
	l := &ledger{written: map[string]int{}, safe: map[string]int{}}
	first, lost := true, 0
	for round := range chaosRounds() {
		begun := time.Now()
		if random.IntN(5) == 0 && !first { // nobody waits until it has started
			r := k.launch(t, dir)
			after := time.Duration(random.IntN(12000)) * time.Millisecond
			time.Sleep(after)
			_ = r.cmd.Process.Kill()
			<-r.ended
			checkRegions(t, dir)
			t.Logf("round %d: killed %v after the start", round, after)
		}
		l.running = k.startLand(t, dir)
		clerk := l.join(client.Options{Name: "Clerk"})
		clerk.must("settle", clerk.Settle(atFirst(t)))
		up := time.Since(begun)
		if first {
			l.prepare()
			l.countTravellers()
			first = false
		} else {
			l.check()
			gone := l.countTravellers()
			lost += gone
			l.quietAfterCrash()
		}
		l.next += 1000
		held := random.IntN(2) == 0 // as if an owner were copying the world
		if held {
			l.command("minecraft:save-off")
		}
		l.crowd(bots, 50)
		for until, last := time.Now().Add(time.Duration(2+random.IntN(14))*time.Second), time.Now(); time.Now().Before(until); time.Sleep(time.Duration(random.IntN(40)) * time.Millisecond) {
			l.write(random)
			if time.Since(last) > 3*time.Second {
				l.save()
				last = time.Now()
			}
		}
		how := random.IntN(4)
		switch how {
		case 0:
			l.command("minecraft:save-all flush")
			time.Sleep(time.Duration(random.IntN(300)) * time.Millisecond)
		case 1:
			l.command("minecraft:stop")
			time.Sleep(time.Duration(random.IntN(3000)) * time.Millisecond)
		}
		_ = l.cmd.Process.Kill()
		<-l.ended
		clerk.Close()
		chunks := checkRegions(t, dir)
		t.Logf("round %d (way %d, save-off %v): up after %v, %d chunks, %d travellers lost so far", round, how, held, up.Round(time.Millisecond), chunks, lost)
		if t.Failed() {
			return
		}
	}
	if os.Getenv(chaosFolder) != "" { // for other servers to look at
		if out, err := exec.Command("cp", "-a", filepath.Join(dir, "world"), filepath.Join(dir, "killed")).CombinedOutput(); err != nil {
			t.Errorf("%v: %s", err, out)
		}
	}
	l.running = k.startLand(t, dir)
	clerk := l.join(client.Options{Name: "Clerk"})
	clerk.must("settle", clerk.Settle(atFirst(t)))
	l.check()
	l.command("stop")
	l.wantEnd(exitOK)
	l.quietAfterCrash()
	checkRegions(t, dir)
}

// quietAfterCrash wants no complaints about the world. Plugins may complain about files of their own.
func (r *running) quietAfterCrash() {
	r.Helper()
	for line := range strings.Lines(r.output()) {
		for _, word := range []string{"corrupted", "cannot be read", "damaged", "unreadable", "_old", "is not saved", "panic", "has crashed"} {
			if strings.Contains(line, word) {
				r.Errorf("the server said %s", line)
			}
		}
	}
}

// checkRegions reads all region files without the code of the server and returns how many chunks there are.
func checkRegions(t *testing.T, dir string) (chunks int) {
	t.Helper()
	beings := map[string]string{}
	twice := 0
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".mca" {
			return err
		}
		n, err := checkRegion(path, func(at string, c *nbt.Compound) {
			list, _ := c.List("Entities")
			for i := range list.Len() {
				e, _ := list.Items[i].(*nbt.Compound)
				id, _ := e.Get("UUID")
				key := fmt.Sprint(id)
				if _, there := beings[key]; there {
					twice++
				}
				beings[key] = at
			}
		})
		chunks += n
		if err != nil {
			t.Errorf("%s: %v", path, err)
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
	if twice > 0 {
		t.Logf("%d entities are in two chunks", twice) // which the server finds out when it loads the second one
	}
	return chunks
}

func checkRegion(path string, visit func(at string, c *nbt.Compound)) (chunks int, err error) {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return 0, err
	}
	if len(b) < 8192 {
		return 0, fmt.Errorf("only %d bytes", len(b))
	}
	var rx, rz int32
	if _, err := fmt.Sscanf(filepath.Base(path), "r.%d.%d.mca", &rx, &rz); err != nil {
		return 0, err
	}
	owner := map[int]int{0: -1, 1: -1}
	var problems []error
	for i := range 1024 {
		place := binary.BigEndian.Uint32(b[4*i:])
		if place == 0 {
			continue
		}
		at, n := int(place>>8), int(place&0xFF)
		for s := at; s < at+n; s++ {
			if other, taken := owner[s]; taken {
				problems = append(problems, fmt.Errorf("chunks %d and %d share sector %d", i, other, s))
			}
			owner[s] = i
		}
		c, err := readRecord(b, at, n, filepath.Dir(path), rx*32+int32(i&31), rz*32+int32(i>>5))
		if err != nil {
			problems = append(problems, fmt.Errorf("chunk %d: %w", i, err))
			continue
		}
		chunks++
		x, _ := c.Int32("xPos")
		z, isChunk := c.Int32("zPos")
		if p, ok := c.Get("Position"); ok {
			at, _ := p.([]int32)
			if len(at) == 2 {
				x, z, isChunk = at[0], at[1], true
			}
		}
		if isChunk && (x != rx*32+int32(i&31) || z != rz*32+int32(i>>5)) {
			problems = append(problems, fmt.Errorf("chunk %d says that it is at %d %d", i, x, z))
		}
		visit(fmt.Sprintf("%s %d", path, i), c)
	}
	return chunks, errors.Join(problems...)
}

// smallDisk runs a server in a copy of its folder that has a file system of its own with little room. The files fill and
// free in the folder decide whether something takes all of it, and what is in the world comes back at the end.
const smallDisk = `#!/bin/sh
[ "$INSIDE" ] || INSIDE=1 exec unshare -Urm --pid --fork --kill-child "$0" "$@"
here=$PWD; there=$here.small; mkdir -p "$there"
mount -t tmpfs -o size=$(($(du -sm "$here" | cut -f1) + 40))m tmpfs "$there" && cp -a "$here/." "$there/" && cd "$there" || exit 99
(while :; do
	[ -e "$here/fill" ] && { cat /dev/zero > world/filler; mv "$here/fill" "$here/filled"; }
	[ -e "$here/free" ] && { rm -f world/filler; mv "$here/free" "$here/freed"; }
	[ -e "$here/keep" ] && { rm -rf "$here/world"; cp -a world "$here/world"; rm -f "$here/world/filler"; mv "$here/keep" "$here/kept"; }
	sleep 0.05
done) 2> /dev/null &
PROGRAM "$@"
code=$?
rm -rf "$here/world"; cp -a world "$here/world"; rm -f "$here/world/filler"
exit $code
`

// TestTroubleWithTheDisk takes the room away from a server, or the right to write, and gives it back. What was saved before stays,
// and what could not be saved is saved later.
func TestTroubleWithTheDisk(t *testing.T) {
	if out, err := exec.Command("unshare", "-Urm", "true").CombinedOutput(); err != nil {
		t.Skipf("no file system of our own: %v %s", err, out)
	}
	bots := buildBots(t)
	ask := func(dir, what, done string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, what), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		for end := time.Now().Add(patience); ; time.Sleep(10 * time.Millisecond) {
			if os.Remove(filepath.Join(dir, done)) == nil {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("nobody has %s it", done)
			}
		}
	}
	rights := func(dir string, may bool) {
		t.Helper()
		var folders []string
		err := filepath.WalkDir(filepath.Join(dir, "world"), func(path string, d os.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir():
				if may {
					return os.Chmod(path, 0o755)
				}
				folders = append(folders, path)
				return nil
			case may:
				return os.Chmod(path, 0o644)
			}
			return os.Chmod(path, 0o444)
		})
		for _, path := range folders {
			err = errors.Join(err, os.Chmod(path, 0o555))
		}
		if err != nil {
			t.Error(err)
		}
	}
	for _, x := range []struct {
		name        string
		small       bool
		broken, fix func(dir string)
	}{
		{"full", true, func(dir string) { ask(dir, "fill", "filled") }, func(dir string) { ask(dir, "free", "freed") }},
		{"read-only", false, func(dir string) { rights(dir, false) }, func(dir string) { rights(dir, true) }},
	} {
		t.Run(x.name, func(t *testing.T) {
			k, dir := chaosServer(t, newest(), "max-players=200\nview-distance=6\n")
			usual := *k
			random := rand.New(rand.NewPCG(1, 1))
			l := &ledger{written: map[string]int{}, safe: map[string]int{}}
			l.running = k.startLand(t, dir)
			clerk := l.join(client.Options{Name: "Clerk"})
			clerk.must("settle", clerk.Settle(soon(t)))
			l.prepare()
			l.countTravellers()
			l.command("minecraft:save-all flush")
			l.says("Saved the game")
			l.command("stop")
			l.wantEnd(exitOK)
			if x.small {
				k.program = filepath.Join(t.TempDir(), "small")
				if err := os.WriteFile(k.program, []byte(strings.ReplaceAll(smallDisk, "PROGRAM", "'"+usual.program+"'")), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() { rights(dir, true) })
			l.running = k.startLand(t, dir)
			clerk = l.join(client.Options{Name: "Clerk"})
			clerk.must("settle", clerk.Settle(soon(t)))
			l.crowd(bots, 20)
			busy := func(d time.Duration) {
				for until := time.Now().Add(d); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
					l.write(random)
				}
			}
			busy(4 * time.Second)
			l.save()
			busy(time.Second)
			x.broken(dir)
			busy(3 * time.Second)
			l.command("minecraft:save-all flush")
			said := l.expect(regexp.MustCompile(`(?m)Saved the game|^.*(?:annot|ailed|not).*sav.*$`), patience)
			t.Logf("while it is broken: %s", said)
			busy(25 * time.Second) // longer than the server waits before it saves again
			x.fix(dir)
			// A full disk may still have room for all chunks, inside of the files that are there. Then nothing had to wait.
			chunksWait := func() bool {
				said := l.output()
				return strings.Contains(said, "Chunks cannot be saved") && !strings.Contains(said, "can be saved again")
			}
			for end := time.Now().Add(patience); chunksWait(); busy(time.Second) {
				if time.Now().After(end) {
					t.Fatal("the server does not find out that it can save again")
				}
			}
			l.save()
			busy(time.Second)
			x.broken(dir)
			busy(3 * time.Second)
			if x.small {
				ask(dir, "keep", "kept") // like after a kill, as nothing is left of the small disk then
			}
			_ = l.cmd.Process.Kill()
			<-l.ended
			clerk.Close()
			rights(dir, true)
			checkRegions(t, dir)
			for name := range files(t, filepath.Join(dir, "world")) {
				if about, err := os.Stat(filepath.Join(dir, "world", name)); err == nil && about.Size() == 0 && !strings.HasSuffix(name, ".lock") {
					t.Errorf("%s is empty", name)
				}
			}
			l.running = usual.startLand(t, dir)
			clerk = l.join(client.Options{Name: "Clerk"})
			clerk.must("settle", clerk.Settle(soon(t)))
			l.check()
			l.quietAfterCrash()
			l.command("stop")
			l.wantEnd(exitOK)
		})
	}
}

// javaWith returns the process of a server that runs a program of ours.
func (r *running) javaWith(word string) *os.Process {
	r.Helper()
	for _, pid := range javasBelow(r.cmd.Process.Pid) {
		if line, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); strings.Contains(string(line), word) {
			p, _ := os.FindProcess(pid)
			return p
		}
	}
	r.Fatalf("no Java with %s", word)
	return nil
}

const (
	pluginJava = "gopher-host"
	landJava   = "helper-"
)

// TestFrozen stops the processes for a while, as a machine does that is short of something, and ends the one with the plugins.
func TestFrozen(t *testing.T) {
	k, dir := chaosServer(t, newest(), "max-players=200\nview-distance=6\n")
	bots := buildBots(t)
	l := &ledger{written: map[string]int{}, safe: map[string]int{}}
	l.running = k.startLand(t, dir, "GOPHER_WATCHDOG=20s")
	clerk := l.join(client.Options{Name: "Clerk"})
	clerk.must("settle", clerk.Settle(soon(t)))
	l.prepare()
	l.crowd(bots, 50)
	random := rand.New(rand.NewPCG(1, 1))
	busy := func(d time.Duration) {
		for until := time.Now().Add(d); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
			l.write(random)
		}
	}
	busy(5 * time.Second)
	online := func() int {
		l.command("minecraft:list")
		said := l.expect(regexp.MustCompile(`There are \d+ of a max`), patience)
		var n int
		_, _ = fmt.Sscanf(said, "There are %d", &n)
		return n
	}
	before := online()
	for _, x := range []struct {
		name string
		p    *os.Process
		d    time.Duration
	}{{"plugins", l.javaWith(pluginJava), 14 * time.Second}, {"land", l.javaWith(landJava), 14 * time.Second}, {"server", l.cmd.Process, 14 * time.Second}, {"server for long", l.cmd.Process, 45 * time.Second}} {
		if err := x.p.Signal(syscall.SIGSTOP); err != nil {
			t.Fatal(err)
		}
		time.Sleep(x.d)
		if err := x.p.Signal(syscall.SIGCONT); err != nil {
			t.Fatal(err)
		}
		begun := time.Now()
		n := online()
		t.Logf("%s stood still for %v: %d of %d players are there, answer after %v", x.name, x.d, n, before, time.Since(begun))
		busy(3 * time.Second)
	}
	for range 2 {
		if err := l.javaWith(pluginJava).Kill(); err != nil {
			t.Fatal(err)
		}
		l.expect(regexp.MustCompile(`The plugins are back after .*`), startLimit)
		clerk.Close()
		clerk = l.join(client.Options{Name: "Clerk"})
		clerk.must("settle", clerk.Settle(soon(t)))
		busy(2 * time.Second)
		l.save()
		l.check()
	}
	if err := l.javaWith(pluginJava).Signal(syscall.SIGSTOP); err != nil { // for good, and the third time within minutes
		t.Fatal(err)
	}
	l.expect(regexp.MustCompile(`has not returned for \d+ seconds. Ending the plugin host`), startLimit)
	l.wantEnd(server.ExitCrashed)
	clerk.Close()
	checkRegions(t, dir)
	l.running = k.startLand(t, dir)
	clerk = l.join(client.Options{Name: "Clerk"})
	clerk.must("settle", clerk.Settle(soon(t)))
	l.check()
	l.command("stop")
	l.wantEnd(exitOK)
}

// TestCrowdedDoor has thousands of connections that want nothing, or stop in the middle of a login, and clients that never read.
func TestCrowdedDoor(t *testing.T) {
	k, dir := chaosServer(t, newest(), "max-players=1000\nview-distance=6\n")
	l := &ledger{written: map[string]int{}, safe: map[string]int{}}
	l.running = k.startLand(t, dir)
	alice := l.join(client.Options{Name: "Alice"})
	alice.must("settle", alice.Settle(soon(t)))
	before := memoryOf(l.cmd.Process.Pid)
	var open []net.Conn
	defer func() {
		for _, c := range open {
			_ = c.Close()
		}
	}()
	hello := func(next byte) []byte { // of the newest version
		b := binary.AppendUvarint([]byte{0}, uint64(uint32(l.kit.data.Version.Protocol)))
		b = append(append(b, 9), "127.0.0.1"...)
		b = append(b, 0x63, 0xDD, next)
		return append(binary.AppendUvarint(nil, uint64(len(b))), b...)
	}
	refused := 0
	begun := time.Now()
	for i := range 6000 {
		c, err := net.DialTimeout("tcp", l.addr, 5*time.Second)
		if err != nil {
			refused++
			continue
		}
		open = append(open, c)
		switch i % 4 {
		case 1:
			_, _ = c.Write(hello(2)[:5])
		case 2:
			_, _ = c.Write(hello(2))
		case 3:
			name := fmt.Sprintf("Half%d", i)
			login := append([]byte{0, byte(len(name))}, name...)
			login = append(login, make([]byte, 16)...)
			_, _ = c.Write(append(append(hello(2), byte(len(login))), login...))
		}
	}
	t.Logf("%d connections in %v, %d refused, %d MiB before, %d MiB now", len(open), time.Since(begun), refused, before, memoryOf(l.cmd.Process.Pid))
	begun = time.Now()
	bob := l.join(client.Options{Name: "Bob"})
	bob.must("settle", bob.Settle(soon(t)))
	t.Logf("Bob joins in %v, Alice's answers take %v", time.Since(begun), l.lag(alice))
	time.Sleep(35 * time.Second) // longer than a login may take
	left := 0
	for _, c := range open {
		_ = c.SetReadDeadline(time.Now().Add(time.Millisecond))
		if _, err := io.Copy(io.Discard, c); err != nil && errors.Is(err, os.ErrDeadlineExceeded) {
			left++
		}
	}
	t.Logf("%d connections are left, %d MiB", left, memoryOf(l.cmd.Process.Pid))
	l.command("stop")
	l.wantEnd(exitOK)
	t.Log(len(l.output()), "bytes of output")
}

// deaf is a connection that nobody reads from any more.
type deaf struct {
	net.Conn
	begins time.Time
}

func (d deaf) Read(b []byte) (int, error) {
	if time.Now().After(d.begins) {
		time.Sleep(time.Hour)
	}
	return d.Conn.Read(b)
}

// TestDeafClients has many players who stop reading, and three hundred who join at once.
func TestDeafClients(t *testing.T) {
	k, dir := chaosServer(t, newest(), "max-players=1000\nview-distance=10\n")
	bots := buildBots(t)
	r := k.startLand(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	alice.must("settle", alice.Settle(soon(t)))
	begins := time.Now().Add(8 * time.Second)
	for i := range 60 {
		conn, err := net.Dial("tcp", r.addr)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.(*net.TCPConn).SetReadBuffer(4096)
		go func() {
			_, _ = k.game.Join(t.Context(), deaf{conn, begins}, client.Options{Name: fmt.Sprint("Deaf", i), Host: r.addr})
		}()
	}
	online := func() (n int) {
		r.command("minecraft:list")
		_, _ = fmt.Sscanf(r.expect(regexp.MustCompile(`There are \d+ of a max`), patience), "There are %d", &n)
		return n
	}
	time.Sleep(time.Until(begins))
	t.Logf("%d players, %d MiB", online(), memoryOf(r.cmd.Process.Pid))
	r.crowd(bots, 300)
	most := time.Duration(0)
	for range 20 {
		time.Sleep(4 * time.Second)
		most = max(most, r.lag(alice))
		if r.lag(alice) > time.Second {
			t.Logf("Alice waits: %d players, %d MiB", online(), memoryOf(r.cmd.Process.Pid))
		}
	}
	n := strings.Count(r.output(), "Deaf") // joined and left
	t.Logf("%d players at the end, %d MiB, longest answer %v, %d words about the deaf", online(), memoryOf(r.cmd.Process.Pid), most, n)
	left := regexp.MustCompile(`Deaf\d+ lost connection: [^\n]*`).FindAllString(r.output(), -1)
	if len(left) != 60 {
		t.Errorf("%d of 60 deaf players were thrown out: %.500q", len(left), left)
	}
	r.command("stop")
	r.wantEnd(exitOK)
}

// TestLittleMemory gives a server with plugins, players and new land as much memory as small hosts sell.
func TestLittleMemory(t *testing.T) {
	limited := func(size int, more ...string) []string {
		return append([]string{"systemd-run", "--user", "--scope", "-q", "-p", fmt.Sprintf("MemoryMax=%dM", size), "-p", "MemorySwapMax=0"}, more...)
	}
	if out, err := exec.Command(limited(100)[0], limited(100, "true")[1:]...).CombinedOutput(); err != nil {
		t.Skipf("no limits here: %v %s", err, out)
	}
	bots := buildBots(t)
	for _, size := range []int{3072, 2048, 1536} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			k, dir := chaosServer(t, newest(), "max-players=200\nview-distance=8\n")
			script := "#!/bin/sh\nexec " + strings.Join(limited(size), " ") + " '" + k.program + "' \"$@\"\n"
			k.args, k.program = nil, filepath.Join(t.TempDir(), "limited")
			if err := os.WriteFile(k.program, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			r := k.startLand(t, dir)
			alice := r.join(client.Options{Name: "Alice", View: 8})
			r.crowd(bots, 50)
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			at := alice.Position()
			at.Y, at.X = flyHeight, at.X+800
			err := alice.FlyTo(ctx, at, flySpeed)
			t.Logf("Alice flies: %v, her answers take %v", err, r.lag(alice))
			r.command("minecraft:save-all flush")
			r.says("Saved the game")
			r.command("stop")
			r.wantEnd(exitOK)
			for line := range strings.Lines(r.output()) {
				if strings.Contains(line, "may use") || strings.Contains(line, "memory") || strings.Contains(line, "gone") || strings.Contains(line, "unexpectedly") || strings.Contains(line, "OutOfMemory") {
					t.Log(strings.TrimSpace(line))
				}
			}
		})
	}
}
