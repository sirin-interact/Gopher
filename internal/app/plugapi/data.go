package plugapi

import (
	"errors"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// DataFiles are the datapacks and what is made of them.
type DataFiles interface {
	// Packs lists the datapacks. With look, it waits a moment for the disk.
	Packs(look bool) []cmds.Pack
	// Begin reads them again on another goroutine. When ready is closed, finish makes them count.
	Begin() (ready <-chan struct{}, finish func() error)
	Enable(name string, on bool) error
}

// rereading is a reload that a plugin waits for.
type rereading struct {
	ready  <-chan struct{}
	finish func() error
}

// DataRenew begins to read the datapacks again, or ends that once it is ready. Only the server thread of the plugins may ask.
func (o ops) DataRenew(ticket int64) (r Renewal, err error) {
	a := o.api
	if a.game.Data == nil {
		return r, ErrUnsupported
	}
	if ticket == 0 {
		a.lastReading++
		x := rereading{}
		x.ready, x.finish = a.game.Data.Begin()
		a.readings[a.lastReading] = x
		return Renewal{Ticket: a.lastReading}, nil
	}
	x, ok := a.readings[ticket]
	if !ok {
		return r, ErrArgument
	}
	r.Ticket = ticket
	select {
	case <-x.ready:
	default:
		return r, nil
	}
	delete(a.readings, ticket)
	a.byPlugin++
	defer func() { a.byPlugin-- }()
	if r.Done = true; x.finish != nil {
		if err := x.finish(); err != nil {
			r.File = []byte(err.Error())
		}
	}
	return r, nil
}

// DataRenew is refused, because everything changes that the server thread works with.
func (t pluginThread) DataRenew(int64) (Renewal, error) {
	return Renewal{}, errors.Join(ErrState, errors.New("only the server thread reads the datapacks again"))
}

func (o ops) DataPacks(look bool) ([]PackInfo, error) {
	if o.api.game.Data == nil {
		return nil, ErrUnsupported
	}
	var list []PackInfo
	for _, p := range o.api.game.Data.Packs(look) {
		about := p.Description
		if about.Value == nil {
			about = text.Plain("")
		}
		list = append(list, PackInfo{Name: p.Name, About: about, Own: p.Source == port.OfGame, Enabled: p.Enabled, Problem: p.Problem, Source: uint8(p.Source), Features: Names(p.Features)})
	}
	return list, nil
}

// Names are keys as the plugin host gets them.
func Names(keys []key.Key) []string {
	list := make([]string, len(keys))
	for i, k := range keys {
		list[i] = string(k)
	}
	return list
}

func (o ops) DataEnable(name string, on bool) error {
	if o.api.game.Data == nil {
		return ErrUnsupported
	}
	if err := o.api.game.Data.Enable(name, on); err != nil {
		return errors.Join(ErrArgument, err)
	}
	return nil
}

// DataRenewed gives the plugins the files of the datapacks as they are now.
func (a *API) DataRenewed(bundle []byte) {
	if a.bus.Wants(event.KindDataRenewed) {
		a.bus.Fire(&event.DataRenewed{Files: bundle, Plugin: a.byPlugin > 0})
	}
}

// Watching asks before a spectator looks through other eyes. now is nil for its own, and may be another one afterwards.
func (a *API) Watching(p *entities.Player, was, now *entity.Entity) (*entity.Entity, bool) {
	if !a.bus.Wants(event.KindPlayerSpectate) {
		return now, true
	}
	e := event.PlayerSpectate{P: idOf(p.Entity), Was: idOf(was), Now: idOf(now)}
	asked := e.Now
	a.bus.Fire(&e)
	if e.Now != asked {
		now, _ = a.optional(e.Now)
	}
	return now, !e.Cancelled
}
