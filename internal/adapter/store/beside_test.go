package store

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	raids = key.Key("minecraft:raids")              // has a file of its own in every version
	bars  = key.Key("minecraft:custom_boss_events") // is in level.dat up to 1.21.11
)

func numbered(n int32) *nbt.Compound { return nbt.NewCompound().Put("next_id", n) }

// readSoon reads on a goroutine of its own, which a store that waits for the disk keeps.
func readSoon(t *testing.T, l *Level, name key.Key) (n int32, soon bool) {
	t.Helper()
	type answer struct {
		n   int32
		err error
	}
	got := make(chan answer, 1)
	go func() {
		data, err := l.Saved(nil, name)
		n, ok := data.Int32("next_id")
		if err == nil && !ok {
			err = fmt.Errorf("%s has %v", name, data)
		}
		got <- answer{n, err}
	}()
	select {
	case a := <-got:
		must(t, a.err)
		return a.n, true
	case <-time.After(5 * time.Second):
		return 0, false
	}
}

// TestReadersDoNotWaitForTheDisk holds up each file of every kind of write, as a slow disk does. The tick reads what is saved meanwhile.
func TestReadersDoNotWaitForTheDisk(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		for name, change := range map[string]func(*Level, *port.LevelInfo, *world.Dimension) error{
			"data": func(l *Level, _ *port.LevelInfo, _ *world.Dimension) error {
				return l.PutSaved(nil, raids, numbered(2))
			},
			"data in level": func(l *Level, _ *port.LevelInfo, _ *world.Dimension) error { return l.PutSaved(nil, bars, numbered(2)) },
			"save":          ways["save"], "state": ways["state"], "finish": ways["finish"], "drop": ways["drop"], "close": ways["close"],
		} {
			t.Run(fmt.Sprint(version, " ", name), func(t *testing.T) {
				t.Parallel()
				l, info := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}})
				must(t, l.PutSaved(nil, raids, numbered(1)))
				must(t, l.PutSaved(nil, bars, numbered(1)))
				made, err := l.AddWorld(port.NewWorld{Name: "other", Key: "minecraft:other", Kind: overworld, Generator: nbt.NewCompound()})
				must(t, err)
				begun, goOn := make(chan string), make(chan struct{})
				l.write = func(path, old string, content []byte) error {
					begun <- path
					<-goOn
					return replaceFile(path, old, content)
				}
				done := make(chan error, 1)
				go func() { done <- change(l, info, made.Dimension) }()
				files := 0
				for more := true; more; {
					select {
					case path := <-begun:
						files++
						for _, name := range []key.Key{raids, bars} {
							n, soon := readSoon(t, l, name)
							if !soon {
								t.Errorf("whoever reads %s waits until %s is on the disk", name, filepath.Base(path))
							} else if n != 1 && n != 2 {
								t.Errorf("%s is %d while %s is written", name, n, filepath.Base(path))
							}
						}
						goOn <- struct{}{}
					case err := <-done:
						must(t, err)
						more = false
					}
				}
				if files == 0 {
					t.Error("nothing was written")
				}
				l.write = replaceFile // the cleanup closes the level
			})
		}
	}
}

// TestReadersSeeWholeFiles reads files while they are replaced again and again. None is ever missing, damaged or older than what was written before.
func TestReadersSeeWholeFiles(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}})
		for _, name := range []key.Key{raids, bars} {
			must(t, l.PutSaved(nil, name, numbered(0)))
			over := make(chan struct{})
			var readers sync.WaitGroup
			for range 3 {
				readers.Go(func() {
					for last := int32(0); ; {
						data, err := l.Saved(nil, name)
						n, ok := data.Int32("next_id")
						if err != nil || !ok || n < last {
							t.Errorf("version %d: %s is %v after %d, %v", version, name, data, last, err)
							return
						}
						last = n
						select {
						case <-over:
							return
						default:
						}
					}
				})
			}
			for n := range int32(15) {
				if err := l.PutSaved(nil, name, numbered(n+1)); err != nil {
					t.Error(err)
				}
			}
			close(over)
			readers.Wait()
		}
	}
}
