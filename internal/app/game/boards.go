package game

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/boards"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

const boardData = key.Key("minecraft:scoreboard")

func (g *Game) addBoards() {
	g.boards = boards.New(boards.Options{Frame: g.publisher.Frame, NameOf: func(owner string) (text.Text, bool) {
		for _, p := range g.people {
			if p.body.Name == owner {
				return g.decorated(p), true
			}
		}
		return text.Text{}, false
	}})
}

func (g *Game) loadBoard(saved *nbt.Compound) {
	g.boards.Main().Restore(func(w scoreboard.Watcher) *scoreboard.Board {
		b, broken := scoreboard.Load(w, saved)
		for _, err := range broken {
			g.log.Warnf("The scoreboard loses %v", err)
		}
		return b
	})
	if t := g.boards.Main().Team(looseTeam); t != nil { // it was saved with the others
		g.boards.Main().RemoveTeam(t)
	}
}

// looseTeam has the players who are in no other team while players do not collide. Only a team tells that to clients.
const looseTeam = "collideRule_gopher"

func (g *Game) loosen(p *person) {
	b, name := g.boards.Main(), p.body.Name
	if !g.opt.NoCollisions || b.TeamOf(name) != nil {
		return
	}
	t := b.Team(looseTeam)
	if t == nil {
		t = b.AddTeam(looseTeam)
		t.Collision, t.SeeInvisible = scoreboard.Never, false
		b.ChangedTeam(t)
	}
	b.Join(t, []string{name})
}

// Queue makes a person somebody who looks at a board.
func (p *person) Queue(f *buf.Frame) {
	if p.session != nil {
		p.session.Queue(f)
	}
}

// ownerOf is the name that an entity has on boards.
func ownerOf(e *entity.Entity) string {
	if p, ok := e.Logic.(*entities.Player); ok {
		return p.Name
	}
	return e.UUID.String()
}

func (g *Game) teamOf(e *entity.Entity) *scoreboard.Team {
	if len(g.boards.Main().Teams()) == 0 { // mobs and selectors ask often, and ownerOf writes a name for each being
		return nil
	}
	if _, player := e.Logic.(*entities.Player); !player {
		if l := g.entities.Level(e); l != nil && g.land(l).settings.OnlyPlayerTeams {
			return nil
		}
	}
	return g.boards.Main().TeamOf(ownerOf(e))
}

// decorated is the name of a player with what its team adds.
func (g *Game) decorated(p *person) text.Text { return g.entities.Titled(p.body.Entity) }

func (g *Game) titled(e *entity.Entity, name text.Text) text.Text {
	if t := g.teamOf(e); t != nil {
		return t.Decorate(name)
	}
	return name
}

// count adds to a statistic of a player and to the objectives about it.
func (p *person) count(kind, name key.Key, n uint64) {
	if api := p.game.api; api != nil && !strings.HasSuffix(string(name), "_one_cm") {
		if was := p.tally.counts[statistic{kind, name}]; !api.Counting(p.body, kind, name, was, grown(was, n)) {
			return
		}
	}
	p.tally.add(kind, name, n)
	p.game.boards.Count(scoreboard.Criterion{Kind: kind, Name: name}, p.body.Name, int32(min(n, math.MaxInt32)))
}

// credit is something to count at the end of the tick.
type credit struct {
	to         *person
	kind, name key.Key
	n          uint64
}

// credit is count for what happens in the middle of a hit, a click or the like, where plugins must not come in between.
func (p *person) credit(kind, name key.Key, n uint64) {
	if g := p.game; g.api != nil && g.api.WantsCounts() {
		g.credits = append(g.credits, credit{p, kind, name, n})
		return
	}
	p.count(kind, name, n)
}

func (g *Game) settleCredits() {
	list := g.credits
	g.credits = nil // plugins may cause more, which wait for the next tick
	for _, c := range list {
		if c.to.session != nil && !c.to.session.Gone() {
			c.to.count(c.kind, c.name, c.n)
		}
	}
}

// went is count for a way of the player.
func (p *person) went(how way, n uint64) {
	p.tally.gone[how] += n
	p.game.boards.Count(scoreboard.Criterion{Kind: custom, Name: wayNames[how]}, p.body.Name, int32(min(n, math.MaxInt32)))
}

// gauges are what fixed criteria show of a player.
type gauges [6]int32

var gaugeCriteria = [len(gauges{})]scoreboard.Criterion{{Name: scoreboard.Health}, {Name: scoreboard.Food}, {Name: scoreboard.Air},
	{Name: scoreboard.Armor}, {Name: scoreboard.Experience}, {Name: scoreboard.Level}}

func (p *person) read() gauges {
	b := p.body
	return gauges{ceiled(b.Health + b.Absorption), b.Food.Level, b.Air, int32(b.Value(p.game.armor)), b.XP.Total, b.XP.Level}
}

func ceiled(v float32) int32 { return int32(math.Ceil(float64(v))) }

// strike takes beings off the board that have died or vanished in this tick, as the game does. Players stay on it.
func (g *Game) strike() {
	b := g.boards.Main()
	if len(b.Teams())+len(b.Objectives()) == 0 {
		return
	}
	for l := range g.all() {
		if l.level == nil {
			continue
		}
		for _, e := range l.level.Ents.(*entity.Index).Gone() {
			if _, ok := e.Logic.(*entities.Player); ok || e.Removed != entity.Killed && e.Removed != entity.Discarded {
				continue
			}
			name := ownerOf(e)
			if t := b.TeamOf(name); t != nil {
				b.Leave(t, []string{name})
			}
			b.Reset(nil, name)
		}
	}
}

// turnBoards brings the scores up to date that change by themselves.
func (g *Game) turnBoards(*tick.Tick) {
	g.strike()
	if g.boardEdition != g.boards.Edition() {
		before := g.followed
		g.boardEdition, g.followed, g.timed = g.boards.Edition(), nil, g.timed[:0]
		for i, c := range gaugeCriteria {
			if !g.boards.Counts(c) {
				continue
			}
			if g.followed = append(g.followed, i); !slices.Contains(before, i) {
				for _, p := range g.people { // those who are there have no score until something changes
					p.gauges[i] = p.read()[i]
				}
			}
		}
		for _, name := range durations {
			if c := (scoreboard.Criterion{Kind: custom, Name: name}); g.boards.Counts(c) {
				g.timed = append(g.timed, c)
			}
		}
	}
	if len(g.followed)+len(g.timed) == 0 {
		for _, p := range g.people {
			p.measured = true
		}
		return
	}
	for _, p := range g.people {
		now := p.read()
		for _, i := range g.followed {
			if p.gauges[i] != now[i] || !p.measured {
				g.boards.Set(gaugeCriteria[i], p.body.Name, now[i])
			}
		}
		p.gauges, p.measured = now, true
		for _, c := range g.timed {
			if (c.Name != sneaks || p.tally.sneaks) && (c.Name != sinceRest || p.bed == nil) {
				g.boards.Count(c, p.body.Name, 1)
			}
		}
	}
}

// factions let teams decide who hurts whom and who hears of a death, and count both.
type factions struct {
	entities.Listener
	game *Game
}

func (f factions) Hurting(e *entity.Entity, h *entities.Hit) bool {
	if victim, attacker := f.game.personOf(e), f.game.personBehind(h.Source); victim != nil && attacker != nil && attacker != victim {
		if t := f.game.teamOf(e); t != nil && !t.FriendlyFire && f.game.teamOf(attacker.body.Entity) == t {
			return false
		}
	}
	return f.Listener.Hurting(e, h)
}

// personBehind returns the player who is to blame for damage, or nil.
func (g *Game) personBehind(s entities.Source) *person {
	if s.By == nil {
		return nil
	}
	return g.personOf(s.By)
}

func (f factions) Dying(e *entity.Entity, d *entities.Death) bool {
	if !f.Listener.Dying(e, d) {
		return false
	}
	g, victim, by := f.game, f.game.personOf(e), f.game.entities.Killer(e, &d.Source)
	if victim != nil {
		victim.died(by)
		g.announceDeath(e, d)
	}
	if by == nil {
		return true
	}
	if killer := g.personOf(by); killer != nil && killer != victim {
		killer.killed(e, victim != nil, d.Source.By == by)
	}
	return true
}

func (p *person) died(by *entity.Entity) {
	p.tally.died(p.game.now)
	p.game.boards.Set(scoreboard.Criterion{Kind: custom, Name: sinceDeath}, p.body.Name, 0)
	p.count(custom, deaths, 1)
	p.game.boards.Count(scoreboard.Criterion{Name: scoreboard.Deaths}, p.body.Name, 1)
	if by == nil {
		return
	}
	p.count(killedBy, p.game.data.Entities[by.Type].Key, 1)
	if t := p.game.teamOf(by); by != p.body.Entity && t != nil && t.Color != scoreboard.Colorless {
		p.game.boards.Count(scoreboard.KilledBy(t.Color), p.body.Name, 1)
	}
}

// killed counts a kill. Only a last blow of its own counts for the kind of the victim, not that of a wolf or what came after.
func (p *person) killed(victim *entity.Entity, isPlayer, itself bool) {
	kind, plain := mobKills, scoreboard.TotalKills
	p.game.boards.Count(scoreboard.Criterion{Name: plain}, p.body.Name, 1)
	if isPlayer {
		kind = playerKills
		p.game.boards.Count(scoreboard.Criterion{Name: scoreboard.PlayerKills}, p.body.Name, 1)
	}
	p.count(custom, kind, 1)
	if itself {
		p.count(killed, p.game.data.Entities[victim.Type].Key, 1)
	}
	if t := p.game.teamOf(victim); t != nil && t.Color != scoreboard.Colorless {
		p.game.boards.Count(scoreboard.KillOf(t.Color), p.body.Name, 1)
	}
}

// announceDeath tells only some people of a death when the team wants it so. Everybody else gets the message from the entities, and
// the dead always sees it on its screen.
func (g *Game) announceDeath(e *entity.Entity, d *entities.Death) {
	t := g.teamOf(e)
	if t == nil || t.Deaths == scoreboard.Always || d.Message == nil || !d.Shown {
		return
	}
	message := &out.SystemChat{Text: *d.Message}
	d.Screen, d.Message = cmp.Or(d.Screen, d.Message), nil
	g.log.Infof("%s", g.lang.Coded(message.Text))
	for _, p := range g.people {
		own := g.teamOf(p.body.Entity) == t
		if t.Deaths == scoreboard.Others && own && p.body.Entity != e || t.Deaths == scoreboard.Own && !own {
			p.Send(message)
		}
	}
}

// scores are the boards as selectors see them.
func (p population) Team(e *entity.Entity) string {
	if t := p.teamOf(e); t != nil {
		return t.Name
	}
	return ""
}

func (p population) Score(e *entity.Entity, objective string) (int32, bool) {
	o := p.boards.Main().Objective(objective)
	if o == nil {
		return 0, false
	}
	s := o.Score(ownerOf(e))
	if s == nil {
		return 0, false
	}
	return s.Value, true
}
