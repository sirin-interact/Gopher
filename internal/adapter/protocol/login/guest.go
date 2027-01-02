package login

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const maxQueued = 8 << 20 // for a client that does not read

var (
	past = time.Unix(1, 0)

	errMessage = errors.New("login: the configuration state does not know this message")
	errList    = errors.New("login: a client cannot list other dialogs before it is in the game")
	errCrammed = errors.New("too much data is waiting")
)

// These packets have the same form in both states, only another id.
var (
	sharedOut = []string{"custom_payload", "resource_pack_push", "resource_pack_pop", "store_cookie", "cookie_request", "transfer", "server_links", "custom_report_details", "clear_dialog"}
	sharedIn  = []string{"custom_payload", "client_information", "resource_pack", "cookie_response", "custom_click_action"}
)

// translation finds the ids of shared packets in the other state.
type translation struct{ out, in map[int32]int32 }

func translationOf(find func(state, direction, name string) (int32, bool)) (t translation, err error) {
	pairs := func(names []string, direction, from, to string) map[int32]int32 {
		ids := map[int32]int32{}
		for _, name := range names {
			a, known := find(from, direction, name)
			b, ok := find(to, direction, name)
			if (!known || !ok) && err == nil {
				err = fmt.Errorf("no id for the %s packet %s in the states %s and %s", direction, name, from, to)
			}
			ids[a] = b
		}
		return ids
	}
	return translation{pairs(sharedOut, "clientbound", "play", "configuration"), pairs(sharedIn, "serverbound", "configuration", "play")}, err
}

// guest is what others may do with a connection. Only the goroutine that reads also writes, so they leave everything to it.
type guest struct {
	*Server
	remote    netip.AddrPort
	balancer  netip.AddrPort
	threshold int
	wake      func() // interrupts the reader

	mu     sync.Mutex
	queue  []byte // whole frames
	asked  int    // cookies without an answer
	ending error  // why the connection has to end
	sealed bool   // nothing can be sent any more
	ready  bool   // the player may go on
}

var _ port.Guest = (*guest)(nil)

func (g *guest) Remote() netip.AddrPort { return g.remote }

// Balancer makes it a port.Balanced.
func (g *guest) Balancer() netip.AddrPort { return g.balancer }

func (g *guest) Close(reason text.Text) {
	if reason.Value == nil {
		reason = command.Translate("multiplayer.disconnect.generic")
	}
	g.end(&Refusal{Message: reason})
}

func (g *guest) end(err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ending == nil {
		g.ending = err
		g.wake()
	}
}

// release lets the client go on to the play state, once everything that was sent before is on its way.
func (g *guest) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ready = true
	g.wake()
}

func (g *guest) Send(m out.Message) error {
	packet, err := g.encode(m)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.sealed || g.ending != nil {
		return port.ErrOver
	}
	if g.queue, err = g.frames.Append(g.queue, packet, g.threshold); err != nil {
		return fmt.Errorf("login: %w", err)
	}
	if len(g.queue) > maxQueued {
		g.ending = because("configuration", errCrammed, "disconnect.timeout")
	}
	if _, ok := m.(*out.AskCookie); ok {
		g.asked++
	}
	g.wake()
	return nil
}

// answered takes note of a cookie. It reports false when nobody has asked for one.
func (g *guest) answered() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.asked == 0 {
		return false
	}
	g.asked--
	return true
}

// take returns the frames that wait and whether they are the last ones, or why the connection ends after them.
func (g *guest) take() (frames []byte, ready bool, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	frames, g.queue = g.queue, nil
	g.sealed = g.sealed || g.ready
	return frames, g.ready, g.ending
}

// seal keeps others from touching the connection any more.
func (g *guest) seal() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.sealed, g.wake = true, func() {}
}

// encode writes a message as this state has it.
func (g *guest) encode(m out.Message) ([]byte, error) {
	var w wire.Writer
	switch m := m.(type) {
	case *out.ClearChat:
		w.VarInt(g.ids.config.out.clearChat)
		return w.B, nil
	case *out.Dialog:
		if m.ID == registry.None && m.Body == nil {
			break
		}
		var body any = m.Body
		if m.ID != registry.None {
			if body = g.dialog(m.ID); body == nil {
				return nil, fmt.Errorf("login: no dialog %d", m.ID)
			}
		}
		if c, _ := body.(*nbt.Compound); c != nil {
			if kind, _ := c.String("type"); kind == dialogList {
				return nil, errList
			}
		}
		w.VarInt(g.ids.config.out.dialog)
		w.NBT(body)
		return w.B, nil
	}
	if g.Codec == nil {
		return nil, errMessage
	}
	b, err := g.Codec.Append(nil, m)
	if err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	r := wire.NewReader(b)
	id, ok := g.shared.out[r.VarInt()]
	if r.Err() != nil || !ok {
		return nil, errMessage
	}
	w.VarInt(id)
	w.Raw(r.Rest())
	return w.B, nil
}

const (
	dialogs    = "minecraft:dialog"
	dialogList = "minecraft:dialog_list"
)

func (s *Server) dialog(id registry.ID) any {
	r := s.Data.Reg[dialogs]
	if r == nil || id < 0 || int(id) >= len(r.Keys) {
		return nil
	}
	return s.value(dialogs, r, int(id))
}

// understand reads what a client says in both states, and returns nil for anything else.
func (g *guest) understand(id int32, body []byte) (in.Message, error) {
	play, ok := g.shared.in[id]
	if !ok {
		return nil, nil
	}
	var w wire.Writer
	w.VarInt(play)
	w.Raw(body)
	return g.Codec.Decode(w.B)
}

// visit runs beside the goroutine that reads.
type visit struct {
	port.Visit
	cancel context.CancelFunc
	done   chan struct{} // nil until Prepare runs
}

func (v *visit) begin(ctx context.Context, g *guest, who port.Player) {
	v.done = make(chan struct{})
	go func() {
		defer close(v.done)
		err := work.Protected(func() error { return v.Prepare(ctx, who) })
		if err != nil {
			g.end(because("configuration", err, "multiplayer.disconnect.generic"))
			return
		}
		g.release()
	}()
}

func (v *visit) end(err error) {
	v.cancel()
	if v.done != nil {
		<-v.done
	}
	v.Over(err)
}
