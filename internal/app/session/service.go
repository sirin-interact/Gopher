// Package session takes players from admission to the end of their connection.
package session

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// Place is where an entity goes, always in absolute numbers. Relative says which of them were given as offsets, so that the
// client can move on smoothly: 1 x, 2 y, 4 z, 8 yaw, 16 pitch and 32, 64, 128 for the speed along x, y and z.
type Place struct {
	Level    *tick.Level
	Pos      geom.Vec3
	Rot      geom.Rot
	Relative int32
}

// Avatar is the entity of a player that is about to join.
type Avatar struct {
	Body           *entity.Entity
	At             Place
	Mode, Previous int8 // Previous is -1 when there is none
	Death          *out.Death
	PortalCooldown int32
	// Force may change the mode, and returns it, once Player has its body. It may be nil.
	Force func(*Player) (mode int8)
}

// Step is what the blocks say about a step of a player.
type Step struct {
	Got     geom.Vec3 // how far the player gets
	Stuck   bool      // the player is inside a block already, only told of somebody who does not get all the way
	Blocked bool      // at the end the player would be in a block that is not in the way now
	Loaded  bool      // false when a chunk is missing, then the rest means nothing
}

// Game owns the entities of players. The tick goroutine calls it.
type Game interface {
	// Create makes the entity of a player from saved data, which is nil for somebody new.
	Create(p port.Profile, saved *nbt.Compound) (Avatar, error)
	// Place is where somebody with this data would begin. Its level is nil when no world is open.
	Place(saved *nbt.Compound) Place
	// Approach loads the land at a place and calls done, perhaps at once, when it is there or cannot be had.
	Approach(at Place, done func())
	Save(*entity.Entity) *nbt.Compound
	// Join puts a new player into a level. Move puts it somewhere else, perhaps in another level, also after it died, and returns the
	// level that it is in then. Leave takes it out of the world. None of them asks plugins or tells the client of the player.
	Join(e *entity.Entity, at Place)
	Move(e *entity.Entity, to Place) *tick.Level
	Leave(*entity.Entity)
	// Free takes a player off its vehicle and everything off the player, in whatever level it is. Departs takes it off its vehicle before it
	// goes somewhere else, unless a plugin objects. Rouse gets it out of its bed.
	Free(*entity.Entity)
	Departs(*entity.Entity) bool
	Rouse(*entity.Entity)
	// Look and Walk carry out what a client has done. Walk returns false when the player is dead or somewhere else afterwards.
	Look(*entity.Entity, geom.Rot)
	Walk(e *entity.Entity, to geom.Vec3, ground bool) bool
	// Step looks at the blocks in the way of a player and changes nothing.
	Step(l *tick.Level, e *entity.Entity, by geom.Vec3) Step
	// Stands reports whether a block is less than depth below the feet of a player, or around them. It is true where a chunk is missing.
	Stands(l *tick.Level, e *entity.Entity, depth float64) bool
	// Floats reports whether e may stay in the air, because it can fly or because a fluid, a ladder or the like holds it.
	// It is not asked about players with something right below their feet.
	Floats(l *tick.Level, e *entity.Entity) bool
	// Strolls is asked at the start of a tick whether the workers may let players walk. Each of them calls Stroll and Rests with its own
	// number, and for different players. Stroll is Look and Walk after Step, for ways that nobody else could notice. It reports false, and
	// changes nothing, for all others. When the player crosses into another chunk, Strolled follows on the tick goroutine.
	Strolls() bool
	Stroll(worker int, l *tick.Level, e *entity.Entity, to geom.Vec3, r geom.Rot) (ok, crosses bool)
	Strolled(*entity.Entity)
	// Rests reports whether a player certainly stands on something. For others Stands knows.
	Rests(worker int, l *tick.Level, e *entity.Entity) bool
	// Hurries reports whether somebody has to be stopped who moves too quickly.
	Hurries(l *tick.Level, e *entity.Entity) bool
	// Own appends what only the player is told on entering a level: abilities, health, experience, inventory, effects.
	Own(e *entity.Entity, dst []out.Message) []out.Message
	// Configure takes over what others see of the settings of a client.
	Configure(*entity.Entity, in.Settings)
}

// Worlds describes levels to the clients that enter them. The tick goroutine calls it.
type Worlds interface {
	// Login fills in everything that does not depend on the player.
	Login(*tick.Level) out.Login
	// Scene appends the border, the clocks, the spawn point and the weather.
	Scene(l *tick.Level, dst []out.Message) []out.Message
}

// Commands runs what players type. The tick goroutine calls it.
type Commands interface {
	Run(p *Player, line string)
	// Suggest completes a line. start counts UTF-16 units.
	Suggest(p *Player, line string) (start int, list []out.Suggestion)
	Tree(*Player) *out.Commands
}

// Access holds the lists that decide about a login. Players are listed by their dashed UUID, addresses in their usual form.
type Access struct{ Ops, Whitelist, Bans, AddressBans port.AccessList }

type Settings struct {
	MOTD        text.Text
	Icon        []byte
	VersionName string
	Contact     string     // for owners of server lists
	Links       []out.Link // in the pause menu
	Hidden      bool       // does not answer to the server list
	Anonymous   bool       // the server list shows no names
	Sample      int        // names that the server list shows, 0 for the usual number and less for none

	Max              int
	Joins            int  // in one tick, 0 for no limit
	Online           bool // accounts are verified, so clients can make a chat session
	Secure           bool // whoever has an account has to sign what it says
	Direct           bool // no proxy may change or hold back what players say, so a wrong signature is refused also without Secure
	View, Simulation int32
	Whitelist        bool

	AllowFlight     bool
	MovedTooQuickly float64 // multiplier of the allowed speed, 10 when it is 0
	MovedWrongly    float64 // tolerated squared distance from where the blocks let a player go, 0.0625 when it is 0
	IdleTimeout     time.Duration
	Autosave        uint64 // ticks between two saves of a player, 0 for never
	LogCommands     bool

	// Who writes faster than one line a second has written too much after so many. 0 stands for the usual number, and less
	// for no limit. Commands that begin with one of Unlimited do not count.
	ChatLines, CommandLines int
	Unlimited               []string
	NoTab                   bool // clients neither learn the commands nor get suggestions
	Tabs, Recipes           Spam // requests for suggestions, and clicks in the recipe book

	NoLegacy bool     // clients before 1.7 get no answer
	Doors    []string // the ids that open the server, empty when none is needed

	HideAddrs bool // in the log

	// These replace the usual messages when they are set.
	Full, NotWhitelisted, Flying, FlyingVehicle text.Text
	Closed                                      text.Text // while nobody can log in
}

// Spam limits what a client asks for. The count rises by Step each time and falls by one per tick. Without Most there is no limit.
type Spam struct{ Step, Most int }

func (s Settings) completed() *Settings {
	if s.MovedTooQuickly == 0 {
		s.MovedTooQuickly = usualSpeed
	}
	if s.MovedWrongly == 0 {
		s.MovedWrongly = usualTolerance
	}
	s.Sample, s.ChatLines, s.CommandLines = cmp.Or(s.Sample, sampleSize), cmp.Or(s.ChatLines, mostLines), cmp.Or(s.CommandLines, mostLines)
	return &s
}

type Options struct {
	Loop      tick.Loop
	Now       func() time.Duration // the clock that keep-alives are stamped with
	Left      func() time.Duration // how long something may take without holding up the next tick, nil for any time
	Data      *registry.Data
	Publisher *publish.Publisher
	Encode    func(out.Message) ([]byte, error) // makes a frame, on any goroutine
	Store     port.PlayerStore
	Access    Access
	Game      Game
	Worlds    Worlds
	Commands  Commands
	Notary    port.Notary                                        // nil when no chat is signed
	Events    Events                                             // nil without plugins
	May       func(p *Player, level int, permission string) bool // nil: operators of that level
	Plain     func(text.Text) string                             // renders a text for the log, with section signs for colours
	NameOf    func(*Player) text.Text                            // how messages call a player, nil for Name
	TeamNames func(*Player) bool                                 // whether chat calls a player by NameOf, as in the game; nil: always by the bare name
	Static    []out.Message                                      // sent to everybody after the login, such as recipes
	Settings  Settings
	WorldName func(*tick.Level) string    // for the log, nil for the name of the dimension
	Changed   func(before, now *Settings) // hears of every change, may be nil
	Log       tick.Logger
}

// Service implements port.Door and server.Players. Methods without a note belong to the tick goroutine.
type Service struct {
	opt      Options
	reaches  map[*tick.Level]reach // of the levels that have their own
	sends    map[*tick.Level]int32 // chunks, for those that get fewer than they see
	most     int32                 // chunks that anybody sees and that run around him, or 0, see Narrow
	log      tick.Logger
	events   Events
	settings atomic.Pointer[Settings]
	strict   bool // clients report the end of their ticks and move at most once in each
	settled  bool // clients say where a teleport left them
	ranks    [len(rankEvents)]registry.EntityEvent

	reports  playerReports
	gate     gate
	passes   passes
	passage  passage
	doorstep chan struct{}
	saves    *saver

	visiting sync.Mutex
	visitors map[*Visitor]struct{} // whose clients are being configured

	now       uint64
	began     time.Duration             // the tick, on the clock of opt.Now
	elapsed   int                       // ticks of the clients since the one before
	players   []*Player                 // in the order they joined
	groups    []*tabGroup               // in the same order, without those who are not on the list yet
	told      int                       // how many of them have sent their pings in this round
	tabList   out.PlayerInfo            // scratch for initial lists and latency updates
	dismissed []*Player                 // who leave as soon as what goes on is over
	byLevel   map[*tick.Level][]*Player // in the order they entered each level
	online    atomic.Pointer[[]*Player]
	byBody    map[entity.ID]*Player
	byID      map[[16]byte]*Player
	handlers  map[reflect.Type]func(*Player, in.Message)
	turns     []*Player
	strolls   []stroll // by turn
	follows   bool     // the workers leave moves that reach the event threshold to Run
	tickEnds  bool     // somebody wants to hear of the end of a client's tick
	static    []*buf.Frame
	said      said
}

var (
	_ port.Door  = (*Service)(nil)
	_ port.Inbox = (*Player)(nil)
)

const (
	protocol26_3 = 777
	protocol26_4 = 779
)

// rankEvents tell a client its operator level, which is the index.
var rankEvents = [...]string{"PERMISSION_LEVEL_ALL", "PERMISSION_LEVEL_MODERATORS", "PERMISSION_LEVEL_GAMEMASTERS", "PERMISSION_LEVEL_ADMINS", "PERMISSION_LEVEL_OWNERS"}

func New(o Options) *Service {
	s := &Service{
		opt: o, log: o.Log, events: o.Events, byBody: map[entity.ID]*Player{}, byID: map[[16]byte]*Player{},
		byLevel:  map[*tick.Level][]*Player{},
		handlers: map[reflect.Type]func(*Player, in.Message){}, doorstep: make(chan struct{}, doorstepSize), visitors: map[*Visitor]struct{}{},
		strict:  o.Data.Version.Protocol >= protocol26_4,
		settled: o.Data.Version.Protocol >= protocol26_3,
	}
	if s.events == nil {
		s.events = NoEvents{}
	}
	if s.opt.WorldName == nil {
		s.opt.WorldName = func(l *tick.Level) string { return string(l.Dim.Key) }
	}
	if s.opt.NameOf == nil {
		s.opt.NameOf = (*Player).Name
	}
	for level, name := range rankEvents {
		var err error
		if s.ranks[level], err = o.Data.EntityEvent(name); err != nil {
			s.log.Errorf("Operators cannot be told their level: %v", err)
		}
	}
	s.settings.Store(o.Settings.completed())
	s.online.Store(&[]*Player{})
	s.passes.now = o.Now
	s.saves = newSaver(o.Store, o.Log)
	return s
}

// Attach registers the input phase with the engine.
func (s *Service) Attach(e interface {
	AddInput(tick.Serial)
	AddEnd(tick.Serial)
}) {
	e.AddInput(s)
	e.AddEnd(farewells{s})
}

func (s *Service) Name() string { return "players" }

// farewells is the system that ends the sessions of those who were sent away while something was going on.
type farewells struct{ s *Service }

func (farewells) Name() string     { return "farewells" }
func (f farewells) Run(*tick.Tick) { f.s.partAll() }

func (s *Service) partAll() {
	for len(s.dismissed) > 0 { // those who hear of one may send away others
		list := s.dismissed
		s.dismissed = nil
		for _, p := range list {
			p.parts()
		}
	}
}

// Handle registers who deals with a message that sessions leave to the game. Confirming block changes is not part of that.
func Handle[M in.Message](s *Service, f func(*Player, M)) {
	s.handlers[reflect.TypeFor[M]()] = func(p *Player, m in.Message) { f(p, m.(M)) }
}

// Settings returns the current settings. Any goroutine may call it, nobody may change the result.
func (s *Service) Settings() *Settings { return s.settings.Load() }

// Opens reports whether a client that names this id may see and enter the server. Any goroutine may ask.
func (s *Service) Opens(id string) bool {
	doors := s.Settings().Doors
	return len(doors) == 0 || slices.Contains(doors, id)
}

// Change replaces the settings and tells the clients what concerns them.
func (s *Service) Change(f func(*Settings)) {
	old := s.settings.Load()
	next := *old
	f(&next)
	s.settings.Store(next.completed())
	if s.opt.Changed != nil {
		s.opt.Changed(old, &next)
	}
	if next.View != old.View || next.Simulation != old.Simulation {
		for _, p := range s.players {
			p.reach(false)
		}
	}
}

// reach is how many chunks away players see a level, and how many around them are alive.
type reach struct{ view, simulation int32 }

// Reach returns the distances for a level, which are those of the settings unless it has its own.
func (s *Service) Reach(l *tick.Level) (view, simulation int32) {
	set, own := s.Settings(), s.reaches[l]
	return cmp.Or(own.view, set.View), cmp.Or(own.simulation, set.Simulation)
}

// Narrow lets nobody see more than so many chunks away, nor have more of them run around him, or everybody as before with 0. It is for a server without memory for more. Clients and plugins hear of it as if
// a plugin had set the distances of each player.
func (s *Service) Narrow(chunks int32) {
	s.most = chunks
	for _, p := range s.players {
		p.reach(false)
	}
}

// SetReach gives a level distances of its own, 0 for those of the settings.
func (s *Service) SetReach(l *tick.Level, view, simulation int32) {
	if s.reaches == nil {
		s.reaches = map[*tick.Level]reach{}
	}
	if s.reaches[l] = (reach{view, simulation}); view == 0 && simulation == 0 {
		delete(s.reaches, l)
	}
	for _, p := range s.players {
		if p.level == l {
			p.reach(false)
			p.viewer.Revive()
		}
	}
}

// Sends returns how many chunks away players in a level get what they see.
func (s *Service) Sends(l *tick.Level) int32 {
	view, _ := s.Reach(l)
	return min(view, cmp.Or(s.sends[l], view))
}

// SetSends sends the players in a level fewer chunks than they could see, 0 for all of them.
func (s *Service) SetSends(l *tick.Level, chunks int32) {
	if s.sends == nil {
		s.sends = map[*tick.Level]int32{}
	}
	if s.sends[l] = chunks; chunks == 0 {
		delete(s.sends, l)
	}
	for _, p := range s.players {
		if p.level == l {
			p.reach(false)
		}
	}
}

// Accept opens or closes the server for logins. Closing also refuses everybody who was admitted but is not in the game yet.
func (s *Service) Accept(open bool) {
	if s.gate.set(open); !open {
		s.turnAway()
	}
}

func (s *Service) Online() int { return len(s.players) }

// Players returns everybody in the game in the order they joined. Any goroutine may call it, nobody may change the result.
func (s *Service) Players() []*Player { return *s.online.Load() }

// PlayersIn lists sessions in the order they entered the level. The tick
// goroutine may read the result until the next join, quit or respawn.
func (s *Service) PlayersIn(l *tick.Level) []*Player { return s.byLevel[l] }

func (s *Service) enterLevel(p *Player, l *tick.Level) {
	p.level = l
	s.byLevel[l] = append(s.byLevel[l], p)
}

func (s *Service) leaveLevel(p *Player) {
	l := p.level
	list := slices.DeleteFunc(s.byLevel[l], func(other *Player) bool { return other == p })
	if len(list) == 0 {
		delete(s.byLevel, l)
	} else {
		s.byLevel[l] = list
	}
}

// Of returns the player with this body, or nil.
func (s *Service) Of(id entity.ID) *Player { return s.byBody[id] }

func (s *Service) ByID(id [16]byte) *Player { return s.byID[id] }

func (s *Service) ByName(name string) *Player {
	for _, p := range s.players {
		if strings.EqualFold(p.profile.Name, name) {
			return p
		}
	}
	return nil
}

// Saved returns the newest data of somebody who is away, also when it is still on the way to the disk, and nil for somebody new.
// It may block. Any goroutine may call it.
func (s *Service) Saved(ctx context.Context, id [16]byte) (*nbt.Compound, error) {
	return s.saves.load(ctx, id)
}

// PutSaved replaces the data of a player who is away. Any goroutine may call it.
func (s *Service) PutSaved(id [16]byte, data *nbt.Compound) { s.saves.put(id, data) }

// Keep saves other data for somebody who is away. It returns false for a player who is here.
func (s *Service) Keep(id [16]byte, data *nbt.Compound) bool {
	if s.ByID(id) != nil {
		return false
	}
	s.saves.put(id, data)
	return true
}

// Save writes the data of all players in the background and then calls done from any goroutine.
// It also runs after a crash, so one broken player must not stop the others from being saved.
func (s *Service) Save(done func(error)) {
	var errs []error
	for _, p := range s.players {
		err := work.Protected(func() error { s.saves.put(p.profile.ID, s.opt.Game.Save(p.body)); return nil })
		if err != nil {
			err = saveError(p.profile.ID, err)
			s.log.Errorf("Cannot %v", err)
			errs = append(errs, err)
		}
	}
	s.saves.flush(func(err error) { done(errors.Join(append(errs, err)...)) })
}

// SaveOne writes the data of one player in the background.
func (s *Service) SaveOne(p *Player) { s.saves.put(p.profile.ID, s.opt.Game.Save(p.body)) }

// Disconnect ends all sessions, also those that have not begun yet.
func (s *Service) Disconnect(reason text.Text) {
	s.sendAway(reason)
	for _, p := range slices.Clone(s.players) {
		p.end(reason)
	}
}

const (
	latencyEvery = 600 // ticks
	clientTick   = 50 * time.Millisecond
)

// Items prepares a tick, in which Run handles what the players sent since the last one.
func (s *Service) Items(t *tick.Tick) int {
	s.now = t.Number
	s.partAll()
	s.elapsed = int((s.opt.Now() - s.began) / clientTick)
	s.began += time.Duration(s.elapsed) * clientTick
	s.passage.tick()
	s.next()
	s.turns = append(s.turns[:0], s.players...)
	s.strolls = append(s.strolls[:0], make([]stroll, len(s.turns))...)
	s.tickEnds = s.events.ClientTicks() || s.handlers[reflect.TypeFor[in.TickEnd]()] != nil
	if !s.opt.Game.Strolls() {
		return 0
	}
	s.follows = s.events.Follows()
	return (len(s.turns) + playersPerItem - 1) / playersPerItem
}

func (s *Service) Run(*tick.Tick) {
	for i, x := range s.strolls {
		if x.crossed {
			s.opt.Game.Strolled(s.turns[i].body)
		}
	}
	for i, p := range s.turns {
		if !s.strolls[i].done && !p.gone {
			p.turn()
		}
	}
	clear(s.turns)
	s.sendPings()
}

func (s *Service) list() {
	list := slices.Clone(s.players)
	s.online.Store(&list)
}

// Greet replaces the messages that everybody gets after the login.
func (s *Service) Greet(with []out.Message) { s.opt.Static, s.static = with, nil }

// Broadcast shows a system message to everybody and writes it to the log.
func (s *Service) Broadcast(t text.Text) {
	s.log.Infof("%s", s.opt.Plain(t))
	s.opt.Publisher.Readers(&out.SystemChat{Text: t})
}
