package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Experience is what a player has learned. Progress goes from 0 to 1.
type Experience struct {
	Level, Total int32
	Progress     float32
	Seed         int32 // of the offers in enchanting tables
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
	x.Level, _ = c.Int32("XpLevel")
	x.Total, _ = c.Int32("XpTotal")
	progress, _ := c.Float64("XpP")
	x.Progress = float32(progress)
	if seed, _ := c.Int32("XpSeed"); seed != 0 {
		x.Seed = seed
	}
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

// SetExperience sets the level and the points of it.
func (s *Entities) SetExperience(p *Player, level, points int32) {
	p.XP.Level = max(level, 0)
	p.XP.Progress = min(max(float32(points)/float32(p.XP.Needed()), 0), 1)
}

func saturate(v int64) int32 { return int32(min(max(v, math.MinInt32), math.MaxInt32)) }
