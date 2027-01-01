package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const (
	regionSide   = 32      // chunks
	convertedOne = 128     // chunks that are in memory at once
	convertRoom  = 1 << 30 // for these
	convertWord  = 10 * time.Second

	hopeless      = 16 // failures without a success, after which the reason is not in the chunks
	namedFailures = 5
)

// converter brings all chunks of a world into the form of this version before anybody plays there.
type converter struct {
	chunks *anvil.Store
	states *world.States
	folder func(*world.Dimension) string
	log    log.Logger

	fresh bool // light and height maps are computed anew, for all chunks
	tidy  bool // the files are written anew

	failed int
}

// converter returns nil when the owner did not ask for one.
func (s *site) converter(f *archive) (*converter, error) {
	if !s.line.ConvertAll && !s.line.Rewrite {
		if s.line.EraseCache {
			s.log.Warnf("--eraseCache does nothing without --forceUpgrade")
		}
		return nil, nil
	}
	states, err := world.NewStates(s.data)
	if err != nil {
		return nil, err
	}
	return &converter{
		chunks: f.chunks, states: states, folder: func(d *world.Dimension) string { return f.level.Folder(d.Key) }, log: s.log, fresh: s.line.EraseCache, tidy: s.line.Rewrite,
	}, nil
}

func (c *converter) convert(ctx context.Context, dims []*world.Dimension) error {
	type file struct {
		dim *world.Dimension
		at  [2]int32
	}
	arena, err := offheap.New[world.Class, world.Ref](convertRoom, nil)
	if err != nil {
		return err
	}
	defer arena.Close()
	var files []file
	for _, d := range dims {
		own := *d // the server binds its own to other memory
		if err := own.Bind(arena, c.states); err != nil {
			return err
		}
		for more := true; more; { // what a server has left that was killed, or the files would not be those to which it belongs
			if more, err = c.chunks.Return(ctx, d, 0); err != nil {
				return err
			}
		}
		found, err := anvil.RegionFiles(filepath.Join(c.folder(d), "region"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for at := range found {
			files = append(files, file{&own, at})
		}
	}
	if len(files) == 0 {
		return nil
	}
	c.log.Infof("Converting all chunks in %d region files. The server starts after that", len(files))
	began, last, changed := time.Now(), time.Now(), 0
	for i, f := range files {
		n, err := c.region(ctx, f.dim, f.at, arena.Reclaim)
		if err != nil {
			return fmt.Errorf("convert the chunks of %s: %w", f.dim.Key, err)
		}
		if changed += n; time.Since(last) > convertWord {
			last = time.Now()
			c.log.Infof("Converting chunks: %d %%", (i+1)*100/len(files))
		}
	}
	for _, d := range dims {
		if err := c.chunks.Sync(ctx, d); err != nil {
			return err
		}
	}
	c.log.Infof("Converted %d chunks in %.0f seconds", changed, time.Since(began).Seconds())
	if c.tidy {
		return c.tidyUp(dims)
	}
	return nil
}

// region returns how many chunks of a region file have changed. Those that cannot be read stay as they are.
func (c *converter) region(ctx context.Context, d *world.Dimension, at [2]int32, reclaim func()) (changed int, err error) {
	for from := 0; from < regionSide*regionSide; from += convertedOne {
		var mu sync.Mutex
		var images []*world.Image
		var problems []error
		_ = work.Each(ctx, c.chunks.Parallel(), convertedOne, func(i int) error {
			n := int32(from + i)
			im, err := c.chunk(ctx, d, geom.ChunkPos{X: at[0]*regionSide + n%regionSide, Z: at[1]*regionSide + n/regionSide})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				problems = append(problems, err)
			} else if im != nil {
				images = append(images, im)
			}
			return nil
		})
		if ctx.Err() != nil {
			return changed, ctx.Err()
		}
		if len(problems) > 0 && len(images) == 0 && len(problems) >= hopeless {
			return changed, problems[0]
		}
		for i, problem := range problems {
			if c.failed++; c.failed <= namedFailures {
				c.log.Warnf("A chunk stays as it is: %v", problem)
			} else if c.failed == namedFailures+1 {
				c.log.Warnf("More chunks stay as they are, first %v", problems[i])
			}
		}
		if err := c.chunks.Save(ctx, images); err != nil {
			return changed, err
		}
		changed += len(images)
		reclaim()
	}
	return changed, nil
}

// chunk returns nil when there is nothing to do.
func (c *converter) chunk(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Image, error) {
	column, entities, later, err := c.chunks.Begin(ctx, d, p)
	if err == nil && later != nil {
		if err = later.Wait(ctx); err == nil {
			column, entities, err = later.Finish()
		}
	}
	if err != nil || column == nil {
		return nil, err
	}
	defer column.Release()
	if column.Status != world.Full || later == nil && !c.fresh {
		return nil, nil
	}
	if c.fresh {
		column.LightValid = false
		column.BuildHeights()
	}
	return c.chunks.Freeze(column, entities), nil
}

func (c *converter) tidyUp(dims []*world.Dimension) error {
	var saved int64
	for _, d := range dims {
		for _, kind := range []string{"region", "entities", "poi"} {
			folder := filepath.Join(c.folder(d), kind)
			files, err := anvil.RegionFiles(folder)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			for _, name := range files {
				n, err := anvil.Tidy(filepath.Join(folder, name))
				if err != nil {
					c.log.Warnf("%v", err)
				}
				saved += n
			}
		}
	}
	c.log.Infof("The region files are %d MB smaller", saved>>20)
	return nil
}
