package plugapi

import (
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Reports has the plugin host answer what owners ask about their plugins. A host that is gone says nothing.
func (a *API) Reports() cmds.Host { return reports{a} }

type reports struct{ api *API }

func (r reports) ask(what Ask, about string) *event.HostReport {
	e := &event.HostReport{What: uint8(what), About: about}
	if r.api.bus.Wants(event.KindHostReport) {
		r.api.bus.Fire(e)
	}
	return e
}

func (r reports) Times() []text.Text { return r.ask(AskTimes, "").Lines }

func (r reports) Open() { r.ask(AskOpen, "") }

func (r reports) Close() (loads []cmds.PluginLoad, more []text.Text) {
	e := r.ask(AskClose, "")
	if n := len(e.Names); n != len(e.Nanos) || n > len(e.Lines) {
		return nil, nil
	}
	for i, name := range e.Names {
		loads = append(loads, cmds.PluginLoad{Name: name, Busy: time.Duration(e.Nanos[i]), With: e.Lines[i]})
	}
	return loads, e.Lines[len(loads):]
}

func (r reports) Describe() []text.Text             { return r.ask(AskPlugins, "").Lines }
func (r reports) Listeners(name string) []text.Text { return r.ask(AskListeners, name).Lines }
func (r reports) DumpHeap() []text.Text             { return r.ask(AskHeap, "").Lines }

func (v voice) ServerWords() ([]string, error) {
	if v.api.game.Lang == nil {
		return nil, ErrUnsupported
	}
	all := v.api.game.Lang.All()
	words := make([]string, 0, 2*len(all))
	for key, message := range all {
		words = append(words, key, message)
	}
	return words, nil
}

func (v voice) ServerSizes() ([]float64, error) {
	sizes := make([]float64, 0, 3*len(v.api.data.Entities))
	for kind := range v.api.data.Entities {
		size, eyes := v.api.game.Entities.Types.Size(registry.ID(kind), 0, false)
		sizes = append(sizes, float64(size.Width), float64(size.Height), float64(eyes))
	}
	return sizes, nil
}

func (v voice) ServerNotices() ([]byte, error) {
	if v.api.game.Blocks == nil {
		return nil, ErrUnsupported
	}
	return v.api.game.Blocks.Notices(), nil
}

// Unsettled reports whether the plugins are told something in the middle of a chain of updates of blocks.
func (s serverThread) Unsettled() bool {
	b := s.ops.api.game.Blocks
	return b != nil && b.Unsettled()
}

func (v voice) ServerUsage() (Usage, error) {
	if v.api.game.Usage == nil {
		return Usage{}, ErrUnsupported
	}
	return v.api.game.Usage(), nil
}
