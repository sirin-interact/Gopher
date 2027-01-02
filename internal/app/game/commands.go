package game

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/sites"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const lookupTimeout = 15 * time.Second

func (g *Game) addCommands() {
	o := &g.opt
	env := cmds.Env{
		Data: g.data, Lang: g.lang, Version: o.Version, Newer: o.Newer, Stop: o.Stop, Restart: o.Restart, Settings: census{g}, Watch: o.Engine, Machine: o.Machine, Lands: g.chunks, Profiler: o.Profiler, Discreet: o.QuietConsole, Unknown: o.Unknown,
		Print:   func(line string) { g.log.Infof("%s", line) },
		Levels:  g.openLevels,
		Seed:    func(l *tick.Level) int64 { return g.land(l).seed },
		Players: crowd{g}, Entities: population{g}, Components: components{g}, Chat: chat{g}, Modes: modes{g}, Mover: mover{g},
		Inventories: pockets{g}, Blocks: g.blocks, Spawner: spawner{g}, Vitals: vitals{g}, Experience: experience{g}, Beings: bodily{g}, Display: display{g}, Rates: g.rates,
		DefaultMode: func(mode uint8) { g.opt.Mode = mode }, ForceMode: g.forceMode,
		Clocks: timepiece{g, plugapi.SkipCommand}, Rules: rules{g}, Difficulty: rules{g}, Weather: weather{g}, Spawns: decrees{spawns{g}}, Borders: borders{g}, Saver: saver{g}, Scoreboard: g.boards,
		Advancements: g.progress, Recipes: g.progress, Forced: g.chunks, Reach: g.open, Fetch: g.fetch, Pace: o.Engine, Locator: g.locator(), Templates: g.templates, Painter: g.painter(), Packs: g.packsOf(), Cameras: cameras{g}, Marks: marks{g}, Interests: landmarks{g},
		Check: func(m out.Message) error { _, err := g.opt.Encode(m); return err },
		Access: &cmds.Access{
			Ops: o.Lists.Ops, Whitelist: o.Lists.Whitelist, Bans: o.Lists.Bans, AddressBans: o.Lists.AddressBans,
			Door: keeper{g}, Profiles: profiles{g}, OpLevel: o.OpLevel,
		},
		Parts: g.parts(), Ways: o.Ways,
	}
	if g.api != nil {
		env.Changes = g.api
		env.Decorated = func(p cmds.Player, line text.Text) text.Text {
			if p == nil {
				return g.api.Decorated(nil, line)
			}
			return g.api.Decorated(personIn(p).body, line)
		}
		env.Host = g.api.Reports()
	}
	g.commands = cmds.New(env)
	o.Engine.OnPace(g.tellPace, g.commands.Sprinted)
	if err := g.commands.AddAliases(o.Aliases); err != nil {
		g.log.Warnf("%v", err)
	}
}

func (g *Game) openLevels() []*tick.Level {
	list := make([]*tick.Level, 0, len(g.lands)) // commands ask for it again and again
	for l := range g.all() {
		if l.level != nil {
			list = append(list, l.level)
		}
	}
	return list
}

// Execute runs a line of the console. Any goroutine may call it; the answers go to the log.
func (g *Game) Execute(line string) {
	g.opt.Engine.Post(func() { g.execute(line) })
}

// Complete completes a line of the console. Any goroutine but the one of the ticks.
func (g *Game) Complete(ctx context.Context, line string) (list []string) {
	if g.opt.Engine.Ask(ctx, func() { list = g.complete(line) }) != nil {
		return nil
	}
	return list
}

// player is a person as commands see it. Two of them are equal when they stand for the same person.
type player struct{ *person }

func (p player) May(level int, permission string) bool { return p.session.May(level, permission) }
func (p player) Name() text.Text                       { return p.game.decorated(p.person) }
func (p player) Send(t text.Text)                      { p.session.Send(t) }
func (p player) Login() string                         { return p.session.Login() }
func (p player) Body() *entity.Entity                  { return p.body.Entity }
func (p player) Mode() uint8                           { return p.session.Mode() }
func (p player) Level() int32                          { return p.body.XP.Level }
func (p player) Addr() netip.Addr                      { return p.session.Addr() }

func personIn(p cmds.Player) *person { return p.(player).person }

func (g *Game) listOnline() {
	g.online = make([]cmds.Player, len(g.people))
	for i, p := range g.people {
		g.online[i] = player{p}
	}
}

// typed runs what players write behind a slash.
type typed struct{ *Game }

func (t typed) source(p *session.Player) *cmds.Source {
	return cmds.PlayerSource(player{t.personOf(p.Body())}, p.Level())
}

func (t typed) Run(p *session.Player, line string) { t.commands.Run(t.source(p), line) }

func (t typed) Suggest(p *session.Player, line string) (int, []out.Suggestion) {
	return t.commands.Suggest(t.source(p), line)
}

func (t typed) Tree(p *session.Player) *out.Commands { return t.commands.Tree(p, t.opt.Namespaces) }

type crowd struct{ *Game }

func (c crowd) Online() []cmds.Player { return c.online }
func (c crowd) Max() int              { return c.sessions.Settings().Max }

func (c crowd) Of(e *entity.Entity) (cmds.Player, bool) {
	if p := c.personOf(e); p != nil {
		return player{p}, true
	}
	return nil, false
}

func (c crowd) Sees(viewer, other cmds.Player) bool {
	return !personIn(viewer).session.Viewer().Hides(other.Body().UUID)
}

type population struct{ *Game }

func (p population) Each(l *tick.Level, visit func(*entity.Entity) bool) {
	for e := range l.Ents.(*entity.Index).All() {
		if !visit(e) {
			return
		}
	}
}

func (population) Alive(e *entity.Entity) bool {
	l := entities.LivingOf(e)
	return l == nil || !l.Dead()
}

func (p population) CustomName(e *entity.Entity) (text.Text, bool) {
	slot := p.entities.Types.Slot("Entity", "DATA_CUSTOM_NAME")
	if int(slot) >= len(e.Meta) {
		return text.Text{}, false
	}
	name, _ := e.Meta[slot].(*text.Text)
	if name == nil {
		return text.Text{}, false
	}
	return *name, true
}

func (p population) TypeName(e *entity.Entity) text.Text { return p.entities.TypeName(e) }

// Passes reports whether an entity passes a predicate of the datapacks.
func (p population) Passes(e *entity.Entity, name key.Key) (passes, known bool) {
	test, err := p.goods.Loot.Predicate(name)
	l := p.entities.Level(e)
	if err != nil || l == nil {
		return false, err == nil
	}
	sky := heavens{p.Game}
	return test(&loot.Context{
		Rand: p.rand, At: block.At(e.Body.Pos), Exact: e.Body.Pos, IsExact: true, World: sites.Site{Level: l, Data: p.data}, This: p.entities.About(e),
		Rain: sky.Raining(l), Thunder: sky.Thundering(l),
	}), true
}

func (p population) Advanced(who cmds.Player, advancement key.Key, criterion string) bool {
	return p.progress.Has(who.Body(), advancement, criterion)
}

func (p population) Save(e *entity.Entity) *nbt.Compound {
	if who, ok := e.Logic.(*entities.Player); ok {
		return p.entities.ShowVehicle(who, p.entities.SavePlayer(who))
	}
	return p.entities.Describe(e)
}

type components struct{ *Game }

func (c components) Check(id registry.ID, value any) (any, error) {
	v, err := c.read(id, value)
	if err == nil && c.opt.Refuse != nil {
		err = c.opt.Refuse(id, v)
	}
	return v, err
}

func (c components) read(id registry.ID, value any) (any, error) {
	name := string(c.items.Name("minecraft:data_component_type", id))
	patch, err := c.items.DecodePatch(nbt.NewCompound().Put(name, value))
	if err != nil {
		return nil, err
	}
	if patch == nil || len(patch.Set) != 1 {
		return nil, fmt.Errorf("%s has no value", name)
	}
	return patch.Set[0].Data, nil
}

func (c components) Get(s item.Stack, id registry.ID) (any, bool) { return c.items.Get(s, id) }

// Component turns the saved form of an item component into the one the game works with. Any goroutine.
func (g *Game) Component(id registry.ID, saved any) any {
	if v, err := (components{g}).read(id, saved); err == nil {
		return v
	}
	return saved
}

// chat delivers what commands say.
type chat struct{ *Game }

// decorated is the whole line as clients show it for a type of message.
func (c chat) decorated(l *cmds.Line) text.Text {
	r := c.data.Reg["minecraft:chat_type"]
	var form *nbt.Compound
	if id := r.ID(l.Type); id != registry.None {
		form, _ = r.Values[id].Compound("chat")
	}
	content := text.Plain(l.Content)
	if l.Shown != nil {
		content = *l.Shown
	}
	parts := map[string]text.Text{"sender": l.From.Name(), "content": content}
	if l.Target != nil {
		parts["target"] = *l.Target
	}
	name, _ := form.String("translation_key")
	var args []any
	list, _ := form.List("parameters")
	for i := range list.Len() {
		parameter, _ := list.Items[i].(string)
		args = append(args, parts[parameter])
	}
	t := command.Translate(name, args...)
	style, _ := form.Compound("style")
	if whole, ok := t.Value.(*nbt.Compound); ok && style.Len() > 0 {
		styled := whole.Clone()
		for k, v := range style.All() {
			styled.Put(k, v)
		}
		t.Value = styled
	}
	return t
}

// message returns nil when the player may not say this.
func (c chat) message(l *cmds.Line) *out.PlayerChat {
	proof, ok := personIn(l.From.Player).session.Vouched(l.Content)
	if !ok {
		return nil
	}
	return &out.PlayerChat{Proof: proof, Sender: l.From.Player.Body().UUID, Content: l.Content, Time: time.Now().UnixMilli(), Shown: l.Shown,
		Type: c.data.ID("minecraft:chat_type", l.Type), Name: l.From.Name(), Target: l.Target}
}

func (c chat) Everyone(l cmds.Line) {
	if l.From.Player == nil {
		line := c.decorated(&l)
		c.log.Infof("%s%s", session.Mark(nil), c.lang.Coded(line))
		c.publisher.Readers(&out.SystemChat{Text: line})
		return
	}
	if m := c.message(&l); m != nil {
		c.log.Infof("%s%s", session.Mark(m.Proof), c.lang.Coded(c.decorated(&l)))
		c.sessions.Tell(m, c.sessions.Players())
	}
}

func (c chat) Only(p cmds.Player, l cmds.Line) {
	if l.From.Player == nil {
		p.Send(c.decorated(&l))
		return
	}
	if m := c.message(&l); m != nil {
		c.sessions.Tell(m, []*session.Player{personIn(p).session})
	}
}

type modes struct{ *Game }

func (m modes) SetMode(p cmds.Player, mode uint8) (changed bool, why text.Text) {
	cause, who := entities.ModeByCommand, personIn(p)
	if m.keyed {
		cause = entities.ModeByKeys
	}
	changed = m.setMode(who, entities.Mode(mode), cause)
	return changed, who.body.ModeNote
}

func (g *Game) setMode(p *person, m entities.Mode, why entities.ModeCause) bool {
	if !g.entities.SetModeFor(p.body, m, why) {
		return false
	}
	p.session.SetMode(uint8(m))
	return true
}

// forceMode returns how many have changed.
func (g *Game) forceMode(mode uint8) (n int) {
	if !g.opt.ForceMode {
		return 0
	}
	for _, p := range slices.Clone(g.people) { // plugins may throw somebody out
		if p.here && g.setMode(p, entities.Mode(mode), entities.ModeByDefault) {
			n++
		}
	}
	return n
}

const byCommand = "COMMAND"

type mover struct{ *Game }

func (m mover) Teleport(e *entity.Entity, to cmds.Place) *entity.Entity {
	defer entities.KeepFall(e)()
	came := e
	if p := m.personOf(e); p != nil {
		if p.body.Dead() && p.body.Removed != entity.Alive {
			return e // it stays where it died until it asks for a new life, and the command says nothing of that, as on Paper
		}
		if _, asleep := p.body.Asleep(); asleep {
			was := p.body.Body
			if m.entities.WakeUp(p.body); !p.alive() {
				return nil
			}
			if _, asleep = p.body.Asleep(); asleep {
				return e // a plugin keeps it there, and the command says nothing of that, as on Paper
			}
			to = shifted(to, &was, &p.body.Body)
			if p.body.Placed() {
				p.session.Put()
			}
		}
		if !p.session.Teleport(session.Place(to), byCommand) {
			return nil
		}
	} else if m.open(to.Level, to.Pos) != nil {
		return nil
	} else if came = m.entities.Teleport(e, entities.Place{Level: to.Level, Pos: to.Pos, Rot: to.Rot}, byCommand); came == nil {
		return nil
	}
	if came != e {
		m.blocks.Track(to.Level, came)
		for _, x := range m.entities.Party(came) {
			m.blocks.Track(to.Level, x.Entity)
		}
	}
	// It goes on along the axes that were given as offsets, but it neither rises nor falls. Plugins may name the same cause for theirs.
	m.entities.Brake(came, to.Relative&keepsSpeedX != 0, false, to.Relative&keepsSpeedZ != 0)
	return came
}

// shifted adds to what was given as an offset how somebody has moved since it was worked out.
func shifted(to cmds.Place, was, now *entity.Body) cmds.Place {
	by := now.Pos.Minus(was.Pos)
	for bit, x := range [...]struct{ v, by *float64 }{{&to.Pos.X, &by.X}, {&to.Pos.Y, &by.Y}, {&to.Pos.Z, &by.Z}} {
		if to.Relative>>bit&1 != 0 {
			*x.v += *x.by
		}
	}
	if to.Relative&yaws != 0 {
		to.Rot.Yaw += now.Rot.Yaw - was.Rot.Yaw
	}
	if to.Relative&pitches != 0 {
		to.Rot.Pitch += now.Rot.Pitch - was.Rot.Pitch
	}
	return to
}

// Bits of cmds.Place.Relative.
const (
	yaws        = 8
	pitches     = 16
	keepsSpeedX = 32
	keepsSpeedZ = 128
)

type pockets struct{ *Game }

// Give leaves out what the item has anyway, so that it goes together with others of its kind.
func (k pockets) Give(p cmds.Player, s item.Stack) {
	personIn(p).screen.Give(k.items.Overlay(item.Stack{Item: s.Item, Count: s.Count}, s.Patch))
}

func (k pockets) Clear(p cmds.Player, match func(item.Stack) bool, most int) int {
	return personIn(p).screen.Clear(match, most)
}

func (k pockets) Held(e *entity.Entity) (item.Stack, bool) {
	l := entities.LivingOf(e)
	if l == nil {
		return item.Stack{}, false
	}
	if p := k.personOf(e); p != nil {
		return p.screen.Inv.Get(p.body.Held), true
	}
	return l.Gear[entities.MainHand], true
}

func (k pockets) SetHeld(e *entity.Entity, s item.Stack) {
	if p := k.personOf(e); p != nil {
		p.screen.Inv.Set(p.body.Held, s)
	} else if l := entities.LivingOf(e); l != nil {
		l.Gear[entities.MainHand] = s
	}
}

type spawner struct{ *Game }

func (s spawner) Summon(l *tick.Level, kind registry.ID, at geom.Vec3, rot geom.Rot, data *nbt.Compound) (*entity.Entity, error) {
	if !s.data.Entities[kind].Peaceful && (rules{s.Game}).Difficulty(l) == 0 {
		return nil, cmds.ErrPeaceful
	}
	return s.bring(l, kind, at, rot, data, entities.Summoned)
}

func (s spawner) bring(l *tick.Level, kind registry.ID, at geom.Vec3, rot geom.Rot, data *nbt.Compound, why entities.Reason) (*entity.Entity, error) {
	c := data.Clone()
	if c == nil {
		c = nbt.NewCompound()
	}
	c.Put("id", string(s.data.Entities[kind].Key)).Put("Pos", nbt.NewList(nbt.Double, at.X, at.Y, at.Z))
	if !c.Has("Rotation") {
		c.Put("Rotation", nbt.NewList(nbt.Float, rot.Yaw, rot.Pitch))
	}
	e, err := s.entities.Load(c)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", cmds.ErrSummon, err)
	}
	if err := s.open(l, at); err != nil {
		return nil, fmt.Errorf("%w: %w", cmds.ErrSummon, err)
	}
	if data == nil { // {} is data, too
		s.entities.Vary(e, l, why)
	}
	if ok, err := s.entities.Introduce(e, l, why); errors.Is(err, entities.ErrDuplicate) {
		return nil, cmds.ErrDuplicate
	} else if err != nil {
		return nil, err
	} else if !ok {
		return nil, cmds.ErrSummon
	}
	s.blocks.Track(l, e)
	return e, nil
}

type experience struct{ *Game }

func (experience) Get(p cmds.Player) (level, points, needed int32) {
	x := &personIn(p).body.XP
	return x.Level, x.Points(), x.Needed()
}

func (x experience) Add(p cmds.Player, levels, points int32) {
	who := personIn(p).body
	if levels != 0 {
		x.entities.AddLevels(who, levels)
	}
	if points != 0 {
		x.entities.AddExperience(who, points)
	}
}

func (x experience) Set(p cmds.Player, level, points int32) {
	x.entities.SetExperience(personIn(p).body, level, points)
}

type spawns struct{ *Game }

func (s spawns) WorldSpawn(l *tick.Level) geom.BlockPos {
	at, _ := s.spawnIn(s.land(l))
	return at
}

// decrees are the spawns as commands set them: all dimensions of the level share one, which goes where the command is given.
type decrees struct{ spawns }

func (o decrees) SetWorldSpawn(l *tick.Level, at geom.BlockPos, look geom.Rot) {
	o.choose(l, at, look, o.land(l).own == nil)
}

// SetWorldSpawn changes the spawn of one world only. Where players begin stays in its dimension.
func (s spawns) SetWorldSpawn(l *tick.Level, at geom.BlockPos, look geom.Rot) {
	s.choose(l, at, look, s.land(l) == s.spawnLand())
}

// choose sets the spawn of a world, which is that of the level when players begin there.
func (s spawns) choose(l *tick.Level, at geom.BlockPos, look geom.Rot, level bool) {
	place := s.land(l)
	if x := place.search; x != nil {
		if s.api != nil && s.api.HearsSpawns() {
			x.Finish() // they are told where it was
		}
		x.Stop()
		place.search = nil
	}
	was, wasLook := s.spawnIn(place)
	if s.api != nil && (was != at || wasLook != look) {
		defer s.api.SpawnMoved(l, was, wasLook)
	}
	if level && place.dim.Key != s.levels.spawnDimension() {
		s.moveSpawn(place, at)
	}
	switch {
	case place.own != nil:
		place.own.Spawn, place.own.SpawnRot, place.own.Begun = at, look, true
		s.publisher.Everywhere(l, s.spawnMessage(place))
		s.holdHaven()
		return
	case place.apart != nil: // nobody but plugins asks for it, unless players begin there
		place.apart.Spawn, place.apart.SpawnRot, place.apart.Begun = at, look, true
	case !level:
		place.begins = &beginning{at, look}
	}
	if level {
		s.levels.info.Spawn, s.levels.info.SpawnRot = at, look
		s.levels.info.Raw.PutBool("initialized", true)
		if s.spawn != nil { // plugins hear of a world before its spawn is held
			s.spawn.Move(at.Chunk())
		}
		s.publisher.Everyone(s.spawnMessage(place))
	}
	s.holdHaven()
}

// moveSpawn lets players begin in another dimension of the level. The one where they began keeps its spawn for plugins.
func (g *Game) moveSpawn(to *land, at geom.BlockPos) {
	info, from := g.levels.info, g.spawnLand()
	if from != to && from.apart == nil {
		pos, look := g.spawnIn(from)
		from.begins = &beginning{pos, look}
	}
	spawn, ok := info.Raw.Compound("spawn")
	if !ok {
		spawn = nbt.NewCompound()
		info.Raw.Put("spawn", spawn)
	}
	spawn.Put("dimension", string(to.dim.Key))
	to.begins = nil
	if g.spawn != nil {
		g.spawn.Release()
		g.spawn = g.chunks.Ticket(to.level, at.Chunk(), spawnView, -1)
	}
}

func (s spawns) SetSpawn(p cmds.Player, l *tick.Level, at geom.BlockPos, look geom.Rot) {
	s.entities.SetHome(personIn(p).body, &entities.Home{Spot: entities.Spot{Dim: l.Dim.Key, Pos: at}, Rot: look, Forced: true}, entities.HomeByCommand)
}

type saver struct{ *Game }

func (s saver) Save(flush bool, done func(error)) {
	s.save(func(part func(error)) { s.chunks.SaveAll(flush, part) }, done)
}

func (s saver) save(chunks func(done func(error)), done func(error)) {
	var (
		open sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	open.Add(3)
	part := func(err error) {
		mu.Lock()
		errs = append(errs, err)
		mu.Unlock()
		open.Done()
	}
	s.saves.begun++
	s.announceSave()
	s.sessions.Save(part)
	s.levels.saveLater(part)
	chunks(part)
	go func() {
		open.Wait()
		s.opt.Engine.Post(func() {
			s.saves.done++
			done(errors.Join(errs...))
		})
	}()
}

func (s saver) AutoSave() bool { return s.chunks.AutoSave() }

func (s saver) SetAutoSave(on bool) {
	s.chunks.SetAutoSave(on)
	s.levels.off = !on
}

// keeper lets players in and puts them out.
type keeper struct{ *Game }

func (keeper) Kick(p cmds.Player, why text.Text) {
	who := personIn(p)
	who.body.Settled(func() { who.session.Dismiss(why) })
}

func (k keeper) Whitelisted() (on, enforced bool) {
	return k.sessions.Settings().Whitelist, k.opt.Enforced
}

func (k keeper) SetWhitelist(on bool) {
	k.sessions.Change(func(s *session.Settings) { s.Whitelist = on })
}

func (k keeper) SetIdleTimeout(minutes int) {
	k.sessions.Change(func(s *session.Settings) { s.IdleTimeout = time.Duration(minutes) * time.Minute })
}

func (k keeper) ReloadWhitelist() error { return k.opt.Relist() }
func (keeper) Changed(p cmds.Player)    { personIn(p).session.Promoted() }

// switched writes down what outlasts the server.
func (g *Game) switched(before, now *session.Settings) {
	if now.Whitelist != before.Whitelist {
		if g.api != nil {
			g.api.Guarded(now.Whitelist)
		}
		g.keep("white-list", now.Whitelist)
	}
	if now.IdleTimeout != before.IdleTimeout {
		g.keep("player-idle-timeout", int(now.IdleTimeout.Minutes()))
	}
}

func (g *Game) enforce(on bool) {
	g.opt.Enforced = on
	g.keep("enforce-whitelist", on)
}

func (g *Game) keep(setting string, value any) {
	if g.opt.Keep != nil {
		g.opt.Keep(setting, fmt.Sprint(value))
	}
}

type profiles struct{ *Game }

func (f profiles) Find(nameOrID string, done func(port.Profile, bool)) {
	if p := f.sessions.ByName(nameOrID); p != nil {
		done(p.Profile(), true)
		return
	}
	if p, ok := f.opt.Known(nameOrID); ok {
		done(p, true)
		return
	}
	if f.opt.Lookup == nil {
		done(port.Profile{}, false)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		p, err := f.opt.Lookup(ctx, nameOrID)
		f.opt.Engine.Post(func() {
			if err != nil {
				f.log.Warnf("%v", err)
			}
			done(p, err == nil)
		})
	}()
}
