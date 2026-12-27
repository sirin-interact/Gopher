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
