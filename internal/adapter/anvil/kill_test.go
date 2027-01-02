package anvil

import (
	"bufio"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	killedEnv    = "GOPHER_TEST_SAVE_UNTIL_KILLED"
	killedChunks = 40
)

func killedFixture(tb testing.TB, dir string, durable bool) *fixture {
	return fixtureOn(tb, osDisk{}, 5141, func(o *Options) {
		o.Durable = durable
		o.Folder = func(key.Key) string { return dir }
	})
}

// onDisk is the last known number of the blocks and of the entities of a chunk, 0 for no entities.
type onDisk struct{ blocks, entities int }

func withEntities(number int) int {
	if number%4 == 0 {
		return 0
	}
	return number
}

func killedPos(i int) geom.ChunkPos { return geom.ChunkPos{X: int32(i%8 - 4), Z: int32(i / 8)} }

// numbered makes a chunk whose blocks and data all show the same number.
func numbered(tb testing.TB, f *fixture, i, number int) (*world.Column, []*nbt.Compound) {
	tb.Helper()
	c := f.dim.NewColumn(killedPos(i))
	cells := new([world.Volume]uint16)
	for k := range cells {
		cells[k] = uint16(1 + (number+k*k)%filler)
	}
	for s := range number % 5 {
		must(tb, c.Fill(1+s, cells))
	}
	c.Extra = nbt.NewCompound().Put("number", int32(number))
	if (number+i)%9 == 0 { // needs a file of its own
		noise := make([]byte, 1200<<10)
		rng := rand.New(rand.NewPCG(uint64(number), 0))
		for k := range noise {
			noise[k] = byte(rng.Uint32())
		}
		c.Extra.Put("noise", noise)
	}
	if withEntities(number) == 0 {
		return c, nil
	}
	return c, []*nbt.Compound{nbt.NewCompound().Put("id", "minecraft:pig").Put("number", int32(number))}
}

// TestSaveUntilKilled is the other process of TestKilledProcessLosesNothing.
func TestSaveUntilKilled(t *testing.T) {
	dir, durable := strings.CutPrefix(os.Getenv(killedEnv), "durable:")
	if dir == "" {
		t.Skip("only runs as a child process")
	}
	f := killedFixture(t, dir, durable)
	rng := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0))
	numbers := [killedChunks]int{}
	for i := range numbers {
		if c, _, err := f.Load(background, f.dim, killedPos(i)); err == nil && c != nil {
			n, _ := c.Extra.Int32("number")
			numbers[i] = int(n)
		}
	}
	for {
		var images []*world.Image
		picked := rng.Perm(killedChunks)[:1+rng.IntN([]int{6, killedChunks}[rng.IntN(2)])]
		for _, i := range picked {
			numbers[i]++
			c, entities := numbered(t, f, i, numbers[i])
			images = append(images, f.Freeze(c, entities))
			c.Release()
		}
		must(t, f.Save(background, images))
		arena, err := sharedArena()
		must(t, err)
		arena.Reclaim()
		line := "saved"
		for _, i := range picked {
			line += fmt.Sprintf(" %d=%d", i, numbers[i])
		}
		fmt.Println(line)
	}
}

func TestKilledProcessLosesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("starts processes")
	}
	for _, mode := range []string{"", "durable:"} {
		t.Run("mode "+mode, func(t *testing.T) {
			dir := t.TempDir()
			var saved [killedChunks]onDisk
			rounds, saves := 12, 0
			for round := range rounds {
				saves += runAndKill(t, mode+dir, time.Duration(20+rand.IntN(150))*time.Millisecond, &saved)
				f := killedFixture(t, dir, false)
				for i := range saved {
					saved[i] = checkNumbered(t, f, i, saved[i], fmt.Sprintf("round %d, chunk %d", round, i))
				}
				must(t, f.Close())
			}
			if saves < rounds {
				t.Errorf("only %d saves in %d rounds", saves, rounds)
			}
		})
	}
}

// runAndKill returns how many saves the child reported before it was killed.
func runAndKill(t *testing.T, target string, after time.Duration, saved *[killedChunks]onDisk) (saves int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestSaveUntilKilled$")
	cmd.Env = append(os.Environ(), killedEnv+"="+target)
	out, err := cmd.StdoutPipe()
	must(t, err)
	must(t, cmd.Start())
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		if saves == 0 {
			time.AfterFunc(after, func() { _ = cmd.Process.Kill() })
		}
		text, ok := strings.CutPrefix(lines.Text(), "saved ")
		if !ok {
			t.Fatalf("the child says %q", lines.Text())
		}
		saves++
		for _, entry := range strings.Fields(text) {
			var i, number int
			if n, _ := fmt.Sscanf(entry, "%d=%d", &i, &number); n == 2 && entry == fmt.Sprintf("%d=%d", i, number) {
				saved[i] = onDisk{number, withEntities(number)}
			}
		}
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("the child ended by itself")
	}
	return saves
}

// checkNumbered accepts what was saved and what the child was saving when it was killed. Blocks and entities are in two files.
func checkNumbered(t *testing.T, f *fixture, i int, saved onDisk, when string) onDisk {
	t.Helper()
	got, entities, err := f.Load(background, f.dim, killedPos(i))
	if err != nil || got == nil && saved.blocks > 0 || got != nil && got.Status != world.Full {
		t.Fatalf("%s: %v, %v", when, got, err)
	}
	if got == nil {
		return saved
	}
	defer got.Release()
	n, _ := got.Extra.Int32("number")
	found := onDisk{blocks: int(n)}
	if len(entities) == 1 {
		n, _ := entities[0].Int32("number")
		found.entities = int(n)
	}
	if found.blocks != saved.blocks && found.blocks != saved.blocks+1 {
		t.Fatalf("%s: number %d, saved was %d", when, found.blocks, saved.blocks)
	}
	if found.entities != saved.entities && found.entities != withEntities(found.blocks) {
		t.Fatalf("%s: entities of number %d with blocks of %d, saved was %d", when, found.entities, found.blocks, saved.entities)
	}
	want, _ := numbered(t, f, i, found.blocks)
	defer want.Release()
	if !nbt.Equal(want.Extra, withoutUpdate(got.Extra)) {
		t.Fatalf("%s: the data is not that of number %d", when, found.blocks)
	}
	for s := range want.Sec {
		var a, b [world.Volume]uint16
		want.Blocks(s).Unpack(a[:])
		got.Blocks(s).Unpack(b[:])
		if a != b {
			t.Fatalf("%s: section %d is not that of number %d", when, s, found.blocks)
		}
	}
	return found
}

func withoutUpdate(c *nbt.Compound) *nbt.Compound {
	c = c.Clone()
	c.Delete("LastUpdate")
	return c
}
