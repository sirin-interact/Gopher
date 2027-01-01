package cmds

import (
	"errors"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// withStorages returns commands that find files by name. One that is an error cannot be read.
func withStorages(files map[key.Key]any) *Commands {
	g := newGame()
	g.disk = files
	return New(g.env())
}

func put(k string, v any) func(*nbt.Compound) error {
	return func(d *nbt.Compound) error { d.Put(k, v); return nil }
}

func stored(t *testing.T, c *Commands, name key.Key) string {
	t.Helper()
	d, err := c.storageHolder(name).read()
	if err != nil {
		t.Fatal(err)
	}
	return nbt.Format(d)
}

func TestStorage(t *testing.T) {
	old := compound(`{contents:{x:{a:1},"y/z":{b:2}}}`)
	broken := errors.New("broken")
	c := withStorages(map[key.Key]any{"old:command_storage": old, "bad:command_storage": broken})
	equal(t, "a read storage", stored(t, c, "old:y/z"), `{b:2}`)
	equal(t, "a new storage", stored(t, c, "new:x"), `{}`)
	equal(t, "files without a change", len(c.Storages()), 0)
	for name, err := range map[key.Key]error{"old:x": nil, "bad:x": broken} {
		for range 2 {
			if got := c.storageHolder(name).edit(put("n", int32(1))); !errors.Is(got, err) {
				t.Errorf("%s: %v", name, got)
			}
		}
	}
	for _, name := range []key.Key{"..:x", ".a:x", "a.:x"} {
		fails(t, string(name), c.storageHolder(name).edit(put("n", int32(1))), "argument.id.invalid")
	}
	files := c.Storages()
	equal(t, "files to save", len(files), 1)
	file := files["old:command_storage"]
	was := nbt.Format(file)
	equal(t, "the file", was, `{contents:{x:{a:1,n:1},"y/z":{b:2}}}`)
	equal(t, "what was read stays", nbt.Format(old), `{contents:{x:{a:1},"y/z":{b:2}}}`)
	if err := c.storageHolder("old:x").edit(put("n", int32(2))); err != nil {
		t.Error(err)
	}
	equal(t, "a file being saved stays", nbt.Format(file), was)
	equal(t, "the storage goes on", stored(t, c, "old:x"), `{a:1,n:2}`)
}

// What a line did to a storage before it failed is saved like everything else. A storage that did not exist is not made by it.
func TestHalfAChangeIsSaved(t *testing.T) {
	g := newGame()
	g.disk = map[key.Key]any{"a:command_storage": compound(`{contents:{b:{m:[[1,2],[3],[4,5]]}}}`)}
	c := New(g.env())
	for _, line := range []string{"data get storage a:b x", "data modify storage a:b x set from storage a:b y", "data modify storage c:d {} append value 0"} {
		if _, ok := c.Run(c.ConsoleSource(true), line); ok || len(c.Storages()) > 0 {
			t.Errorf("%s: %v, %d files to save", line, ok, len(c.Storages()))
		}
	}
	if _, ok := c.Run(c.ConsoleSource(true), "data modify storage a:b m[] insert 2 value 0"); ok {
		t.Error("it did not fail")
	}
	c = g.restart(t, c)
	equal(t, "after a restart", stored(t, c, "a:b"), `{m:[[1,2,0],[3],[4,5]]}`)
}

// A storage that has lost all it had is like one that never was: a line that fails leaves nothing there.
func TestEmptiedStorage(t *testing.T) {
	c := New(newGame().env())
	run := func(line string) { c.Run(c.ConsoleSource(true), "data "+line) }
	for _, x := range [][2]string{{"modify storage a:b z set value 1", `{z:1,a:{b:[]}}`}, {"remove storage a:b z", `{a:{b:[]}}`}, {"remove storage a:b a", `{}`}, {"modify storage a:b k set value 1", `{k:1,a:{b:[]}}`}} {
		run(x[0])
		run("modify storage a:b a.b[0] set value 5")
		equal(t, x[0]+" and half a change", stored(t, c, "a:b"), nbt.Format(compound(x[1])))
	}
}

func TestBrokenStorageIsReadOnce(t *testing.T) {
	g, reads := newGame(), 0
	env := g.env()
	env.Saved = func(key.Key) (*nbt.Compound, error) { reads++; return nil, errBroken }
	c := New(env)
	for range 3 {
		if _, ok := c.Run(c.ConsoleSource(true), "data get storage bad:x"); ok {
			t.Error("a broken file was read")
		}
	}
	equal(t, "reads", reads, 1)
}

func TestStorageAfterRestart(t *testing.T) {
	g := newGame()
	c := New(g.env())
	const data = `{list:[1,"two",{x:3}],bytes:[B;1b,2b],"a key":1.5f}`
	for _, name := range []key.Key{"a:b", "a:c/d", "e:f"} {
		if err := c.storageHolder(name).edit(merge(data)); err != nil {
			t.Fatal(err)
		}
	}
	c = g.restart(t, c)
	equal(t, "files with changes", len(c.Storages()), 0)
	for _, name := range []key.Key{"a:b", "a:c/d", "e:f"} {
		d, err := c.storageHolder(name).read()
		if err != nil || !nbt.Equal(d, compound(data)) {
			t.Errorf("%s: %s %v", name, nbt.Format(d), err)
		}
	}
}

// While somebody saves a storage, only the first change copies it, also when changes fail.
func TestLentStorageIsCopiedOnce(t *testing.T) {
	c := withStorages(nil)
	h := c.storageHolder("a:b")
	if err := h.edit(put("n", int32(1))); err != nil {
		t.Fatal(err)
	}
	lent, _ := h.read()
	c.Storages()
	var seen []*nbt.Compound
	for range 3 {
		if err := h.edit(func(d *nbt.Compound) error { seen = append(seen, d); return errFailed }); err != errFailed {
			t.Error(err)
		}
	}
	if seen[0] == lent || seen[1] != seen[0] || seen[2] != seen[0] {
		t.Error("copied again, or not at all")
	}
}

func TestKeep(t *testing.T) {
	c := withStorages(nil)
	defer c.begin(c.ConsoleSource(true))()
	v := compound(`{a:{b:1}}`)
	kept, err := c.keep(v, command.Deepest-2)
	if err != nil || kept == any(v) || !nbt.Equal(kept, v) {
		t.Error(kept, err)
	}
	if _, err := c.keep(v, command.Deepest-1); err == nil {
		t.Error("too deep")
	}
	if _, err := c.keep(strings.Repeat("x", 1<<16), 0); err == nil {
		t.Error("too long for a file")
	}
	big := make([]int64, 1<<20)
	n := 0
	for ; err == nil && n < 100; n++ {
		_, err = c.keep(big, 0)
	}
	equal(t, "copies of 8 MiB", n, 16)
}
