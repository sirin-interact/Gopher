package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
)

func TestListsThatAreWrittenLater(t *testing.T) {
	file := filepath.Join(t.TempDir(), "ops.json")
	l, err := OpenList(file, Ops)
	must(t, err)
	var jobs []func()
	var failures int
	l.WriteLater(func(f func()) { jobs = append(jobs, f) }, func(error) { failures++ })
	run := func() {
		t.Helper()
		if len(jobs) != 1 {
			t.Fatalf("%d jobs", len(jobs))
		}
		f := jobs[0]
		jobs = nil
		f()
	}
	onDisk := func() int {
		t.Helper()
		again, err := OpenList(file, Ops)
		must(t, err)
		return len(again.All())
	}
	must(t, l.Remove("nobody"))
	if len(jobs) != 0 {
		t.Error("a change that is none is written")
	}
	must(t, l.Put(port.Access{ID: "a", Level: 1}))
	must(t, l.Put(port.Access{ID: "b", Level: 2}))
	if a, ok := l.Get("b"); !ok || a.Level != 2 || len(l.All()) != 2 || onDisk() != 0 {
		t.Errorf("the list has %v and the file %d", l.All(), onDisk())
	}
	run()
	if onDisk() != 2 {
		t.Errorf("the file has %d entries", onDisk())
	}

	must(t, l.Remove("a"))
	must(t, l.Reload())
	if _, ok := l.Get("a"); ok || onDisk() != 1 {
		t.Error("reading the file again takes a change back")
	}
	run()

	must(t, os.Remove(file))
	must(t, os.MkdirAll(filepath.Join(file, "in the way"), 0o755))
	must(t, l.Put(port.Access{ID: "c"}))
	run()
	if failures != 1 {
		t.Errorf("%d failures were reported", failures)
	}
	if l.Reload() == nil || l.Settle() == nil || len(l.All()) != 2 {
		t.Errorf("a file that cannot be read makes the list %v", l.All())
	}
	must(t, os.RemoveAll(file))
	must(t, l.Settle())
	if onDisk() != 2 {
		t.Errorf("the file has %d entries when it can be written again", onDisk())
	}
	must(t, l.Put(port.Access{ID: "d"}))
	run()
	if onDisk() != 3 || failures != 1 {
		t.Errorf("the file has %d entries after %d failures", onDisk(), failures)
	}
}

func TestOwnersCanReloadAListThatOnlyTheyWrite(t *testing.T) {
	file := filepath.Join(t.TempDir(), "whitelist.json")
	must(t, os.WriteFile(file, []byte("[]"), 0o444))
	t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
	if f, err := os.OpenFile(file, os.O_WRONLY, 0); err == nil {
		must(t, f.Close())
		t.Skip("root can write to everything")
	}
	l, err := OpenList(file, Whitelist)
	must(t, err)
	var job func()
	l.WriteLater(func(f func()) { job = f }, func(error) {})
	must(t, l.Put(port.Access{ID: "a"}))
	job()
	if err := l.Reload(); err != nil || len(l.All()) != 0 {
		t.Errorf("the list has %v, %v", l.All(), err)
	}
}

func TestManyChangesAtOnce(t *testing.T) {
	const writers, changes = 8, 20
	dir := t.TempDir()
	l, err := OpenList(filepath.Join(dir, "whitelist.json"), Whitelist)
	must(t, err)
	names, err := OpenNames(filepath.Join(dir, "usercache.json"), 1000)
	must(t, err)
	var jobs, busy sync.WaitGroup
	background := func(f func()) { jobs.Go(f) }
	l.WriteLater(background, func(err error) { t.Error(err) })
	names.WriteLater(background, func(err error) { t.Error(err) })
	for w := range writers {
		busy.Go(func() {
			for i := range changes {
				must(t, l.Put(port.Access{ID: fmt.Sprintf("%d %d", w, i)}))
				must(t, names.Add([16]byte{byte(w), byte(i)}, fmt.Sprintf("%d %d", w, i)))
				if i%10 == 9 {
					must(t, l.Reload())
					must(t, l.Remove(fmt.Sprintf("%d %d", w, i)))
				}
			}
		})
	}
	busy.Wait()
	jobs.Wait()
	want := writers * changes * 9 / 10
	again, err := OpenList(filepath.Join(dir, "whitelist.json"), Whitelist)
	if err != nil || len(l.All()) != want || len(again.All()) != want {
		t.Errorf("the list has %d entries and the file %d instead of %d, %v", len(l.All()), len(again.All()), want, err)
	}
	if again, err := OpenNames(filepath.Join(dir, "usercache.json"), 1000); err != nil || len(again.All()) != writers*changes {
		t.Errorf("the file has %d names, %v", len(again.All()), err)
	}
}
