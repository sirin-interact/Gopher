package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

// savedStats is the key under which the statistics of a player travel with the rest of the data. They have a file of their own.
const savedStats = "stats"

type statsFile struct {
	Stats   map[string]map[string]int64 `json:"stats"`
	Version int32                       `json:"DataVersion"`
}

// oldestStats is the version of files that do not name one. Up to Minecraft 1.12 they also had another form.
const oldestStats = 1343

// statsUpgrader is what an upgrader can do besides, because statistics are no NBT.
type statsUpgrader interface {
	Statistics(ctx context.Context, from int32, data []byte) ([]byte, error)
}

// readStats returns nil when there are none.
func (p *Players) readStats(id [16]byte) []byte {
	content, err := filesys.Read(p.statsFile(id))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		p.log.Warnf("The statistics of player %s start again: %v", entity.UUID(id).String(), err)
	}
	return content
}

// parseStats keeps no player out. It copies a file that it cannot use as a whole, because the next save replaces that.
func (p *Players) parseStats(ctx context.Context, id [16]byte, content []byte) (*nbt.Compound, error) {
	if len(content) == 0 {
		return nil, nil
	}
	f := statsFile{Version: oldestStats}
	err := json.Unmarshal(content, &f)
	if err == nil && f.Version < p.version {
		var current statsFile
		if current, err = p.upgradeStats(ctx, f.Version, content); err == nil {
			f = current
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		if err := keepCorrupted(p.statsFile(id), content); err != nil {
			return nil, err
		}
		p.log.Warnf("Some statistics of player %s start again, a copy of them is next to their file: %v", entity.UUID(id).String(), err)
	}
	if f.Stats == nil {
		return nil, nil
	}
	stats := nbt.NewCompound()
	for kind, counts := range f.Stats {
		c := nbt.NewCompound()
		for name, n := range counts {
			c.Put(name, int32(min(max(n, math.MinInt32), math.MaxInt32)))
		}
		stats.Put(kind, c)
	}
	return stats, nil
}

func (p *Players) upgradeStats(ctx context.Context, from int32, content []byte) (f statsFile, err error) {
	upgrader, ok := p.upgrader.(statsUpgrader)
	if !ok {
		return f, &VersionError{Have: from, Want: p.version}
	}
	if content, err = upgrader.Statistics(ctx, from, content); err == nil {
		err = json.Unmarshal(content, &f)
	}
	return f, err
}

func (p *Players) writeStats(id [16]byte, stats *nbt.Compound) error {
	f := statsFile{Stats: map[string]map[string]int64{}, Version: p.version}
	for kind, v := range stats.All() {
		counts, _ := v.(*nbt.Compound)
		of := map[string]int64{}
		for name := range counts.All() {
			of[name], _ = counts.Int64(name)
		}
		f.Stats[kind] = of
	}
	content, err := json.Marshal(f)
	if err == nil {
		err = replaceFile(p.statsFile(id), "", content)
	}
	if err != nil {
		return fmt.Errorf("save the statistics of player %s: %w", entity.UUID(id).String(), err)
	}
	return nil
}
