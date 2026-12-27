package login

import (
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/port"
)

const (
	maxPacks   = 64
	maxLocale  = 16
	maxBrand   = 256
	maxPackets = 4096 // that a client may send in one configuration

	packDeclined   = 1
	packAccepted   = 3
	packDownloaded = 4
)

// defaultSettings hold until the client sends its own.
var defaultSettings = in.Settings{Locale: "en_us", ViewDistance: 2, ChatColors: true}

type answer uint8

const (
	knownPacks answer = iota
	resourcePack
	finished
)

// configuration is one pass through the configuration state.
type configuration struct {
	*attempt
	player  *port.Player
	waiting answer
	beat    int64
	beating bool // the last keep-alive is not answered yet
}

func (a *attempt) configure(player *port.Player) error {
	g := &configuration{attempt: a, player: player}
	if err := g.schedule(); err != nil {
		return err
	}
	a.idle = g.keepAlive
	a.out = append(a.out, a.opening...)
	for range maxPackets {
		id, r, err := a.next()
		if err != nil {
			return err
		}
		if done, err := g.handle(id, r); err != nil {
			return err
		} else if done {
			return a.release()
		}
	}
	return refuse("disconnect.exceeded_packet_rate")
}

func (g *configuration) schedule() error {
	return g.raw.SetReadDeadline(time.Now().Add(g.beatInterval))
}

// keepAlive runs while the reader waits. The client leaves when it hears nothing for 30 seconds.
func (g *configuration) keepAlive() error {
	if g.beating {
		return refuse("disconnect.timeout")
	}
	g.beat, g.beating = time.Now().UnixMilli(), true
	if g.stage == silent {
		return g.schedule()
	}
	g.begin(g.ids.config.out.alive).I64(g.beat)
	g.end()
	if err := g.flush(); err != nil {
		return err
	}
	return g.schedule()
}

func (g *configuration) handle(id int32, r *wire.Reader) (done bool, err error) {
	var (
		beat   int64
		hasAll bool
		pack   [16]byte
		status int32
		in     = &g.ids.config.in
	)
	switch id {
	case in.settings:
		g.player.Settings = readSettings(r)
	case in.payload:
		if r.Identifier() == brandChannel {
			g.player.Brand = r.String(maxBrand)
		} else {
			r.Rest()
		}
	case in.alive:
		beat = r.I64()
	case in.known:
		hasAll = g.readPacks(r)
	case in.pack:
		pack, status = r.UUID(), r.VarInt()
	case in.pong, in.click:
		r.Rest()
	case in.finish:
	case in.cookie:
		return false, refuse("multiplayer.disconnect.unexpected_query_response")
	default:
		return false, invalid("unexpected configuration packet %#x", id)
	}
	if err := r.Close(); err != nil {
		return false, invalid("configuration packet %#x: %w", id, err)
	}
	switch id {
	case in.alive:
		if !g.beating || beat != g.beat {
			return false, refuse("disconnect.timeout")
		}
		g.beating = false
	case in.known:
		if g.waiting != knownPacks {
			return false, invalid("unexpected list of known packs")
		}
		g.sendRegistries(hasAll)
	case in.pack:
		return false, g.packAnswered(pack, status)
	case in.finish:
		if g.waiting != finished {
			return false, invalid("configuration finished too early")
		}
		return true, nil
	}
	return false, nil
}

func (g *configuration) sendRegistries(hasVanilla bool) {
	if hasVanilla {
		g.out = append(g.out, g.vanilla...)
	} else {
		g.out = append(g.out, g.full...)
	}
	if g.Pack == nil {
		g.sendFinish()
		return
	}
	g.out = append(g.out, g.pack...)
	g.waiting = resourcePack
}

func (g *configuration) packAnswered(id [16]byte, status int32) error {
	if g.waiting != resourcePack || id != g.Pack.ID || status == packAccepted || status == packDownloaded {
		return nil
	}
	if status == packDeclined && g.Pack.Required {
		return refuse("multiplayer.requiredTexturePrompt.disconnect")
	}
	g.sendFinish()
	return nil
}

func (g *configuration) sendFinish() {
	g.begin(g.ids.config.out.finish)
	g.end()
	g.waiting, g.stage = finished, silent
}

// readPacks reports whether the client has its own copy of this version's data.
func (g *configuration) readPacks(r *wire.Reader) (hasOne bool) {
	for range r.Count(maxPacks, 3) {
		namespace, id, version := r.String(wire.MaxString), r.String(wire.MaxString), r.String(wire.MaxString)
		hasOne = hasOne || namespace == packNamespace && id == packName && slices.Contains(g.layout.packs, version)
	}
	return hasOne
}

func readSettings(r *wire.Reader) in.Settings {
	return in.Settings{
		Locale:       r.String(maxLocale),
		ViewDistance: r.I8(),
		ChatMode:     readEnum(r, 3),
		ChatColors:   r.Bool(),
		SkinParts:    r.U8(),
		LeftHanded:   readEnum(r, 2) == 0,
		Filter:       r.Bool(),
		Listed:       r.Bool(),
		Particles:    readEnum(r, 3),
	}
}

func readEnum(r *wire.Reader, n int32) uint8 {
	if v := r.VarInt(); v > 0 && v < n {
		return uint8(v)
	}
	return 0
}
