package bind

import (
	"reflect"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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
