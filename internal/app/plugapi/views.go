package plugapi

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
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
	"harm":     {get: (*API).harmView},
	"keys":     {get: keysView},
	"stuckIn":  {get: stuckView},
	"pushed":   {get: pushedView},
	"afloat":   {get: afloatView},
	"caravan":  {get: (*API).caravanView},
	"hunger":   {hungerView, setHunger},
	"swell":    {swellView, setSwell},
	"dread":    {dreadView, setDread},
	"orbPause": {orbView, setOrb},
	"score":    {scoreView, (*API).setScore},
	"died":     {(*API).diedView, setDied},
	"strikes":  {strikesView, setStrikes},
	"ignored":  {ignoredView, setIgnored},
	"alight":   {alightView, setAlight},
	"cast":     {get: castView},
	"luck":     {luckView, setLuck},
	"friction": {frictionView, setFriction},
	"stance":   {stanceView, setStance},
	"exempt":   {get: exemptView},
	"inPeace":  {inPeaceView, setInPeace},
	"rolls": {func(_ *API, e *entity.Entity) any {
		if v, ok := entities.Rolling(e); ok {
			return int32(v)
		}
		return nil
	}, func(a *API, e *entity.Entity, v *nbt.Compound) bool {
		x, ok := verdictOf(v)
		return ok && a.game.Entities.SetRolling(e, x)
	}},
	"synced":   {get: (*API).syncedView},
	"boost":    {(*API).boostView, (*API).setBoost},
	"school":   {get: (*API).schoolView},
	"flight":   {flightView, setFlight},
	"wanders":  {wandersView, (*API).setWanders},
	"drinks":   {drinksView, setDrinks},
	"treasure": {treasureView, setTreasure},
	"explored": {get: exploredView},
	"unseen":   {func(*API, *entity.Entity) any { return nil }, setUnseen},
	"wool":     {woolView, (*API).setWool},
	"sips": {func(_ *API, e *entity.Entity) any { return ticksIn(entities.Sips(e)) }, func(_ *API, e *entity.Entity, v *nbt.Compound) bool {
		n, ok := v.Int32(theValue)
		return ok && entities.SetSips(e, n)
	}},
	"roams":     {roamsView, setRoams},
	"igniter":   {(*API).igniterView, (*API).setIgniter},
	"sways":     {get: (*API).swaysView},
	"snowedFor": {get: func(_ *API, e *entity.Entity) any { return ticksIn(entities.InSnowFor(e)) }},
	// Where its ways may lead.
	"passage": {func(a *API, e *entity.Entity) any {
		x := a.game.Entities.PassageOf(e)
		return nbt.NewCompound().PutBool("closed", x.Closed).PutBool("open", x.Open).PutBool("floats", x.Floats)
	}, func(a *API, e *entity.Entity, v *nbt.Compound) bool {
		x := a.game.Entities.PassageOf(e)
		for name, to := range map[string]*bool{"closed": &x.Closed, "open": &x.Open, "floats": &x.Floats} {
			if on, ok := v.Bool(name); ok {
				*to = on
			}
		}
		a.game.Entities.SetPassage(e, x)
		return true
	}},
	"way": {get: func(a *API, e *entity.Entity) any {
		way, ok := a.game.Entities.WayOf(e)
		if !ok {
			return nil
		}
		return wayForm(way)
	}},
	"prey": {get: func(a *API, e *entity.Entity) any {
		o := a.game.Entities.BulletTarget(e)
		if o == nil {
			return nil
		}
		return nbt.NewCompound().Put("target", idOf(o))
	}},
	"podium": {podiumView, setPodium},
	"limbs":  {get: limbsView},
	"walks": {get: func(a *API, e *entity.Entity) any {
		if !a.game.Entities.Walks(e) {
			return nil
		}
		return nbt.NewCompound().PutBool("now", true)
	}},
	"wishes": {get: func(a *API, e *entity.Entity) any {
		wishes := a.game.Entities.Wishes(e)
		if len(wishes) == 0 {
			return nil
		}
		list := nbt.NewList(nbt.CompoundKind)
		for _, w := range wishes {
			list.Append(nbt.NewCompound().Put("name", w.Name).Put("rank", int32(w.Rank)).Put("uses", int32(w.Uses)).PutBool("hunts", w.Hunts).
				PutBool("runs", w.Running).PutBool("taken", w.Taken))
		}
		return nbt.NewCompound().Put("list", list)
	}},
	"airDrag": {get: func(a *API, e *entity.Entity) any { return float32(a.game.Entities.AirDrag(e)) }},
	"leavesPeace": {get: func(a *API, e *entity.Entity) any {
		if _, ok := e.Logic.(*entities.Mob); !ok {
			return nil
		}
		return truth(a.game.Entities.LeavesPeace(e))
	}},
	"tridentDamage": {tridentView, setTrident},
	"weight":        {get: func(a *API, e *entity.Entity) any { return a.game.Entities.Weight(e) }},
	"gills":         {get: func(a *API, e *entity.Entity) any { return truth(a.game.Entities.BreathesWater(e)) }},
	"alone":         {(*API).aloneView, (*API).setAlone},
	"heading":       {get: headingView},
	"hurtDirection": {hurtView, setHurt},
	"stungFor": {func(_ *API, e *entity.Entity) any { return ticksIn(entities.SinceSting(e)) }, func(_ *API, e *entity.Entity, v *nbt.Compound) bool {
		n, ok := v.Int32(theValue)
		return ok && entities.SetSinceSting(e, n)
	}},
	"outside": {outsideView, setOutside},
	"beam":    {beamView, setBeam},
	"wet": {get: func(_ *API, e *entity.Entity) any {
		if wet, ok := entities.Soaked(e); ok {
			return truth(wet)
		}
		return nil
	}},
	"jukebox": {get: func(_ *API, e *entity.Entity) any {
		if at, ok := entities.DancesTo(e); ok {
			return []int32{at.X, at.Y, at.Z}
		}
		return nil
	}},
	// The saved form of what sits on a shoulder of a player.
	"leftShoulder":  shoulderView(0),
	"rightShoulder": shoulderView(1),
	"ranks": {get: func(a *API, e *entity.Entity) any {
		r := a.game.Entities.Ranks(e)
		if r == [4]int8{entities.Unruled, entities.Unruled, entities.Unruled, entities.Unruled} {
			return nil
		}
		return nbt.NewCompound().Put("ranks", []int32{int32(r[0]), int32(r[1]), int32(r[2]), int32(r[3])})
	}},
}

func shoulderView(side int) view {
	return view{func(_ *API, e *entity.Entity) any {
		if p := playerIn(e); p != nil && p.Perched(side).Len() > 0 {
			return p.Perched(side).Clone()
		}
		return nil
	}, func(_ *API, e *entity.Entity, v *nbt.Compound) bool {
		p := playerIn(e)
		if p != nil {
			p.Perch(side, v.Clone())
		}
		return p != nil
	}}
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
		Put("on", on).Put("state", int32(x.State)).PutBool("open", x.Open).Put("waiting", x.Waiting).Put("coming", x.Coming)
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

// harmView is what hurts somebody at this moment. Its direct entity is nobody when the one to blame has hit by himself.
func (a *API) harmView(e *entity.Entity) any {
	src, ok := a.game.Entities.Harming(e)
	if !ok {
		return nil
	}
	c := nbt.NewCompound().Put("type", int32(src.Type)).Put("by", idOf(src.By)).Put("direct", idOf(src.Direct))
	if at := src.At; at != nil {
		c.Put("at", nbt.NewList(nbt.Double, at.X, at.Y, at.Z))
	}
	return c
}

func keysView(_ *API, e *entity.Entity) any {
	if p := playerIn(e); p != nil {
		return int32(p.Keys)
	}
	return nil
}

// stuckView is the block that an arrow sticks in.
func stuckView(_ *API, e *entity.Entity) any {
	if at, ok := entities.StuckIn(e); ok {
		return []int32{at.X, at.Y, at.Z}
	}
	return nil
}

func setUnseen(a *API, e *entity.Entity, v *nbt.Compound) bool {
	on, ok := v.Bool(theValue)
	a.game.Entities.TakeUnseen(e, on)
	return ok
}

// pushedView is what a piston does to an entity if it does not move it.
func pushedView(_ *API, e *entity.Entity) any {
	h, hangs := e.Logic.(*entities.Hanging)
	switch {
	case e.Body.Size == (entity.Size{}), hangs && h.Fixed:
		return "IGNORE"
	case e.Body.Hold != nil && entities.LivingOf(e) == nil: // a shulker holds on as well, but it is moved
		return "BREAK"
	}
	return nil
}

func afloatView(_ *API, e *entity.Entity) any {
	if status := entities.StatusOf(e); status != "" {
		return status
	}
	return nil
}

func (a *API) caravanView(e *entity.Entity) any {
	ahead, behind := entities.CaravanOf(e)
	if ahead == 0 && behind == 0 {
		return nil
	}
	return nbt.NewCompound().Put("ahead", idOf(a.find(ahead))).Put("behind", idOf(a.find(behind)))
}

// boostView is how long an animal runs faster that its rider steers with a rod.
func (a *API) boostView(e *entity.Entity) any {
	lasts, over, ok := a.game.Entities.Dash(e)
	if !ok {
		return nil
	}
	return nbt.NewCompound().Put("lasts", lasts).Put("over", over)
}

// setBoost takes one of both. With lasts it begins anew.
func (a *API) setBoost(e *entity.Entity, v *nbt.Compound) bool {
	if lasts, ok := v.Int32("lasts"); ok {
		return a.game.Entities.SetDash(e, lasts)
	}
	over, ok := v.Int32("over")
	return ok && a.game.Entities.SetDashed(e, over)
}

func (a *API) schoolView(e *entity.Entity) any {
	leader, mates, most, ok := entities.SchoolOf(e)
	if !ok {
		return nil
	}
	return nbt.NewCompound().Put("leader", idOf(a.find(leader))).Put("mates", mates).Put("most", most)
}

func blockForm(at *geom.BlockPos) any {
	if at == nil {
		return nil
	}
	return []int32{at.X, at.Y, at.Z}
}

// blockIn reads what blockForm wrote. Nothing is nil.
func blockIn(v *nbt.Compound) (at *geom.BlockPos, ok bool) {
	if v.Len() == 0 {
		return nil, true
	}
	list, _ := v.Get(theValue)
	pos, _ := list.([]int32)
	if len(pos) != 3 {
		return nil, false
	}
	return &geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}, true
}

// flightView is the block that a bat flies to.
func flightView(_ *API, e *entity.Entity) any {
	at, _ := entities.FlightOf(e)
	return blockForm(at)
}

func setFlight(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	at, ok := blockIn(v)
	return ok && entities.SetFlight(e, at)
}

// wandersView is where a wandering trader goes.
func wandersView(_ *API, e *entity.Entity) any {
	if x := entities.TraderIn(e); x != nil {
		return blockForm(x.Goal)
	}
	return nil
}

func (a *API) setWanders(e *entity.Entity, v *nbt.Compound) bool {
	at, ok := blockIn(v)
	return ok && a.game.Entities.SendTrader(e, at)
}

// drinksView is what a wandering trader drinks when it wants to.
func drinksView(_ *API, e *entity.Entity) any {
	x := entities.TraderIn(e)
	if x == nil {
		return nil
	}
	return nbt.NewCompound().PutBool("potion", !x.NoPotion).PutBool("milk", !x.NoMilk)
}

func setDrinks(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	x := entities.TraderIn(e)
	if x == nil {
		return false
	}
	if on, ok := v.Bool("potion"); ok {
		x.NoPotion = !on
	}
	if on, ok := v.Bool("milk"); ok {
		x.NoMilk = !on
	}
	return true
}

// treasureView is the block that a dolphin leads players to.
func treasureView(_ *API, e *entity.Entity) any { return blockForm(entities.TreasureOf(e)) }

func setTreasure(a *API, e *entity.Entity, v *nbt.Compound) bool {
	at, ok := blockIn(v)
	return ok && a.game.Entities.SetTreasure(e, at)
}

// exploredView is where a sniffer has dug.
func exploredView(_ *API, e *entity.Entity) any {
	places := entities.ExploredBy(e)
	if len(places) == 0 {
		return nil
	}
	list := nbt.NewList(nbt.CompoundKind)
	for _, at := range places {
		list.Append(nbt.NewCompound().Put("dimension", string(at.Dim)).Put("pos", []int32{at.Pos.X, at.Pos.Y, at.Pos.Z}))
	}
	return list
}

// woolView is the sheep that an evoker dyes.
func woolView(a *API, e *entity.Entity) any {
	if o := a.game.Entities.WoolOf(e); o != nil {
		return idOf(o)
	}
	return nil
}

func (a *API) setWool(e *entity.Entity, v *nbt.Compound) bool {
	id, ok := v.Int32(theValue)
	o, err := a.optional(id)
	return ok && err == nil && a.game.Entities.SetWool(e, o)
}

func roamsView(_ *API, e *entity.Entity) any {
	if roams, ok := entities.Roams(e); ok {
		return truth(roams)
	}
	return nil
}

func setRoams(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	on, ok := v.Bool(theValue)
	return ok && entities.SetRoams(e, on)
}

// stanceView is the pose of anything, and whether it keeps it.
func stanceView(_ *API, e *entity.Entity) any {
	return nbt.NewCompound().Put("pose", int32(e.Body.Pose)).PutBool("fixed", e.Posed)
}

// setStance gives something a pose. Without one a player stands as the game wants again.
func setStance(a *API, e *entity.Entity, v *nbt.Compound) bool {
	if v.Len() == 0 {
		a.game.Entities.Unpose(e)
		return true
	}
	pose, ok := v.Int32("pose")
	fixed, _ := v.Bool("fixed")
	if !ok || pose < 0 || pose > 0xFF {
		return false
	}
	a.game.Entities.Pose(e, uint8(pose), fixed)
	return true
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
	if a.levelNamed(key.Key(dim)) == nil {
		return false
	}
	p.LastDeath = &entities.Spot{Dim: key.Key(dim), Pos: geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}}
	return true
}

// strikesView is how long ago the last hit of a player was, and how long it has to wait for the next strong one.
func strikesView(a *API, e *entity.Entity) any {
	p := playerIn(e)
	if p == nil {
		return nil
	}
	return nbt.NewCompound().Put("since", p.SinceSwing()).Put("pause", a.game.Entities.SwingPause(p))
}

func setStrikes(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	n, ok := v.Int32("since")
	p := playerIn(e)
	if ok = ok && p != nil; ok {
		p.SetSinceSwing(n)
	}
	return ok
}

func ignoredView(_ *API, e *entity.Entity) any {
	if p := playerIn(e); p != nil {
		return truth(p.Unnoticed)
	}
	return nil
}

func setIgnored(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	on, ok := v.Bool(theValue)
	p := playerIn(e)
	if ok = ok && p != nil; ok {
		p.Unnoticed = on
	}
	return ok
}

func alightView(_ *API, e *entity.Entity) any { return truth(e.Alight) }

func setAlight(a *API, e *entity.Entity, v *nbt.Compound) bool {
	on, ok := v.Bool(theValue)
	if !ok {
		return false
	}
	a.game.Entities.SetAlight(e, on)
	if playerIn(e) == nil {
		kept(e).PutBool("HasVisualFire", on)
	}
	return true
}

func frictionView(_ *API, e *entity.Entity) any { return int32(e.Friction) }

func setFriction(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	x, ok := verdictOf(v)
	if ok {
		entities.SetFriction(e, x)
	}
	return ok
}

// exemptView has four numbers for the UUID of each of those for whom the opposite is true of whether a being collides with others.
func exemptView(_ *API, e *entity.Entity) any {
	var all []int32
	for _, id := range entities.Exempts(e) {
		all = append(all, id.Ints()...)
	}
	if all == nil {
		return nil
	}
	return all
}

func inPeaceView(_ *API, e *entity.Entity) any {
	if m, ok := e.Logic.(*entities.Mob); ok {
		return int32(m.InPeace)
	}
	return nil
}

func setInPeace(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	x, ok := verdictOf(v)
	return ok && entities.SetInPeace(e, x)
}

func verdictOf(v *nbt.Compound) (entity.Verdict, bool) {
	n, ok := v.Int32(theValue)
	return entity.Verdict(n), ok && n >= 0 && n <= int32(entity.Always)
}

func tridentView(_ *API, e *entity.Entity) any {
	if points, ok := entities.TridentDamage(e); ok {
		return points
	}
	return nil
}

func setTrident(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	points, ok := v.Float64(theValue)
	return ok && entities.SetTridentDamage(e, points)
}

// luckView is what the offers of enchanting tables depend on.
func luckView(_ *API, e *entity.Entity) any {
	if p := playerIn(e); p != nil {
		return p.XP.Seed
	}
	return nil
}

func setLuck(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	n, ok := v.Int32(theValue)
	p := playerIn(e)
	if ok = ok && p != nil; ok {
		p.XP.Seed = n
	}
	return ok
}

func ticksIn(n int32, ok bool) any {
	if !ok {
		return nil
	}
	return n
}

// outsideView is how often a raid has looked for one of its raiders in vain.
func outsideView(_ *API, e *entity.Entity) any {
	if x := entities.RaiderOf(e); x != nil {
		return x.Dull
	}
	return nil
}

func setOutside(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	n, ok := v.Int32(theValue)
	x := entities.RaiderOf(e)
	if ok = ok && x != nil; ok {
		x.Dull = max(n, 0)
	}
	return ok
}

func beamView(a *API, e *entity.Entity) any {
	ticks, lasts, ok := a.game.Entities.Beam(e)
	if !ok {
		return nil
	}
	return nbt.NewCompound().Put("ticks", ticks).Put("lasts", lasts)
}

func setBeam(a *API, e *entity.Entity, v *nbt.Compound) bool {
	n, ok := v.Int32("ticks")
	return ok && a.game.Entities.SetBeam(e, n)
}

func castView(a *API, e *entity.Entity) any {
	if p := playerIn(e); p != nil {
		return idOf(a.game.Entities.Cast(p))
	}
	return nil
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
	// {who, on} adds somebody to those in exempt, or takes them away.
	"exempt": func(_ *API, e *entity.Entity, v any) (any, error) {
		id, _ := asked(v).Get("who")
		who, ok := entity.ReadUUID(id)
		if !ok {
			return nil, ErrArgument
		}
		on, _ := asked(v).Bool("on")
		return did(entities.Exempt(e, who, on))
	},
	"pick": func(a *API, e *entity.Entity, _ any) (any, error) {
		if st := a.game.Entities.Pick(e); !st.Empty() {
			return a.game.Items.Encode(st), nil
		}
		return nil, nil
	},
	"crits": func(a *API, e *entity.Entity, v any) (any, error) {
		o, err := a.entity(number(v, theValue))
		p := playerIn(e)
		if p == nil || err != nil {
			return nil, err
		}
		return did(a.game.Entities.CanCrit(p, o))
	},
	"swingAs": func(a *API, e *entity.Entity, v any) (any, error) {
		a.game.Publisher.Entity(e, &out.ArmSwing{ID: int32(e.ID), Off: number(v, "off") != 0, Kind: uint8(number(v, "kind")), Ticks: number(v, "ticks")}, true)
		return nil, nil
	},
	"lands": func(a *API, e *entity.Entity, _ any) (any, error) {
		if s := a.sessionOf(e); s != nil {
			s.Lands()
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
	// {pos, front} of a sign that only the client needs to have.
	"sign": func(a *API, e *entity.Entity, v any) (any, error) {
		at, _ := asked(v).Get("pos")
		pos, _ := at.([]int32)
		s := a.sessionOf(e)
		if len(pos) != 3 || s == nil {
			return nil, ErrArgument
		}
		front, _ := asked(v).Bool("front")
		s.Viewer().Send(&out.OpenSign{Pos: geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}, Front: front})
		return nil, nil
	},
	"stopUsing": func(a *API, e *entity.Entity, _ any) (any, error) {
		a.game.Entities.Ends(e)
		return nil, nil
	},
	"finishUsing": func(a *API, e *entity.Entity, _ any) (any, error) {
		a.game.Entities.Completes(e)
		return nil, nil
	},
	"use": func(a *API, e *entity.Entity, v any) (any, error) {
		return did(a.game.Entities.Begins(e, number(v, theValue) != 0))
	},
	// {ticks, strength, item} of a spin like that of a trident.
	"spin": func(a *API, e *entity.Entity, v any) (any, error) {
		with, _ := asked(v).Get("item")
		st, err := a.stackIn(with)
		strength, _ := asked(v).Float64("strength")
		p := playerIn(e)
		if err != nil || p == nil || number(v, "ticks") <= 0 || !finite(strength) {
			return did(false)
		}
		a.game.Entities.Spin(p, number(v, "ticks"), float32(strength), st)
		return did(true)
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
	// Lets what sits on the left (0) or right (1) shoulder fly off. The answer is its number.
	"freeShoulder": func(a *API, e *entity.Entity, v any) (any, error) {
		p := playerIn(e)
		if p == nil {
			return nil, nil
		}
		if o := a.game.Entities.FreeShoulder(p, int(number(v, theValue)&1)); o != nil {
			return idOf(o), nil
		}
		return nil, nil
	},
	// Repairs gear with points of experience. The answer is what is left of them.
	"mend": func(a *API, e *entity.Entity, v any) (any, error) {
		if p := playerIn(e); p != nil {
			return a.game.Entities.Mend(p, number(v, theValue)), nil
		}
		return nil, nil
	},
	"wake": func(a *API, e *entity.Entity, _ any) (any, error) {
		if p := playerIn(e); p != nil {
			_, asleep := p.Asleep()
			a.game.Entities.WakeUp(p)
			return did(asleep)
		}
		return did(a.game.Entities.GetUp(e))
	},
	// {to, reach, pace} of a walk, {to, reach} of a way that is only looked for. to has three numbers.
	"walk": func(a *API, e *entity.Entity, v any) (any, error) {
		to, ok := spotIn(v)
		pace, _ := asked(v).Float64("pace")
		return did(ok && finite(pace) && a.game.Entities.Send(e, to, pace, max(number(v, "reach"), 0)))
	},
	// {head, target} of a wither.
	"prey": func(a *API, e *entity.Entity, v any) (any, error) {
		o, err := a.optional(number(v, "target"))
		if err != nil || a.game.Encounters == nil {
			return nil, err
		}
		return did(a.game.Encounters.SetPrey(e, int(number(v, "head")), o))
	},
	"worth": func(a *API, e *entity.Entity, _ any) (any, error) {
		if points, ok := a.game.Entities.MayPay(e); ok {
			return points, nil
		}
		return nil, nil
	},
	"dance": func(a *API, e *entity.Entity, v any) (any, error) {
		return did(a.game.Entities.LetDance(e, number(v, theValue)))
	},
	// Whether the beam of a guardian shines now as it should.
	"shine": func(a *API, e *entity.Entity, v any) (any, error) {
		return did(a.game.Entities.ShowBeam(e, number(v, theValue) != 0))
	},
	// Whether a cube explodes with what it has swallowed. 1 lights it.
	"explosive": func(a *API, e *entity.Entity, v any) (any, error) {
		return did(a.game.Entities.Explosive(e, number(v, theValue) != 0))
	},
	"halt": func(a *API, e *entity.Entity, _ any) (any, error) { a.game.Entities.Stay(e); return nil, nil },
	"findWay": func(a *API, e *entity.Entity, v any) (any, error) {
		if to, ok := spotIn(v); ok {
			if way, ok := a.game.Entities.FindWay(e, to, max(number(v, "reach"), 0)); ok {
				return wayForm(way), nil
			}
		}
		return nil, nil
	},
	// The ranks of the goals of plugins that use its legs, head, jumps and aims.
	"rule": func(a *API, e *entity.Entity, v any) (any, error) {
		list, _ := asked(v).Get(theValue)
		ranks, _ := list.([]int32)
		if len(ranks) != 4 {
			return nil, ErrArgument
		}
		var to [4]int8
		for i, n := range ranks {
			to[i] = int8(min(max(n, 0), int32(entities.Unruled)))
		}
		a.game.Entities.Rule(e, to)
		return nil, nil
	},
	// It has the goals of its kind again, as if no plugin had ever changed them.
	"renew": func(a *API, e *entity.Entity, _ any) (any, error) {
		a.game.Entities.Unrule(e)
		return nil, nil
	},
	"mute": func(a *API, e *entity.Entity, v any) (any, error) {
		all, _ := asked(v).Bool("all")
		a.game.Entities.Mute(e, entities.Limbs(number(v, "limbs")), all)
		return nil, nil
	},
	// {name} or {hunts} for all goals that hunt or do not, and whether they are taken away. It returns how many that were.
	"wish": func(a *API, e *entity.Entity, v any) (any, error) {
		name, _ := asked(v).String("name")
		hunts, _ := asked(v).Bool("hunts")
		away, _ := asked(v).Bool("away")
		return int32(a.game.Entities.Take(e, name, hunts, away)), nil
	},
	// {places, next, pace, to} of a way that somebody else has found.
	"follow": func(a *API, e *entity.Entity, v any) (any, error) {
		list, _ := asked(v).Get("places")
		flat, _ := list.([]int32)
		way := entities.Way{Next: int(number(v, "next"))}
		for i := 0; i+2 < len(flat); i += 3 {
			way.Places = append(way.Places, geom.BlockPos{X: flat[i], Y: flat[i+1], Z: flat[i+2]})
		}
		pace, _ := asked(v).Float64("pace")
		to, ok := spotIn(v)
		return did(ok && finite(pace) && a.game.Entities.Follow(e, way, to, pace))
	},
	"pace": func(a *API, e *entity.Entity, v any) (any, error) {
		if pace, ok := asked(v).Float64(theValue); ok && finite(pace) {
			a.game.Entities.Hurry(e, pace)
		}
		return nil, nil
	},
	// {to, pace} of a place to go to without a way.
	"steer": func(a *API, e *entity.Entity, v any) (any, error) {
		pace, _ := asked(v).Float64("pace")
		if to, ok := spotIn(v); ok && finite(pace) {
			a.game.Entities.Head(e, to, pace)
		}
		return nil, nil
	},
	// {to, turn, lift} of a place to look at, turn in degrees per tick and lift in degrees up or down.
	"gaze": func(a *API, e *entity.Entity, v any) (any, error) {
		turn, _ := asked(v).Float64("turn")
		lift, _ := asked(v).Float64("lift")
		if to, ok := spotIn(v); ok && finite(turn) && finite(lift) {
			a.game.Entities.Gaze(e, to, float32(turn), float32(lift))
		}
		return nil, nil
	},
	// {target, force} of a shot.
	"fire": func(a *API, e *entity.Entity, v any) (any, error) {
		o, err := a.optional(number(v, "target"))
		force, _ := asked(v).Float64("force")
		return truth(err == nil && finite(force) && a.game.Entities.Fires(e, o, float32(force))), err
	},
	"ram": func(a *API, e *entity.Entity, v any) (any, error) {
		o, err := a.optional(number(v, theValue))
		return truth(err == nil && a.game.Entities.Rams(e, o)), err
	},
	"aim": func(a *API, e *entity.Entity, v any) (any, error) {
		o, err := a.optional(number(v, theValue))
		return truth(err == nil && a.game.Entities.AimBullet(e, o)), err
	},
	// The number of the llama or the fish that it follows, -1 for none.
	"joinCaravan": func(a *API, e *entity.Entity, v any) (any, error) {
		o, err := a.optional(number(v, theValue))
		if err != nil {
			return nil, err
		}
		return did(a.game.Entities.JoinCaravan(e, o))
	},
	"joinSchool": func(a *API, e *entity.Entity, v any) (any, error) {
		o, err := a.optional(number(v, theValue))
		if err != nil {
			return nil, err
		}
		return did(a.game.Entities.JoinSchool(e, o))
	},
	// 1 rolls an armadillo up, 0 opens it.
	"roll": func(a *API, e *entity.Entity, v any) (any, error) {
		return did(a.game.Entities.Roll(e, number(v, theValue) != 0))
	},
	// The number of the player whom a creaking hunts from now on, -1 to let it sleep.
	"provoke": func(a *API, e *entity.Entity, v any) (any, error) {
		o, err := a.optional(number(v, theValue))
		if err != nil {
			return nil, err
		}
		var p *entities.Player
		if o != nil {
			if p = playerIn(o); p == nil {
				return nil, ErrArgument
			}
		}
		return did(a.game.Entities.Provoke(e, p))
	},
	// {to} of something that a warden hears.
	"disturb": func(a *API, e *entity.Entity, v any) (any, error) {
		at, ok := spotIn(v)
		return did(ok && a.game.Entities.Disturb(e, at))
	},
	// {dimension, pos, on} of a place where a sniffer has dug or not.
	"explore": func(a *API, e *entity.Entity, v any) (any, error) {
		at, _ := asked(v).Get("pos")
		pos, _ := at.([]int32)
		if len(pos) != 3 {
			return nil, ErrArgument
		}
		on, _ := asked(v).Bool("on")
		return did(entities.Explore(e, entities.Spot{Dim: key.Key(wordIn(v, "dimension")), Pos: geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}}, on))
	},
	"canDig": func(a *API, e *entity.Entity, _ any) (any, error) { return did(a.game.Entities.CanDig(e)) },
	"findDig": func(a *API, e *entity.Entity, _ any) (any, error) {
		if at, ok := a.game.Entities.PlaceToDig(e); ok {
			return blockForm(&at), nil
		}
		return nil, nil
	},
	// The item that a witch drinks, or nothing to stop her.
	"drink": func(a *API, e *entity.Entity, v any) (any, error) {
		st, err := a.stackIn(v)
		return truth(err == nil && a.game.Entities.Serve(e, st)), err
	},
	// The item that a sulfur cube swallows, or nothing to take that out.
	"swallow": func(a *API, e *entity.Entity, v any) (any, error) {
		st, err := a.stackIn(v)
		return truth(err == nil && a.game.Entities.Swallow(e, st)), err
	},
	"hop": func(a *API, e *entity.Entity, _ any) (any, error) { a.game.Entities.Hop(e); return nil, nil },
	"tug": func(a *API, e *entity.Entity, _ any) (any, error) { return did(a.game.Entities.Tug(e)) },
	"reel": func(a *API, e *entity.Entity, v any) (any, error) {
		return did(a.game.Entities.Reel(e, number(v, theValue) != 0))
	},
	"shear": func(a *API, e *entity.Entity, _ any) (any, error) {
		return did(a.game.Entities.Shear(e, &entities.Shears{}))
	},
	"light": func(a *API, e *entity.Entity, v any) (any, error) {
		return did(a.game.Entities.Light(e, number(v, theValue)))
	},
	"detonate": func(a *API, e *entity.Entity, v any) (any, error) {
		power, _ := asked(v).Float64(theValue)
		return did(finite(power) && a.game.Entities.Detonate(e, power))
	},
	// The number of an entity that a projectile hits from where it is.
	"hit": func(a *API, e *entity.Entity, v any) (any, error) {
		switch e.Logic.(type) {
		case *entities.Projectile, *entities.Bobber:
		default:
			if !a.isBall(e) {
				return nil, ErrUnsupported
			}
		}
		o, err := a.entity(number(v, theValue))
		if err != nil {
			return nil, err
		}
		if a.isBall(e) {
			return did(a.game.Encounters.HitBall(e, o))
		}
		return did(a.game.Entities.Collide(e, o))
	},
	// The same for whether it would hit it on its way.
	"canHit": func(a *API, e *entity.Entity, v any) (any, error) {
		o, err := a.entity(number(v, theValue))
		if err != nil {
			return nil, err
		}
		return did(a.game.Entities.CanHit(e, o) || a.isBall(e) && a.game.Encounters.CanHitBall(e, o))
	},
	"goOff": func(a *API, e *entity.Entity, _ any) (any, error) { return did(a.game.Entities.GoOff(e)) },
	"save": func(a *API, e *entity.Entity, _ any) (any, error) {
		s := a.sessionOf(e)
		if s != nil {
			a.game.Sessions.SaveOne(s)
		}
		return did(s != nil)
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
}

// stackIn reads an item, which may be none.
func (a *API) stackIn(v any) (item.Stack, error) {
	c, _ := v.(*nbt.Compound)
	if c.Len() == 0 {
		return item.Stack{}, nil
	}
	st, err := a.game.Items.Decode(c)
	if err != nil {
		return item.Stack{}, fmt.Errorf("%w: %w", ErrArgument, err)
	}
	return st, nil
}

// swellView is for how many ticks the fuse of a creeper has burnt.
func swellView(_ *API, e *entity.Entity) any {
	if x := creeperIn(e); x != nil {
		return x.Swell
	}
	return nil
}

func setSwell(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	n, ok := v.Int32(theValue)
	x := creeperIn(e)
	if x == nil || !ok {
		return false
	}
	x.Swell = max(min(n, x.Fuse), 0)
	return true
}

func creeperIn(e *entity.Entity) *entities.Creeper {
	if m, ok := e.Logic.(*entities.Mob); ok {
		x, _ := m.Nature.(*entities.Creeper)
		return x
	}
	return nil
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

// isBall reports whether an entity is the fireball of a dragon.
func (a *API) isBall(e *entity.Entity) bool {
	return a.game.Encounters != nil && a.game.Encounters.IsBall(e)
}

// lie lets a being sleep at a place. A player needs a bed there, and the game has nothing to say against it when forced is set.
func (a *API) lie(e *entity.Entity, v any) (any, error) {
	at, _ := asked(v).Get("pos")
	pos, _ := at.([]int32)
	if len(pos) != 3 {
		return nil, ErrArgument
	}
	p := geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}
	who := playerIn(e)
	if who == nil {
		return did(a.game.Entities.LieDown(e, p))
	}
	if a.game.Sleep == nil {
		return nil, ErrUnsupported
	}
	l := a.game.Entities.Level(e)
	if l == nil {
		return did(false)
	}
	for _, way := range [...]geom.BlockPos{{}, {X: 1}, {X: -1}, {Z: 1}, {Z: -1}} { // the other half may be in the next chunk
		if _, _, err := a.chunk(int32(l.Index), geom.BlockPos{X: p.X + way.X, Y: p.Y, Z: p.Z + way.Z}.Chunk()); err != nil {
			return nil, err
		}
	}
	forced, _ := asked(v).Bool("forced")
	return did(a.game.Sleep(who, p, forced))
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
