package msg

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func table() *Table {
	return NewTable(&registry.Data{
		States: make([]registry.StateInfo, 10),
		Items:  make([]registry.Item, 5),
		Reg: map[key.Key]*registry.Registry{
			key.MC("data_component_type"): {Keys: []key.Key{key.MC("glint"), key.MC("damage"), key.MC("unbreakable")}},
		},
	})
}

func read[T any](t *testing.T, b []byte, f func(*Reader) T) (T, error) {
	t.Helper()
	released := 0
	r := &Reader{Table: table()}
	r.Reset(b, func() { released++ })
	v := f(r)
	err := r.End()
	r.End()
	if released != 1 {
		t.Errorf("released %d times", released)
	}
	return v, err
}

func TestScalars(t *testing.T) {
	w := &Writer{}
	w.Bool(true)
	w.U8(200)
	w.I8(-3)
	w.U16(60000)
	w.I16(-2)
	w.U32(4e9)
	w.I32(math.MinInt32)
	w.I64(math.MinInt64)
	w.F32(1.5)
	w.F64(math.Inf(-1))
	w.Str("한글")
	w.Bytes([]byte{1, 2})
	w.UUID([16]byte{1, 15: 2})
	w.Pos(geom.BlockPos{X: 1, Y: -2, Z: 3})
	w.Vec(geom.Vec3{X: 1, Y: -2, Z: 3})
	w.State(9)
	w.Text(text.Plain("hi"))
	_, err := read(t, w.B, func(r *Reader) bool {
		for i, ok := range []bool{
			r.Bool(), r.U8() == 200, r.I8() == -3, r.U16() == 60000, r.I16() == -2, r.U32() == 4e9, r.I32() == math.MinInt32,
			r.I64() == math.MinInt64, r.F32() == 1.5, r.F64() == math.Inf(-1), r.Str() == "한글", string(r.Bytes()) == "\x01\x02",
			r.UUID() == [16]byte{1, 15: 2}, r.Pos() == geom.BlockPos{X: 1, Y: -2, Z: 3}, r.Vec() == geom.Vec3{X: 1, Y: -2, Z: 3},
			r.State() == 9, r.Text() == text.Plain("hi"),
		} {
			if !ok {
				t.Errorf("value %d is wrong", i)
			}
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestItems(t *testing.T) {
	full := item.Stack{Item: 4, Count: 64, Patch: &item.Patch{
		Set: []item.Value{
			{Type: 0, Data: true}, {Type: 1, Data: item.Opaque{1, 2, 3}}, {Type: 2, Data: item.Unit{}},
		},
	}}
	tab := table()
	tab.Component = func(id registry.ID, disk any) any {
		switch id {
		case 0:
			return disk.(int8) != 0
		case 2:
			return item.Unit{}
		}
		return disk
	}
	w := &Writer{Table: tab}
	w.Item(full)
	r := &Reader{Table: tab}
	r.Reset(w.B, nil)
	if got := r.Item(); r.End() != nil || !reflect.DeepEqual(got, full) {
		t.Fatalf("%+v", got)
	}

	w.Reset()
	removed := item.Stack{Item: 1, Count: 1, Patch: &item.Patch{Removed: []registry.ID{0, 2}}}
	w.Item(removed)
	if got, err := read(t, w.B, (*Reader).Item); err != nil || !reflect.DeepEqual(got, removed) {
		t.Fatalf("%+v %v", got, err)
	}
	w.Reset()
	w.Item(item.Stack{Item: 3})
	if got, err := read(t, w.B, (*Reader).Item); err != nil || got != (item.Stack{}) {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestPublishedRegistryLimits(t *testing.T) {
	shared := table()
	main, async := Reader{Table: shared}, Reader{Table: shared}
	check := func(state registry.State, id registry.ID, want error) {
		t.Helper()
		w := Writer{Table: shared}
		w.State(state)
		main.Reset(w.B, nil)
		if got, err := main.State(), main.End(); err != want || err == nil && got != state {
			t.Errorf("read state %d as %d, got %v, want %v", state, got, err, want)
		}
		w.Reset()
		w.Item(item.Stack{Item: id, Count: 2})
		async.Reset(w.B, nil)
		if got, err := async.Item(), async.End(); err != want || err == nil && (got.Item != id || got.Count != 2) {
			t.Errorf("read item %d as %v, got %v, want %v", id, got, err, want)
		}
	}
	check(10, 5, ErrInvalid)
	shared.Limits(&registry.Data{States: make([]registry.StateInfo, 13), Items: make([]registry.Item, 7)})
	check(10, 5, nil)
	check(12, 6, nil)
	check(13, 7, ErrInvalid)
}

func TestInvalidAndMalformed(t *testing.T) {
	stack := func(id, count int32, patch any) []byte {
		w := &Writer{}
		w.I32(id)
		w.I32(count)
		w.NBT(patch)
		return w.B
	}
	for _, c := range []struct {
		name string
		b    []byte
		f    func(*Reader) any
		want error
	}{
		{"item beyond the registry", stack(5, 1, nil), func(r *Reader) any { return r.Item() }, ErrInvalid},
		{"negative item", stack(-2, 1, nil), func(r *Reader) any { return r.Item() }, ErrInvalid},
		{"negative count", stack(1, -1, nil), func(r *Reader) any { return r.Item() }, ErrInvalid},
		{"unknown component", stack(1, 1, nbt.NewCompound().Put("a:b", int32(1))), func(r *Reader) any { return r.Item() }, ErrInvalid},
		{"component without name", stack(1, 1, nbt.NewCompound().Put("", int32(1))), func(r *Reader) any { return r.Item() }, ErrInvalid},
		{"opaque component without bytes", stack(1, 1, nbt.NewCompound().Put("#minecraft:glint", int32(1))), func(r *Reader) any { return r.Item() }, ErrInvalid},
		{"patch that is no compound", stack(1, 1, "x"), func(r *Reader) any { return r.Item() }, ErrMalformed},
		{"state beyond the registry", []byte{10, 0, 0, 0}, func(r *Reader) any { return r.State() }, ErrInvalid},
		{"invalid, then short", []byte{10, 0, 0, 0}, func(r *Reader) any { return []any{r.State(), r.U8()} }, ErrMalformed},
		{"bool of two", []byte{2}, func(r *Reader) any { return r.Bool() }, ErrMalformed},
		{"broken UTF-8", []byte{1, 0, 0, 0, 0xff}, func(r *Reader) any { return r.Str() }, ErrMalformed},
		{"text that is a number", []byte{2, 0, 0, 0, 1, 5}, func(r *Reader) any { return r.Text() }, ErrMalformed},
		{"rest behind NBT", []byte{3, 0, 0, 0, 1, 5, 5}, func(r *Reader) any { return r.NBT() }, ErrMalformed},
		{"huge list", []byte{0xff, 0xff, 0xff, 0xff}, func(r *Reader) any { return r.Count(1 << 20) }, ErrMalformed},
		{"unread bytes", []byte{1, 2}, func(r *Reader) any { return r.U8() }, ErrMalformed},
		{"mask with other bits", []byte{4, 0, 0, 0}, func(r *Reader) any { return r.Mask(3) }, ErrMalformed},
	} {
		if _, err := read(t, c.b, c.f); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, not %v", c.name, err, c.want)
		}
	}
}

func TestRepeatedText(t *testing.T) {
	var r Reader
	r.ReuseText()
	w := &Writer{}
	w.Text(text.Text{Value: nbt.NewCompound().Put("text", "hello")})
	wire := w.B
	r.Reset(wire, nil)
	first := r.Text()
	if err := r.End(); err != nil {
		t.Fatal(err)
	}
	if n := testing.AllocsPerRun(1000, func() {
		r.Reset(wire, nil)
		if r.Text() != first || r.End() != nil {
			t.Fatal("another component for the same bytes")
		}
	}); n != 0 {
		t.Fatalf("%v allocations for repeated text", n)
	}

	// An NBT field with identical bytes still belongs to its caller.
	r.Reset(wire, nil)
	r.NBT().(*nbt.Compound).Put("text", "other")
	if err := r.End(); err != nil {
		t.Fatal(err)
	}
	// The ring may be overwritten as soon as the call ends.
	w.Reset()
	w.Text(text.Text{Value: nbt.NewCompound().Put("text", "there")})
	r.Reset(w.B, func() { clear(w.B) })
	next := r.Text()
	if err := r.End(); err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Value.(*nbt.Compound).String("text"); got != "hello" {
		t.Errorf("first text changed to %q", got)
	}
	if got, _ := next.Value.(*nbt.Compound).String("text"); got != "there" {
		t.Errorf("second text is %q", got)
	}
	w.Reset()
	w.Text(text.Text{Value: nbt.NewCompound().Put("text", "there")})
	same := w.B
	r.Reset(same, nil)
	if r.Text() != next || r.End() != nil {
		t.Fatal("the reader retained the released bytes")
	}
	w.Reset()
	w.Text(text.Text{Value: nbt.NewCompound().Put("text", "hello")})
	w.Bool(true)
	r.Reset(w.B, nil)
	if r.Text() != first || !r.Bool() || r.End() != nil {
		t.Fatal("lost the component or its following flag")
	}
	for _, b := range [][]byte{w.B, {2, 0, 0, 0, 1, 5}, {2, 0, 0, 0, 8}, {3, 0, 0, 0, 8, 0, 1}} {
		for range 2 {
			r.Reset(b, nil)
			r.Text()
			if !errors.Is(r.End(), ErrMalformed) {
				t.Errorf("accepted %x as text", b)
			}
		}
	}
}

func TestTextLimits(t *testing.T) {
	var r Reader
	w := &Writer{}
	check := func(value any) {
		t.Helper()
		w.Reset()
		w.NBT(value)
		r.Reset(w.B, nil)
		got := r.Text()
		if err := r.End(); err != nil || !reflect.DeepEqual(got.Value, value) {
			t.Fatalf("got %v, %v for %v", got, err, value)
		}
	}
	check("한글")
	if r.texts != nil {
		t.Fatal("a regular reader retained text")
	}
	r.ReuseText()
	check(nil)
	check(string(make([]byte, 300)))
	if len(r.texts) != 0 {
		t.Fatal("kept a missing or large component")
	}
	for i := range 2*maxTexts + 1 {
		check(nbt.NewCompound().Put("i", int32(i)))
		if len(r.texts) > maxTexts {
			t.Fatal("too many components retained")
		}
	}
}

func TestWriterDoesNotAllocate(t *testing.T) {
	w := &Writer{Table: table()}
	stack := item.Stack{Item: 4, Count: 64, Patch: &item.Patch{Set: []item.Value{{Type: 1, Data: int32(5)}}, Removed: []registry.ID{0}}}
	message := text.Text{Value: nbt.NewCompound().Put("text", "hello")}
	if n := testing.AllocsPerRun(1000, func() {
		w.Reset()
		w.Item(stack)
		w.Text(message)
		w.Str("abc")
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}
