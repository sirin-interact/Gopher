package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestPluginsChooseWhereWaysLead(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		if err := core.EntitySetMeta(cow, "passage", nbt.NewCompound().PutBool("closed", true)); err != nil {
			t.Error(err)
		}
		if err := core.EntitySetMeta(cow, "passage", nbt.NewCompound().PutBool("floats", false)); err != nil {
			t.Error(err)
		}
		if v, err := core.EntityMeta(cow, "passage"); err != nil || nbt.Format(v) != "{closed:1b,open:1b,floats:0b}" {
			t.Errorf("it may go %v, %v", nbt.Format(v), err)
		}
	})
}
