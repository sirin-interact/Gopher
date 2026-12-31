package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

// savedAdvancements is the key under which the advancements of a player travel with the rest of the data.
const savedAdvancements = "advancements"

// Advancements is a store of players that keeps their advancements in files of their own, like vanilla.
type Advancements struct {
	*Players
	write bool
}

var _ port.PlayerStore = (*Advancements)(nil)

// WithAdvancements returns the same players with their advancements. Without write the files are only read.
func (p *Players) WithAdvancements(write bool) *Advancements {
	return &Advancements{Players: p, write: write}
}

func (a *Advancements) advancementsFile(id [16]byte) string {
	return filepath.Join(filepath.Dir(a.dir), "advancements", entity.UUID(id).String()+".json")
}

// Load works like that of Players. A damaged file does not keep the player out, one that the system cannot read does.
func (a *Advancements) Load(ctx context.Context, id [16]byte) (*nbt.Compound, error) {
	data, err := a.Players.Load(ctx, id)
	if err != nil {
		return nil, err
	}
	earned, err := a.readAdvancements(id)
	if err != nil {
		return nil, fmt.Errorf("advancements of player %s: %w", entity.UUID(id).String(), err)
	}
	if earned != nil {
		if data == nil {
			data = nbt.NewCompound()
		}
		data.Put(savedAdvancements, earned)
	}
	return data, nil
}

// readAdvancements returns nil when there are none to go on with. It keeps a copy of a file that the next save would replace.
func (a *Advancements) readAdvancements(id [16]byte) (*nbt.Compound, error) {
	unlock, err := a.lock(id)
	if err != nil {
		return nil, err
	}
	defer unlock()
	name := a.advancementsFile(id)
	content, err := filesys.Read(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	earned, err := parseAdvancements(content, a.version)
	if err == nil {
		return earned, nil
	}
	if copyErr := keepCorrupted(name, content); copyErr != nil {
		return nil, fmt.Errorf("%w, and copying %s failed: %w", err, name, copyErr)
	}
	a.log.Warnf("The advancements of player %s start again, and a copy of the old ones was kept: %v", entity.UUID(id).String(), err)
	return nil, nil
}

// parseAdvancements keeps the version of an older file among them, because nobody has upgraded its names yet.
func parseAdvancements(content []byte, version int32) (*nbt.Compound, error) {
	var file map[string]any
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, err
	}
	all, from := nbt.NewCompound(), float64(oldestStats)
	if v, ok := file["DataVersion"].(float64); ok {
		from = v
	}
	if from < float64(version) {
		all.Put("DataVersion", int32(from))
	}
	for name, v := range file {
		of, ok := v.(map[string]any)
		if !ok {
			continue // the data version
		}
		dates, _ := of["criteria"].(map[string]any)
		criteria := nbt.NewCompound()
		for criterion, date := range dates {
			text, _ := date.(string)
			at, err := time.Parse(dateFormat, text)
			if err != nil {
				at = time.Now()
			}
			criteria.Put(criterion, max(at.UnixMilli(), 1)) // 0 means that it is not met
		}
		done, _ := of["done"].(bool)
		all.Put(name, nbt.NewCompound().Put("criteria", criteria).PutBool("done", done))
	}
	return all, nil
}

// Save writes the advancements first. When the server dies in between, a reward is missing, but it cannot be earned twice.
func (a *Advancements) Save(ctx context.Context, id [16]byte, data *nbt.Compound) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rest := nbt.NewCompound()
	for name, v := range data.All() {
		if name != savedAdvancements {
			rest.Put(name, v)
		}
	}
	var err error
	if earned, ok := data.Compound(savedAdvancements); ok && a.write {
		err = a.writeAdvancements(id, earned)
	}
	return errors.Join(err, a.Players.Save(ctx, id, rest))
}

func (a *Advancements) writeAdvancements(id [16]byte, earned *nbt.Compound) error {
	unlock, err := a.lock(id)
	if err != nil {
		return err
	}
	defer unlock()
	file := map[string]any{"DataVersion": a.version}
	if from, ok := earned.Int32("DataVersion"); ok {
		file["DataVersion"] = from
	}
	for name, v := range earned.All() {
		of, ok := v.(*nbt.Compound)
		if !ok {
			continue
		}
		criteria, _ := of.Compound("criteria")
		dates := map[string]string{}
		for criterion := range criteria.All() {
			at, _ := criteria.Int64(criterion)
			dates[criterion] = time.UnixMilli(at).Format(dateFormat)
		}
		done, _ := of.Bool("done")
		file[name] = map[string]any{"criteria": dates, "done": done}
	}
	content, err := json.Marshal(file)
	if err == nil {
		err = replaceFile(a.advancementsFile(id), "", content)
	}
	if err != nil {
		return fmt.Errorf("save the advancements of player %s: %w", entity.UUID(id).String(), err)
	}
	return nil
}
