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

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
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
