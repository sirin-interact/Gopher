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
