package nbt

import "testing"

func TestPack(t *testing.T) {
	for _, x := range []struct {
		items []any
		want  string
		kind  Kind
	}{
		{nil, `[]`, End},
		{[]any{int32(1), int32(2)}, `[1,2]`, Int},
		{[]any{"a", int32(2), NewCompound().Put("b", "c")}, `[{"":a},{"":2},{b:c}]`, CompoundKind},
		{[]any{NewCompound(), NewCompound().Put("b", "c")}, `[{},{b:c}]`, CompoundKind},
	} {
		want, err := Parse(x.want)
		if err != nil {
			t.Fatal(err)
		}
		was := append([]any(nil), x.items...)
		l := Pack(x.items)
		if l.Kind != x.kind || !Equal(l, want) {
			t.Errorf("got %s of kind %v, want %s of kind %v", Format(l), l.Kind, x.want, x.kind)
		}
		for i, v := range l.Items {
			if !Equal(Unwrap(v), was[i]) {
				t.Errorf("%s does not give %s back", Format(v), Format(was[i]))
			}
		}
	}
}

func TestCompounds(t *testing.T) {
	a, b := NewCompound().Put("a", "1"), NewCompound()
	if got := Compounds(NewList(CompoundKind, a, b)); len(got) != 2 || got[0] != a || got[1] != b {
		t.Errorf("got %v", got)
	}
	for _, v := range []any{nil, a, &List{}, NewList(String, "x"), []int32{1}} {
		if got := Compounds(v); got != nil {
			t.Errorf("%v has %v", v, got)
		}
	}
}

func TestInOrder(t *testing.T) {
	inner := NewCompound().Put("y", int32(1)).Put("x", "2")
	c := NewCompound().Put("c", NewList(CompoundKind, inner)).Put("a", inner).Put("b", int8(1))
	if got, want := Format(InOrder(c)), Format(NewCompound().Put("a", NewCompound().Put("x", "2").Put("y", int32(1))).Put("b", int8(1)).
		Put("c", NewList(CompoundKind, NewCompound().Put("x", "2").Put("y", int32(1))))); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if name, _ := c.At(0); name != "c" {
		t.Error("the original has changed")
	}
}
