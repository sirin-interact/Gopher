package plugapi

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const selected int16 = -1

func (o ops) playerSlot(id int32, slot int16) (*entities.Player, int, error) {
	p, _, err := o.api.player(id)
	if err != nil {
		return nil, 0, err
	}
	if slot == selected {
		return p, p.Held, nil
	}
	if slot < 0 || slot >= inventory.PlayerSize {
		return nil, 0, fmt.Errorf("%w: players have no slot %d", ErrArgument, slot)
	}
	return p, int(slot), nil
}

func (o ops) PlayerInvItem(id int32, slot int16) (item.Stack, error) {
	p, i, err := o.playerSlot(id, slot)
	if err != nil {
		return item.Stack{}, err
	}
	return p.Inventory.Get(i), nil
}

func (o ops) PlayerSetInvItem(id int32, slot int16, it item.Stack) error {
	p, i, err := o.playerSlot(id, slot)
	if err == nil {
		p.Inventory.Set(i, it)
	}
	return err
}

func (o ops) PlayerInvChanges(id int32, since int64) (InventoryChanges, error) {
	p, s, err := o.api.player(id)
	if err != nil {
		return InventoryChanges{}, err
	}
	if since < 0 {
		return InventoryChanges{}, ErrArgument
	}
	now := int64(p.Inventory.Rev() + 1)
	if now <= 0 || since > now {
		return InventoryChanges{Revision: max(now, 0), Slots: 1<<inventory.PlayerSize - 1}, nil
	}
	return InventoryChanges{Revision: now, Slots: s.ReplacedSlots(uint64(since))}, nil
}

func (o ops) PlayerInvAll(id int32) ([]item.Stack, error) {
	p, _, err := o.api.player(id)
	if err != nil {
		return nil, err
	}
	list := make([]item.Stack, inventory.PlayerSize)
	for i := range list {
		list[i] = p.Inventory.Get(i)
	}
	return list, nil
}

// PlayerSetInvAll empties the slots behind the end of the list.
func (o ops) PlayerSetInvAll(id int32, items []item.Stack) error {
	p, _, err := o.api.player(id)
	if err != nil {
		return err
	}
	if len(items) > inventory.PlayerSize {
		return fmt.Errorf("%w: players have no %d slots", ErrArgument, len(items))
	}
	for i := range inventory.PlayerSize {
		var it item.Stack
		if i < len(items) {
			it = items[i]
		}
		p.Inventory.Set(i, it)
	}
	return nil
}

// forPlugin marks what happens in f as the work of a plugin.
func (a *API) forPlugin(f func()) {
	a.byPlugin++
	defer func() { a.byPlugin-- }()
	f()
}

func (o ops) PlayerKick(id int32, why text.Text) error {
	p, s, err := o.api.player(id)
	if err != nil {
		return err
	}
	p.Settled(func() { o.api.forPlugin(func() { s.Dismiss(why) }) })
	return nil
}

// PlayerResync makes the client get its inventory, health and abilities again.
func (o ops) PlayerResync(id int32) error {
	p, _, err := o.api.player(id)
	if err != nil {
		return err
	}
	o.api.game.Screen(p).Resend()
	o.api.game.Entities.Refresh(p)
	o.api.tellAbilities(p)
	return nil
}

func (o ops) PlayerSetMode(id int32, mode uint8) error {
	p, s, err := o.api.player(id)
	if err != nil {
		return err
	}
	m := entities.Mode(mode)
	if mode > uint8(entities.Spectator) {
		return fmt.Errorf("%w: no game mode %d", ErrArgument, mode)
	}
	o.api.forPlugin(func() {
		if o.api.game.Entities.SetMode(p, m) {
			s.SetMode(uint8(p.Mode))
		}
	})
	return nil
}

// longestName is what clients accept.
const longestName = 16

func (o ops) PlayerSetProfile(id int32, to Profile) error {
	_, s, err := o.api.player(id)
	if err != nil {
		return err
	}
	if to.Name == "" || utf8.RuneCountInString(to.Name) > longestName {
		return fmt.Errorf("%w: a player cannot be called %q", ErrArgument, to.Name)
	}
	s.SetProfile(to.Name, profileFrom(to).Properties)
	return nil
}

func (o ops) PlayerVisible(id, target int32, show bool) error {
	_, s, err := o.api.player(id)
	if err != nil {
		return err
	}
	e, err := o.api.entity(target)
	if err != nil {
		return err
	}
	if show {
		s.Show(e)
	} else {
		s.Hide(e)
	}
	return nil
}

// PlayerOpenBook puts the book into the hand of the client for as long as it takes to open it.
func (o ops) PlayerOpenBook(id int32, book item.Stack) error {
	p, s, err := o.api.player(id)
	if err != nil {
		return err
	}
	if book.Empty() {
		return fmt.Errorf("%w: no book", ErrArgument)
	}
	screen := o.api.game.Screen(p)
	w := screen.Window()
	for i := range w.Slots {
		if slot := &w.Slots[i]; slot.Inv == w.Player && slot.Index == p.Held {
			s.Viewer().Send(&out.Slot{Container: w.ID(), Slot: int16(i), Item: book})
			s.Viewer().Send(&out.OpenBook{})
			screen.Resend()
			return nil
		}
	}
	return ErrState
}

// PlayerChat lets a player say something, or run a command when the line begins with a slash.
func (o ops) PlayerChat(id int32, line string) error {
	_, s, err := o.api.player(id)
	if err != nil {
		return err
	}
	if command, ok := strings.CutPrefix(line, "/"); ok {
		s.Order(command)
	} else {
		s.Speak(line)
	}
	return nil
}

func (o ops) PlayerLevel(id, level int32, bar float32, total int32) error {
	p, _, err := o.api.player(id)
	if err != nil {
		return err
	}
	if level < 0 || total < 0 || !(bar >= 0 && bar <= 1) {
		return fmt.Errorf("%w: level %d, %v of it, %d points in total", ErrArgument, level, bar, total)
	}
	p.XP.Level, p.XP.Progress, p.XP.Total = level, bar, total
	return nil
}

func (o ops) PlayerFly(id int32, allow, flying bool, fly, walk float32) error {
	p, _, err := o.api.player(id)
	if err != nil {
		return err
	}
	if !(fly >= -1 && fly <= 1 && walk >= -1 && walk <= 1) {
		return fmt.Errorf("%w: speeds of %v and %v", ErrArgument, fly, walk)
	}
	a := &p.Abilities
	a.MayFly, a.Flying, a.FlySpeed = allow, allow && flying, fly/speedOfAPI
	if walk /= speedOfAPI; a.WalkSpeed != walk { // clients take the pace from the attribute
		a.WalkSpeed = walk
		p.SetBase(o.api.known.speed, float64(walk))
	}
	o.api.tellAbilities(p)
	return nil
}

func (o ops) PlayerClientTime(id int32, ticks int64, fixed, reset bool) error {
	_, s, err := o.api.player(id)
	switch sky := o.api.game.Private; {
	case err != nil:
		return err
	case sky == nil:
		return ErrUnsupported
	case reset:
		sky.ResetTime(s)
	default:
		sky.SetTime(s, ticks, fixed)
	}
	return nil
}

// PlayerClientWeather shows rain for 1, a clear sky for 0 and what the world has for anything below.
func (o ops) PlayerClientWeather(id int32, rain int8) error {
	_, s, err := o.api.player(id)
	switch sky := o.api.game.Private; {
	case err != nil:
		return err
	case sky == nil:
		return ErrUnsupported
	case rain < 0:
		sky.ResetWeather(s)
	default:
		sky.SetWeather(s, rain > 0)
	}
	return nil
}

// PlayerRespawnAt returns where a bed or an anchor of the player is, or where the player would stand beside it. It is nil without one.
func (o ops) PlayerRespawnAt(id int32, stands bool) (*Loc, error) {
	p, _, err := o.api.player(id)
	if err != nil || p.Home == nil {
		return nil, err
	}
	if !stands {
		return o.api.homeAt(p.Home), nil
	}
	to, ok := o.api.game.Home(p)
	if !ok {
		return nil, nil
	}
	place := at(int32(to.Level.Index), to.Pos, to.Rot)
	return &place, nil
}

// PlayerStat returns 0 for what was never counted.
func (o ops) PlayerStat(id int32, kind, name string) (int32, error) {
	p, _, err := o.api.player(id)
	if err != nil {
		return 0, err
	}
	if o.api.game.Statistic == nil {
		return 0, ErrUnsupported
	}
	return o.api.game.Statistic(p, key.Key(kind), key.Key(name)), nil
}

func (o ops) PlayerSetStat(id int32, kind, name string, value int32) error {
	p, _, err := o.api.player(id)
	switch set := o.api.game.SetStatistic; {
	case err != nil:
		return err
	case set == nil:
		return ErrUnsupported
	case value < 0 || !set(p, key.Key(kind), key.Key(name), value):
		return fmt.Errorf("%w: %d for the statistic %s %s", ErrArgument, value, kind, name)
	}
	return nil
}

// PlayerRespawn does nothing for somebody who is alive.
func (o ops) PlayerRespawn(id int32) error {
	p, s, err := o.api.player(id)
	if err != nil {
		return err
	}
	if !p.Dead() {
		return nil
	}
	if s.Push(in.Respawn{}) != nil {
		return ErrGone // it is about to leave
	}
	if x := o.api.peers.find(id); x != nil {
		x.raised = true
	}
	return nil
}
