package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// savedStats is the key under which the statistics of a player travel with the rest of the data. They have a file of their own.
const savedStats = "stats"

type statsFile struct {
	Stats   map[string]map[string]int64 `json:"stats"`
	Version int32                       `json:"DataVersion"`
}

// readStats returns nil when there are none. Damaged ones do not keep the player out.
func (p *Players) readStats(id [16]byte) *nbt.Compound {
	name := p.statsFile(id)
	content, err := readFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var f statsFile
	if err == nil {
		if err = json.Unmarshal(content, &f); err != nil {
			err = errors.Join(err, keepCorrupted(name, content))
		}
	}
	if err != nil {
		p.log.Warnf("The statistics of player %s start again: %v", FormatUUID(id), err)
		return nil
	}
	stats := nbt.NewCompound()
	for kind, counts := range f.Stats {
		c := nbt.NewCompound()
		for name, n := range counts {
			c.Put(name, int32(min(max(n, math.MinInt32), math.MaxInt32)))
		}
		stats.Put(kind, c)
	}
	return stats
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
		return fmt.Errorf("save the statistics of player %s: %w", FormatUUID(id), err)
	}
	return nil
}
