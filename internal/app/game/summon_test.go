package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestSummonedArms(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		for _, w := range []struct {
			name  key.Key
			data  string
			armed bool
		}{{"skeleton", "", true}, {"stray", " {}", false}, {"bogged", " {Silent:1b}", false}} {
			r.must("summon " + string(w.name) + " ~ ~ ~" + w.data)
			if armed := r.being(w.name).Logic.(*entities.Mob).Gear[entities.MainHand].Count > 0; armed != w.armed {
				t.Errorf("summon %s%s: armed %v", w.name, w.data, armed)
			}
		}
	})
}
