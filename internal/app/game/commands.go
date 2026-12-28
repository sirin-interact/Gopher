package game

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const lookupTimeout = 15 * time.Second

func (g *Game) addCommands() error {
	o := &g.opt
	env := cmds.Env{
		Data: g.data, Lang: g.lang, Version: o.Version, Stop: o.Stop,
		Print:   func(line string) { g.log.Infof("%s", line) },
		Levels:  g.openLevels,
		Seed:    func(*tick.Level) int64 { return g.levels.info.Seed },
		Players: crowd{g}, Entities: population{g}, Components: components{g}, Chat: chat{g}, Modes: modes{g}, Mover: mover{g},
		Inventories: pockets{g}, Blocks: blocks{g}, Spawner: spawner{g}, Vitals: vitals{g}, Experience: experience{g},
		Clocks: timepiece{g}, Rules: rules{g}, Difficulty: rules{g}, Weather: weather{g}, Spawns: spawns{g}, Borders: borders{g}, Saver: saver{g},
		Access: &cmds.Access{
			Ops: o.Lists.Ops, Whitelist: o.Lists.Whitelist, Bans: o.Lists.Bans, AddressBans: o.Lists.AddressBans,
			Door: keeper{g}, Profiles: profiles{g}, OpLevel: o.OpLevel,
		},
	}
	g.commands = cmds.New(env)
	if err := g.commands.AddAliases(o.Aliases); err != nil {
		g.log.Warnf("%v", err)
	}
	return nil
}

func (g *Game) openLevels() []*tick.Level {
	var list []*tick.Level
	for _, l := range g.lands {
		if l.level != nil {
			list = append(list, l.level)
		}
	}
	return list
}

// Execute runs a line of the console. Any goroutine may call it; the answers go to the log.
func (g *Game) Execute(line string) {
	g.opt.Engine.Post(func() { g.commands.Run(g.commands.ConsoleSource(false), line) })
}

// Complete completes a line of the console. Any goroutine but the one of the ticks.
func (g *Game) Complete(ctx context.Context, line string) (list []string) {
	if g.opt.Engine.Ask(ctx, func() { list = g.commands.Complete(line) }) != nil {
		return nil
	}
	return list
}

// remote is somebody who sends commands from outside and reads the answers.
type remote struct {
	game *Game
	said strings.Builder
}

func (*remote) May(int, string) bool { return true }
func (*remote) Name() text.Text      { return text.Plain("Rcon") }
func (r *remote) Send(t text.Text) {
	r.said.WriteString(r.game.lang.Plain(t))
	r.said.WriteByte('\n')
}

// Remote runs a line and returns what was answered at once. Any goroutine but the one of the ticks.
func (g *Game) Remote(ctx context.Context, line string) string {
	r := &remote{game: g}
	err := g.opt.Engine.Ask(ctx, func() {
		src := g.commands.ConsoleSource(false)
		src.Sender = r
		g.commands.Run(src, line)
	})
	if err != nil {
		return "The server is stopping"
	}
	return r.said.String()
}

// player is a person as commands see it. Two of them are equal when they stand for the same person.
type player struct{ *person }

func (p player) May(level int, permission string) bool { return p.session.May(level, permission) }
func (p player) Name() text.Text                       { return p.session.Name() }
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

func (population) Team(*entity.Entity) string                          { return "" }
func (population) Score(*entity.Entity, string) (int32, bool)          { return 0, false }
func (population) Advanced(cmds.Player, key.Key, string) bool          { return false }
func (population) Passes(*entity.Entity, key.Key) (passes, known bool) { return false, false }

func (p population) Save(e *entity.Entity) *nbt.Compound {
	if who, ok := e.Logic.(*entities.Player); ok {
		return p.entities.SavePlayer(who)
	}
	return p.entities.Save(e)
}

type components struct{ *Game }

func (c components) Check(id registry.ID, value any) (any, error) {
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

func (c chat) signed(l *cmds.Line) *out.PlayerChat {
	return &out.PlayerChat{Sender: l.From.Player.Body().UUID, Content: l.Content, Time: time.Now().UnixMilli(), Shown: l.Shown,
		Type: c.data.ID("minecraft:chat_type", l.Type), Name: l.From.Name(), Target: l.Target}
}

func (c chat) Everyone(l cmds.Line) {
	if l.From.Player == nil {
		c.sessions.Broadcast(c.decorated(&l))
		return
	}
	c.log.Infof("%s", c.lang.Plain(c.decorated(&l)))
	c.sessions.Chat(c.signed(&l), c.sessions.Players())
}

func (c chat) Only(p cmds.Player, l cmds.Line) {
	if l.From.Player == nil {
		p.Send(c.decorated(&l))
		return
	}
	c.sessions.Chat(c.signed(&l), []*session.Player{personIn(p).session})
}

type modes struct{ *Game }

func (m modes) SetMode(p cmds.Player, mode uint8) bool {
	who := personIn(p)
	if !m.entities.SetMode(who.body, entities.Mode(mode)) {
		return false
	}
	who.session.SetMode(mode)
	return true
}

const byCommand = "COMMAND"

type mover struct{ *Game }

func (m mover) Teleport(e *entity.Entity, to cmds.Place) *entity.Entity {
	if p := m.personOf(e); p != nil {
		if !p.session.Teleport(session.Place(to), byCommand) {
			return nil
		}
		return e
	}
	return m.entities.Teleport(e, entities.Place{Level: to.Level, Pos: to.Pos, Rot: to.Rot}, byCommand)
}

type pockets struct{ *Game }

// Give leaves out what the item has anyway, so that it goes together with others of its kind.
func (k pockets) Give(p cmds.Player, s item.Stack) {
	personIn(p).screen.Give(k.items.Overlay(item.Stack{Item: s.Item, Count: s.Count}, s.Patch))
}

func (k pockets) Clear(p cmds.Player, match func(item.Stack) bool, most int) (count int) {
	inv := personIn(p).screen.Inv
	for i := range inv.Len() {
		s := inv.Get(i)
		if s.Empty() || !match(s) {
			continue
		}
		n := s.Count
		if most > 0 {
			if n = min(n, int32(most-count)); n == 0 {
				break
			}
		}
		if count += int(n); most != 0 {
			inv.Take(i, n)
		}
	}
	return count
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
	if err := s.entities.Enter(e, l); errors.Is(err, entities.ErrDuplicate) {
		return nil, cmds.ErrDuplicate
	} else if err != nil {
		return nil, err
	}
	return e, nil
}

// vitals knows no status effects yet, so that nothing ever changes them.
type vitals struct{ *Game }

func (v vitals) Kill(e *entity.Entity)                       { v.entities.Kill(e) }
func (vitals) AddEffect(*entity.Entity, cmds.Effect) bool    { return false }
func (vitals) RemoveEffect(*entity.Entity, registry.ID) bool { return false }
func (vitals) ClearEffects(*entity.Entity) bool              { return false }
func (vitals) Instant(registry.ID) bool                      { return false }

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

func (s spawns) WorldSpawn(*tick.Level) geom.BlockPos { return s.levels.info.Spawn }

// SetWorldSpawn knows one spawn, in the first dimension.
func (s spawns) SetWorldSpawn(l *tick.Level, at geom.BlockPos, look geom.Rot) {
	if l != s.main().level {
		return
	}
	s.levels.info.Spawn, s.levels.info.SpawnRot = at, look
	s.spawn.Move(at.Chunk())
	s.publisher.Everyone(s.spawnMessage())
}

func (s spawns) SetSpawn(p cmds.Player, l *tick.Level, at geom.BlockPos, look geom.Rot) {
	personIn(p).body.Home = &entities.Home{Spot: entities.Spot{Dim: l.Dim.Key, Pos: at}, Rot: look, Forced: true}
}

type saver struct{ *Game }

func (s saver) Save(flush bool, done func(error)) {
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
	s.sessions.Save(part)
	s.levels.saveLater(part)
	s.chunks.SaveAll(flush, part)
	go func() {
		open.Wait()
		s.opt.Engine.Post(func() { done(errors.Join(errs...)) })
	}()
}

func (s saver) AutoSave() bool { return s.chunks.AutoSave() }

func (s saver) SetAutoSave(on bool) {
	s.chunks.SetAutoSave(on)
	s.levels.off = !on
}

// keeper lets players in and puts them out.
type keeper struct{ *Game }

func (keeper) Kick(p cmds.Player, why text.Text) { personIn(p).session.Kick(why) }

func (k keeper) Whitelisted() (on, enforced bool) {
	return k.sessions.Settings().Whitelist, k.opt.Enforced
}

func (k keeper) SetWhitelist(on bool) {
	k.sessions.Change(func(s *session.Settings) { s.Whitelist = on })
}

func (k keeper) ReloadWhitelist() error { return k.opt.Reload() }
func (keeper) Changed(p cmds.Player)    { personIn(p).session.Promoted() }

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
