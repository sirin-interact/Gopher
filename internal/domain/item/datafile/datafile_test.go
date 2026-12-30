package datafile

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// What the official servers make of numbers in the custom data of a loot table.
func TestNumbersOfFiles(t *testing.T) {
	doc, err := Parse([]byte(`{"a":1,"b":300,"c":70000,"d":5000000000,"e":1.5,"f":0.1,"g":true,"h":[1,2],"i":[1,300],"j":[1,"x"],"k":[],"n":-128,"o":-129,"x":1.0,"y":1e2,"z":16777217.5,"big":1e40}`))
	if err != nil {
		t.Fatal(err)
	}
	want, err := nbt.Parse(`{a:1b,b:300s,c:70000,d:5000000000L,e:1.5f,f:0.1d,g:1b,h:[1b,2b],i:[{"":1b},{"":300s}],j:[{"":1b},{"":"x"}],k:[],n:-128b,o:-129s,x:1b,y:100b,z:16777217.5d,big:1e40d}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.NBT(); !nbt.Equal(got, want) || doc.Err() != nil {
		t.Errorf("got %s, %v", nbt.Format(got), doc.Err())
	}
}

// A line has no true, only numbers, of which any may stand for it. A file has to say it.
func TestTruth(t *testing.T) {
	for in, want := range map[string]bool{"1b": true, "0b": false, "2": true, "0": false, "0.5": true, "0.0f": false, "3L": true} {
		v, err := nbt.Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		if n := Of(v); n.BoolOr(!want) != want || n.Err() != nil {
			t.Errorf("%s is not %v: %v", in, want, n.Err())
		}
	}
	for in, good := range map[string]bool{"true": true, "false": true, "1": false, "0": false, `"true"`: false, "{}": false} {
		n, err := Parse([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		if n.BoolOr(false); (n.Err() == nil) != good {
			t.Errorf("%s: %v", in, n.Err())
		}
	}
}
