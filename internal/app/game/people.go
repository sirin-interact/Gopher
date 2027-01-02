package game

import (
	"errors"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
)

const (
	enderSlots   = 27
	playerStep   = 0.6
	touchMargin  = 1e-5
	nearby       = 0.0625 // blocks around a player that keep it from floating
	below        = 0.55
	keyboardDown = 32 // in.Input.Flags of the key for sneaking
)

// person is a player with everything that belongs to it. It is what windows know of the player.
type person struct {
	game     *Game
	body     *entities.Player
	session  *session.Player // nil until the player is in the world
	screen   *container.Screen
	here     bool         // as long as byBody knows it
	told     clientChoice // to plugins
	toldOnce bool
	hand     blocks.Player
	click    click
	curtain  curtain
	tally    *tally
	gauges   gauges // as boards show them
	measured bool   // gauges have been read
	bed      *berth // nil while it is up
	busy     uint64 // tick in which the player last did something to a block or with an item
	counted  uint64 // tick in which its client last got the statistics
	camera   camera
	swings   [2]uint64 // until when the main and the other arm swing
	watched  func()    // goes on after the credits, nil when none are shown
	pearls   []*pearl
	mount    entity.ID // what it rode in the last tick
	seat     geom.Vec3 // where it was then
}

func (p *person) Send(m out.Message) {
	if p.session != nil {
		p.session.Viewer().Send(m)
	}
}

func (p *person) Drop(x item.Stack)         { p.game.entities.Throw(p.body, x) }
func (p *person) Held() int                 { return p.body.Held }
func (p *person) Creative() bool            { return p.body.Abilities.Instabuild }
func (p *person) Spectator() bool           { return p.body.Mode == entities.Spectator }
func (p *person) Levels() int32             { return p.body.XP.Level }
func (p *person) AddLevels(n int32)         { p.game.entities.AddLevels(p.body, n) }
func (p *person) Rand() enchant.Rand        { return p.game.rand }
func (p *person) EnchantSeed() int32        { return p.body.XP.Seed }
func (p *person) SetEnchantSeed(seed int32) { p.body.XP.Seed = seed }
func (p *person) alive() bool               { return p.body.Removed == entity.Alive && !p.body.Dead() }
func (p *person) Reward(points int32) {
	p.game.entities.Award(p.session.Level(), p.body.Body.Pos, points)
}

// personOf returns nil for everything that is no player and for those who have left.
func (g *Game) personOf(e *entity.Entity) *person {
	if b, ok := e.Logic.(*entities.Player); ok {
		if p, ok := b.Client.(*person); ok && p.here {
			return p
		}
	}
	return nil
}

// runsAround returns how many chunks around a player run, and in how many of them mobs appear.
func (g *Game) runsAround(p *entities.Player) (all, spawn int32) {
	if x := g.personOf(p.Entity); x != nil {
		return x.session.Runs()
	}
	return 0, 0
}

// bodies owns the entities of players for the sessions.
type bodies struct{ *Game }

func (g bodies) Create(who port.Profile, saved *nbt.Compound) (session.Avatar, error) {
	known := port.HasPlayed(saved)
	carried := inventory.New(g.items, inventory.PlayerSize)
	body := g.entities.NewPlayer(who.ID, who.Name, carried, entities.Mode(g.opt.Mode))
	body.Ender = inventory.New(g.items, enderSlots)
	counted, _ := saved.Compound(savedTally)
	saved.Delete(savedTally)
	p := &person{game: g.Game, body: body, tally: loadTally(counted, g.now), pearls: readPearls(saved)}
	p.tally.force(g.opt.Forced)
	body.Client, p.hand = p, g.hands.Of(body)
	p.screen = container.NewScreen(g.book, p, carried, g.windowsOf(body))
	if g.opt.Books != (container.BookLimit{}) {
		p.screen.Books = g.opt.Books
	}
	p.screen.Count = func(kind, name key.Key, n int64) { p.credit(kind, name, uint64(n)) }
	g.progress.Load(body, saved)
	var at entities.Place
	if known {
		at = g.entities.LoadPlayer(body, saved)
	}
	if at.Level == nil || g.land(at.Level).closed {
		if g.main().level == nil {
			g.progress.Leave(body)
			return session.Avatar{}, errors.New("no world is open")
		}
		if at = g.start(); !known {
			at = g.debut()
		}
	}
	g.byBody[body.ID], p.here = p, true
	a := session.Avatar{Body: body.Entity, At: session.Place{Level: at.Level, Pos: at.Pos, Rot: at.Rot}, Mode: int8(body.Mode), Previous: int8(body.Previous)}
	if d := body.LastDeath; d != nil {
		a.Death = &out.Death{World: d.Dim, Pos: d.Pos}
	}
	if known && g.opt.ForceMode && a.Mode != int8(g.opt.Mode) {
		a.Force = func(s *session.Player) int8 {
			if g.api != nil {
				g.api.Introduce(s)
			}
			g.entities.ForceMode(body, entities.Mode(g.opt.Mode))
			return int8(body.Mode)
		}
	}
	return a, nil
}

func (g bodies) Place(saved *nbt.Compound) session.Place {
	if port.HasPlayed(saved) {
		if at := g.entities.SavedPlace(saved); at.Level != nil && !g.land(at.Level).closed {
			return session.Place{Level: at.Level, Pos: at.Pos, Rot: at.Rot}
		}
	}
	if g.main().level == nil {
		return session.Place{}
	}
	at := g.start()
	if !port.HasPlayed(saved) {
		at = g.debut()
	}
	return session.Place{Level: at.Level, Pos: at.Pos, Rot: at.Rot}
}

// Save returns the data of a player. Of somebody who leaves it also has what was on the cursor and in the crafting grid.
func (g bodies) Save(e *entity.Entity) *nbt.Compound {
	p := g.personOf(e)
	gone, rides := p.session != nil && p.session.Gone(), nbt.NewCompound()
	if gone { // before anything is written, because plugins hear of it
		p.screen.Leave()
		p.count(custom, leaves, 1)
		g.entities.TakeVehicle(p.body, rides)
		g.writePearls(p, rides, true)
	} else {
		g.entities.NoteVehicle(p.body, rides)
	}
	c := g.entities.SavePlayer(p.body)
	for name, x := range rides.All() {
		c.Put(name, x)
	}
	g.progress.Write(p.body, c)
	if !gone {
		g.writePearls(p, c, false)
	}
	if g.opt.Statistics {
		c.Put(savedTally, p.tally.save(g.now))
	}
	return c
}

func (g bodies) Join(e *entity.Entity, at session.Place) {
	p := g.personOf(e)
	p.session = g.sessions.Of(e.ID)
	inv := p.screen.Inv
	inv.Watch(func(slot int) { p.session.ReportSlot(slot, inv.Rev()) })
	p.session.ReportInventory(inv.Rev())
	p.body.WatchSelection(p.session.ReportHeld)
	p.body.WatchAttributes(p.session.ReportAttributes)
	g.entities.Join(p.body, entities.Place{Level: at.Level, Pos: at.Pos, Rot: at.Rot})
	g.entities.Refresh(p.body)
	g.people = append(g.people, p)
	g.progress.Join(p.body, p.screen)
	g.listOnline()
	g.loosen(p)
	g.boards.Show(p, g.boards.Main())
	g.commands.Welcome(player{p})
	g.greetPace(p)
	g.atlas.Join(p.body, p, p.screen.Inv)
	if tell := g.opt.Joined; tell != nil {
		tell(p.session.Profile())
	}
}

func (g bodies) Move(e *entity.Entity, to session.Place) *tick.Level {
	return g.entities.Level(g.entities.Move(e, entities.Place{Level: to.Level, Pos: to.Pos, Rot: to.Rot}))
}

func (g bodies) Free(e *entity.Entity) { g.entities.Free(e) }

func (g bodies) Departs(e *entity.Entity) bool { return g.entities.Departs(e) }

func (g bodies) Rouse(e *entity.Entity) { g.entities.WakeUp(g.personOf(e).body) }

func (g bodies) Leave(e *entity.Entity) {
	p := g.personOf(e)
	g.blocks.StopDigging(p.hand)
	for _, x := range p.pearls {
		x.letGo()
	}
	p.screen.Inv.Watch(nil)
	p.body.WatchSelection(nil)
	p.body.WatchAttributes(nil)
	g.entities.Leave(p.body)
	g.progress.Leave(p.body)
	p.here = false
	delete(g.byBody, e.ID)
	delete(g.portals.by, e.ID)
	g.people = slices.DeleteFunc(slices.Clone(g.people), func(o *person) bool { return o == p })
	g.leaveBed(p)
	g.boards.Leave(p)
	g.atlas.Leave(p.body)
	g.listOnline()
}

func (g bodies) Look(e *entity.Entity, r geom.Rot) { g.entities.Look(e, r) }

func (g bodies) Walk(e *entity.Entity, to geom.Vec3, ground bool) bool {
	p, l := g.personOf(e), g.entities.Level(e)
	fallen, before := p.body.Fallen+max(e.Body.Pos.Y-to.Y, 0), e.Body
	if !g.entities.Walk(p.body, to, ground) {
		return false
	}
	p.travelled(&before)
	if !p.Spectator() {
		at := e.Body.Pos
		if g.touch(p, g.entities.Felt(p.body, fallen)); !p.alive() || g.entities.Level(e) != l || e.Body.Pos != at {
			return false
		}
	}
	return true
}

func (g *Game) stanceOf(p *person) entity.Stance {
	boots := &p.body.Gear[entities.Feet]
	return entity.Stance{Fallen: p.body.Fallen, Sinks: p.body.Body.Pose == g.crouching, Snow: g.entities.Treads(p.body.Entity) || boots.Count > 0 && boots.Item == g.softBoots}
}

func (g bodies) Step(l *tick.Level, e *entity.Entity, by geom.Vec3) session.Step {
	space, stance, body := g.land(l).space, g.stanceOf(g.personOf(e)), &e.Body
	end := geom.Vec3{X: body.Pos.X + by.X, Y: body.Pos.Y + by.Y, Z: body.Pos.Z + by.Z}
	before, after := inner(body.Box()), inner(body.Size.At(end))
	got, blocked, loaded := space.Arrive(body.Box(), by, playerStep, body.OnGround, stance, after)
	if !loaded {
		return session.Step{}
	}
	if g.land(l).leaves(body.Pos, end) {
		return session.Step{Got: got, Loaded: true, Blocked: true}
	}
	return session.Step{Got: got, Loaded: true, Stuck: got != by && space.Stuck(before, stance), Blocked: blocked && entersBlock(space, before, after)}
}

func (g bodies) Stands(l *tick.Level, e *entity.Entity, depth float64) bool {
	space, body := g.land(l).space, &e.Body
	if carried(space, body) {
		return true // what almost everybody does
	}
	stance := g.stanceOf(g.personOf(e))
	got, loaded := space.Slide(body.Box(), geom.Vec3{Y: -depth}, playerStep, body.OnGround, stance)
	return !loaded || got.Y > -depth || space.Stuck(inner(body.Box()), stance)
}

// stroller belongs to a worker that lets players walk.
type stroller struct {
	space *entity.Space
	_     [56]byte
}

func (g *Game) spaceOf(worker int, l *tick.Level) *entity.Space {
	w := &g.strollers[worker]
	if w.space == nil {
		w.space = g.shapes.Space(l.Blocks)
	}
	w.space.Blocks = l.Blocks
	return w.space
}

// Strolls reports whether anybody may stroll in this tick. While boards count ways, the order of the players matters.
func (g bodies) Strolls() bool {
	for _, name := range wayNames {
		if g.boards.Counts(scoreboard.Criterion{Kind: custom, Name: name}) {
			return false
		}
	}
	return true
}

func (g bodies) Stroll(worker int, l *tick.Level, e *entity.Entity, to geom.Vec3, rot geom.Rot) (ok, crosses bool) {
	p, space, body := g.personOf(e), g.spaceOf(worker, l), &e.Body
	if p == nil || g.entities.Level(e) != l {
		return false, false
	}
	box, by := body.Size.At(to), geom.Vec3{X: to.X - body.Pos.X, Y: to.Y - body.Pos.Y, Z: to.Z - body.Pos.Z}
	if by != (geom.Vec3{}) {
		got, blocked, loaded := space.Arrive(body.Box(), by, playerStep, body.OnGround, g.stanceOf(p), inner(box))
		if !loaded || got != by || blocked || g.land(l).leaves(body.Pos, to) {
			return false, false
		}
	}
	if g.blocks.Stirs(l, box) || g.blocks.Feels(l, command.BlockAt(geom.Vec3{X: to.X, Y: to.Y - soles, Z: to.Z})) {
		return false, false
	}
	before := *body
	if ok, crosses = g.entities.Stroll(p.body, to, rot); ok {
		p.travelled(&before)
	}
	return ok, crosses
}

func (g bodies) Strolled(e *entity.Entity) { g.entities.Strolled(g.personOf(e).body) }

func (g bodies) Rests(worker int, l *tick.Level, e *entity.Entity) bool {
	return carried(g.spaceOf(worker, l), &e.Body)
}

// carried reports whether a whole block is right below the feet.
func carried(space *entity.Space, b *entity.Body) bool {
	return space.Solid(command.BlockAt(geom.Vec3{X: b.Pos.X, Y: b.Pos.Y - touchMargin, Z: b.Pos.Z}))
}

// inner leaves out what a box only touches.
func inner(b geom.AABB) geom.AABB { return entity.Grow(b, -touchMargin, -touchMargin, -touchMargin) }

// entersBlock reports whether a block is in the way after a step that was not before it.
func entersBlock(space *entity.Space, before, after geom.AABB) bool {
	from, to := command.BlockAt(after.Min), command.BlockAt(after.Max)
	for y := from.Y - 1; y <= to.Y; y++ { // fences are higher than their block
		for z := from.Z; z <= to.Z; z++ {
			for x := from.X; x <= to.X; x++ {
				if p := (geom.BlockPos{X: x, Y: y, Z: z}); space.Touches(after, p) && !space.Touches(before, p) {
					return true
				}
			}
		}
	}
	return false
}

func (g bodies) Hurries(l *tick.Level, e *entity.Entity) bool {
	r := rules{g.Game}
	return r.on(l, "minecraft:player_movement_check") && (!e.Flag(g.sharedFlags, bitGliding) || r.on(l, "minecraft:elytra_movement_check"))
}

func (g bodies) Floats(l *tick.Level, e *entity.Entity) bool {
	p := g.personOf(e)
	if p.body.Abilities.MayFly {
		return true
	}
	if p.body.Vehicle != 0 {
		if e = g.entities.Hovering(p.body); e == nil {
			return true
		}
	}
	around := entity.Grow(e.Body.Box(), nearby, nearby, nearby)
	from, to := command.BlockAt(geom.Vec3{X: around.Min.X, Y: around.Min.Y - below, Z: around.Min.Z}), command.BlockAt(around.Max)
	for y := from.Y; y <= to.Y; y++ {
		for z := from.Z; z <= to.Z; z++ {
			for x := from.X; x <= to.X; x++ {
				if s, ok := l.Blocks.Get(geom.BlockPos{X: x, Y: y, Z: z}); !ok || g.data.States[s].Flags&registry.Air == 0 {
					return true
				}
			}
		}
	}
	return false
}

// Own begins with what the client forgets when it enters a level: the open window.
func (g bodies) Own(e *entity.Entity, dst []out.Message) []out.Message {
	p := g.personOf(e)
	p.screen.Close(container.Teleported)
	p.screen.Resend()
	g.atlas.Renew(p.body)
	g.entities.Refresh(p.body)
	if list := postEffectsOf(e); len(list) > 0 {
		dst = append(dst, &out.PostEffects{List: list})
	}
	return g.entities.EffectMessages(p.body, append(dst, p.body.Abilities.Message(), &out.HeldSlot{Slot: int32(p.body.Held)}))
}

func (g bodies) Configure(e *entity.Entity, s in.Settings) {
	p := g.personOf(e)
	g.adjusted(p, &s) // which may send the player away
	g.entities.SetLook(p.body, s.SkinParts, s.LeftHanded)
}

// adjusted tells plugins which settings somebody has changed since joining.
func (g *Game) adjusted(p *person, s *in.Settings) {
	was, known := p.told, p.toldOnce
	p.told, p.toldOnce = clientChoice{s.Locale, s.LeftHanded}, true
	if g.api == nil || !known || was == p.told {
		return
	}
	locale, hand := "", uint8(noHand)
	if was.locale != s.Locale {
		locale = s.Locale
	}
	if was.leftHanded != s.LeftHanded {
		hand = 0
		if s.LeftHanded {
			hand = 1
		}
	}
	g.api.Adjusted(p.body, locale, hand)
}

const noHand = 255

type clientChoice struct {
	locale     string
	leftHanded bool
}

// handle registers who carries out what clients ask for.
func (g *Game) handle() {
	g.toldSwings = slices.Contains(g.data.Packets["play.serverbound"], "swing")
	on(g, g.selectSlot)
	on(g, func(p *person, m in.Click) { p.screen.Click(m) })
	on(g, func(p *person, m in.CloseContainer) { p.screen.Closed(m) })
	on(g, func(p *person, m in.ContainerButton) { p.screen.Button(m) })
	on(g, func(p *person, m in.ToggleSlot) { p.screen.Toggle(m) })
	on(g, func(p *person, m in.CreativeSlot) { p.screen.Creative(m) })
	on(g, func(p *person, m in.Rename) { p.screen.Rename(m) })
	on(g, func(p *person, m in.BundleItem) { p.screen.ChooseItem(m) })
	on(g, func(p *person, m in.Trade) { p.screen.ChooseOffer(m) })
	on(g, func(p *person, m in.Beacon) { p.screen.ChooseEffects(m) })
	on(g, func(p *person, m in.Recipe) { g.progress.Place(p.body, m) })
	on(g, func(p *person, m in.RecipeBook) { g.progress.Settings(p.body, m) })
	on(g, func(p *person, m in.RecipeSeen) { g.progress.Seen(p.body, m) })
	on(g, func(p *person, m in.Abilities) { g.entities.SetFlying(p.body, m.Flying) })
	on(g, g.steer)
	on(g, g.drive)
	on(g, g.attack)
	on(g, g.meet)
	on(g, func(p *person, m in.Command) {
		switch m.Action {
		case in.StartSprint, in.StopSprint:
			g.entities.SetSprinting(p.body, m.Action == in.StartSprint)
		case in.StartGliding:
			g.entities.SetGliding(p.body, true)
		case in.StopSleeping:
			g.entities.WakeUp(p.body)
		case in.OpenVehicleInventory:
			if !g.entities.OpenOwn(p.body) {
				g.entities.OpenBags(p.body)
			}
		case in.StartRidingJump:
			g.entities.Leap(p.body, m.Data)
		}
	})
	on(g, func(p *person, m in.Swing) {
		if g.api != nil {
			if !m.Off {
				g.hitAir(p)
			}
			if !p.alive() || !g.api.Swinging(p.body, m.Off) {
				return
			}
		}
		g.swing(p, m.Off)
		p.body.SetSinceSwing(0)
	})
	on(g, g.pickBlock)
	on(g, g.chooseMode)
	on(g, g.chooseDifficulty)
	on(g, g.lockDifficulty)
	on(g, g.setRules)
	on(g, func(p *person, _ in.WantRules) { g.showRules(p) })
	on(g, g.visit)
	on(g, g.spectate)
	on(g, g.showBlockData)
	on(g, g.showEntityData)
	on(g, g.pickEntity)
	on(g, g.dig)
	on(g, g.useOn)
	on(g, g.use)
	on(g, func(p *person, m in.SignText) {
		if g.api == nil || g.api.Lettering(p.body, &m) {
			g.blocks.Write(p.hand, &m)
		}
	})
	on(g, g.writeBook)
	on(g, g.editBlock)
	on(g, g.editCart)
	on(g, g.editStructure)
	on(g, g.editJigsaw)
	on(g, g.growJigsaw)
	on(g, g.editTest)
	if g.api != nil {
		session.Handle(g.sessions, func(s *session.Player, m in.ClickAction) { g.api.Clicked(g.personOf(s.Body()).body, m) })
		session.Handle(g.sessions, func(s *session.Player, m in.CookieReply) { g.api.Baked(g.personOf(s.Body()).body, m) })
		session.Handle(g.sessions, func(s *session.Player, m in.ResourcePack) { g.api.Unpacked(g.personOf(s.Body()).body, m) })
		session.Handle(g.sessions, func(s *session.Player, m in.Payload) { g.api.Received(g.personOf(s.Body()).body, m) })
	}
	session.Handle(g.sessions, func(s *session.Player, m in.AdvancementTab) { g.progress.Tab(g.personOf(s.Body()).body, m) })
	session.Handle(g.sessions, func(s *session.Player, _ in.WantStats) { g.showStatistics(g.personOf(s.Body())) })
	session.Handle(g.sessions, func(s *session.Player, _ in.Respawn) { g.respawn(g.personOf(s.Body())) })
}

const swingTicks = 3 // half of a swing, after which clients can show the next one

// swing shows the movement of an arm to everybody else.
func (g *Game) swing(p *person, off bool) {
	code, arm := out.SwingMain, &p.swings[0]
	if off {
		code, arm = out.SwingOff, &p.swings[1]
	}
	if *arm > g.thisTick() {
		return
	}
	*arm = g.thisTick() + swingTicks
	g.publisher.Entity(p.body.Entity, &out.Animation{ID: int32(p.body.ID), Code: code}, false)
}

// showSwing shows an arm of any being to all who see it, and to the being itself.
func (g *Game) showSwing(e *entity.Entity, off bool) {
	code := out.SwingMain
	if off {
		code = out.SwingOff
	}
	if p := g.personOf(e); p != nil && g.toldSwings { // up to 26.2 a swing costs strength
		p.body.SetSinceSwing(0)
	}
	g.publisher.Entity(e, &out.Animation{ID: int32(e.ID), Code: code}, true)
}

// showArm is showSwing with a kind of movement and a duration.
func (g *Game) showArm(e *entity.Entity, off bool, kind uint8, ticks int32) {
	g.publisher.Entity(e, &out.ArmSwing{ID: int32(e.ID), Off: off, Kind: kind, Ticks: ticks}, true)
}

// used shows the arm that has used something. Clients of versions with a packet for every swing have told that themselves.
func (g *Game) used(p *person, off bool) {
	if !g.toldSwings {
		g.swing(p, off)
	}
}

// on registers what somebody who is alive can do.
func on[M in.Message](g *Game, f func(*person, M)) {
	session.Handle(g.sessions, func(s *session.Player, m M) {
		if p := g.personOf(s.Body()); p.alive() {
			f(p, m)
		}
	})
}

func (g *Game) selectSlot(p *person, m in.HeldSlot) {
	if g.api != nil && m.Slot >= 0 && m.Slot < inventory.HotbarSize && !g.api.Holding(p.body, int(m.Slot)) {
		p.Send(&out.HeldSlot{Slot: int32(p.body.Held)})
		return
	}
	g.entities.Select(p.body, int(m.Slot))
}

func (g *Game) respawn(p *person) {
	if g.rolled(p) {
		return
	}
	id := p.body.ID
	if _, waits := g.returning[id]; waits || !p.body.Dead() {
		return
	}
	g.returning[id] = g.thisTick()
	had := p.body.Home != nil
	reach := func(done func(error)) { g.reachHome(p.body, done) }
	if !had {
		reach = g.reachHaven
	}
	reach(func(err error) {
		if delete(g.returning, id); p.session.Gone() || !p.body.Dead() {
			return
		}
		if err != nil && p.body.Home != nil {
			g.log.Warnf("%s cannot come back at its bed: %v", p.body.Name, err)
			p.body.Tell(translated("block.minecraft.spawn.not_valid"), false)
		}
		g.revive(p, had)
	})
}

// revive brings somebody back at its bed or anchor, or at a spawn when it has none any more.
func (g *Game) revive(p *person, had bool) {
	if p.screen.Close(container.Died); !p.here {
		return // a plugin that has heard of the window has sent the player away
	}
	to, ok, lost := g.home(p.body)
	back := g.entities.Respawn
	if ok {
		if _, anchored := g.blocks.AnchorAt(to.Level, p.body.Home.Pos); anchored && !p.body.Home.Forced {
			g.blocks.SpendAnchor(to.Level, p.body.Home.Pos)
		}
	} else {
		if lost {
			back = g.entities.RespawnWithoutHome
		}
		if to = g.comeback(); lost || had && p.body.Home == nil {
			p.Send(&out.Event{Code: eventNoReturn})
			p.body.Tell(translated("block.minecraft.spawn.not_valid"), false)
		}
	}
	if at, ok := back(p.body, to); ok {
		if d := p.body.LastDeath; d != nil {
			p.session.Died(out.Death{World: d.Dim, Pos: d.Pos})
		}
		p.session.Respawn(session.Place{Level: at.Level, Pos: at.Pos, Rot: at.Rot}, 0)
		// Only the level decides, as on Paper: who dies in a hardcore world of a plugin lives on.
		if g.levels.info.Hardcore && !p.session.Gone() && g.setMode(p, entities.Spectator, entities.ModeByDeath) && g.data.Version.Protocol < protocol26_2 {
			Office{g}.SetRule("minecraft:spectators_generate_chunks", 0)
		}
	}
}
