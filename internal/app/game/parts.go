package game

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// parts is what only execute, data, loot and function need.
func (g *Game) parts() cmds.Parts {
	sky := heavens{g}
	return cmds.Parts{
		Saved:     func(name key.Key) (*nbt.Compound, error) { return g.levels.Saved(g.main().dim, name) },
		BlockData: yard{g}, Rewriter: rewriter{g}, Drops: g.entities, Slots: gear{g}, Loot: g.goods.Loot, Subject: g.entities.About, Remains: g.remains,
		Related: g.related, Active: g.chunks.Active, Raining: sky.Raining, Thundering: sky.Thundering, FunctionLevel: g.opt.FunctionLevel,
		Repaint: g.publisher.Refresh, Swing: g.showSwing, SwingAs: g.showArm, PaintsWritten: true,
	}
}

type rewriter struct{ *Game }

func (r rewriter) SetVelocity(e *entity.Entity, v geom.Vec3) { r.entities.SetVelocity(e, v) }

func (r rewriter) Rewrite(e *entity.Entity, data *nbt.Compound) error {
	err := r.entities.Rewrite(e, data)
	if l := r.entities.Level(e); err == nil && l != nil {
		r.blocks.Track(l, e) // lit TNT and falling blocks belong to the blocks
	}
	return err
}

// remains names the loot table of an entity.
func (g *Game) remains(e *entity.Entity) (key.Key, bool) {
	table := g.data.Entities[e.Type].Loot
	if own, ok := e.Extra.String("DeathLootTable"); ok {
		table = key.Key(item.Canonical(own))
	}
	if table == "" {
		return "", false
	}
	_, err := g.goods.Loot.Table(table)
	return table, err == nil
}

// related finds whom an entity has to do with, owners and attackers in every dimension.
func (g *Game) related(e *entity.Entity, relation string) []*entity.Entity {
	l := g.entities.Level(e)
	if l == nil {
		return nil
	}
	kind := g.data.Entities[e.Type].Key
	var found *entity.Entity
	switch relation {
	case "attacker":
		if found = g.entities.AttackerOf(e); kind == interaction {
			found = g.clicked(l, e, "attack")
		}
	case "controller":
		found = g.driver(l, e)
	case "leasher":
		found = g.entities.HolderOf(e)
	case "owner":
		if tamed[kind] {
			found = being(g.anybody(noted(g.entities.Save(e), "Owner")))
		} else if kind == vex && g.data.Version.Protocol >= protocol26_2 {
			found = being(g.anybody(noted(g.entities.Save(e), "owner")))
		}
	case "target":
		if found = l.Ents.ByID(entities.TargetOf(e)); kind == interaction {
			found = g.clicked(l, e, "interaction")
		}
	case "origin":
		switch x := e.Logic.(type) {
		case *entities.Projectile:
			found = g.anybody(x.Owner)
		case *entities.Cloud:
			found = being(g.anybody(x.Owner))
		case *blocks.Primed:
			found = being(g.anybody(x.By))
		case *entities.Item:
			found = g.anybody(x.Thrower)
		default:
			switch kind {
			case "minecraft:shulker_bullet", "minecraft:llama_spit", "minecraft:dragon_fireball":
				found = g.anybody(noted(g.entities.Save(e), "Owner"))
			case "minecraft:evoker_fangs":
				found = being(g.anybody(noted(g.entities.Save(e), "Owner")))
			case vex:
				found = being(g.anybody(noted(g.entities.Save(e), "owner")))
				if found != nil && g.data.Version.Protocol < protocol26_2 {
					if _, mob := found.Logic.(*entities.Mob); !mob {
						found = nil
					}
				}
			}
		}
	}
	if found == nil {
		return nil
	}
	return []*entity.Entity{found}
}

const (
	protocol26_1 = 775
	protocol26_2 = 776
	protocol26_3 = 777
	protocol26_4 = 779 // of 26.4.1

	interaction key.Key = "minecraft:interaction"
	vex         key.Key = "minecraft:vex"
)

// tamed are the animals that remember an owner.
var tamed = map[key.Key]bool{
	"minecraft:wolf": true, "minecraft:cat": true, "minecraft:parrot": true, "minecraft:horse": true, "minecraft:donkey": true, "minecraft:mule": true,
	"minecraft:skeleton_horse": true, "minecraft:zombie_horse": true, "minecraft:llama": true, "minecraft:trader_llama": true,
	"minecraft:camel": true, "minecraft:camel_husk": true, "minecraft:nautilus": true, "minecraft:zombie_nautilus": true,
}

// noted returns the UUID that saved data has under a name, or none.
func noted(data *nbt.Compound, name string) (id entity.UUID) {
	v, _ := data.Get(name)
	id, _ = entity.ReadUUID(v)
	return id
}

// anybody returns the entity with a UUID, whichever dimension it is in.
func (g *Game) anybody(id entity.UUID) *entity.Entity {
	for _, l := range g.openLevels() {
		if e := l.Ents.ByUUID(id); e != nil && id != (entity.UUID{}) {
			return e
		}
	}
	return nil
}

// being returns e if it lives, for nothing else can own an animal or light TNT.
func being(e *entity.Entity) *entity.Entity {
	if entities.LivingOf(e) == nil {
		return nil
	}
	return e
}

// clicked returns the last player who attacked or used an interaction entity, if they are in its dimension.
func (g *Game) clicked(l *tick.Level, e *entity.Entity, how string) *entity.Entity {
	click, _ := g.entities.Save(e).Compound(how)
	if by := l.Ents.ByUUID(noted(click, "player")); by != nil && g.personOf(by) != nil {
		return by
	}
	return nil
}

// reins are the animals that a player steers with a saddle, and what else has to be in a hand.
var reins = map[key.Key]key.Key{
	"minecraft:horse": "", "minecraft:donkey": "", "minecraft:mule": "", "minecraft:skeleton_horse": "", "minecraft:zombie_horse": "",
	"minecraft:camel": "", "minecraft:camel_husk": "", "minecraft:nautilus": "", "minecraft:zombie_nautilus": "",
	"minecraft:pig": "minecraft:carrot_on_a_stick", "minecraft:strider": "minecraft:warped_fungus_on_a_stick",
}

// driver returns who controls a vehicle, which only the first rider can do.
func (g *Game) driver(l *tick.Level, e *entity.Entity) *entity.Entity {
	if len(e.Riders) == 0 {
		return nil
	}
	first := l.Ents.ByID(e.Riders[0])
	if entities.LivingOf(first) == nil {
		return nil
	}
	m, ok := e.Logic.(*entities.Mob)
	if !ok {
		if _, boat := e.Logic.(*entities.Boat); boat && (g.data.Version.Protocol < protocol26_3 || g.personOf(first) != nil) {
			return first
		}
		return nil
	}
	p := g.personOf(first)
	if p == nil {
		if _, mob := first.Logic.(*entities.Mob); mob && !m.Still && !g.data.Tagged("minecraft:entity_type", "minecraft:non_controlling_rider", first.Type) {
			return first
		}
		return nil
	}
	kind := g.data.Entities[e.Type].Key
	stick, steers := reins[kind]
	holds := func(slot int) bool {
		s, _ := gear{g}.Slot(first, slot)
		return !s.Empty() && g.data.Items[s.Item].Key == stick
	}
	switch {
	case kind == "minecraft:happy_ghast":
		steers = !m.Gear[entities.BodyArmor].Empty()
	case !steers || m.Gear[entities.Saddle].Empty() || kind == "minecraft:camel" && m.Baby():
		return nil
	case stick != "":
		steers = holds(command.SlotMainHand) || holds(command.SlotOffHand)
	}
	if !steers {
		return nil
	}
	return first
}

// gear is what entities carry, by the numbers of the commands.
type gear struct{ *Game }

var gearSlots = map[int]uint8{
	command.SlotMainHand: entities.MainHand, command.SlotOffHand: entities.OffHand, command.SlotFeet: entities.Feet, command.SlotLegs: entities.Legs,
	command.SlotChest: entities.Chest, command.SlotHead: entities.Head, command.SlotBody: entities.BodyArmor, command.SlotSaddle: entities.Saddle,
}

// worn are the slots that only take what is made for them. Hands and heads hold everything.
var worn = map[int]string{command.SlotFeet: "feet", command.SlotLegs: "legs", command.SlotChest: "chest", command.SlotBody: "body", command.SlotSaddle: "saddle"}

// singles are the things that are or show one item, and where they keep it.
var singles = map[key.Key]string{
	"minecraft:item": "Item", "minecraft:item_frame": "Item", "minecraft:glow_item_frame": "Item", "minecraft:item_display": "item",
	"minecraft:arrow": "item", "minecraft:spectral_arrow": "item", "minecraft:trident": "item", "minecraft:fireball": "Item", "minecraft:small_fireball": "Item",
}

// pieces are the names that saved data has for what somebody wears.
var pieces = map[int]string{
	command.SlotMainHand: "mainhand", command.SlotOffHand: "offhand", command.SlotHead: "head", command.SlotChest: "chest",
	command.SlotLegs: "legs", command.SlotFeet: "feet", command.SlotBody: "body", command.SlotSaddle: "saddle",
}

// models reports whether something wears things without being alive here.
func (k gear) models(e *entity.Entity) bool {
	return k.kind(e) == "minecraft:mannequin" && entities.LivingOf(e) == nil
}

func (k gear) kind(e *entity.Entity) key.Key { return k.data.Entities[e.Type].Key }

// pack reports whether an animal can carry a chest.
func (k gear) pack(e *entity.Entity) bool {
	return k.entities.Types.Info(e.Type).Is("AbstractChestedHorse")
}

// of finds a slot of a player, of a vehicle with cargo or in the bag of a mob.
func (k gear) of(e *entity.Entity, n int) (hold entities.Hold, i int) {
	p := k.personOf(e)
	switch {
	case p == nil:
		if hold, i = k.entities.Cargo(e), n; hold == nil && n >= command.SlotHorse && k.pack(e) {
			hold, i = k.entities.Bag(e), n-command.SlotHorse
		} else if hold == nil && n >= command.SlotVillager && n < command.SlotCarried && k.trades(e) {
			hold, i = k.entities.Bag(e), n-command.SlotVillager
		}
		if hold != nil && i < hold.Len() {
			return hold, i
		}
	case n < inventory.MainSize:
		return p.screen.Inv, n
	case n == command.SlotMainHand:
		return p.screen.Inv, p.body.Held
	case n == command.SlotOffHand:
		return p.screen.Inv, inventory.Offhand
	case n >= command.SlotFeet && n <= command.SlotHead:
		return p.screen.Inv, inventory.Feet + n - command.SlotFeet
	case n == command.SlotBody:
		return p.screen.Inv, inventory.BodyArmor
	case n == command.SlotSaddle:
		return p.screen.Inv, inventory.Saddle
	case n >= command.SlotEnder && n < command.SlotEnder+enderSlots:
		if ender, ok := p.body.Ender.(*inventory.Inventory); ok {
			return ender, n - command.SlotEnder
		}
	case n >= command.SlotHorse && n < command.SlotHorse+p.screen.Grid().Len():
		return p.screen.Grid(), n - command.SlotHorse
	}
	return nil, 0
}

// trades reports whether commands reach what a mob has picked up.
func (k gear) trades(e *entity.Entity) bool {
	switch k.kind(e) {
	case "minecraft:villager", "minecraft:wandering_trader", "minecraft:pillager":
		return true
	case "minecraft:piglin":
		return k.data.Version.Protocol >= protocol26_1
	}
	return false
}

func (k gear) Slot(e *entity.Entity, n int) (item.Stack, bool) {
	if hold, i := k.of(e, n); hold != nil {
		return hold.Get(i), true
	}
	if p := k.personOf(e); p != nil {
		if n == command.SlotCarried {
			return p.screen.Window().Carried, true
		}
		return item.Stack{}, false
	}
	if name, ok := singles[k.kind(e)]; ok && n == 0 {
		saved, _ := k.entities.Save(e).Compound(name)
		s, _ := k.items.Decode(saved)
		return s, true
	}
	if n == command.SlotCarried && k.pack(e) {
		if chested, _ := k.entities.Save(e).Bool("ChestedHorse"); chested {
			return item.Stack{Item: k.data.ID("minecraft:item", chest), Count: 1}, true
		}
		return item.Stack{}, true
	}
	if name, ok := pieces[n]; ok && k.models(e) {
		outfit, _ := k.entities.Save(e).Compound("equipment")
		saved, _ := outfit.Compound(name)
		s, _ := k.items.Decode(saved)
		return s, true
	}
	slot, ok := gearSlots[n]
	if l := entities.LivingOf(e); l != nil && ok {
		return l.Gear[slot], true
	}
	return item.Stack{}, false
}

func (k gear) SetSlot(e *entity.Entity, n int, s item.Stack) bool {
	if !k.fits(e, n, s) {
		return false
	}
	if hold, i := k.of(e, n); hold != nil {
		hold.Set(i, s)
		return true
	}
	if p := k.personOf(e); p != nil {
		if n == command.SlotCarried {
			p.screen.SetCursor(s)
		}
		return n == command.SlotCarried
	}
	if _, ok := singles[k.kind(e)]; ok && n == 0 {
		return k.setSingle(e, s)
	}
	if n == command.SlotCarried && k.pack(e) {
		return k.setChest(e, s)
	}
	if name, ok := pieces[n]; ok && k.models(e) {
		return k.dressUp(e, name, s)
	}
	slot, ok := gearSlots[n]
	if entities.LivingOf(e) == nil || !ok {
		return false
	}
	k.entities.Wear(e, slot, s)
	return true
}

// fits reports whether a being would wear a stack in a slot. It can always wear nothing.
func (k gear) fits(e *entity.Entity, n int, s item.Stack) bool {
	place, ok := worn[n]
	if !ok || s.Empty() {
		return true
	}
	if k.items.EquipmentSlot(s) != place {
		// A sulfur cube also takes the blocks that it swallows.
		return n == command.SlotBody && k.kind(e) == "minecraft:sulfur_cube" && k.data.Tagged("minecraft:item", "minecraft:sulfur_cube_swallowable", s.Item)
	}
	switch k.kind(e) {
	case "minecraft:armor_stand":
		return n < command.SlotBody
	case "minecraft:nautilus", "minecraft:zombie_nautilus":
		_, tame := k.entities.Save(e).Get("Owner")
		return tame || n < command.SlotBody
	case "minecraft:donkey", "minecraft:mule":
		tame, _ := k.entities.Save(e).Bool("Tame")
		return tame || n != command.SlotSaddle
	}
	return true
}

// setSingle changes the item that something is or shows. Things that fly without one look as usual.
func (k gear) setSingle(e *entity.Entity, s item.Stack) bool {
	name := singles[k.kind(e)]
	switch e.Logic.(type) {
	case *entities.Item:
		return k.entities.SetStack(e, s)
	case *entities.Hanging:
		return k.entities.Show(e, k.entities.Types.Slot("ItemFrame", "DATA_ITEM"), s)
	}
	saved := k.entities.Save(e)
	if saved.Delete(name); !s.Empty() {
		if strings.HasSuffix(string(k.kind(e)), "fireball") {
			s = s.WithCount(1)
		}
		saved.Put(name, k.items.Encode(s))
	}
	return k.entities.Rewrite(e, saved) == nil
}

func (k gear) dressUp(e *entity.Entity, piece string, s item.Stack) bool {
	saved, outfit := k.entities.Save(e), nbt.NewCompound()
	if old, ok := saved.Compound("equipment"); ok {
		outfit = old.Clone()
	}
	if outfit.Delete(piece); !s.Empty() {
		outfit.Put(piece, k.items.Encode(s))
	}
	if saved.Delete("equipment"); outfit.Len() > 0 {
		saved.Put("equipment", outfit)
	}
	return k.entities.Rewrite(e, saved) == nil
}

const chest key.Key = "minecraft:chest"

// setChest straps a chest to an animal, or takes it away with everything in it.
func (k gear) setChest(e *entity.Entity, s item.Stack) bool {
	if !s.Empty() && k.data.Items[s.Item].Key != chest {
		return false
	}
	saved := k.entities.Save(e)
	if bag := k.entities.Bag(e); s.Empty() && bag != nil {
		bag.Retire()
		saved.Delete("Items")
	}
	return k.entities.Rewrite(e, saved.PutBool("ChestedHorse", !s.Empty())) == nil
}

// turnFunctions runs what datapacks do in every tick.
func (g *Game) turnFunctions(*tick.Tick) {
	if len(g.lands) > 0 && g.main().level != nil {
		g.commands.Tick()
	}
}
