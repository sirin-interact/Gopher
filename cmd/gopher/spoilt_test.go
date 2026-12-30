package main

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const spoilSeed = "GOPHER_SPOIL_SEED"

// spoiler changes places in the files of a world, which stay well-formed.
type spoiler struct {
	itemtest.Spoiler
	t       *testing.T
	changed []string
}

func (s *spoiler) tree(what string, c *nbt.Compound) *nbt.Compound {
	s.LearnNBT(c)
	spoilt, ok := s.SpoilNBT(c).(*nbt.Compound)
	if !ok || nbt.Equal(spoilt, c) {
		return c
	}
	s.changed = append(s.changed, what+": "+difference("", c, spoilt))
	return spoilt
}

// difference shows the first place where two values differ.
func difference(path string, a, b any) string {
	switch x := a.(type) {
	case *nbt.Compound:
		if y, ok := b.(*nbt.Compound); ok {
			for name, v := range x.All() {
				w, there := y.Get(name)
				if !there {
					return path + "." + name + " is gone"
				}
				if !nbt.Equal(v, w) {
					return difference(path+"."+name, v, w)
				}
			}
		}
	case *nbt.List:
		if y, ok := b.(*nbt.List); ok && len(y.Items) == len(x.Items) {
			for i := range x.Items {
				if !nbt.Equal(x.Items[i], y.Items[i]) {
					return difference(fmt.Sprintf("%s[%d]", path, i), x.Items[i], y.Items[i])
				}
			}
		}
	}
	return fmt.Sprintf("%s was %.100s, is %.200s", path, nbt.Format(a), nbt.Format(b))
}

func zipped(b []byte, gz bool) []byte {
	var out bytes.Buffer
	if gz {
		w := gzip.NewWriter(&out)
		_, _ = w.Write(b)
		_ = w.Close()
	} else {
		w := zlib.NewWriter(&out)
		_, _ = w.Write(b)
		_ = w.Close()
	}
	return out.Bytes()
}

// parts returns what is alive in a chunk.
func (*spoiler) parts(c *nbt.Compound) []any {
	l, _ := c.List("block_entities")
	if l == nil {
		return nil
	}
	return l.Items
}

// region writes all chunks of a file anew, and some of them with changes.
func (s *spoiler) region(name string, one int) {
	b, err := os.ReadFile(name)
	if err != nil {
		s.t.Fatal(err)
	}
	if len(b) < 8192 {
		return
	}
	made := make([]byte, 8192)
	copy(made[4096:], b[4096:8192])
	for i := range 1024 {
		at := binary.BigEndian.Uint32(b[4*i:])
		if at == 0 {
			continue
		}
		c, err := readRecord(b, int(at>>8), int(at&0xFF), filepath.Dir(name), 0, 0)
		if err != nil {
			s.t.Fatalf("%s: chunk %d: %v", name, i, err)
		}
		if s.IntN(one) == 0 || len(s.parts(c)) > 0 && s.IntN(2) == 0 {
			what := fmt.Sprintf("%s %d", filepath.Join(filepath.Base(filepath.Dir(name)), filepath.Base(name)), i)
			for range 1 + s.IntN(4) {
				c = s.tree(what, c)
			}
		}
		record := zipped(nbt.Encode(nil, "", c), false)
		sectors := (len(record) + 5 + 4095) / 4096
		if sectors > 255 {
			continue
		}
		binary.BigEndian.PutUint32(made[4*i:], uint32(len(made)/4096<<8|sectors))
		made = binary.BigEndian.AppendUint32(made, uint32(len(record)+1))
		made = append(append(made, 2), record...)
		made = append(made, make([]byte, (4096-len(made)%4096)%4096)...)
	}
	if err := os.WriteFile(name, made, 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *spoiler) file(name string) {
	b, err := os.ReadFile(name)
	if err != nil {
		s.t.Fatal(err)
	}
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		return
	}
	root, c, err := nbt.Decode(raw)
	if err != nil {
		return
	}
	for range 1 + s.IntN(3) {
		c = s.tree(filepath.Base(name), c)
	}
	if err := os.WriteFile(name, zipped(nbt.Encode(nil, root, c), true), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *spoiler) world(dir string) {
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		switch folder := filepath.Base(filepath.Dir(path)); {
		case strings.HasSuffix(path, ".mca") && folder == "region":
			s.region(path, 6)
		case strings.HasSuffix(path, ".mca"):
			s.region(path, 2)
		case filepath.Base(path) == "level.dat":
			if s.IntN(4) == 0 {
				s.file(path)
			}
		case strings.HasSuffix(path, ".dat"):
			if s.IntN(3) == 0 || folder == "playerdata" || folder == "players" {
				s.file(path)
			}
		}
		return nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
}

// fillWorld puts everything that a world can keep into the chunks around a player.
func (r *running) fillWorld(clerk bot) {
	r.command("minecraft:gamerule spawn_mobs false")
	at := clerk.Position()
	x, y, z := int(at.X), 200, int(at.Z)
	r.command(fmt.Sprintf("minecraft:fill %d %d %d %d %d %d minecraft:stone", x-20, y-1, z-20, x+40, y-1, z+20))
	r.says("filled")
	i := 0
	next := func() (int, int) { i++; return x - 19 + i%28*2, z - 19 + i/28*2 }
	for id := range r.kit.data.Entities {
		name := r.kit.data.Entities[id].Key
		if name == "minecraft:player" || name == "minecraft:wither" || name == "minecraft:ender_dragon" || name == "minecraft:lightning_bolt" {
			continue
		}
		x, z := next()
		r.command(fmt.Sprintf(`minecraft:summon %s %d %d %d {PersistenceRequired:1b,NoAI:1b,Invulnerable:1b,NoGravity:1b,Item:{id:"minecraft:stone",count:3},fuse:3000s}`, name, x, y, z))
	}
	for id := range r.kit.data.Blocks {
		b := &r.kit.data.Blocks[id]
		if b.Entity == registry.None {
			continue
		}
		x, z := next()
		r.command(fmt.Sprintf("minecraft:setblock %d %d %d %s", x, y+4, z, b.Key))
		for slot := range 3 {
			r.command(fmt.Sprintf("minecraft:item replace block %d %d %d container.%d with minecraft:stone 5", x, y+4, z, slot))
		}
	}
	for slot := range 9 {
		r.command(fmt.Sprintf("minecraft:item replace entity Clerk hotbar.%d with minecraft:%s", slot, []string{"diamond_sword[enchantments={sharpness:3}]", "bundle[bundle_contents=[{id:stone,count:3}]]", "shulker_box[container=[{slot:0,item:{id:stone,count:3}}]]", "filled_map[map_id=1]", "written_book", "bread 5", "crossbow", "potion[potion_contents=swiftness]", "white_banner"}[slot]))
	}
	r.command("minecraft:effect give Clerk minecraft:speed 1000")
	r.command("minecraft:scoreboard objectives add a dummy")
	r.command("minecraft:scoreboard players set Clerk a 5")
	r.command("minecraft:team add b")
	r.command("minecraft:team join b Clerk")
	r.command("minecraft:bossbar add a:b \"c\"")
	r.command("minecraft:data modify storage a:b c set value [1,2,3]")
	r.command("minecraft:forceload add ~ ~")
	r.command("minecraft:save-all flush")
	r.says("Saved the game")
}

// TestSpoiltWorld changes files of a world at random places. The server may leave something out or refuse the whole world, but never crash.
func TestSpoiltWorld(t *testing.T) {
	k := endToEnd(t, cmp.Or(os.Getenv("GOPHER_SPOIL_VERSION"), newest()))
	dir := k.landFolder(t, "gamemode=creative\nview-distance=6\n")
	r := k.startLand(t, dir)
	clerk := r.join(client.Options{Name: "Clerk", View: 6})
	clerk.must("settle", clerk.Settle(soon(t)))
	r.fillWorld(clerk)
	r.stop()
	world, good := filepath.Join(dir, "world"), filepath.Join(t.TempDir(), "good")
	if err := os.CopyFS(good, os.DirFS(world)); err != nil {
		t.Fatal(err)
	}
	seed, _ := strconv.ParseUint(os.Getenv(spoilSeed), 10, 64)
	rounds, _ := strconv.Atoi(os.Getenv("GOPHER_CHAOS"))
	for round := range uint64(max(rounds, 2)) {
		if err := os.RemoveAll(world); err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(world, os.DirFS(good)); err != nil {
			t.Fatal(err)
		}
		s := &spoiler{t: t, Spoiler: itemtest.Spoiler{Rand: rand.New(rand.NewPCG(seed+round, 3)), Spare: []string{"DataVersion", "Position", "xPos", "zPos", "yPos", "status", "Heightmaps", "LastUpdate", "InhabitedTime"}}}
		if os.Getenv("GOPHER_SPOIL_ALL") != "" {
			s.Spare = nil
		}
		s.world(world)
		if !k.survives(t, dir) {
			t.Errorf("seed %d: %d changes:\n%s", seed+round, len(s.changed), strings.Join(s.changed, "\n"))
		}
	}
}

func (k *kit) survives(t *testing.T, dir string) (well bool) {
	begun := time.Now()
	r := k.launch(t, dir)
	for !ready.MatchString(r.output()) {
		select {
		case <-r.ended:
			t.Logf("the server ends with code %d: %.600s", r.cmd.ProcessState.ExitCode(), lastLines(r.output(), 4))
			return !broken(t, r.output()) && r.cmd.ProcessState.ExitCode() != 0
		case <-time.After(100 * time.Millisecond):
			if time.Since(begun) > landLimit {
				t.Errorf("the server does not start: %s", lastLines(r.output(), 9))
				return false
			}
		}
	}
	r.addr = place.FindStringSubmatch(r.output())[1]
	well = true
	clerk, err := r.dial(client.Options{Name: "Clerk", View: 6})
	if err != nil {
		t.Logf("Clerk cannot join: %v", err)
	} else {
		at := clerk.Position()
		at.X += 60
		_ = clerk.FlyTo(soon(t), at, flySpeed)
		for _, line := range []string{"gamemode survival Clerk", "data get entity Clerk", "effect give @e minecraft:instant_damage", "execute as @e run damage @s 5 minecraft:generic", "scoreboard players list", "tp @e[type=!player] Clerk", "save-all flush"} {
			r.command("minecraft:" + line)
		}
		time.Sleep(3 * time.Second)
		clerk.Close()
	}
	r.command("stop")
	select {
	case <-r.ended:
	case <-time.After(startLimit):
		t.Errorf("the server does not end: %s", lastLines(r.output(), 9))
		return false
	}
	if code := r.cmd.ProcessState.ExitCode(); code != exitOK {
		t.Errorf("exit code %d", code)
		well = false
	}
	return well && !broken(t, r.output())
}

func broken(t *testing.T, said string) (bad bool) {
	for line := range strings.Lines(said) {
		if strings.Contains(line, "terrain of Minecraft") && !strings.Contains(line, "finished already") || strings.Contains(line, "Minecraft's code ended") {
			t.Logf("the server said %.300s", line)
			continue // which does not like the settings of the land
		}
		for _, word := range []string{"panic", "goroutine ", "has crashed", "crash report", "runtime error", "Exception", "Can't keep up", "finished already"} {
			if strings.Contains(line, word) {
				t.Errorf("the server said %.300s", line)
				bad = true
			}
		}
	}
	return bad
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

func readRecord(b []byte, at, n int, dir string, x, z int32) (*nbt.Compound, error) {
	from := at * 4096
	if at < 2 || n == 0 || from+5 > len(b) {
		return nil, fmt.Errorf("%d sectors at %d in a file with %d", n, at, len(b)/4096)
	}
	size, kind := int(binary.BigEndian.Uint32(b[from:]))-1, b[from+4]
	if size < 0 || size+5 > n*4096 || from+5+size > len(b) {
		return nil, fmt.Errorf("%d bytes in %d sectors", size, n)
	}
	data := b[from+5 : from+5+size]
	if kind&0x80 != 0 {
		var err error
		if data, err = os.ReadFile(filepath.Join(dir, fmt.Sprintf("c.%d.%d.mcc", x, z))); err != nil {
			return nil, err
		}
	}
	var r io.Reader = bytes.NewReader(data)
	var err error
	switch kind & 0x7F {
	case 1:
		r, err = gzip.NewReader(r)
	case 2:
		r, err = zlib.NewReader(r)
	case 3:
	case 4: // only in the files of the terrain helper
		return nbt.NewCompound(), nil
	default:
		return nil, fmt.Errorf("unknown compression %d", kind)
	}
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
