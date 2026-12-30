package bind

import (
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

type ear struct{ heard []out.Message }

func (e *ear) Send(m out.Message) { e.heard = append(e.heard, m) }

// Changes of blocks travel at the end of the tick, but clients only write on signs that they know.
func TestClientKnowsTheSignItWritesOn(t *testing.T) {
	e, at := &ear{}, geom.BlockPos{X: 1, Y: 2, Z: 3}
	(&Screens{}).Open(&entities.Player{Client: e}, blocks.Place{Pos: at, State: 5}, blocks.Window{Kind: blocks.SignText, Front: true})
	want := []out.Message{&out.BlockChange{Pos: at, State: 5}, &out.OpenSign{Pos: at, Front: true}}
	if !reflect.DeepEqual(e.heard, want) {
		t.Errorf("the client hears %+v", e.heard)
	}
}

// Both halves of a double chest are one container, whichever of them is locked.
func TestLockedDoubleChest(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		left, right := at, block.Next(at, geom.East)
		s.blocks.Set(s.level, left, s.state("chest[type=left]"), false)
		s.blocks.Set(s.level, right, s.state("chest[type=right]"), false)
		lock := nbt.NewCompound().Put("items", "minecraft:stick")
		whole := nbt.NewCompound().Put("translate", "container.chestDouble")
		for _, c := range []struct {
			locked []geom.BlockPos
			names  map[geom.BlockPos]string
			want   any
		}{
			{[]geom.BlockPos{left, right}, nil, whole},
			{[]geom.BlockPos{left}, nil, whole},
			{[]geom.BlockPos{right}, nil, whole},
			{[]geom.BlockPos{right}, map[geom.BlockPos]string{left: "One"}, "One"},
			{[]geom.BlockPos{left, right}, map[geom.BlockPos]string{left: "One", right: "Two"}, "Two"},
		} {
			for _, p := range []geom.BlockPos{left, right} {
				data := nbt.NewCompound()
				if slices.Contains(c.locked, p) {
					data.Put("lock", lock)
				}
				if name := c.names[p]; name != "" {
					data.Put("CustomName", name)
				}
				s.blocks.SetEntityData(s.level, p, data)
			}
			for _, p := range []geom.BlockPos{left, right} {
				s.hall.near, s.hall.heard = nil, nil
				s.click(p)
				if len(s.hall.near) != 1 || len(s.hall.heard) == 0 || s.screen.Window().Kind != "" {
					t.Fatalf("%+v, click on %v: %+v is played, the window %q is open", c, p, s.hall.near, s.screen.Window().Kind)
				}
				want := geom.Vec3{X: float64(right.X), Y: float64(at.Y) + 0.5, Z: float64(at.Z) + 0.5}
				if x, _ := s.hall.near[0].(out.Sound); x.Name != "minecraft:block.chest.locked" || x.At != want || x.Seed == 0 {
					t.Errorf("%+v, click on %v: %+v is played, not any variant at %v", c, p, x, want)
				}
				told := command.Translate("container.isLocked", text.Text{Value: c.want})
				if x, _ := s.hall.heard[0].(*out.SystemChat); x == nil || !x.ActionBar || !reflect.DeepEqual(x.Text, told) {
					t.Errorf("%+v, click on %v: %+v is sent, not %+v", c, p, s.hall.heard[0], told)
				}
			}
		}
	})
}
