package feature

import (
	"errors"
	"testing"
)

func TestObject(t *testing.T) {
	o := open([]byte(`{"type":"minecraft:thing","a":3,"b":[1,2,3],"c":"#x","d":["y","z"],"e":true}`), "type")
	if o.kind != "thing" || o.integer("a") != 3 || o.place("b") != [3]int32{1, 2, 3} || !o.flag("e") || o.number("f", 0.5) != 0.5 {
		t.Error("a field is wrong")
	}
	if n := o.names("c"); len(n) != 1 || n[0] != "#x" {
		t.Error("one name:", n)
	}
	if err := o.end(); !errors.Is(err, ErrUnsupported) {
		t.Error("a field that nobody took gave", err)
	}
	if n := o.names("d"); len(n) != 2 || o.end() != nil {
		t.Error("two names:", n, o.err)
	}
	o.integer("missing")
	if o.end() == nil {
		t.Error("a missing field is no mistake")
	}
}
