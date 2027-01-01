package cmds

import (
	"errors"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Spawner creates entities.
type Spawner interface {
	// Summon creates an entity with its passengers. data may be nil, then the entity is set up like a naturally spawned one.
	Summon(l *tick.Level, kind registry.ID, at geom.Vec3, rot geom.Rot, data *nbt.Compound) (*entity.Entity, error)
}

// Why an entity could not be summoned.
var (
	ErrPeaceful  = errors.New("monsters cannot live in peaceful difficulty")
	ErrDuplicate = errors.New("an entity with this UUID exists")
	ErrSummon    = errors.New("the entity could not be created")
)

// Effect is a status effect given by a command.
type Effect struct {
	ID        registry.ID
	Ticks     int32 // -1 lasts for ever
	Amplifier uint8
	Particles bool
	Source    *entity.Entity // nil when nobody in the world caused it
}

const forever = -1

// Vitals changes the condition of entities. Methods report false when nothing changed.
type Vitals interface {
	Kill(*entity.Entity)
	AddEffect(*entity.Entity, Effect) bool
	RemoveEffect(*entity.Entity, registry.ID) bool
	ClearEffects(*entity.Entity) bool
	// Instant reports whether an effect works once instead of over time. Its duration then is in ticks.
	Instant(effect registry.ID) bool
}

const effects = "minecraft:mob_effect"

// manyEffects reports whether the effect command takes tags. Older versions take one effect and answer with its name.
func (c *Commands) manyEffects() bool { return c.env.Lang.Has("commands.effect.no_effects") }

func (c *Commands) effectArg() *command.Node {
	if c.manyEffects() {
		return command.Arg("effect", command.Entries(c.env.Data, effects))
	}
	return command.Arg("effect", command.Entry(c.env.Data, effects))
}

func effectsIn(line *command.Context) (ids []registry.ID, ok bool) {
	if id, ok := command.Optional[registry.ID](line, "effect"); ok {
		return []registry.ID{id}, true
	}
	return command.Optional[[]registry.ID](line, "effect")
}

// aboutEffects is what the answer says about effects: how many of them did something, or the name of the only one.
func (c *Commands) aboutEffects(ids []registry.ID, count int) any {
	if c.manyEffects() {
		return count
	}
	return command.Translate(command.DescriptionKey("effect", c.env.Data.Reg[effects].Keys[ids[0]]))
}

func (c *Commands) addEntities() {
	d := c.env.Data
	if c.env.Spawner != nil {
		run := c.do(c.summon)
		c.add(builtin("summon", command.Gamemaster).Then(
			command.Arg("entity", command.Entry(d, "minecraft:entity_type")).Hint(command.Summonable(d)).Do(run).Then(
				command.Arg("pos", command.Vec3()).Do(run).Then(
					command.Arg("nbt", command.Compound()).Do(run)))))
	}
	if c.env.Vitals == nil {
		return
	}
	kill, give, clear := c.do(c.kill), c.do(c.giveEffect), c.do(c.clearEffect)
	targets := func() *command.Node { return command.Arg("targets", command.Entities(d)) }
	strength := func() *command.Node {
		return command.Arg("amplifier", command.Int(0, 255)).Do(give).Then(command.Arg("hideParticles", command.Bool()).Do(give))
	}
	c.add(
		builtin("kill", command.Gamemaster).Do(kill).Then(targets().Do(kill)),
		builtin("effect", command.Gamemaster).Then(
			command.Word("clear").Do(clear).Then(targets().Do(clear).Then(
				c.effectArg().Do(clear))),
			command.Word("give").Then(targets().Then(
				c.effectArg().Do(give).Then(
					command.Arg("seconds", command.Int(1, 1_000_000)).Do(give).Then(strength()),
					command.Word("infinite").Do(give).Then(strength()))))))
}

func (c *Commands) summon(src *Source, line *command.Context) (int, error) {
	at := src.Pos
	if p, ok := command.Optional[command.Position](line, "pos"); ok {
		at = p.Resolve(src.origin())
	}
	data, _ := command.Optional[*nbt.Compound](line, "nbt")
	e, err := c.spawn(src, command.Value[registry.ID](line, "entity"), at, data)
	if err != nil {
		return 0, err
	}
	c.report(src, "commands.summon.success", c.nameFor(src, e))
	return 1, nil
}

func (c *Commands) spawn(src *Source, kind registry.ID, at geom.Vec3, data *nbt.Compound) (*entity.Entity, error) {
	if t := &c.env.Data.Entities[kind]; !t.Summon {
		return nil, command.Fail("entity.not_summonable", t.Key)
	}
	if src.Level == nil || !inBounds(at) {
		return nil, command.Fail("commands.summon.invalidPosition")
	}
	if err := c.claim(data, 1); err != nil {
		return nil, err
	}
	if !c.work(riders(data)*dropEffort) || !c.reach(src.Level, at) {
		return nil, errVoid
	}
	e, err := c.env.Spawner.Summon(src.Level, kind, at, geom.Rot{}, withoutTeams(data))
	switch {
	case err == nil:
		c.enlist(e, data)
	case errors.Is(err, ErrPeaceful):
		err = command.Fail("commands.summon.failed.peaceful")
	case errors.Is(err, ErrDuplicate):
		err = command.Fail("commands.summon.failed.uuid")
	case errors.Is(err, ErrSummon):
		err = command.Fail("commands.summon.failed")
	}
	return e, err
}

const (
	savedTeam    = "Team"
	teamedThings = 777 // protocol since which not only living beings have it
)

// enlist puts an entity and its riders into the teams that data names. Nothing but the scoreboard knows of them afterwards.
func (c *Commands) enlist(e *entity.Entity, data *nbt.Compound) {
	if c.env.Scoreboard == nil || data == nil {
		return
	}
	name, _ := data.String(savedTeam)
	joins := c.env.Data.Version.Protocol >= teamedThings || slices.Contains(c.env.Data.Entities[e.Type].Classes, "LivingEntity")
	if t := c.board().Team(name); t != nil && joins {
		c.board().Join(t, []string{c.ownerName(e)})
	}
	if list, ok := data.List("Passengers"); ok {
		if riders := c.related(e, "passengers"); len(riders) == list.Len() {
			for i, o := range riders {
				rider, _ := list.Items[i].(*nbt.Compound)
				c.enlist(o, rider)
			}
		}
	}
}

// withoutTeams returns data, or a copy when it or a rider names a team.
func withoutTeams(data *nbt.Compound) *nbt.Compound {
	if data == nil || !namesTeam(data) {
		return data
	}
	data = data.Clone()
	dropTeams(data)
	return data
}

func dropTeams(data *nbt.Compound) {
	data.Delete(savedTeam)
	list, _ := data.List("Passengers")
	for i := range list.Len() {
		if rider, ok := list.Items[i].(*nbt.Compound); ok {
			dropTeams(rider)
		}
	}
}

func namesTeam(data *nbt.Compound) bool {
	if data.Has(savedTeam) {
		return true
	}
	list, _ := data.List("Passengers")
	return list != nil && slices.ContainsFunc(list.Items, func(x any) bool {
		rider, ok := x.(*nbt.Compound)
		return ok && namesTeam(rider)
	})
}

// riders counts the entities that come with one that has this data.
func riders(data *nbt.Compound) (n int) {
	if list, ok := data.List("Passengers"); ok {
		for _, x := range list.Items {
			if rider, ok := x.(*nbt.Compound); ok {
				n += 1 + riders(rider)
			}
		}
	}
	return n
}

func (c *Commands) kill(src *Source, line *command.Context) (int, error) {
	targets, err := c.entitiesOrSelf(src, line, "targets")
	if err != nil {
		return 0, err
	}
	key, who := c.about(src, "commands.kill.success", targets)
	for e := range c.present(targets) {
		c.env.Vitals.Kill(e)
	}
	c.report(src, key, who)
	return len(targets), nil
}

// concerned are those that an answer names, which were all targets before 26.3.
func (c *Commands) concerned(targets, changed []*entity.Entity) []*entity.Entity {
	if c.env.Data.Version.Protocol < changedRecipes {
		return targets
	}
	return changed
}

func (c *Commands) giveEffect(src *Source, line *command.Context) (int, error) {
	targets, err := c.entities(src, line, "targets")
	if err != nil {
		return 0, err
	}
	ids, _ := effectsIn(line)
	if len(ids) == 0 {
		return 0, command.Fail("commands.effect.no_effects")
	}
	amplifier, _ := command.Optional[int32](line, "amplifier")
	hide, _ := command.Optional[bool](line, "hideParticles")
	total := 0
	var affected []*entity.Entity
	for e := range c.present(targets) {
		n := 0
		for _, id := range ids {
			effect := Effect{ID: id, Ticks: c.effectTicks(line, id), Amplifier: uint8(amplifier), Particles: !hide, Source: src.Body}
			if c.env.Vitals.AddEffect(e, effect) {
				n++
			}
		}
		if n > 0 {
			total += n
			affected = append(affected, e)
		}
	}
	if total == 0 {
		if !c.manyEffects() {
			return 0, command.Fail("commands.effect.give.failed")
		}
		key, who := c.about(src, "commands.effect.give.failed", targets)
		return 0, command.Fail(key, len(ids), who)
	}
	key, who := c.about(src, "commands.effect.give.success", c.concerned(targets, affected))
	c.report(src, key, c.aboutEffects(ids, total), who)
	return total, nil
}

const defaultEffectTicks = 600

func (c *Commands) effectTicks(line *command.Context, id registry.ID) int32 {
	seconds, given := command.Optional[int32](line, "seconds")
	instant := c.env.Vitals.Instant(id)
	switch {
	case line.Has("infinite"):
		return forever
	case given && instant:
		return seconds
	case given:
		return seconds * 20
	case instant:
		return 1
	}
	return defaultEffectTicks
}

func (c *Commands) clearEffect(src *Source, line *command.Context) (int, error) {
	targets, err := c.entitiesOrSelf(src, line, "targets")
	if err != nil {
		return 0, err
	}
	ids, specific := effectsIn(line)
	if specific && len(ids) == 0 {
		return 0, command.Fail("commands.effect.no_effects")
	}
	total := 0
	var affected []*entity.Entity
	for e := range c.present(targets) {
		n := 0
		if !specific && c.env.Vitals.ClearEffects(e) {
			n = 1
		}
		for _, id := range ids {
			if c.env.Vitals.RemoveEffect(e, id) {
				n++
			}
		}
		if n > 0 {
			total += n
			affected = append(affected, e)
		}
	}
	switch {
	case total == 0 && specific && !c.manyEffects():
		return 0, command.Fail("commands.effect.clear.specific.failed")
	case total == 0 && specific:
		key, who := c.about(src, "commands.effect.clear.specific.failed", targets)
		return 0, command.Fail(key, who)
	case total == 0:
		return 0, command.Fail("commands.effect.clear.everything.failed")
	case specific:
		key, who := c.about(src, "commands.effect.clear.specific.success", c.concerned(targets, affected))
		c.report(src, key, c.aboutEffects(ids, total), who)
	default:
		key, who := c.about(src, "commands.effect.clear.everything.success", c.concerned(targets, affected))
		c.report(src, key, who)
	}
	return total, nil
}
