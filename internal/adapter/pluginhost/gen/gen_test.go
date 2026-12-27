package gen

import (
	"errors"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/msg"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func table() *msg.Table {
	return msg.NewTable(&registry.Data{
		States: make([]registry.StateInfo, 100),
		Items:  make([]registry.Item, 100),
		Reg:    map[key.Key]*registry.Registry{key.MC("data_component_type"): {Keys: []key.Key{key.MC("damage")}}},
	})
}

// FuzzOp feeds arbitrary bytes to every op. A malformed message must not reach the core.
func FuzzOp(f *testing.F) {
	w := &msg.Writer{Table: table()}
	w.I32(1)
	w.NBT(nbt.NewCompound().Put("text", "hello"))
	w.Bool(true)
	f.Add(uint16(122), w.B)
	f.Add(uint16(110), make([]byte, 16))
	f.Add(uint16(252), []byte{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 7, 0, 0, 0, 10, 1, 0, 1, 'x', 5, 0})
	res := &msg.Writer{Table: w.Table}
	args := &msg.Reader{Table: w.Table}
	f.Fuzz(func(t *testing.T, number uint16, b []byte) {
		op := FindOp(number % uint16(len(ops)))
		if op == nil {
			return
		}
		args.Reset(b, nil)
		err := op.Run(plugapi.Unsupported{}, args, res)
		if !errors.Is(err, plugapi.ErrUnsupported) && !errors.Is(err, msg.ErrMalformed) && !errors.Is(err, msg.ErrInvalid) {
			t.Fatalf("%s: %v", op.Name, err)
		}
	})
}

func FuzzAnswer(f *testing.F) {
	f.Add([]byte{0, 0, 0, 0})
	f.Add([]byte{1, 0, 0, 128, 5, 0, 0, 0})
	args := &msg.Reader{Table: table()}
	f.Fuzz(func(t *testing.T, b []byte) {
		for _, e := range []event.Event{
			&event.BlockBreak{}, &event.PlayerDeath{}, &event.AsyncChat{}, &event.StructureGrow{}, &event.AsyncPlayerPreLogin{}, &event.EntityExplode{},
		} {
			args.Reset(b, nil)
			err := FindEvent(e.Kind()).ReadAnswer(args, e)
			if err != nil && !errors.Is(err, msg.ErrMalformed) && !errors.Is(err, msg.ErrInvalid) {
				t.Fatal(err)
			}
		}
	})
}

func TestLookupsRejectUnknownNumbers(t *testing.T) {
	for _, n := range []uint16{0, 1, 99, 105, 65535} {
		if FindOp(n) != nil {
			t.Errorf("op %d", n)
		}
	}
	for _, n := range []event.Kind{0, 11, 2047, 65535} {
		if FindEvent(n) != nil {
			t.Errorf("event %d", n)
		}
	}
	if FindEvent(event.KindBlockBreak).Write(&msg.Writer{}, &event.BlockPlace{}) == nil {
		t.Error("an event of another type was accepted")
	}
}
