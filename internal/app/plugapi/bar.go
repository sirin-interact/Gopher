package plugapi

import (
	"fmt"
	"slices"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Operations of out.BossBar.
const (
	barAdd uint8 = iota
	barRemove
	barProgress
	barTitle
	barStyle
	barFlags
)

type bar struct {
	id                  [16]byte
	title               text.Text
	value               float32
	color, style, flags uint8
	viewers             []int32
}

// bars are the boss bars of plugins. Any goroutine may use them. The lock is held until everybody was told, and everybody is told
// in the same way: clients end the connection when they hear of a change before they have the bar.
type bars struct {
	mu   sync.Mutex
	list map[[16]byte]*bar
}

// dismiss takes a player off all bars after it has left.
func (b *bars) dismiss(id int32) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, x := range b.list {
		x.viewers = slices.DeleteFunc(x.viewers, func(v int32) bool { return v == id })
	}
}

func (b *bars) clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.list = map[[16]byte]*bar{}
}

// tellBar sends m to those of the players whose login has gone out. The others get their bars from welcome.
func (a *API) tellBar(ids []int32, m out.Message) error {
	var to []*peer
	for _, id := range ids {
		if p := a.peers.find(id); p != nil && p.seated.Load() {
			to = append(to, p)
		}
	}
	if len(to) == 0 {
		return nil
	}
	return a.tellFromAnywhere(to, m)
}

// welcome gives a player the bars that were meant for it while its login was on the way.
func (a *API) welcome(p *peer) {
	a.bars.mu.Lock()
	defer a.bars.mu.Unlock()
	p.seated.Store(true)
	for _, b := range a.bars.list {
		if b.visible() && slices.Contains(b.viewers, p.id) {
			if err := a.tellBar([]int32{p.id}, b.message(barAdd)); err != nil {
				a.log.Warnf("A bar does not reach %s: %v", p.Login(), err)
			}
		}
	}
}

func (b *bar) visible() bool { return b.flags>>BarFlagVisible&1 != 0 }

func (b *bar) message(op uint8) *out.BossBar {
	return &out.BossBar{ID: b.id, Op: op, Title: b.title, Value: b.value, Color: b.color, Style: b.style, Flags: b.flags &^ (1 << BarFlagVisible)}
}

func (v voice) BarCreate(id [16]byte, title text.Text, color, style, flags uint8) error {
	bars := &v.api.bars
	bars.mu.Lock()
	defer bars.mu.Unlock()
	if bars.list[id] != nil {
		return ErrState
	}
	bars.list[id] = &bar{id: id, title: title, value: 1, color: color, style: style, flags: flags}
	return nil
}

func (v voice) BarUpdate(id [16]byte, what uint8, title text.Text, value float32, color, style, flags uint8) error {
	bars := &v.api.bars
	bars.mu.Lock()
	defer bars.mu.Unlock()
	b := bars.list[id]
	if b == nil {
		return ErrGone
	}
	has := func(part BarPart) bool { return what>>part&1 != 0 }
	if has(BarPartValue) && !(value >= 0 && value <= 1) {
		return fmt.Errorf("%w: a bar that is %v full", ErrArgument, value)
	}
	was := b.visible()
	if has(BarPartFlags) {
		b.flags = flags
	}
	if has(BarPartTitle) {
		b.title = title
	}
	if has(BarPartValue) {
		b.value = value
	}
	if has(BarPartStyle) {
		b.color, b.style = color, style
	}
	switch {
	case b.visible() && !was:
		return v.api.tellBar(b.viewers, b.message(barAdd))
	case !b.visible() && was:
		return v.api.tellBar(b.viewers, b.message(barRemove))
	case !was:
		return nil
	}
	for part, op := range [...]uint8{BarPartTitle: barTitle, BarPartValue: barProgress, BarPartStyle: barStyle, BarPartFlags: barFlags} {
		if has(BarPart(part)) {
			if err := v.api.tellBar(b.viewers, b.message(op)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (v voice) BarViewers(id [16]byte, add, del []int32) error {
	bars := &v.api.bars
	bars.mu.Lock()
	defer bars.mu.Unlock()
	b := bars.list[id]
	if b == nil {
		return ErrGone
	}
	var come, left []int32
	for _, p := range del {
		if i := slices.Index(b.viewers, p); i >= 0 {
			b.viewers = slices.Delete(b.viewers, i, i+1)
			left = append(left, p)
		}
	}
	for _, p := range add {
		if !slices.Contains(b.viewers, p) && v.api.peers.find(p) != nil {
			b.viewers = append(b.viewers, p)
			come = append(come, p)
		}
	}
	if !b.visible() {
		return nil
	}
	if err := v.api.tellBar(left, b.message(barRemove)); err != nil {
		return err
	}
	return v.api.tellBar(come, b.message(barAdd))
}

func (v voice) BarFree(id [16]byte) error {
	bars := &v.api.bars
	bars.mu.Lock()
	defer bars.mu.Unlock()
	b := bars.list[id]
	if b == nil {
		return nil
	}
	delete(bars.list, id)
	if !b.visible() {
		return nil
	}
	return v.api.tellBar(b.viewers, b.message(barRemove))
}
