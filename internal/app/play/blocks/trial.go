package blocks

import (
	"encoding/json"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/cage"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// --- what both blocks of trial chambers need ------------------------------------------------------------------------

func savedIDs(ids []entity.UUID) *nbt.List {
	list := &nbt.List{}
	for _, id := range ids {
		list.Append(id.Ints())
	}
	return list
}

func readIDs(list *nbt.List) (ids []entity.UUID) {
	if list == nil {
		return nil
	}
	for _, x := range list.Items {
		if id, ok := entity.ReadUUID(x); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// treeOf turns a JSON document into saved data.
func treeOf(v any) any {
	switch v := v.(type) {
	case map[string]any:
		c := nbt.NewCompound()
		for name, x := range v {
			c.Put(name, treeOf(x))
		}
		return c
	case []any:
		list := &nbt.List{}
		for _, x := range v {
			list.Append(treeOf(x))
		}
		return list
	case bool:
		if v {
			return int8(1)
		}
		return int8(0)
	}
	return v
}

// eject throws a stack out of the top of a block.
func (l *level) eject(p pos, s item.Stack) {
	r := l.b.rand
	at := geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y) + 1.2, Z: float64(p.Z) + 0.5}
	l.b.env.Beings.Throw(l.Level, at, geom.Vec3{X: (r.Float64() - 0.5) * 0.06, Y: 0.25, Z: (r.Float64() - 0.5) * 0.06}, s)
}

func (l *level) rollAt(p pos, s state, table key.Key) []item.Stack {
	return l.rollSeeded(p, s, table, 0)
}

func (l *level) rollSeeded(p pos, s state, table key.Key, seed int64) (list []item.Stack) {
	if l.b.env.Spoils == nil || table == "" {
		return nil
	}
	for _, x := range l.b.env.Spoils.Roll(l.Level, nil, table, &Broken{Pos: p, State: s, Seed: seed}) {
		if !empty(x) {
			list = append(list, x)
		}
	}
	return list
}

// box returns everything up to a distance from the middle of a block.
func box(p pos, r float64) geom.AABB {
	m := block.Middle(p)
	return geom.AABB{Min: geom.Vec3{X: m.X - r, Y: m.Y - r, Z: m.Z - r}, Max: geom.Vec3{X: m.X + r, Y: m.Y + r, Z: m.Z + r}}
}

// --- vaults ---------------------------------------------------------------------------------------------------------

const (
	vaultLooks    = 20 // ticks
	vaultUnlocks  = 14
	vaultRemember = 128 // players
	mostSpoils    = 64
	vaultReward   = "minecraft:chests/trial_chambers/reward"
)

// vault is the data of a vault.
type vault struct {
	config      *nbt.Compound // as it was saved
	key         registry.ID
	table, show key.Key
	near, far   float64
	served      []entity.UUID // the first ones are forgotten first
	spoils      Inventory     // what it still gives out, nil without anything
	given       int           // slots of it that are empty already
	resume      int64
	display     *nbt.Compound // the stack behind its bars
	watched     []entity.UUID // players who see particles
}

func (b *Blocks) emptyVault() *vault {
	return &vault{key: b.data.ID("minecraft:item", "minecraft:trial_key"), table: vaultReward, near: 4, far: 4.5}
}

func newVault(l *level, _ pos, _ state) entityData { return l.b.emptyVault() }

func readVault(b *Blocks, saved *nbt.Compound) entityData {
	v := b.emptyVault()
	if c, ok := saved.Compound("config"); ok {
		v.config = c
		if own, ok := c.Compound("key_item"); ok {
			name, _ := own.String("id")
			v.key = b.data.ID("minecraft:item", key.Key(name))
		}
		if table, ok := c.String("loot_table"); ok {
			v.table = key.Key(table)
		}
		show, _ := c.String("override_loot_table_to_display")
		v.show = key.Key(show)
		if n, ok := c.Float64("activation_range"); ok {
			v.near = min(max(n, 0), 64)
		}
		if n, ok := c.Float64("deactivation_range"); ok {
			v.far = min(max(n, 0), 64)
		}
	}
	server, _ := saved.Compound("server_data")
	served, _ := server.List("rewarded_players")
	v.served = readIDs(served)
	v.resume, _ = server.Int64("state_updating_resumes_at")
	if left, _ := server.List("items_to_eject"); left.Len() > 0 && b.env.Goods != nil {
		list := &nbt.List{}
		for i, x := range left.Items {
			if one, ok := x.(*nbt.Compound); ok && i < mostSpoils {
				list.Append(one.Clone().Put("Slot", int8(i)))
			}
		}
		v.spoils = b.env.Goods.Inventory(list.Len())
		v.spoils.Read(list)
	}
	return v
}

func (v *vault) Save(into *nbt.Compound) {
	if v.config != nil {
		into.Put("config", v.config)
	}
	server := nbt.NewCompound().Put("rewarded_players", savedIDs(v.served)).Put("state_updating_resumes_at", v.resume)
	if v.spoils != nil {
		left := &nbt.List{}
		for _, x := range v.spoils.Write().Items {
			one := x.(*nbt.Compound).Clone()
			one.Delete("Slot")
			left.Append(one)
		}
		server.Put("items_to_eject", left).Put("total_ejections_needed", int32(v.spoils.Len()))
	}
	into.Put("server_data", server).Put("shared_data", v.shared())
}

func (v *vault) shared() *nbt.Compound {
	c := nbt.NewCompound().Put("connected_players", savedIDs(v.watched)).Put("connected_particles_range", v.far)
	if v.display != nil {
		c.Put("display_item", v.display)
	}
	return c
}

func (v *vault) ClientData() *nbt.Compound { return nbt.NewCompound().Put("shared_data", v.shared()) }

func (l *level) vaultAt(p pos) *vault {
	if e := l.entity(p); e != nil {
		v, _ := e.Data.(*vault)
		return v
	}
	return nil
}

// newGuest reports whether somebody is near who has not opened the vault yet.
func (l *level) newGuest(p pos, v *vault, reach float64) bool {
	middle := block.Middle(p)
	v.watched = v.watched[:0]
	l.visit(box(p, reach), l.plays, func(e being) {
		if e.Body.Pos.Minus(middle).Squared() <= reach*reach && !slices.Contains(v.served, e.UUID) {
			v.watched = append(v.watched, e.UUID)
		}
	})
	return len(v.watched) > 0
}

// present puts something else that the vault may give out behind its bars.
func (l *level) present(p pos, s state, v *vault) {
	table := v.show
	if table == "" {
		table = v.table
	}
	all := l.rollAt(p, s, table)
	var shown item.Stack
	if len(all) > 0 {
		shown = all[l.b.rand.IntN(len(all))]
	}
	if !l.b.env.Listener.Displaying(l.place(p, s), &shown) {
		return
	}
	v.display = nil
	if !empty(shown) && l.b.env.Goods != nil {
		one := l.b.env.Goods.Inventory(1)
		one.Set(0, shown)
		v.display = onlyItem(one)
	}
	l.refresh(p)
}

func (l *level) setVault(p pos, s state, to int, sound registry.ID, by Player) bool {
	if !l.mayTurn(p, s, to, by) {
		return false
	}
	l.turnVault(p, s, to, sound)
	return true
}

func (l *level) mayTurn(p pos, s state, to int, by Player) bool {
	return l.b.env.Listener.Turning(l.place(p, s), by, to) && l.get(p) == s
}

func (l *level) turnVault(p pos, s state, to int, sound registry.ID) {
	l.set(p, l.b.table.With(s, block.VaultState, to), notify)
	l.sound(p, sound, 1, 0.8+l.b.rand.Float32()*0.4, 0)
}

func runVault(l *level, p pos, s state, e *world.BlockEntity) {
	v, ok := e.Data.(*vault)
	if !ok {
		return
	}
	if l.world.Time < v.resume {
		l.nextTurn = v.resume
		return
	}
	t, x, now := l.b.table, &l.b.sounds, l.world.Time
	ominous := int32(0)
	if t.Is(s, block.Ominous) {
		ominous = 1
	}
	switch t.Get(s, block.VaultState) {
	case block.VaultInactive:
		if l.newGuest(p, v, v.near) {
			if l.setVault(p, s, block.VaultActive, x.VaultWakes, nil) {
				l.happen(p, "ANIMATION_VAULT_ACTIVATE", ominous, 0)
				l.present(p, s, v)
			}
		}
		v.resume = now + vaultLooks
	case block.VaultActive:
		if !l.newGuest(p, v, v.far) {
			if l.setVault(p, s, block.VaultInactive, x.VaultSleeps, nil) {
				l.happen(p, "ANIMATION_VAULT_DEACTIVATE", ominous, 0)
				v.display = nil
				l.refresh(p)
			}
		} else {
			l.present(p, s, v)
		}
		v.resume = now + vaultLooks
	case block.VaultUnlocking:
		l.setVault(p, s, block.VaultEjecting, x.VaultOpens, nil)
		v.resume = now + vaultLooks
	default:
		if v.spoils == nil || v.given >= v.spoils.Len() {
			v.spoils = nil
			next := block.VaultInactive
			if l.newGuest(p, v, v.near) {
				next = block.VaultActive
			}
			l.setVault(p, s, next, x.VaultShuts, nil)
		} else {
			next := v.spoils.Get(v.given)
			l.eject(p, v.spoils.Take(v.given, next.Count))
			v.given++
			l.sound(p, x.VaultEjects, 1, 0.8+l.b.rand.Float32()*0.4, 0)
			l.happen(p, "ANIMATION_VAULT_EJECT_ITEM", 0, 0)
		}
		v.resume = now + vaultLooks
		l.kept(p)
	}
	l.nextTurn = v.resume
}

func useVaultWith(l *level, p pos, s state, c *Click) result {
	v := l.vaultAt(p)
	if v == nil || l.b.table.Get(s, block.VaultState) != block.VaultActive {
		return passed
	}
	who := c.By.Body().UUID
	if c.Stack.Item != v.key || v.key == registry.None {
		l.sound(p, l.b.sounds.VaultRefuses, 1, 1, 0)
		return done
	}
	if slices.Contains(v.served, who) {
		l.sound(p, l.b.sounds.VaultKnows, 1, 1, 0)
		return done
	}
	spoils := l.rollAt(p, s, v.table)
	if len(spoils) == 0 || l.b.env.Goods == nil {
		return passed
	}
	if !l.b.env.Listener.Ejecting(l.place(p, s), c.By, v.table, &spoils) || l.get(p) != s || !l.mayTurn(p, s, block.VaultUnlocking, c.By) || l.vaultAt(p) != v || !l.spend(c) {
		return refused
	}
	spoils = spoils[:min(len(spoils), mostSpoils)]
	v.spoils, v.given = l.b.env.Goods.Inventory(len(spoils)), 0
	for i, x := range spoils {
		v.spoils.Set(i, x)
	}
	if v.served = append(v.served, who); len(v.served) > vaultRemember {
		v.served = slices.Delete(v.served, 0, len(v.served)-vaultRemember)
	}
	v.resume = l.world.Time + vaultUnlocks
	l.turnVault(p, s, block.VaultUnlocking, l.b.sounds.VaultTakesKey)
	l.waves(c)
	return done
}

// spillVault keeps what a broken vault had not given out yet.
func spillVault(l *level, p pos, _ state, e blockEntity) {
	if v, ok := e.Data.(*vault); ok && v.spoils != nil {
		for _, s := range v.spoils.Retire() {
			l.shed(p, s)
		}
		v.spoils = nil
	}
}

// --- trial spawners -------------------------------------------------------------------------------------------------

const (
	trialLooks     = 20 // ticks between two looks for players
	trialBegins    = 40 // from the first player to the first mob at least
	trialWaits     = 40 // from the last mob until it opens
	trialEjects    = 30 // between two rewards, also counted from the last mob
	trialFar       = 47 // blocks from which on a mob counts as gone
	mostTrialMobs  = 256
	mostTrialGuest = 64
)

// contest is one of the two difficulties of a trial spawner.
type contest struct {
	reach                                    int32
	total, atOnce, morePerPlayer, morePeople float64
	pause                                    int32
	mobs, rewards                            []cage.Lure
	mobWeights, rewardWeights                int32
	omens                                    key.Key // table of what falls from above in an ominous trial
}

// trial is the data of a trial spawner.
type trial struct {
	usual, ominous   *contest
	reach, rests     int32
	guests, mobs     []entity.UUID
	coolsUntil, next int64
	spawned          int32
	data             *nbt.Compound // the next being
	reward           key.Key
	nextOmen         int64
}

// trialRules returns the rules of trial spawners with a name, written out, or nil without such a file.
func (b *Blocks) trialRules(name string) any {
	doc, _ := b.data.File(registry.PathOf("trial_spawner", key.Key(name), ".json"))
	var tree map[string]any
	if json.Unmarshal(doc, &tree) != nil {
		return nil
	}
	return treeOf(tree)
}

// contestOf reads a difficulty, which is a name or written out.
func (b *Blocks) contestOf(v any) *contest {
	c := &contest{omens: usualOmens, reach: 4, total: 6, atOnce: 2, morePeople: 2, morePerPlayer: 1, pause: 40}
	if name, ok := v.(string); ok {
		v = b.trialRules(name)
	}
	saved, ok := v.(*nbt.Compound)
	if !ok {
		return c
	}
	for name, at := range map[string]*float64{
		"total_mobs": &c.total, "simultaneous_mobs": &c.atOnce, "total_mobs_added_per_player": &c.morePeople, "simultaneous_mobs_added_per_player": &c.morePerPlayer,
	} {
		if n, ok := saved.Float64(name); ok {
			*at = min(max(n, 0), mostTrialMobs)
		}
	}
	if name, ok := saved.String("items_to_drop_when_ominous"); ok {
		c.omens = key.Key(item.Canonical(name))
	}
	for name, at := range map[string]*int32{"spawn_range": &c.reach, "ticks_between_spawn": &c.pause} {
		if n, ok := saved.Float64(name); ok {
			*at = min(max(int32(n), 1), 1<<15)
		}
	}
	list := func(name string) (all []cage.Lure, sum int32) {
		items, _ := saved.List(name)
		if items == nil {
			return nil, 0
		}
		for _, x := range items.Items {
			one, _ := x.(*nbt.Compound)
			weight, _ := one.Float64("weight")
			data, ok := one.Compound("data")
			if table, named := one.String("data"); named {
				data, ok = nbt.NewCompound().Put("table", table), true
			}
			if ok && weight > 0 && weight < 1<<15 {
				all, sum = append(all, cage.Lure{Weight: int32(weight), Data: data}), sum+int32(weight)
			}
		}
		return all, sum
	}
	c.mobs, c.mobWeights = list("spawn_potentials")
	if c.rewards, c.rewardWeights = list("loot_tables_to_eject"); len(c.rewards) == 0 {
		for _, name := range [...]string{"consumables", "key"} {
			c.rewards = append(c.rewards, cage.Lure{Weight: 1, Data: nbt.NewCompound().Put("table", "minecraft:spawners/trial_chamber/"+name)})
		}
		c.rewardWeights = 2
	}
	return c
}

func (l *level) draw(all []cage.Lure, weights int32) *nbt.Compound {
	return cage.Draw(l.b.rand, all, weights)
}

func newTrial(l *level, _ pos, _ state) entityData { return readTrial(l.b, nbt.NewCompound()) }

func readTrial(b *Blocks, saved *nbt.Compound) entityData {
	d := &trial{reach: 14, rests: 36000}
	normal, _ := saved.Get("normal_config")
	hard, ok := saved.Get("ominous_config")
	d.usual = b.contestOf(normal)
	if d.ominous = d.usual; ok {
		d.ominous = b.contestOf(hard)
	}
	if n, ok := saved.Int32("required_player_range"); ok {
		d.reach = min(max(n, 1), 128)
	}
	if n, ok := saved.Int32("target_cooldown_length"); ok {
		d.rests = max(n, 0)
	}
	guests, _ := saved.List("registered_players")
	mobs, _ := saved.List("current_mobs")
	d.guests, d.mobs = readIDs(guests), readIDs(mobs)
	d.coolsUntil, _ = saved.Int64("cooldown_ends_at")
	d.next, _ = saved.Int64("next_mob_spawns_at")
	d.spawned, _ = saved.Int32("total_mobs_spawned")
	d.data, _ = saved.Compound("spawn_data")
	reward, _ := saved.String("ejecting_loot_table")
	d.reward = key.Key(reward)
	return d
}

func (d *trial) Save(into *nbt.Compound) {
	put := func(name string, v any, known bool) {
		if into.Delete(name); known {
			into.Put(name, v)
		}
	}
	put("registered_players", savedIDs(d.guests), len(d.guests) > 0)
	put("current_mobs", savedIDs(d.mobs), len(d.mobs) > 0)
	put("cooldown_ends_at", d.coolsUntil, d.coolsUntil != 0)
	put("next_mob_spawns_at", d.next, d.next != 0)
	put("total_mobs_spawned", d.spawned, d.spawned != 0)
	put("spawn_data", d.data, d.data != nil)
	put("ejecting_loot_table", string(d.reward), d.reward != "")
}

// ClientData shows the being inside.
func (d *trial) ClientData() *nbt.Compound {
	if d.data == nil {
		return nil
	}
	return nbt.NewCompound().Put("spawn_data", d.data)
}

// rested returns how many ticks ago the last mob was beaten.
func (d *trial) rested(now int64) int64 { return now - d.coolsUntil + int64(d.rests) }

// turn is the number of a place by which spawners share the ticks for their looks.
func turn(p pos) int64 {
	return int64(p.X)<<38 | int64(p.Z)&0x3ffffff<<12 | int64(p.Y)&0xfff
}

func (d *trial) forget() {
	d.guests, d.mobs, d.next, d.spawned, d.reward = nil, nil, 0, 0, ""
}

// darken makes a trial harder when somebody brings a bad omen.
func (l *level) darken(p pos, s state, d *trial) bool {
	if len(d.ominous.mobs) == 0 {
		return false
	}
	omen := false
	l.visit(box(p, float64(d.reach)), l.plays, func(e being) {
		omen = omen || d.spots(l, p, e, true) && l.b.env.Beings.Omen(e)
	})
	if !omen || l.get(p) != s {
		return false
	}
	for _, id := range d.mobs {
		if o := l.Ents.ByUUID(id); o != nil {
			l.happen(block.At(o.Body.Pos), "PARTICLES_TRIAL_SPAWNER_SPAWN_MOB_AT", 1, 0)
			l.b.env.Beings.Dismiss(o)
		}
	}
	d.mobs, d.spawned, d.coolsUntil = nil, 0, 0
	if d.next = 0; l.b.table.Get(s, block.TrialState) != block.TrialCooling {
		d.next = l.world.Time + int64(d.ominous.pause)
	}
	d.data = l.draw(d.ominous.mobs, d.ominous.mobWeights)
	l.happen(p, "PARTICLES_TRIAL_SPAWNER_BECOME_OMINOUS", 1, 0)
	l.sound(p, l.b.soundNamed("minecraft:block.trial_spawner.ominous_activate"), 1, 1, 0)
	l.set(p, l.b.table.Put(s, block.Ominous, true), notify)
	l.refresh(p)
	return true
}

// meet notes the players who take part, and reports whether there is a new one. A trial that has begun knows them behind walls too.
func (d *trial) meet(l *level, p pos, seen bool) (more bool) {
	l.visit(box(p, float64(d.reach)), l.plays, func(e being) {
		if len(d.guests) < mostTrialGuest && !slices.Contains(d.guests, e.UUID) && d.spots(l, p, e, seen) {
			d.guests, more = append(d.guests, e.UUID), true
		}
	})
	return more
}

// spots reports whether a player is near enough, and not hidden when the spawner has to see somebody.
func (d *trial) spots(l *level, p pos, e being, seen bool) bool {
	about, eyes := l.b.env.Beings.Describe(e), e.Body.Pos
	eyes.Y += float64(about.Eyes)
	far := block.Middle(block.At(e.Body.Pos)).Minus(block.Middle(p)).Squared()
	return !about.Creative && far < float64(d.reach)*float64(d.reach) && (!seen || block.Sees(l.b.data, l.get, p, eyes))
}

// fights reports whether the rules of a level let trials begin and go on.
func (l *level) fights() bool {
	return l.b.env.Rules.Difficulty(l.Level) != 0 && l.flag("minecraft:spawner_blocks_work") && l.flag("minecraft:spawn_mobs")
}

func (l *level) setTrial(p pos, s state, to int) {
	l.set(p, l.b.table.With(s, block.TrialState, to), notify)
}

func runTrial(l *level, p pos, s state, e *world.BlockEntity) {
	d, ok := e.Data.(*trial)
	if !ok {
		return
	}
	t, now := l.b.table, l.world.Time
	c, ominous := d.usual, int32(0)
	if t.Is(s, block.Ominous) {
		c, ominous = d.ominous, 1
	}
	looks, begins := (now+turn(p))%trialLooks == 0, int64(trialBegins)
	how := t.Get(s, block.TrialState)
	if looks && ominous == 0 && (how == block.TrialCooling || (how == block.TrialWaiting || how == block.TrialActive) && l.fights()) && l.darken(p, s, d) {
		if s = l.get(p); how == block.TrialCooling {
			l.setTrial(p, s, block.TrialActive)
		}
		if how != block.TrialWaiting || l.entity(p) != e {
			return
		}
		c, ominous, begins = d.ominous, 1, max(begins, int64(d.ominous.pause))
	}
	switch how {
	case block.TrialInactive:
		if len(c.mobs) > 0 {
			d.data = l.draw(c.mobs, c.mobWeights)
			l.setTrial(p, s, block.TrialWaiting)
			l.refresh(p)
		}
	case block.TrialWaiting:
		if !looks || !l.fights() {
			return
		}
		if d.data == nil {
			if d.data = l.draw(c.mobs, c.mobWeights); d.data == nil {
				l.setTrial(p, s, block.TrialInactive)
				return
			}
			l.refresh(p)
		}
		if d.meet(l, p, true) {
			if ominous != 0 {
				l.happen(p, "PARTICLES_TRIAL_SPAWNER_DETECT_PLAYER_OMINOUS", int32(len(d.guests)), 0)
			} else {
				l.happen(p, "PARTICLES_TRIAL_SPAWNER_DETECT_PLAYER", int32(len(d.guests)), 0)
			}
			l.sound(p, l.b.sounds.TrialSees, 1, 1, 0)
			d.next = now + begins
			l.setTrial(p, s, block.TrialActive)
		}
	case block.TrialActive:
		if !l.fights() {
			d.guests, d.next, d.spawned = nil, 0, 0
			l.setTrial(p, s, block.TrialWaiting)
			return
		}
		l.fightTrial(p, s, e, d, c, ominous, looks)
	case block.TrialEmptied:
		if d.rested(now) >= trialWaits {
			l.sound(p, l.b.sounds.TrialOpens, 1, 1, 0)
			d.reward = ""
			if x := l.draw(c.rewards, c.rewardWeights); x != nil {
				table, _ := x.String("table")
				d.reward = key.Key(table)
			}
			l.setTrial(p, s, block.TrialRewards)
		}
	case block.TrialRewards:
		if d.rested(now)%trialEjects != 0 {
			return
		}
		if len(d.guests) == 0 {
			l.sound(p, l.b.sounds.TrialShuts, 1, 1, 0)
			d.forget()
			l.setTrial(p, s, block.TrialCooling)
			return
		}
		d.guests = d.guests[1:] // or everybody would get something again after the chunk was away
		l.kept(p)
		if spoils := l.rollAt(p, s, d.reward); l.b.env.Listener.Ejecting(l.place(p, s), nil, d.reward, &spoils) {
			for _, x := range spoils {
				l.eject(p, x)
			}
		}
		l.sound(p, l.b.sounds.TrialEjects, 1, 1, 0)
		l.happen(p, "ANIMATION_TRIAL_SPAWNER_EJECT_ITEM", 0, 0)
	default:
		if now >= d.coolsUntil {
			d.coolsUntil = 0
			l.setTrial(p, t.Put(s, block.Ominous, false), block.TrialWaiting)
		}
	}
}

// kept marks the chunk of a block as changed.
func (l *level) kept(p pos) {
	if c := l.world.Column(p.Chunk()); c != nil {
		c.Dirty = true
	}
}

// fightTrial sends in one being after the other until all have been beaten.
func (l *level) fightTrial(p pos, s state, e *world.BlockEntity, d *trial, c *contest, ominous int32, looks bool) {
	now := l.world.Time
	if looks {
		d.meet(l, p, false)
	}
	middle, had := block.Middle(p), len(d.mobs)
	d.mobs = slices.DeleteFunc(d.mobs, func(id entity.UUID) bool {
		o := l.Ents.ByUUID(id)
		if o == nil || o.Removed != entity.Alive || o.Body.Pos.Minus(middle).Squared() > trialFar*trialFar {
			return true
		}
		about := l.b.env.Beings.Describe(o)
		return !about.Living || about.Dead
	})
	if len(d.mobs) < had { // the next one waits anew
		d.next = now + int64(c.pause)
	}
	if ominous != 0 && now >= d.nextOmen {
		if d.nextOmen = now + omenEvery; d.spawned > 0 {
			l.hangOmen(p, s, d, c)
		}
	}
	more := float64(max(len(d.guests)-1, 0))
	total, atOnce := int32(c.total+c.morePeople*more), int32(c.atOnce+c.morePerPlayer*more)
	if d.spawned >= total {
		if len(d.mobs) == 0 {
			d.coolsUntil, d.next = now+int64(d.rests), 0
			l.setTrial(p, s, block.TrialEmptied)
		}
		return
	}
	if now < d.next || int32(len(d.mobs)) >= atOnce || d.data == nil {
		return
	}
	being, ok := d.data.Compound("entity")
	if !ok {
		return
	}
	rules, _ := d.data.Compound("custom_spawn_rules")
	gear, _ := d.data.Compound("equipment")
	brood := Brood{Being: being, Rules: rules, Gear: gear, Reach: c.reach, Crowd: mostTrialMobs, Trial: true}
	if birth := l.b.env.Beings.Release(l.place(p, s), &brood); birth != Born || brood.Born == nil {
		if birth != NoRoom {
			d.next = now + int64(c.pause)
		}
		return
	}
	if l.entity(p) != e || l.get(p) != s {
		return
	}
	d.mobs = append(d.mobs, brood.Born.UUID)
	d.spawned++
	d.next = now + int64(c.pause)
	d.data = l.draw(c.mobs, c.mobWeights)
	l.sound(p, l.b.sounds.TrialSpawns, 1, 1, 0)
	l.happen(p, "PARTICLES_TRIAL_SPAWNER_SPAWN", ominous, 0)
	l.happen(block.At(brood.Born.Body.Pos), "PARTICLES_TRIAL_SPAWNER_SPAWN_MOB_AT", ominous, 0)
	l.refresh(p)
}

func useTrialWith(l *level, p pos, s state, c *Click) result {
	b := l.b
	kind := b.data.Hatches(c.Stack.Item)
	e := l.entity(p)
	if kind == registry.None || e == nil || !c.By.Fits(c.Off, p) || !c.By.Allowed(p, s) {
		return passed
	}
	d, ok := e.Data.(*trial)
	if !ok || !l.spend(c) {
		return passed
	}
	d.forget()
	d.data = nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", string(b.data.Entities[kind].Key)))
	own := *d.usual
	own.mobs, own.mobWeights = []cage.Lure{{Weight: 1, Data: d.data}}, 1
	d.usual, d.ominous = &own, &own
	l.setTrial(p, s, block.TrialWaiting)
	l.refresh(p)
	return done
}
