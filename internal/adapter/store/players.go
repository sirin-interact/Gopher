package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// Players implements port.PlayerStore.
type Players struct {
	level    *Level
	dir      string
	stats    string // folder of the statistics
	version  int32
	worlds   *worldIDs
	names    *NameCache
	upgrader port.Upgrader
	log      log.Logger
	frozen   bool           // only statistics and advancements are written
	locks    [64]sync.Mutex // by player
}

var _ port.PlayerStore = (*Players)(nil)

// Players returns the players of an open level. names may be nil.
func (l *Level) Players(names *NameCache) *Players {
	l.mu.Lock()
	defer l.mu.Unlock()
	return &Players{level: l, dir: l.layout.players("data"), stats: l.layout.players("stats"), version: l.version, worlds: &l.ids, names: names, upgrader: l.o.Upgrader, log: l.o.Log}
}

// WithData returns the same players. Without write their inventories, places and the like are only read.
func (p *Players) WithData(write bool) *Players {
	p.frozen = !write
	return p
}

func (p *Players) file(id [16]byte) string {
	return filepath.Join(p.dir, entity.UUID(id).String()+".dat")
}

func (p *Players) statsFile(id [16]byte) string {
	return filepath.Join(p.stats, entity.UUID(id).String()+".json")
}

// lock returns a function to call when the file of the player is no longer in use.
func (p *Players) lock(id [16]byte) (unlock func(), err error) {
	p.level.inUse.RLock()
	if !p.level.open {
		p.level.inUse.RUnlock()
		return nil, ErrClosed
	}
	mu := &p.locks[id[15]%64]
	mu.Lock()
	return func() {
		mu.Unlock()
		p.level.inUse.RUnlock()
	}, nil
}

// Load returns nil when the player is new, and the save before when the last one is damaged. Statistics outlive the rest, because owners
// delete that to give everybody an empty inventory.
func (p *Players) Load(ctx context.Context, id [16]byte) (*nbt.Compound, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, saved, err := p.read(id)
	if err != nil || data == nil && len(saved) == 0 {
		return nil, err
	}
	if data == nil {
		stats, err := p.parseStats(ctx, id, saved)
		if err != nil {
			return nil, fmt.Errorf("statistics of player %s: %w", entity.UUID(id).String(), err)
		}
		if stats == nil {
			return nil, nil
		}
		return nbt.NewCompound().Put(savedStats, stats), nil
	}
	if data, err = UpgradePlayer(ctx, p.upgrader, data, p.version); err != nil {
		return nil, fmt.Errorf("player %s: %w", entity.UUID(id).String(), err)
	}
	if stats, err := p.parseStats(ctx, id, saved); err != nil {
		return nil, fmt.Errorf("statistics of player %s: %w", entity.UUID(id).String(), err)
	} else if stats != nil {
		data.Put(savedStats, stats)
	}
	most, _ := data.Int64("WorldUUIDMost")
	least, _ := data.Int64("WorldUUIDLeast")
	id = whole(most, least)
	name, _ := data.String("Dimension")
	if own, ok := p.worlds.id(key.Key(name)); ok && own == id {
		return data, nil // copied worlds have the same id
	}
	if dim, ok := p.worlds.dimension(id); ok {
		data.Put("Dimension", string(dim)) // Paper goes by the id as well
	}
	return data, nil
}

func (p *Players) read(id [16]byte) (data *nbt.Compound, stats []byte, err error) {
	unlock, err := p.lock(id)
	if err != nil {
		return nil, nil, err
	}
	defer unlock()
	data, err = readOrRestore(p.file(id), "", p.log)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, p.readStats(id), nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("player %s: %w", entity.UUID(id).String(), err)
	}
	return data, p.readStats(id), nil
}

// UpgradePlayer returns the data of a player in the form of a data version. That of the same version stays as it is.
func UpgradePlayer(ctx context.Context, upgrader port.Upgrader, data *nbt.Compound, version int32) (*nbt.Compound, error) {
	from, ok := data.Int32("DataVersion")
	if !ok {
		from = -1
	}
	if from == version {
		return data, nil
	}
	if from > version || upgrader == nil {
		return nil, &VersionError{Have: from, Want: version}
	}
	raw, err := upgrader.Player(ctx, from, nbt.Encode(nil, "", data))
	if err != nil {
		return nil, fmt.Errorf("upgrade from data version %d: %w", from, err)
	}
	_, data, err = nbt.Decode(raw)
	if err != nil {
		return nil, fmt.Errorf("upgrade from data version %d: %w", from, err)
	}
	dropLegacy(data)
	if vehicle, ok := data.Compound("RootVehicle"); ok {
		if entity, ok := vehicle.Compound("Entity"); ok {
			dropLegacy(entity)
		}
	}
	return data.Put("DataVersion", version), nil
}

// dropLegacy removes what Mojang's upgrade leaves behind next to the new form.
func dropLegacy(entity *nbt.Compound) {
	for _, name := range [...]string{"ArmorItems", "HandItems", "Attributes"} {
		entity.Delete(name)
	}
	riders, _ := entity.List("Passengers")
	for i := range riders.Len() {
		if rider, ok := riders.Items[i].(*nbt.Compound); ok {
			dropLegacy(rider)
		}
	}
}

// Save returns when the data is on the device. The save before is kept.
func (p *Players) Save(ctx context.Context, id [16]byte, data *nbt.Compound) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	out := data.Copy()
	stats, counted := out.Compound(savedStats)
	out.Delete(savedStats)
	out.Put("DataVersion", p.version)
	dim, _ := data.String("Dimension")
	if id, ok := p.worlds.id(key.Key(dim)); ok {
		most, least := halves(id)
		out.Put("WorldUUIDMost", most).Put("WorldUUIDLeast", least)
	} else {
		out.Delete("WorldUUIDMost")
		out.Delete("WorldUUIDLeast")
	}
	unlock, err := p.lock(id)
	if err != nil {
		return err
	}
	defer unlock()
	if !p.frozen {
		if err := writeNBT(p.file(id), p.file(id)+"_old", out); err != nil {
			return fmt.Errorf("save player %s: %w", entity.UUID(id).String(), err)
		}
	}
	if counted {
		return p.writeStats(id, stats)
	}
	return nil
}

// LastName returns the name under which a player came last, or nothing when that is forgotten.
func (p *Players) LastName(id [16]byte) string { return p.names.Last(id) }

// Names returns all known players, some without a name. It opens the files of those who are not cached and can take seconds.
func (p *Players) Names(ctx context.Context) (map[[16]byte]string, error) {
	names := p.names.All()
	files, err := os.ReadDir(p.dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		text, isData := strings.CutSuffix(f.Name(), ".dat")
		id, ok := ParseUUID(text)
		if _, known := names[id]; !isData || !ok || known {
			continue
		}
		names[id] = ""
		if content, err := os.ReadFile(filepath.Join(p.dir, f.Name())); err == nil {
			if data, err := parseNBT(content); err == nil {
				bukkit, _ := data.Compound("bukkit")
				names[id], _ = bukkit.String("lastKnownName")
			}
		}
	}
	return names, nil
}
