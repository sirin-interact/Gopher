package entities

import (
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Hull is what boats and minecarts have in common.
type Hull struct {
	Damage float32 // it breaks above 40
	Item   key.Key // it leaves when it breaks

	rocking int32       // ticks since the last hit
	side    int32       // it leans to
	was     entity.Body // before its last move
	taking  entity.ID   // a being it runs into and takes along
	pushed  geom.Vec3   // by others in this tick
	work    func(*tick.Tick)
}

// vessel is something to sit in.
type vessel interface {
	hull() *Hull
	// seats returns how many can ride at once.
	seats() int
}

func (h *Hull) hull() *Hull { return h }

const (
	hullHolds   = 40
	hullHit     = 10 // damage points for each one of a hit
	rocksFor    = 10
	shipReach   = float64(float32(0.2))
	exitUp      = 1
	pickUpSpeed = 0.01
)

func (h *Hull) bind(s *Entities, l *tick.Level, id entity.ID) {
	h.work = func(*tick.Tick) { s.takeAlong(l, id) }
}

// calm lets the traces of a hit fade.
func (h *Hull) calm() {
	if h.rocking > 0 {
		h.rocking--
	}
	if h.Damage > 0 {
		h.Damage--
	}
}

func (h *Hull) show(s *Entities, e *entity.Entity) {
	e.SetInt(s.known.rocking, h.rocking)
	e.SetInt(s.known.leaning, h.side)
	e.SetFloat(s.known.cracks, h.Damage)
}

// meet pushes a vessel away from the beings around it, and finds one that it takes along.
func (h *Hull) meet(w *worker, e *entity.Entity, b *entity.Body, strength float64, takes bool) {
	h.taking, h.pushed = 0, geom.Vec3{}
	w.room.ents.Around(entity.Grow(b.Box(), shipReach, -0.01, shipReach), func(o *entity.Entity) bool {
		if o == e || o.Vehicle == e.ID || e.Vehicle == o.ID || !pushes(o) && !isVessel(o) {
			return true
		}
		if m, ok := o.Logic.(*Mob); ok && takes && h.taking == 0 && o.Vehicle == 0 && len(o.Riders) == 0 && o.Body.Size.Width < b.Size.Width && m.kind != nil {
			h.taking = o.ID
			return true
		}
		h.pushed = plus(h.pushed, apart(b.Pos, o.Body.Pos, strength))
		return true
	})
}

func isVessel(e *entity.Entity) bool {
	_, ok := e.Logic.(vessel)
	return ok
}

func (s *Entities) takeAlong(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if e == nil {
		return
	}
	if x, ok := e.Logic.(*Cart); ok && x.ejects {
		for _, id := range e.Riders {
			if o := l.Ents.ByID(id); o != nil {
				s.Dismount(o)
			}
		}
	}
	if v, ok := e.Logic.(vessel); ok && v.hull().taking != 0 {
		if o := l.Ents.ByID(v.hull().taking); alive(o) && !isPlayer(o) && o.Vehicle == 0 {
			s.Mount(o, e)
		}
	}
}

// --- riding -------------------------------------------------------------------------------------------------------------

// Mount lets a being ride on something. It returns false when there is no room, or somebody objects.
func (s *Entities) Mount(rider, vehicle *entity.Entity) bool {
	return s.climbOn(rider, vehicle, s.hasSeat)
}

// Ride is Mount however many ride already.
func (s *Entities) Ride(rider, vehicle *entity.Entity) bool {
	return s.climbOn(rider, vehicle, s.rideable)
}

func (s *Entities) climbOn(rider, vehicle *entity.Entity, may func(rider, vehicle *entity.Entity) bool) bool {
	if !may(rider, vehicle) || !s.env.Listener.Boarding(rider, vehicle) || !may(rider, vehicle) {
		return false
	}
	if rider.Vehicle != 0 && (!s.Dismount(rider) || !may(rider, vehicle)) {
		return false
	}
	s.mount(rider, vehicle)
	s.sit(s.roomOf(vehicle), vehicle)
	return true
}

// Seat is Ride without asking anybody.
func (s *Entities) Seat(rider, vehicle *entity.Entity) bool {
	if !s.rideable(rider, vehicle) {
		return false
	}
	r := s.roomOf(vehicle)
	s.unseat(r, rider)
	s.mount(rider, vehicle)
	s.sit(r, vehicle)
	return true
}

// Unseat takes a being off what it rides without asking anybody. It stays where it is.
func (s *Entities) Unseat(rider *entity.Entity) {
	r := s.roomOf(rider)
	if rider.Vehicle == 0 || r == nil {
		return
	}
	s.unseat(r, rider)
	if p, ok := rider.Logic.(*Player); ok {
		p.put = true
	}
}

func (s *Entities) hasSeat(rider, vehicle *entity.Entity) bool {
	if !s.rideable(rider, vehicle) {
		return false
	}
	if v, ok := vehicle.Logic.(vessel); ok {
		return len(vehicle.Riders) < v.seats()
	}
	return len(vehicle.Riders) == 0
}

// rideable reports whether one being could ride on another if there were room.
func (s *Entities) rideable(rider, vehicle *entity.Entity) bool {
	if !alive(rider) || !alive(vehicle) || rider == vehicle || rider.Vehicle == vehicle.ID {
		return false
	}
	r := s.roomOf(vehicle)
	return r != nil && r.ents.ByID(vehicle.ID) == vehicle && r.ents.ByID(rider.ID) == rider && !s.carriedBy(vehicle, rider)
}

func (s *Entities) mount(rider, vehicle *entity.Entity) {
	r := s.roomOf(vehicle)
	if !slices.Contains(r.ridden, vehicle.ID) {
		r.ridden = append(r.ridden, vehicle.ID)
	}
	rider.Vehicle, vehicle.Riders = vehicle.ID, append(slices.Clone(vehicle.Riders), rider.ID)
	if l := LivingOf(rider); l != nil {
		l.Fallen = 0
	}
	if p, ok := rider.Logic.(*Player); ok {
		p.put = false // its client follows the vehicle now
	}
}

// carriedBy reports whether e rides on by, directly or not.
func (s *Entities) carriedBy(e, by *entity.Entity) bool {
	r := s.roomOf(e)
	for range deepestStack {
		if e = r.ents.ByID(e.Vehicle); e == nil {
			return false
		}
		if e == by {
			return true
		}
	}
	return true
}

// Dismount lets a being get off what it rides. It returns false when somebody objects.
func (s *Entities) Dismount(rider *entity.Entity) bool {
	r := s.roomOf(rider)
	if rider.Vehicle == 0 || r == nil {
		return true
	}
	vehicle := r.ents.ByID(rider.Vehicle)
	if vehicle == nil {
		rider.Vehicle = 0
		return true
	}
	if !s.env.Listener.Leaving(rider, vehicle) {
		return false
	}
	if !alive(rider) || rider.Vehicle != vehicle.ID {
		return rider.Vehicle == 0
	}
	s.unseat(r, rider)
	at := s.exitOf(r, rider, vehicle)
	edit(rider, func(b *entity.Body) { b.Pos, b.Vel = at, geom.Vec3{} })
	r.ents.Moved(rider)
	if p, ok := rider.Logic.(*Player); ok {
		p.put = true
	}
	return true
}

func (s *Entities) unseat(r *room, rider *entity.Entity) {
	if vehicle := r.ents.ByID(rider.Vehicle); vehicle != nil {
		vehicle.Riders = slices.DeleteFunc(slices.Clone(vehicle.Riders), func(id entity.ID) bool { return id == rider.ID })
	}
	rider.Vehicle = 0
}

// letGo separates an entity that leaves from its vehicle and its riders.
func (s *Entities) letGo(r *room, e *entity.Entity) {
	s.unseat(r, e)
	for _, id := range e.Riders {
		if rider := r.ents.ByID(id); rider != nil {
			rider.Vehicle = 0
			if p, ok := rider.Logic.(*Player); ok {
				p.put = true
			}
		}
	}
	e.Riders = nil
}

// Placed reports once whether the server has put a player somewhere else without a teleport, such as next to a boat it
// left. Its client has to be told.
func (p *Player) Placed() bool {
	put := p.put
	p.put = false
	return put
}

// exitOf finds a place beside a vehicle where somebody who gets off can stand.
func (s *Entities) exitOf(r *room, rider, vehicle *entity.Entity) geom.Vec3 {
	v, size := &vehicle.Body, rider.Body.Size
	gap := float64(v.Size.Width+size.Width)/2 + 0.1
	for _, turn := range [...]float64{90, -90, 180, 0, 135, -135, 45, -45} {
		sin, cos := math.Sincos((float64(v.Rot.Yaw) + turn) * math.Pi / 180)
		for _, up := range [...]float64{0, exitUp, -exitUp} {
			at := geom.Vec3{X: v.Pos.X - sin*gap, Y: math.Floor(v.Pos.Y+0.5) + up, Z: v.Pos.Z + cos*gap}
			at.Y = r.floorBelow(s, at)
			box := size.At(at)
			if math.Abs(at.Y-v.Pos.Y) <= exitUp+0.6 && r.space.Free(box, entity.Stance{}) && !s.flooded(r.space, box) {
				return at
			}
		}
	}
	return geom.Vec3{X: v.Pos.X, Y: v.Pos.Y + float64(v.Size.Height), Z: v.Pos.Z}
}

// floorBelow returns the height at which one stands at a place.
func (r *room) floorBelow(s *Entities, at geom.Vec3) float64 {
	p := blockAt(at)
	for _, y := range [...]int32{p.Y, p.Y - 1} {
		state, _ := r.Blocks.Get(geom.BlockPos{X: p.X, Y: y, Z: p.Z})
		if top := s.terrain.Top(state); top > 0 && top <= 1 {
			return float64(y) + float64(top)
		}
	}
	return math.Inf(-1)
}

const (
	rootVehicle = "RootVehicle"
	besideMount = 100.0 // squared blocks
)

// remount brings back the vehicle in the file of a player, where the game itself keeps it while its rider is away. It waits for
// the chunk, because nobody would save the vehicle without one.
func (s *Entities) remount(r *room, p *Player) {
	saved, _ := p.data.Compound(rootVehicle)
	c, _ := saved.Compound("Entity")
	at, ok := vector(c, "Pos")
	if ok && r.Blocks.Column(entity.ChunkAt(bounded(at))) == nil {
		return
	}
	p.mounted = false
	e, err := s.Load(c.Clone())
	if err != nil {
		s.warn(fmt.Errorf("the vehicle of %s stays in its file: %w", p.Name, err))
		return
	}
	p.data.Delete(rootVehicle)
	if s.Enter(e, r.Level) != nil {
		return // it was saved with its chunk, too
	}
	seat, _ := saved.Get("Attach")
	id, _ := uuidOf(seat)
	if v := r.ents.ByUUID(id); v != nil && p.Vehicle == 0 && !p.Dead() && !p.sleeps && between(v.Body.Pos, p.Body.Pos) < besideMount {
		s.Seat(p.Entity, v)
	}
}

// tickRiders keeps everybody who rides at their seat.
func (s *Entities) tickRiders(*tick.Tick) {
	for _, r := range s.rooms {
		if r == nil {
			continue
		}
		kept := r.ridden[:0]
		for _, id := range r.ridden {
			v := r.ents.ByID(id)
			if v != nil && len(v.Riders) > 0 {
				s.sit(r, v)
				kept = append(kept, id)
			}
		}
		r.ridden = kept
	}
}

func (s *Entities) sit(r *room, v *entity.Entity) {
	for i, id := range v.Riders {
		o := r.ents.ByID(id)
		if o == nil {
			continue
		}
		at := s.seatOf(v, o, i)
		turn := v.Body.Rot.Yaw - v.Next.Rot.Yaw
		edit(o, func(b *entity.Body) {
			b.Pos, b.Vel, b.OnGround = at, geom.Vec3{}, false
			if !isPlayer(o) && turn != 0 {
				b.Rot.Yaw = between180(b.Rot.Yaw + turn)
			}
		})
		if l := LivingOf(o); l != nil {
			l.Fallen = 0
		}
		r.ents.Moved(o)
		if len(o.Riders) > 0 {
			s.sit(r, o)
		}
	}
}

// seatOf returns where the feet of a rider are.
func (s *Entities) seatOf(v, rider *entity.Entity, place int) geom.Vec3 {
	info := s.Types.Info(v.Type)
	seat := geom.Vec3{Y: float64(v.Body.Size.Height)}
	if len(info.Seats) > 0 {
		seat = info.Seats[min(place, len(info.Seats)-1)]
		if info.Height > 0 {
			seat.Y *= float64(v.Body.Size.Height / info.Height)
		}
	}
	if x, ok := v.Logic.(*Boat); ok {
		seat = x.seat(v, place, isPlayer(rider))
	}
	grip := s.Types.Info(rider.Type).Grip
	if full := s.Types.Info(rider.Type).Height; full > 0 {
		grip.Y *= float64(rider.Body.Size.Height / full)
	}
	sin, cos := math.Sincos(float64(v.Body.Rot.Yaw) * math.Pi / 180)
	return geom.Vec3{X: v.Body.Pos.X + seat.X*cos - seat.Z*sin, Y: v.Body.Pos.Y + seat.Y - grip.Y, Z: v.Body.Pos.Z + seat.Z*cos + seat.X*sin}
}

// Bits of what a client says its player wants to do.
const (
	WantsAhead uint8 = 1 << iota
	WantsBack
	WantsLeft
	WantsRight
	WantsUp
	WantsOff
)

// Steer takes over what a player who rides wants.
func (s *Entities) Steer(p *Player, wants uint8) {
	p.wants = wants
	if p.Vehicle == 0 {
		return
	}
	if wants&WantsOff != 0 {
		s.Dismount(p.Entity)
		return
	}
	v := s.roomOf(p.Entity).ents.ByID(p.Vehicle)
	if v == nil || v.Riders[0] != p.ID {
		return
	}
	if x, ok := v.Logic.(*Boat); ok {
		ahead := wants&WantsAhead != 0
		x.paddle(s, v, wants&WantsRight != 0 && wants&WantsLeft == 0 || ahead, wants&WantsLeft != 0 && wants&WantsRight == 0 || ahead)
	}
}

const (
	fastestDrive = 100.0 // squared blocks per tick
	mostAstray   = 0.0625
	driveMargin  = 0.0625
)

// Drive takes over where a client says the vehicle of its player is now. It returns false when that cannot be, and the client
// has to be told where the vehicle really is.
func (s *Entities) Drive(p *Player, to geom.Vec3, look geom.Rot, ground bool) bool {
	r := s.roomOf(p.Entity)
	if !alive(p.Entity) || p.Vehicle == 0 {
		return false
	}
	v := r.ents.ByID(p.Vehicle)
	if v == nil || v.Riders[0] != p.ID {
		return false
	}
	x, ok := v.Logic.(*Boat)
	if !ok {
		return false
	}
	if x.driven != v.Age {
		x.start = v.Body.Pos
	}
	if !(between(to, x.start) <= fastestDrive) {
		return false
	}
	to = bounded(to)
	way := geom.Vec3{X: to.X - v.Body.Pos.X, Y: to.Y - v.Body.Pos.Y, Z: to.Z - v.Body.Pos.Z}
	if r.space.Free(entity.Grow(v.Body.Box(), -driveMargin, -driveMargin, -driveMargin), entity.Stance{}) {
		tried := v.Body
		if _, ok := r.space.MoveBy(&tried, way, &entity.Traits{}); !ok || between(tried.Pos, to) > mostAstray {
			return false
		}
	} else if there := v.Body.Size.At(to); !r.space.Free(there, entity.Stance{}) && !r.space.Stuck(there, entity.Stance{}) {
		return false // the chunk is missing
	}
	look, was := turned(look), v.Body
	edit(v, func(b *entity.Body) { b.Pos, b.Rot, b.HeadYaw, b.Vel, b.OnGround = to, look, look.Yaw, way, ground })
	x.driven = v.Age
	r.ents.Moved(v)
	s.sit(r, v)
	s.tellWay(v, was)
	return true
}

// tellWay tells of the way of a vehicle.
func (s *Entities) tellWay(e *entity.Entity, from entity.Body) {
	if (from.Pos != e.Body.Pos || from.Rot != e.Body.Rot) && s.env.Listener.Rolls() {
		s.env.Listener.Rolled(e, from)
	}
}

// tickVehicles tells of the ways of all vehicles when somebody wants to know.
func (s *Entities) tickVehicles(*tick.Tick) {
	if !s.env.Listener.Rolls() {
		return
	}
	var list []*entity.Entity
	for _, r := range s.rooms {
		if r == nil || !r.has(s.classes["VehicleEntity"]) {
			continue
		}
		list = list[:0]
		for e := range r.ents.All() {
			if isVessel(e) {
				list = append(list, e)
			}
		}
		for _, e := range list {
			if v, ok := e.Logic.(vessel); ok && alive(e) {
				s.tellWay(e, v.hull().was)
			}
		}
	}
}

// --- hits ---------------------------------------------------------------------------------------------------------------

func (s *Entities) hurtVessel(e *entity.Entity, v vessel, src Source, amount float32) bool {
	h := v.hull()
	if lasts, _ := e.Extra.Bool("Invulnerable"); lasts && !s.hurtOf(src.Type).ignoresInvulnerable {
		return false
	}
	if !s.env.Listener.Cracking(e, src.By, &amount) || !alive(e) {
		return false
	}
	h.side, h.rocking = -h.side, rocksFor
	if h.side == 0 {
		h.side = 1
	}
	h.Damage += countable(amount) * hullHit
	h.show(s, e)
	p, _ := s.playerOf(src.By)
	creative := p != nil && p.Abilities.Instabuild
	if !creative && h.Damage <= hullHolds {
		return true
	}
	if !s.env.Listener.Wrecking(e, src.By) {
		h.Damage = hullHolds
		return true
	}
	if !alive(e) {
		return true
	}
	l, at := s.Level(e), e.Body.Pos
	s.exit(e, entity.Killed)
	if !creative && s.rule(l, "minecraft:entity_drops") {
		s.DropItem(l, at, s.scattered(), s.one(h.Item), pickedAfter)
	}
	for c := range compounds(first(e.Extra.List("Items"))) {
		if st, err := s.env.Items.Decode(c); err == nil && st.Count > 0 {
			s.DropItem(l, at, s.scattered(), st, pickedAfter)
		}
	}
	return true
}

// --- what players do ----------------------------------------------------------------------------------------------------

// board lets a player get into something without a life of its own.
func (s *Entities) board(p *Player, e *entity.Entity, t Touch) bool {
	if _, ok := e.Logic.(vessel); !ok || t.Sneaks || p.Vehicle == e.ID {
		return false
	}
	if c, ok := e.Logic.(*Cart); ok && !c.Seat {
		return false
	}
	return s.Mount(p.Entity, e)
}

// Launch puts a new boat or minecart into the world. It returns nil when there is no room for it.
func (s *Entities) Launch(l *tick.Level, kind registry.ID, at geom.Vec3, yaw float32) *entity.Entity {
	return s.launch(l, kind, at, yaw, nil)
}

// launch also asks somebody about the finished vehicle, when ask is not nil.
func (s *Entities) launch(l *tick.Level, kind registry.ID, at geom.Vec3, yaw float32, ask func(*entity.Entity) bool) *entity.Entity {
	if kind < 0 || int(kind) >= len(s.data.Entities) || !s.data.Entities[kind].Is("VehicleEntity") {
		return nil
	}
	r := s.rooms[l.Index]
	e := s.Types.New(s.NewID(), s.newUUID(), kind)
	e.Extra = nbt.NewCompound()
	e.Body.Pos, e.Body.Rot.Yaw = bounded(at), yaw
	e.Body.HeadYaw = yaw
	e.Next = e.Body
	if !r.space.Free(entity.Grow(e.Body.Box(), -boxMargin, -boxMargin, -boxMargin), entity.Stance{}) {
		return nil
	}
	s.loadVessel(e, e.Extra)
	e.Dim = l.Dim.Key
	if ask != nil && !ask(e) || !s.env.Listener.Spawning(e, l, ByDefault) || !alive(e) || l.Ents.ByID(e.ID) != nil {
		return nil
	}
	s.enter(e, l)
	return e
}

// loadVessel gives a boat or minecart its logic.
func (s *Entities) loadVessel(e *entity.Entity, c *nbt.Compound) {
	info := s.Types.Info(e.Type)
	h := Hull{side: 1, Item: info.Key}
	if info.Is("AbstractMinecart") {
		x := &Cart{Hull: h, Seat: info.Class == "Minecart"}
		x.turned, _ = c.Bool("FlippedRotation")
		x.Fuel, x.Push = number(c, "Fuel", 0), geom.Vec3{X: decimal(c, "PushX", 0), Z: decimal(c, "PushZ", 0)}
		x.burner, x.drag = info.Class == "MinecartFurnace", freeDrag
		if info.Is("AbstractMinecartContainer") {
			x.drag = float64(fullDrag + emptyBonus*float32(15-s.fullness(c, info.Class == "MinecartHopper")))
		}
		e.Logic = x
		return
	}
	x := &Boat{Hull: h, Chest: info.Is("AbstractChestBoat"), Raft: info.Is("Raft") || info.Is("ChestRaft"), driven: math.MinInt32 / 2}
	e.Logic = x
}

// fullness returns how full the chest or hopper of a minecart is, from 0 to 15, as a comparator sees it.
func (s *Entities) fullness(c *nbt.Compound, hopper bool) int {
	slots, filled := 27.0, 0.0
	if hopper {
		slots = 5
	}
	list, _ := c.List("Items")
	for saved := range compounds(list) {
		if st, err := s.env.Items.Decode(saved); err == nil && st.Count > 0 {
			filled += float64(st.Count) / float64(max(s.env.Items.StackSize(st), 1))
		}
	}
	if filled <= 0 {
		return 0
	}
	return int(math.Floor(1 + filled/slots*14))
}
