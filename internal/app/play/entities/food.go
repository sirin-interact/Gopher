package entities

import (
	"cmp"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Food is how well a player is fed.
type Food struct {
	Level                  int32
	Saturation, Exhaustion float32
	timer                  int32

	Quick, Slow, Starve int32 // ticks between two points of health, 0 for the usual
}

const (
	fullFood       = 20
	mostExhaustion = 40
	hungerStep     = 4 // exhaustion that costs one point
	healLevel      = 18
	healTicks      = 80
	quickHealTicks = 10
	healCost       = 6
	starveSafe     = 10 // health that starving leaves in easy difficulty
	peacefulHeal   = 20
	peacefulFeed   = 10
	jumpCost       = float32(0.05)
	sprintJumpCost = float32(0.2)
	sprintCost     = float32(0.1) // per block
	swimCost       = float32(0.01)

	regeneration key.Key = "minecraft:natural_health_regeneration"
)

var fed = Food{Level: fullFood, Saturation: 5}

func (f *Food) save(c *nbt.Compound) {
	c.Put("foodLevel", f.Level).Put("foodSaturationLevel", f.Saturation).Put("foodExhaustionLevel", f.Exhaustion).Put("foodTickTimer", f.timer)
}

func (f *Food) load(c *nbt.Compound) {
	f.Level, f.timer = min(max(number(c, "foodLevel", fed.Level), 0), fullFood), number(c, "foodTickTimer", 0)
	f.Saturation = float32(decimal(c, "foodSaturationLevel", float64(fed.Saturation)))
	f.Exhaustion = float32(decimal(c, "foodExhaustionLevel", 0))
}

// Tire makes a player hungrier, unless it is invulnerable. Plugins hear also of walks, which cost nothing.
func (s *Entities) Tire(p *Player, exhaustion float32, why Effort) {
	if !p.Abilities.Invulnerable && (exhaustion != 0 || (why == Walking || why == Crouching) && s.env.Listener.Tires()) {
		p.exhaust(s.env.Listener.Tiring(p, why, exhaustion))
	}
}

func (p *Player) exhaust(points float32) {
	if !p.Abilities.Invulnerable {
		p.Food.Exhaustion = min(p.Food.Exhaustion+points, mostExhaustion)
	}
}

// SetFood changes the food level. It returns false when a plugin refuses.
func (s *Entities) SetFood(p *Player, level int32) bool {
	if level = min(max(level, 0), fullFood); level == p.Food.Level {
		return true
	}
	if !s.env.Listener.FoodChanging(p, &level) {
		return false
	}
	p.Food.Level = min(max(level, 0), fullFood)
	return true
}

// Feed is what a meal does. Listeners hear of all that it gives, even if less has room.
func (s *Entities) Feed(p *Player, points int32, saturation float32) {
	if level := p.Food.Level + points; s.env.Listener.FoodChanging(p, &level) {
		p.Food.Level = min(max(level, 0), fullFood)
		p.Food.Saturation = min(max(p.Food.Saturation+saturation, 0), float32(p.Food.Level))
	}
}

// digestion returns how many ticks pass until food heals or the lack of it hurts, 0 when neither happens, and whether it heals quickly.
func (s *Entities) digestion(p *Player, regenerates bool) (wait int32, quick bool) {
	f, hurt := &p.Food, p.Health > 0 && p.Health < float32(p.Value(s.known.maxHealth))
	switch {
	case regenerates && hurt && f.Saturation > 0 && f.Level >= fullFood:
		return cmp.Or(f.Quick, quickHealTicks), true
	case regenerates && hurt && f.Level >= healLevel:
		return cmp.Or(f.Slow, healTicks), false
	case f.Level <= 0:
		return cmp.Or(f.Starve, healTicks), false
	}
	return 0, false
}

func (s *Entities) digest(r *room, p *Player) {
	f, difficulty := &p.Food, s.env.Rules.Difficulty(r.Level)
	regenerates := s.rule(r.Level, regeneration)
	if difficulty == peaceful && regenerates {
		if p.Age%peacefulHeal == 0 {
			s.Heal(p.Entity, 1, Peaceful)
			f.Saturation = min(f.Saturation+1, fullFood)
		}
		if p.Age%peacefulFeed == 0 && f.Level < fullFood {
			s.SetFood(p, f.Level+1)
		}
	}
	if f.Exhaustion > hungerStep {
		f.Exhaustion -= hungerStep
		if f.Saturation > 0 {
			f.Saturation = max(f.Saturation-1, 0)
		} else if difficulty != peaceful {
			s.SetFood(p, f.Level-1)
		}
	}
	wait, quick := s.digestion(p, regenerates)
	if wait == 0 {
		f.timer = 0
		return
	}
	if f.timer++; f.timer < wait {
		return
	}
	f.timer = 0
	switch {
	case quick:
		spent := min(f.Saturation, healCost)
		s.Heal(p.Entity, spent/healCost, Satiated)
		s.Tire(p, spent, Recovering)
	case f.Level > 0:
		s.Heal(p.Entity, 1, Satiated)
		s.Tire(p, r.set.Hunger.Heal, Recovering)
	case p.Health > starveSafe || difficulty == hard || p.Health > 1 && difficulty == normal:
		s.Hurt(p.Entity, s.Damage(starving), 1)
	}
}
