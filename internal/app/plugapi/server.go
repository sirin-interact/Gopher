package plugapi

import (
	"bytes"
	"context"
	"fmt"
	"runtime/debug"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// ReportPlayers connects the current host to live session changes.
func (s serverThread) ReportPlayers(reports port.PlayerReports) {
	if players := s.ops.api.game.Sessions; players != nil {
		players.ReportPlayers(reports)
	}
}

const playerReadLimit = 128

// ServerPlayerData keeps small compounds together. A missing player or a
// large compound leaves a hole for an individual lookup, preserving order.
func (o ops) ServerPlayerData(ids []int32) ([][]byte, error) {
	if len(ids) > playerReadLimit {
		return nil, ErrArgument
	}
	const perPlayer = 1024
	rows := make([][]byte, len(ids))
	data := make([]byte, 0, 2*len(ids))
	empty := nbt.NewCompound()
	for i, id := range ids {
		p, _, err := o.api.player(id)
		if err != nil {
			continue
		}
		c, ok := saved(p.Entity).Compound(savedValues)
		if !ok {
			c = empty
		} else if dataBudget(c, perPlayer) < 0 {
			continue
		}
		start := len(data)
		encoded := nbt.EncodeNetwork(data, c)
		if len(encoded)-start <= perPlayer {
			data = encoded
			rows[i] = data[start:len(data):len(data)]
		}
	}
	return rows, nil
}

// Cheap lower bound before encoding. Do not copy a large byte array or walk
// a long list for each player just to discard the result. The encoder checks
// the exact length, including tag headers and modified UTF-8 expansion.
func dataBudget(v any, left int) int {
	if left < 0 {
		return left
	}
	switch value := v.(type) {
	case *nbt.Compound:
		for k, x := range value.All() {
			left = dataBudget(x, left-len(k)-3)
			if left < 0 {
				return left
			}
		}
		return left - 1
	case *nbt.List:
		left -= 5
		for _, x := range value.Items {
			left = dataBudget(x, left)
			if left < 0 {
				break
			}
		}
		return left
	case []byte:
		return left - len(value) - 4
	case []int32:
		return left - 4*len(value) - 4
	case []int64:
		return left - 8*len(value) - 4
	case string:
		return left - len(value) - 2
	case nbt.Raw:
		return left - len(value.Data)
	}
	return left - 1
}

// ServerPlayerNumbers answers a run of reads without looking up every
// player on the server. Keep positions even when someone has just left.
func (o ops) ServerPlayerNumbers(ids []int32) ([]PlayerNumbers, error) {
	if len(ids) > playerReadLimit {
		return nil, ErrArgument
	}
	a := o.api
	rows := make([]PlayerNumbers, len(ids))
	for i, id := range ids {
		p, _, err := a.player(id)
		if err != nil {
			rows[i].ID = -1
			continue
		}
		rows[i] = PlayerNumbers{
			ID: id, Flags: a.flagsOf(p.Entity), Health: p.Health, Food: p.Food.Level,
			Mode: uint8(p.Mode), Held: uint8(p.Held), Keys: p.Keys, Cooldown: a.game.Entities.Force(p),
		}
	}
	return rows, nil
}

// ServerPlayerPlaces keeps the order supplied by the caller. A missing
// player has no world, so later answers keep their positions.
func (o ops) ServerPlayerPlaces(ids []int32) ([]Loc, error) {
	if len(ids) > playerReadLimit {
		return nil, ErrArgument
	}
	a := o.api
	rows := make([]Loc, len(ids))
	for i, id := range ids {
		p, _, err := a.player(id)
		if err != nil {
			rows[i].W = -1
			continue
		}
		rows[i] = a.locOf(p.Entity)
	}
	return rows, nil
}

// ServerPlayerAttributes keeps one row per requested player. Only a
// single player's read needs to fall back when its modifiers are large.
func (o ops) ServerPlayerAttributes(ids []int32, attribute int32) ([]PlayerAttribute, error) {
	if len(ids) > playerReadLimit {
		return nil, ErrArgument
	}
	x, err := o.api.attribute(attribute)
	if err != nil {
		return nil, err
	}
	// Leave room in one 16 KiB fragment for 128 rows and the reply header.
	const modifierBytes = 96
	rows := make([]PlayerAttribute, len(ids))
	for i, id := range ids {
		rows[i].ID = -1
		p, _, err := o.api.player(id)
		if err != nil || !p.Has(x) {
			continue
		}
		if state, ok := readAttribute(&p.Living, x, modifierBytes); ok {
			rows[i] = PlayerAttribute{ID: id, State: state}
		}
	}
	return rows, nil
}

func (o ops) ServerOnline() ([]PlayerInfo, error) {
	online := o.api.game.Sessions.Players()
	list := make([]PlayerInfo, len(online))
	for i, p := range online {
		list[i] = o.api.playerInfo(p)
	}
	return list, nil
}

const patience = 30 * time.Second // for the disk

// aside runs f on another goroutine and waits for it, while plugin threads are still served. The log says what it is when it takes long.
func aside[T any](a *API, what string, f func(context.Context) (T, error)) (v T, err error) {
	return asideFor(a, patience, what, f)
}

func asideFor[T any](a *API, limit time.Duration, what string, f func(context.Context) (T, error)) (v T, err error) {
	type outcome struct {
		v   T
		err error
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	done, result := make(chan struct{}), make(chan outcome, 1)
	go func() {
		defer close(done)
		defer func() {
			if p := recover(); p != nil {
				result <- outcome{err: fmt.Errorf("panic: %v\n%s", p, debug.Stack())}
			}
		}()
		v, err := f(ctx)
		result <- outcome{v, err}
	}()
	if err := a.opt.Loop.WaitFor(ctx, done, func() string { return what }); err != nil {
		return v, err
	}
	r := <-result
	return r.v, r.err
}

// savedPlayer returns the data of somebody who plays now.
func (a *API) savedPlayer(id [16]byte) (*nbt.Compound, bool) {
	p := a.game.Sessions.ByID(id)
	if p == nil {
		return nil, false
	}
	return a.game.Entities.SavePlayer(bodyOf(p)), true
}

// offline reads the data of a player who is away. It may block.
func (a *API) offline(ctx context.Context, id [16]byte) (any, error) {
	c, err := a.game.Sessions.Saved(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read the data of player %s: %w", entity.UUID(id).String(), err)
	}
	if !port.HasPlayed(c) {
		return nil, nil
	}
	return c, nil
}

func (o ops) ServerOffline(id [16]byte) (any, error) {
	if c, ok := o.api.savedPlayer(id); ok {
		return c, nil
	}
	return aside(o.api, "the data of a player who is away", func(ctx context.Context) (any, error) { return o.api.offline(ctx, id) })
}

// ServerKeep replaces the data of a player who has been here before.
func (o ops) ServerKeep(id [16]byte, data any) (bool, error) {
	c, ok := data.(*nbt.Compound)
	if _, version := c.Int32("DataVersion"); !ok || !version {
		return false, fmt.Errorf("%w: no data of a player", ErrArgument)
	}
	return o.api.game.Sessions.Keep(id, c.Clone()), nil
}

func (o ops) ServerOfflineByName(name string) (*Profile, error) {
	if p := o.api.game.Sessions.ByName(name); p != nil {
		profile := profileOf(p.Profile())
		return &profile, nil
	}
	p, ok := o.api.game.Known(name)
	if !ok {
		return nil, nil
	}
	// In offline mode every name has an id, but only those of players who were here lead back to a name.
	if _, ok := o.api.game.Known(entity.UUID(p.ID).String()); !ok {
		return nil, nil
	}
	profile := profileOf(p)
	return &profile, nil
}

func (o ops) ServerKnown() ([]Profile, error) {
	return aside(o.api, "the list of all players", o.api.everybody)
}

// everybody lists who has a player file. It may block.
func (a *API) everybody(ctx context.Context) ([]Profile, error) {
	names, err := a.game.Players.Names(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the player files: %w", err)
	}
	list := make([]Profile, 0, len(names))
	for id, name := range names {
		list = append(list, Profile{ID: id, Name: name})
	}
	slices.SortFunc(list, func(a, b Profile) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	return list, nil
}

func (o ops) ServerWorlds() ([]WorldInfo, error) {
	var list []WorldInfo
	for _, l := range *o.api.levels.Load() {
		if l != nil {
			list = append(list, o.api.worldInfo(l))
		}
	}
	return list, nil
}

func (a *API) worldInfo(l *tick.Level) WorldInfo {
	about := a.game.Worlds.About(l)
	return WorldInfo{
		W: int32(l.Index), Key: string(l.Dim.Key), Name: about.Name, UUID: about.ID,
		Env: environment(about.Kind), MinY: l.Dim.MinY, MaxY: l.Dim.MinY + l.Dim.Height(), Seed: about.Seed, Sea: a.game.Sea(l),
	}
}

// levelInfo is empty while no level is open, which plugins that load early can see.
func (a *API) levelInfo() *port.LevelInfo {
	if info := a.game.Level(); info != nil {
		return info
	}
	return &port.LevelInfo{}
}

// Places of the Environment enum of the Bukkit API.
const (
	envNormal uint8 = iota
	envNether
	envEnd
	envCustom
)

func environment(kind key.Key) uint8 {
	switch kind {
	case "minecraft:overworld":
		return envNormal
	case "minecraft:the_nether":
		return envNether
	case "minecraft:the_end":
		return envEnd
	}
	return envCustom
}
