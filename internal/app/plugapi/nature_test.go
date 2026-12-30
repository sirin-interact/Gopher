package plugapi

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
)

type ending struct {
	Nature
	err error
}

func (e ending) Fix(context.Context, port.OldKind, int32, []byte) ([]byte, error) { return nil, e.err }

// TestWorkGivenUpAtTheEnd has a plugin wait for Minecraft's code while the server stops, which is no failure that belongs into the log.
func TestWorkGivenUpAtTheEnd(t *testing.T) {
	r := newRig(t)
	for err, gone := range map[error]bool{fmt.Errorf("closed: %w", port.ErrStops): true, errors.New("no memory"): false} {
		r.api.game.Nature = ending{err: err}
		if _, got := r.api.fix(t.Context(), 0, 1631, nil); got == nil || errors.Is(got, ErrGone) != gone {
			t.Errorf("%v became %v", err, got)
		}
	}
}
