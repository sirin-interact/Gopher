package key

import "testing"

func TestNames(t *testing.T) {
	for name, want := range map[string]Key{"stone": "minecraft:stone", "minecraft:stone": "minecraft:stone", "own:stone": "own:stone", ":stone": ":stone"} {
		if got := Full(name); got != want || Named(name) != want {
			t.Errorf("Full(%q) = %q and Named = %q, want %q", name, got, Named(name), want)
		}
	}
	if Full("") != "" || Named("") != "minecraft:" {
		t.Errorf("no name gives %q and %q", Full(""), Named(""))
	}
}

func TestValid(t *testing.T) {
	for name, want := range map[Key]bool{"minecraft:stone": true, "a-1.b_c:d/e": true, ":stone": true, "stone": false, "": false, "a/b:c": false, "a:b c": false, "a:B": false, "a:b:c": false} {
		if name.Valid() != want {
			t.Errorf("%q is valid: %v", name, !want)
		}
	}
}

func TestLookupsDoNotAllocate(t *testing.T) {
	ids, found := map[Key]int{"minecraft:stone": 1}, 0
	names := []string{"stone", "minecraft:stone"}
	if n := testing.AllocsPerRun(100, func() {
		for _, name := range names {
			found += ids[Named(name)]
		}
	}); n != 0 || found == 0 {
		t.Errorf("%v allocations, found %d", n, found)
	}
}
