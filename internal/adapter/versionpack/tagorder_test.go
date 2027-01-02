package versionpack

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Measured with a datapack on the official server: clients get the entries as the files list them, those of another tag at its place, and of equal
// ones only the first.
func TestTagsKeepTheOrderOfTheirFiles(t *testing.T) {
	low := datapack(map[string]string{
		"data/a/tags/block/inner.json":    `{"values":["chest","oak_log"]}`,
		"data/a/tags/block/outer.json":    `{"values":["creaking_heart","#a:inner","air","chest","creaking_heart"]}`,
		"data/a/tags/block/merged.json":   `{"values":["chest","air"]}`,
		"data/a/tags/block/replaced.json": `{"values":["chest","air"]}`,
		"data/a/tags/block/twice.json":    `{"values":["air","chest","air"]}`,
	})
	high := datapack(map[string]string{
		"data/a/tags/block/merged.json":   `{"values":["oak_log","chest"]}`,
		"data/a/tags/block/replaced.json": `{"replace":true,"values":["oak_log","air"]}`,
	})
	o := writeOptions(t, smallPack().encode(), encodeBundle(smallBundle()))
	o.Datapacks = []Datapack{low, high}
	d, err := Load(o)
	if err != nil {
		t.Fatal(err)
	}
	check := func(when string, tag key.Key, sorted, listed []registry.ID) {
		t.Helper()
		equal(t, string(tag)+" "+when+", sorted", d.TagsOf("minecraft:block")[tag], sorted)
		equal(t, string(tag)+" "+when+", as listed", d.InOrder("minecraft:block", tag), listed)
	}
	check("at first", "a:inner", []registry.ID{1, 2}, []registry.ID{2, 1})
	check("at first", "a:outer", []registry.ID{0, 1, 2, 3}, []registry.ID{3, 2, 1, 0})
	check("at first", "a:merged", []registry.ID{0, 1, 2}, []registry.ID{2, 0, 1})
	check("at first", "a:replaced", []registry.ID{0, 1}, []registry.ID{1, 0})
	check("at first", "a:twice", []registry.ID{0, 2}, []registry.ID{0, 2})
	check("at first", "minecraft:logs", []registry.ID{1, 2}, []registry.ID{1, 2})

	o.Datapacks = o.Datapacks[:1]
	fresh, err := Reload(o, d)
	if err != nil {
		t.Fatal(err)
	}
	d.Renew(fresh)
	check("read again", "a:merged", []registry.ID{0, 2}, []registry.ID{2, 0})
	check("read again", "a:outer", []registry.ID{0, 1, 2, 3}, []registry.ID{3, 2, 1, 0})
}
