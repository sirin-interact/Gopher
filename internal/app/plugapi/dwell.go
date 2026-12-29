package plugapi

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func (o ops) ChunkLived(w, x, z int32) (int64, error) {
	l, c, err := o.api.chunk(w, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		return 0, err
	}
	return o.api.game.Entities.Lived(l, c), nil
}

func (o ops) ChunkSetLived(w, x, z int32, ticks int64) error {
	if ticks < 0 {
		return fmt.Errorf("%w: nobody spends %d ticks in a chunk", ErrArgument, ticks)
	}
	_, c, err := o.api.chunk(w, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		return err
	}
	if c.Status != world.Full {
		return unfinished(c)
	}
	c.Dirty = c.Dirty || c.Inhabited != ticks
	c.Inhabited = ticks
	return nil
}

func (o ops) ChunkSlimes(w, x, z int32) (bool, error) {
	l, err := o.api.level(w)
	if err != nil {
		return false, err
	}
	return o.api.game.Entities.Slimes(l, geom.ChunkPos{X: x, Z: z}), nil
}

func (o ops) WorldRefills(w int32) (Refills, error) {
	l, err := o.api.level(w)
	if err != nil {
		return Refills{}, err
	}
	how := &o.api.game.Entities.Decided(l).Refills
	return Refills{On: how.On, Again: how.Again, After: how.AgainAfter}, nil
}

func (t pluginThread) ChunkLived(w, x, z int32) (int64, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x, Z: z}) {
		return 0, t.retry
	}
	return t.ops.ChunkLived(w, x, z)
}

func (d detached) ChunkLived(w, x, z int32) (ticks int64, err error) {
	err = d.read(w, geom.ChunkPos{X: x, Z: z}, true, func(c *world.Column) { ticks = c.Inhabited })
	return ticks, err
}
