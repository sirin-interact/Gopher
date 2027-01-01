package entities

import (
	"cmp"
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// What messages say about deaths.

const (
	highDrop = 5 // blocks from which on a fall is told as one

	designBug = "MCPE-28723"
	bugs      = "https://bugs.mojang.com/browse/"
)

// cling is the block that a being held on to last.
type cling struct {
	at geom.BlockPos
	ok bool
}

// drop is a fall that is over.
type drop struct {
	fallen float64
	clung  cling
	dust   int32
}

// clutches remembers what a being holds on to, until it is on the ground. In water nobody does.
func (s *Entities) clutches(b world.Blocks, l *Living, at geom.Vec3, wet bool) {
	if wet {
		return
	}
	if p := blockAt(at); s.climbable(b, p) != nil {
		l.clung = cling{p, true}
	}
}

// climbable returns what is known of a block that somebody with the feet in it can climb, or nil.
func (s *Entities) climbable(b world.Blocks, p geom.BlockPos) *touch {
	state, _ := b.Get(p)
	if t := &s.touches[s.data.States[state].Block]; t.kind == hold || s.goesOn(b, p, state) {
		return t
	}
	return nil
}

func (s *Entities) property(state registry.State, name string) string {
	return s.value(state, s.data.BlockOf(state).Property(name))
}

// fallsFrom is the word of the messages for what a being falls from, or "".
func (s *Entities) fallsFrom(e *entity.Entity, l *Living) string {
	if !l.clung.ok {
		if l.fluids.Water > 0 {
			return "water"
		}
		return ""
	}
	state, _ := s.roomOf(e).Blocks.Get(l.clung.at) // it may be another block by now
	if t := &s.touches[s.data.States[state].Block]; t.lid && t.kind != hold {
		return "ladder"
	}
	name := strings.TrimSuffix(strings.TrimPrefix(string(s.data.BlockOf(state).Key), "minecraft:"), "_plant")
	switch name {
	case "ladder", "scaffolding", "weeping_vines", "twisting_vines":
		return name
	case "vine":
		return "vines"
	}
	return "other_climbable"
}

// depth is how far a hit tells of a fall, below 0 for all that has nothing to do with one. The void is deeper than any fall.
func (s *Entities) depth(p *Pain) float64 {
	switch {
	case p.Type == s.Damage(belowWorld).Type:
		return math.Inf(1)
	case s.hurtOf(p.Type).fall:
		return float64(p.Fallen)
	}
	return -1
}

// guilty are the things that are to blame themselves when nobody has sent them.
var guilty = []string{"AbstractArrow", "SmallFireball", "LargeFireball", "FallingBlockEntity"}

// causeOf returns who or what is to blame for a hit, or nil.
func (s *Entities) causeOf(src *Source) *entity.Entity {
	if src.By != nil || src.Direct == nil {
		return src.By
	}
	info := s.Types.Info(src.Direct.Type)
	for _, class := range guilty {
		if info.Is(class) {
			return src.Direct
		}
	}
	return nil
}

// foe returns whom a message names when nobody gave the last blow: who hurt e last, or the owner of that wolf, or nil.
func (s *Entities) foe(e *entity.Entity, l *Living) *entity.Entity {
	by := s.AttackerOf(e)
	if b := LivingOf(by); b == nil || b.Dead() && by != e {
		by = s.culprit(e, l)
	}
	if who, ok := Backer(by); ok {
		return cmp.Or(s.inGame(who), by)
	}
	return by
}

func (s *Entities) deathMessage(e *entity.Entity, l *Living, src Source) text.Text {
	src = s.lastBlow(e, l, src)
	h, victim := s.hurtOf(src.Type), s.Titled(e)
	name := "death.attack." + h.message
	switch h.told {
	case "intentional_game_design":
		return translate(name+".message", victim, designed(name+".link"))
	case "fall_variants":
		if m, ok := s.fellMessage(e, l, &src, victim); ok {
			return m
		}
	}
	by := src.By
	if by == nil && src.Type != s.Damage(lightning).Type && src.Type != s.Damage(magic).Type { // nobody hears of flashes and fangs
		by = src.Direct
	}
	if by == nil {
		if by = s.foe(e, l); by != nil {
			return translate(name+".player", victim, s.Titled(by))
		}
		return translate(name, victim)
	}
	if src.By == nil {
		return translate(name, victim, s.Titled(by))
	}
	return s.using(name, victim, by)
}

// fellMessage tells of the deepest fall in a fight, and of the hit before it that is to blame. It returns false for a short fall.
func (s *Entities) fellMessage(e *entity.Entity, l *Living, src *Source, victim text.Text) (text.Text, bool) {
	pains, _, _ := l.Fight(e)
	if len(pains) == 0 {
		return text.Text{}, false
	}
	at, deepest := 0, s.depth(&pains[0])
	for i := range pains {
		if d := s.depth(&pains[i]); d > deepest {
			at, deepest = i, d
		}
	}
	if deepest <= highDrop {
		from := pains[len(pains)-1].from
		return slipped(from, victim), from != ""
	}
	if at > 0 {
		at--
		if before := &pains[at]; s.depth(before) < 0 {
			by, last := before.cause, s.causeOf(src)
			if by != nil {
				by = cmp.Or(s.roomOf(e).ents.ByID(by.ID), by) // a command may have made it anew
			}
			switch {
			case by != nil && by != last:
				return s.using("death.fell.assist", victim, by), true
			case last != nil:
				return s.using("death.fell.finish", victim, last), true
			}
			return translate("death.fell.killer", victim), true
		}
	}
	return slipped(pains[at].from, victim), true
}

func slipped(from string, victim text.Text) text.Text {
	return translate("death.fell.accident."+cmp.Or(from, "generic"), victim)
}

// designed is the note about beds and respawn anchors, with its link.
func designed(name string) text.Text {
	c := translate("chat.square_brackets", translate(name)).Value.(*nbt.Compound)
	c.Put("click_event", nbt.NewCompound().Put("action", "open_url").Put("url", bugs+designBug))
	return text.Text{Value: c.Put("hover_event", nbt.NewCompound().Put("action", "show_text").Put("value", designBug))}
}

// using names who is to blame, and also what it holds when that has a name of its own.
func (s *Entities) using(name string, victim text.Text, by *entity.Entity) text.Text {
	if tool := held(by); LivingOf(by) != nil && tool.Count > 0 {
		if title := s.part(tool, namePart); title != nil {
			return translate(name+".item", victim, s.Titled(by), s.label(tool, title))
		}
	}
	return translate(name, victim, s.Titled(by))
}

var (
	rarityColors = map[string]string{"uncommon": "yellow", "rare": "aqua", "epic": "light_purple"}
	// enchantedRarity is what enchantments make of the others.
	enchantedRarity = map[string]string{"uncommon": "rare", "rare": "epic", "epic": "epic"}
)

// label is the name that somebody gave an item, in brackets and with what the client shows about the item.
func (s *Entities) label(st item.Stack, title any) text.Text {
	name := command.Join(text.Text{Value: title})
	name.Value.(*nbt.Compound).PutBool("italic", true)
	rarity, _ := s.part(st, rarityPart).(string)
	if s.isEnchanted(st) {
		rarity = cmp.Or(enchantedRarity[rarity], "rare")
	}
	about := s.env.Items.Encode(st).Copy().Put("action", "show_item")
	c := translate("chat.square_brackets", name).Value.(*nbt.Compound)
	return text.Text{Value: c.Put("color", cmp.Or(rarityColors[rarity], "white")).Put("hover_event", about)}
}

func (s *Entities) isEnchanted(st item.Stack) bool {
	data, _ := s.component(st, "minecraft:enchantments")
	list, ok := data.(interface{ Len() int })
	return ok && list.Len() > 0
}

// pointed adds what the client shows when the mouse is over the name of something that is no player.
func (s *Entities) pointed(e *entity.Entity, shown, name text.Text) text.Text {
	var c *nbt.Compound
	switch v := shown.Value.(type) {
	case *nbt.Compound:
		c = v.Copy()
	case string:
		c = nbt.NewCompound().Put("text", v)
	default:
		c = command.Join(shown).Value.(*nbt.Compound)
	}
	about := nbt.NewCompound().Put("action", "show_entity").Put("id", string(s.Types.Info(e.Type).Key)).Put("uuid", uuidInts(e.UUID)).Put("name", name.Value)
	return text.Text{Value: c.Put("insertion", e.UUID.String()).Put("hover_event", about)}
}
