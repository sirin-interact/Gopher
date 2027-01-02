package login

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	maxPacks   = 64
	maxLocale  = 16
	maxBrand   = 256
	maxPackets = 4096 // that a client may send in one configuration

	packetWeight = 8 << 10 // larger packets count more than once

	packDeclined   = 1
	packAccepted   = 3
	packDownloaded = 4
)

// What the game takes of a list of mods.
const (
	modsChannel   = "minecraft:mod_list"
	firstWithMods = 779

	maxMods          = 8192
	maxModName       = 256
	maxModProperties = 32
	maxPropertyName  = 64
	maxPropertyValue = 128
)

var errName = errors.New("not a name")

// defaultSettings hold until the client sends its own.
var defaultSettings = in.Settings{Locale: "en_us", ViewDistance: 2, ChatColors: true}

type answer uint8

const (
	knownPacks answer = iota
	agreement
	resourcePack
	prepared // the door is at work
	finished
)

// configuration is one pass through the configuration state.
type configuration struct {
	*attempt
	guest   *guest
	visit   visit
	ctx     context.Context
	player  *port.Player
	waiting answer
	beat    int64
	beating bool // the last keep-alive is not answered yet
	due     time.Time
}

// configure leaves the connection to the play state when it returns nil.
func (a *attempt) configure(ctx context.Context, player *port.Player, again bool) (err error) {
	g := &configuration{attempt: a, player: player}
	g.guest = &guest{Server: a.Server, remote: a.remote, balancer: port.BalancerOf(ctx), threshold: a.threshold, wake: func() { a.raw.SetReadDeadline(past) }}
	a.stream.guest.Store(g.guest)
	g.ctx, g.visit.cancel = context.WithCancel(ctx)
	g.visit.Visit = a.door.Receive(g.guest, again)
	defer func() {
		if err == nil {
			a.stream.guest.Store(nil)
		}
		g.guest.seal()
		g.visit.end(err)
	}()
	if err := g.schedule(); err != nil {
		return err
	}
	a.idle = g.interrupted
	a.out = append(a.out, a.opening...)
	for packets := 0; packets < maxPackets; packets++ {
		if err := g.pass(); err != nil {
			return err
		}
		id, r, err := a.next()
		if err != nil {
			return err
		}
		if packets += r.Remaining() / packetWeight; id == a.ids.config.in.alive {
			packets-- // there is one every now and then for as long as it takes
		}
		if done, err := g.handle(id, r); err != nil {
			return err
		} else if done {
			g.guest.seal()
			return a.release()
		}
	}
	return refuse("disconnect.exceeded_packet_rate")
}

// schedule begins the wait for the next keep-alive.
func (g *configuration) schedule() error {
	g.due = time.Now().Add(g.beatInterval)
	return g.listen()
}

func (g *configuration) listen() error {
	g.guest.mu.Lock()
	defer g.guest.mu.Unlock()
	return g.raw.SetReadDeadline(g.due)
}

// interrupted runs while the reader waits, because it is time for a keep-alive or because somebody has something to send.
func (g *configuration) interrupted() error {
	if time.Now().Before(g.due) {
		if err := g.listen(); err != nil {
			return err
		}
	} else if err := g.keepAlive(); err != nil {
		return err
	}
	if err := g.pass(); err != nil {
		return err
	}
	return g.flush()
}

// keepAlive also finds out who is gone. The client leaves when it hears nothing for 30 seconds.
func (g *configuration) keepAlive() error {
	if g.beating {
		return refuse("disconnect.timeout")
	}
	g.beat, g.beating = time.Now().UnixMilli(), true
	if g.stage != silent {
		g.begin(g.ids.config.out.alive).I64(g.beat)
		g.end()
	}
	return g.schedule()
}

// pass sends what others have left, and lets the client go on when it is time.
func (g *configuration) pass() error {
	queue, ready, err := g.guest.take()
	if g.out = append(g.out, queue...); err != nil {
		return err
	}
	if ready && g.stage != silent {
		g.sendFinish()
	}
	return nil
}

func (g *configuration) handle(id int32, r *wire.Reader) (done bool, err error) {
	body := r.Rest()
	if m, err := g.guest.understand(id, body); err != nil {
		return false, invalid("configuration packet %#x: %w", id, err)
	} else if m != nil {
		g.visit.Hear(m)
	}
	r.Reset(body)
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
		switch channel := r.Identifier(); {
		case channel == brandChannel:
			g.player.Brand = r.String(maxBrand)
		case channel == modsChannel && g.Data.Version.Protocol >= firstWithMods:
			g.player.Mods = readMods(r)
		default:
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
	case in.finish, in.agreed:
	case in.cookie:
		if !g.guest.answered() {
			return false, refuse("multiplayer.disconnect.unexpected_query_response")
		}
		r.Rest()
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
	case in.agreed:
		if g.waiting != agreement {
			return false, invalid("nobody has asked for an agreement")
		}
		g.offerPack()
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

func readMods(r *wire.Reader) []port.Mod {
	mods := make([]port.Mod, r.Count(maxMods, 2))
	for i := range mods {
		mods[i].Name = readName(r, maxModName)
		mods[i].Properties = make([]port.ModProperty, r.Count(maxModProperties, 2))
		for j := range mods[i].Properties {
			mods[i].Properties[j] = port.ModProperty{Name: readName(r, maxPropertyName), Value: r.String(maxPropertyValue)}
		}
	}
	return mods
}

func readName(r *wire.Reader, limit int) key.Key {
	name := key.Named(r.String(limit))
	if !name.Valid() {
		r.Fail(errName)
	}
	return name
}

func (g *configuration) sendRegistries(hasVanilla bool) {
	// Only one answer to the known packs is accepted. Keep its frames in
	// the server's buffer until the next flush, between the other packets.
	g.beforeRegistry = len(g.out)
	if hasVanilla {
		g.registryFrames = g.vanilla
	} else {
		g.registryFrames = g.full
	}
	rules := ""
	if g.Conduct != nil {
		rules = g.Conduct(g.player.Settings.Locale)
	}
	if rules = g.visit.Rules(g.ctx, *g.player, rules); rules == "" {
		g.offerPack()
		return
	}
	g.begin(g.ids.config.out.conduct).String(rules)
	g.end()
	g.waiting = agreement
}

func (g *configuration) offerPack() {
	if g.Pack == nil {
		g.prepare()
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
	g.prepare()
	return nil
}

// prepare gives the door its turn, which may show the client something and ask it for answers.
func (g *configuration) prepare() {
	g.waiting = prepared
	g.visit.begin(g.ctx, g.guest, *g.player)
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
