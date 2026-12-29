package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// view is a field of entity.meta that belongs to the game and not to a file. get returns nil for an entity without it, and set
// reports false for a value that does not fit. Without set nobody can change it.
type view struct {
	get func(a *API, e *entity.Entity) any
	set func(a *API, e *entity.Entity, v *nbt.Compound) bool
}

var views = map[string]view{
	"hook":     {(*API).hookView, (*API).setHook},
	"client":   {get: (*API).clientView},
	"keys":     {get: keysView},
	"pack":     {get: (*API).packView},
	"idle":     {get: (*API).idleView},
	"stuckIn":  {get: stuckView},
	"hunger":   {hungerView, setHunger},
	"dread":    {dreadView, setDread},
	"orbPause": {orbView, setOrb},
	"score":    {scoreView, (*API).setScore},
	"died":     {(*API).diedView, setDied},
}

func playerIn(e *entity.Entity) *entities.Player {
	p, _ := e.Logic.(*entities.Player)
	return p
}

func (a *API) hookView(e *entity.Entity) any {
	x, ok := entities.HookOf(e)
	if !ok {
		return nil
	}
	h := a.game.Entities.Angling(e)
	on := nobody
	if l := a.game.Entities.Level(e); l != nil && x.On != 0 {
		on = idOf(l.Ents.ByID(x.On))
	}
	return nbt.NewCompound().Put("waitLeast", h.WaitLeast).Put("waitMost", h.WaitMost).Put("lureLeast", h.LureLeast).Put("lureMost", h.LureMost).
		Put("angleLeast", h.AngleLeast).Put("angleMost", h.AngleMost).Put("reach", h.Reach).PutBool("lure", h.Lure).PutBool("sky", h.Sky).PutBool("rain", h.Rain).
		Put("on", on).PutBool("swims", x.Swims).PutBool("open", x.Open).Put("waiting", x.Waiting).Put("coming", x.Coming)
}

// setHook changes what v names. waiting and coming begin that phase.
func (a *API) setHook(e *entity.Entity, v *nbt.Compound) bool {
	h := a.game.Entities.Angling(e)
	for name, to := range map[string]*int32{"waitLeast": &h.WaitLeast, "waitMost": &h.WaitMost, "lureLeast": &h.LureLeast, "lureMost": &h.LureMost} {
		if n, ok := v.Int32(name); ok {
			*to = n
		}
	}
	for name, to := range map[string]*float32{"angleLeast": &h.AngleLeast, "angleMost": &h.AngleMost, "reach": &h.Reach} {
		if n, ok := v.Float64(name); ok {
			*to = float32(n)
		}
	}
	for name, to := range map[string]*bool{"lure": &h.Lure, "sky": &h.Sky, "rain": &h.Rain} {
		if on, ok := v.Bool(name); ok {
			*to = on
		}
	}
	// Plugins set the two ends of a range one after the other.
	h.WaitMost, h.LureMost, h.AngleMost = max(h.WaitLeast, h.WaitMost), max(h.LureLeast, h.LureMost), max(h.AngleLeast, h.AngleMost)
	if !a.game.Entities.SetAngling(e, h) {
		return false
	}
	if id, ok := v.Int32("on"); ok {
		on, err := a.optional(id)
		if err != nil || !entities.Hang(e, on) {
			return false
		}
	}
	if n, ok := v.Int32("waiting"); ok && !entities.Await(e, n, false) {
		return false
	}
	n, ok := v.Int32("coming")
	return !ok || entities.Await(e, n, true)
}

func (a *API) clientView(e *entity.Entity) any {
	s := a.game.Sessions.Of(e.ID)
	if s == nil {
		return nil
	}
	x := s.Settings()
	return nbt.NewCompound().Put("chat", int32(x.ChatMode)).PutBool("colors", x.ChatColors).Put("skin", int32(x.SkinParts)).PutBool("filter", x.Filter).
		PutBool("listed", x.Listed).Put("particles", int32(x.Particles))
}

func keysView(_ *API, e *entity.Entity) any {
	if p := playerIn(e); p != nil {
		return int32(p.Keys)
	}
	return nil
}

// packView is the last answer of a client about a resource pack, below 0 before the first one.
func (a *API) packView(e *entity.Entity) any {
	if x := a.peers.find(int32(e.ID)); x != nil {
		return x.pack - 1
	}
	return nil
}

func stuckView(_ *API, e *entity.Entity) any {
	if at, ok := entities.StuckIn(e); ok {
		return []int32{at.X, at.Y, at.Z}
	}
	return nil
}

func (a *API) idleView(e *entity.Entity) any {
	if s := a.game.Sessions.Of(e.ID); s != nil {
		return int64(s.Idle())
	}
	return nil
}

func hungerView(_ *API, e *entity.Entity) any {
	p := playerIn(e)
	if p == nil {
		return nil
	}
	return nbt.NewCompound().Put("quick", p.Food.Quick).Put("slow", p.Food.Slow).Put("starve", p.Food.Starve)
}

func setHunger(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	p := playerIn(e)
	if p == nil {
		return false
	}
	for name, to := range map[string]*int32{"quick": &p.Food.Quick, "slow": &p.Food.Slow, "starve": &p.Food.Starve} {
		if n, ok := v.Int32(name); ok {
			*to = max(n, 0)
		}
	}
	return true
}

func dreadView(_ *API, e *entity.Entity) any {
	p := playerIn(e)
	if p == nil {
		return nil
	}
	d := p.Dread()
	return nbt.NewCompound().Put("level", d.Level).Put("since", d.Since).Put("pause", d.Pause)
}

func setDread(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	p := playerIn(e)
	if p == nil {
		return false
	}
	d := p.Dread()
	for name, to := range map[string]*int32{"level": &d.Level, "since": &d.Since, "pause": &d.Pause} {
		if n, ok := v.Int32(name); ok {
			*to = n
		}
	}
	p.SetDread(d)
	return true
}

func orbView(_ *API, e *entity.Entity) any {
	if p := playerIn(e); p != nil {
		return p.OrbPause()
	}
	return nil
}

func setOrb(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	n, ok := v.Int32(theValue)
	p := playerIn(e)
	if ok = ok && p != nil; ok {
		p.SetOrbPause(n)
	}
	return ok
}

func scoreView(_ *API, e *entity.Entity) any {
	if p := playerIn(e); p != nil {
		return p.Score
	}
	return nil
}

func (a *API) setScore(e *entity.Entity, v *nbt.Compound) bool {
	n, ok := v.Int32(theValue)
	p := playerIn(e)
	if ok = ok && p != nil; ok {
		p.Score = n
		p.SetInt(a.game.Entities.Types.Slot("Player", "DATA_SCORE_ID"), n)
	}
	return ok
}

func (a *API) diedView(e *entity.Entity) any {
	p := playerIn(e)
	if p == nil || p.LastDeath == nil {
		return nil
	}
	at := p.LastDeath.Pos
	return nbt.NewCompound().Put("dimension", string(p.LastDeath.Dim)).Put("pos", []int32{at.X, at.Y, at.Z})
}

func setDied(a *API, e *entity.Entity, v *nbt.Compound) bool {
	p := playerIn(e)
	if p == nil {
		return false
	}
	dim, _ := v.String("dimension")
	at, _ := v.Get("pos")
	pos, _ := at.([]int32)
	if len(pos) != 3 {
		p.LastDeath = nil
		return v.Len() == 0
	}
	if !a.hasWorld(key.Key(dim)) {
		return false
	}
	p.LastDeath = &entities.Spot{Dim: key.Key(dim), Pos: geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}}
	return true
}

// theValue is the only entry of a compound that stands for a single number.
const theValue = "value"

// asked turns the value for a view into a compound.
func asked(v any) *nbt.Compound {
	if c, ok := v.(*nbt.Compound); ok {
		return c
	}
	return nbt.NewCompound().Put(theValue, v)
}

func number(v any, name string) int32 {
	n, _ := asked(v).Int32(name)
	return n
}

// did answers for a deed that either happens or does not.
func did(ok bool) (any, error) { return truth(ok), nil }

var entityDeeds = map[string]func(a *API, e *entity.Entity, v any) (any, error){
	// {type, by} of some damage. It does nothing to the entity when the answer is 1.
	"spares": func(a *API, e *entity.Entity, v any) (any, error) {
		kind := a.data.ID("minecraft:damage_type", key.Key(wordIn(v, "type")))
		if kind < 0 {
			return nil, ErrArgument
		}
		by, err := a.optional(number(v, "by"))
		if err != nil {
			return nil, err
		}
		return did(a.game.Entities.Spares(e, entities.Source{Type: kind, By: by}))
	},
	"pick": func(a *API, e *entity.Entity, _ any) (any, error) {
		if st := a.game.Entities.Pick(e); !st.Empty() {
			return a.game.Items.Encode(st), nil
		}
		return nil, nil
	},
	"tilt": func(a *API, e *entity.Entity, v any) (any, error) {
		yaw, _ := asked(v).Float64("yaw")
		if to, ok := asked(v).Int32("to"); ok {
			p, err := a.entity(to)
			if s := a.sessionOf(p); err == nil && s != nil {
				s.Viewer().Send(&out.HurtTilt{ID: int32(e.ID), Yaw: float32(yaw)})
			}
			return nil, err
		}
		a.game.Entities.Tilt(e, float32(yaw))
		return nil, nil
	},
	"take": func(a *API, e *entity.Entity, v any) (any, error) {
		what, err := a.entity(number(v, "what"))
		if err == nil {
			a.game.Entities.TakeUp(what, e, number(v, "count"))
		}
		return nil, err
	},
	"stopUsing": func(a *API, e *entity.Entity, _ any) (any, error) {
		if p := playerIn(e); p != nil {
			a.game.Entities.StopUsing(p)
		}
		return nil, nil
	},
	"finishUsing": func(a *API, e *entity.Entity, _ any) (any, error) {
		if p := playerIn(e); p != nil {
			a.game.Entities.Finish(p)
		}
		return nil, nil
	},
	"use": func(a *API, e *entity.Entity, v any) (any, error) {
		p := playerIn(e)
		return did(p != nil && a.game.Entities.UseItem(p, number(v, theValue) != 0))
	},
	"flit": func(a *API, e *entity.Entity, v any) (any, error) {
		to, err := a.optional(number(v, theValue))
		if err != nil {
			return nil, err
		}
		return did(a.game.Entities.Flits(e, to))
	},
	"restock": func(a *API, e *entity.Entity, _ any) (any, error) { return did(a.game.Entities.Restock(e)) },
	"addTrades": func(a *API, e *entity.Entity, v any) (any, error) {
		return did(a.game.Entities.AddTrades(e, int(number(v, theValue))))
	},
	"forgetTrades": func(a *API, e *entity.Entity, _ any) (any, error) {
		return did(a.game.Entities.ForgetTrades(e))
	},
	"zombify": (*API).zombify,
	"lie":     (*API).lie,
	"wake": func(a *API, e *entity.Entity, _ any) (any, error) {
		if p := playerIn(e); p != nil {
			_, asleep := p.Asleep()
			a.game.Entities.WakeUp(p)
			return did(asleep)
		}
		return did(a.game.Entities.GetUp(e))
	},
	"tug": func(a *API, e *entity.Entity, _ any) (any, error) { return did(a.game.Entities.Tug(e)) },
	"reel": func(a *API, e *entity.Entity, v any) (any, error) {
		return did(a.game.Entities.Reel(e, number(v, theValue) != 0))
	},
	"shear": func(a *API, e *entity.Entity, _ any) (any, error) {
		return did(a.game.Entities.Shear(e, &entities.Shears{}))
	},
	"detonate": func(a *API, e *entity.Entity, v any) (any, error) {
		power, _ := asked(v).Float64(theValue)
		return did(finite(power) && a.game.Entities.Detonate(e, power))
	},
	"sent": func(a *API, e *entity.Entity, _ any) (any, error) {
		list := []int64{}
		if s := a.sessionOf(e); s != nil {
			for _, p := range s.Viewer().Sent() {
				list = append(list, packed(p))
			}
		}
		return list, nil
	},
	"stir": func(a *API, e *entity.Entity, _ any) (any, error) {
		if s := a.sessionOf(e); s != nil {
			s.Stir()
		}
		return nil, nil
	},
	// {id} asks whether a client lists another player, {id, on} changes that.
	"list": func(a *API, e *entity.Entity, v any) (any, error) {
		o, err := a.entity(number(v, "id"))
		s, other := a.sessionOf(e), a.sessionOf(o)
		if err != nil || s == nil || other == nil {
			return nil, err
		}
		on, change := asked(v).Bool("on")
		if !change {
			return did(s.Lists(other))
		}
		return did(s.List(other, on))
	},
	"words": func(a *API, e *entity.Entity, v any) (any, error) {
		if s := a.sessionOf(e); s != nil {
			s.Viewer().Send(&out.ChatWords{How: uint8(min(max(number(v, "how"), 0), 2)), Words: namesIn(asked(v))})
		}
		return nil, nil
	},
	"transfer": func(a *API, e *entity.Entity, v any) (any, error) {
		host := wordIn(v, "host")
		if s := a.sessionOf(e); s != nil && host != "" {
			s.Viewer().Send(&out.Transfer{Host: host, Port: number(v, "port")})
		}
		return nil, nil
	},
	"links": func(a *API, e *entity.Entity, v any) (any, error) {
		s := a.sessionOf(e)
		if s == nil {
			return nil, nil
		}
		m := &out.Links{}
		list, _ := asked(v).List("links")
		for i := range list.Len() {
			c, _ := list.Items[i].(*nbt.Compound)
			l := out.Link{Kind: -1}
			if n, ok := c.Int32("kind"); ok {
				l.Kind = n
			}
			name, _ := c.Get("name")
			l.Name = text.Text{Value: name}
			l.URL, _ = c.String("url")
			m.List = append(m.List, l)
		}
		s.Viewer().Send(m)
		return nil, nil
	},
	"cookie": func(a *API, e *entity.Entity, v any) (any, error) {
		s := a.sessionOf(e)
		if s == nil {
			return nil, nil
		}
		name := key.Key(wordIn(v, "key"))
		if data, ok := asked(v).Get("data"); ok {
			b, _ := data.([]int8)
			raw := make([]byte, len(b))
			for i, x := range b {
				raw[i] = byte(x)
			}
			s.Viewer().Send(&out.StoreCookie{Key: name, Data: raw})
		} else {
			s.Viewer().Send(&out.AskCookie{Key: name})
		}
		return nil, nil
	},
}

func (a *API) sessionOf(e *entity.Entity) *session.Player {
	if e == nil {
		return nil
	}
	return a.game.Sessions.Of(e.ID)
}

func wordIn(v any, name string) string {
	s, _ := asked(v).String(name)
	return s
}

// lie lets a being sleep at a place. A player needs a bed there unless force is set.
func (a *API) lie(e *entity.Entity, v any) (any, error) {
	at, _ := asked(v).Get("pos")
	pos, _ := at.([]int32)
	if len(pos) != 3 {
		return nil, ErrArgument
	}
	p := geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}
	if playerIn(e) == nil {
		return did(a.game.Entities.LieDown(e, p))
	}
	return nil, ErrUnsupported
}

// zombify turns a villager into a zombie that keeps its trade.
func (a *API) zombify(e *entity.Entity, _ any) (any, error) {
	kind := a.data.ID("minecraft:entity_type", "minecraft:zombie_villager")
	l := a.game.Entities.Level(e)
	if a.data.Entities[e.Type].Class != "Villager" || kind < 0 || l == nil || l.Ents.ByID(e.ID) != e {
		return nil, nil
	}
	saved := a.game.Entities.Save(e)
	saved.Delete("UUID")
	saved.Delete("attributes")
	saved.Delete("Health")
	if age, _ := saved.Int32("Age"); age < 0 {
		saved.PutBool("IsBaby", true)
	}
	saved.Delete("Age")
	saved.Put("id", string(a.data.Entities[kind].Key)).PutBool("PersistenceRequired", true)
	o, err := a.game.Entities.Load(a.named(saved))
	if err != nil {
		return nil, err
	}
	o.Dim = l.Dim.Key
	if !(beings{API: a}).Transforming(e, []*entity.Entity{o}, "INFECTION") || e.Removed != entity.Alive || o.Removed != entity.Alive {
		return nil, nil
	}
	a.game.Entities.Vanish(e)
	a.goodbye(e)
	if ok, err := a.add(o, func() bool { return a.spawning(o, "INFECTION") }); !ok || err != nil {
		return nil, err
	}
	return idOf(o), nil
}
