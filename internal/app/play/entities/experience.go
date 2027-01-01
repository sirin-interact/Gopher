package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Experience is what a player has learned. Progress goes from 0 to 1.
type Experience struct {
	Level, Total int32
	Progress     float32
	Seed         int32 // of the offers in enchanting tables, 0 for who is here for the first time
}

const (
	deathPoints    = 7 // per level
	mostDeathXP    = 100
	jubilee        = 5 // levels between two sounds
	jubileePause   = 100
	loudestJubilee = 30
)

func (x *Experience) save(c *nbt.Compound) {
	c.Put("XpLevel", x.Level).Put("XpP", x.Progress).Put("XpTotal", x.Total).Put("XpSeed", x.Seed)
}

func (x *Experience) load(c *nbt.Compound) {
	x.Level, x.Total = max(number(c, "XpLevel", 0), 0), max(number(c, "XpTotal", 0), 0)
	x.Progress = float32(min(max(decimal(c, "XpP", 0), 0), 1))
	x.Seed, _ = c.Int32("XpSeed")
}

// Needed returns how many points lead to the next level.
func (x *Experience) Needed() int32 {
	switch level := int64(x.Level); {
	case level >= 30:
		return saturate(112 + (level-30)*9)
	case level >= 15:
		return int32(37 + (level-15)*5)
	default:
		return int32(7 + level*2)
	}
}

// Points returns how many points of the current level are there.
func (x *Experience) Points() int32 {
	return int32(math.Floor(float64(x.Progress * float32(x.Needed()))))
}

// AddExperience gives points to a player, or takes them when n is negative.
func (s *Entities) AddExperience(p *Player, n int32) {
	x := &p.XP
	p.Score = saturate(int64(p.Score) + int64(n))
	p.SetInt(s.known.score, p.Score)
	x.Progress += float32(n) / float32(x.Needed())
	x.Total = max(saturate(int64(x.Total)+int64(n)), 0)
	for x.Progress < 0 {
		left := x.Progress * float32(x.Needed())
		if x.Level <= 0 {
			s.AddLevels(p, -1)
			x.Progress = 0
			break
		}
		s.AddLevels(p, -1)
		x.Progress = 1 + left/float32(x.Needed())
	}
	for x.Progress >= 1 {
		left := (x.Progress - 1) * float32(x.Needed())
		if x.Level == math.MaxInt32 {
			x.Progress = 0
			break
		}
		s.AddLevels(p, 1)
		x.Progress = left / float32(x.Needed())
	}
}

// AddLevels raises or lowers the level. Below zero everything is lost.
func (s *Entities) AddLevels(p *Player, n int32) {
	x := &p.XP
	if x.Level = saturate(int64(x.Level) + int64(n)); x.Level < 0 {
		x.Level, x.Progress, x.Total = 0, 0, 0
	}
	if n > 0 && x.Level%jubilee == 0 && p.level+jubileePause < p.Age {
		p.level = p.Age
		s.play(p.Entity, "minecraft:entity.player.levelup", min(float32(x.Level)/loudestJubilee, 1)*0.75, 1, true)
	}
}

// SetExperience sets the level and the points of it, which never complete the level.
func (s *Entities) SetExperience(p *Player, level, points int32) {
	p.XP.Level = max(level, 0)
	needed := float32(p.XP.Needed())
	p.XP.Progress = min(max(float32(points)/needed, 0), (needed-1)/needed)
}

func saturate(v int64) int32 { return int32(min(max(v, math.MinInt32), math.MaxInt32)) }
