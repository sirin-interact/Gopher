package game

import (
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// sky is the weather of a dimension.
type sky struct {
	open                 bool // there is weather
	clear, rain, thunder int32
	raining, thundering  bool
	wet, dark            float32 // how far rain and thunder have come, from 0 to 1
	darkness             uint8   // of night and weather
}

// Ticks that weather lasts: at least the first number, less than the sum.
var (
	dry          = [2]int32{12000, 168001}
	rainy        = [2]int32{12000, 12001}
	stormy       = [2]int32{3600, 12001}
	calm         = [2]int32{12000, 168001}
	weatherSpeed = float32(0.01) // per tick
)

func (s *sky) load(c *nbt.Compound) {
	s.clear, _ = c.Int32("clear_weather_time")
	s.rain, _ = c.Int32("rain_time")
	s.thunder, _ = c.Int32("thunder_time")
	s.raining, _ = c.Bool("raining")
	s.thundering, _ = c.Bool("thundering")
	if s.raining {
		s.wet = 1
		if s.thundering {
			s.dark = 1
		}
	}
}

func (s *sky) save() *nbt.Compound {
	return nbt.NewCompound().Put("clear_weather_time", s.clear).Put("rain_time", s.rain).Put("thunder_time", s.thunder).
		PutBool("raining", s.raining).PutBool("thundering", s.thundering)
}

func (s *sky) messages(dst []out.Message) []out.Message {
	if s.wet <= 0 {
		return dst
	}
	return append(dst, &out.Event{Code: eventRain}, &out.Event{Code: eventRainLevel, Value: s.wet}, &out.Event{Code: eventThunderLevel, Value: s.dark})
}

// next counts a kind of weather down and turns it around at the end.
func next(left *int32, on *bool, while, until [2]int32, random *rand.Rand) {
	switch {
	case *left > 0:
		if *left--; *left == 0 {
			*on = !*on
		}
	case *on:
		*left = while[0] + random.Int32N(while[1])
	default:
		*left = until[0] + random.Int32N(until[1])
	}
}

func (s *sky) turn(random *rand.Rand) {
	if s.clear > 0 {
		s.clear--
		s.raining, s.thundering, s.rain, s.thunder = false, false, 1, 1 // so a thunderstorm follows
		return
	}
	next(&s.thunder, &s.thundering, stormy, calm, random)
	next(&s.rain, &s.raining, rainy, dry, random)
}

func towards(level float32, on bool) float32 {
	if on {
		return min(level+weatherSpeed, 1)
	}
	return max(level-weatherSpeed, 0)
}

func (g *Game) turnWeather(l *land) {
	s := &l.sky
	if (rules{g}).on(l.level, "minecraft:advance_weather") {
		was := *s
		s.turn(g.rand)
		g.askWeather(l, &was, "NATURAL")
	}
	wet, dark := s.wet, s.dark
	s.wet, s.dark = towards(wet, s.raining), towards(dark, s.thundering)
	s.darkness = darknessAt(heavens{g}.DayTime(l.level), s.wet, s.dark)
	switch {
	case wet == 0 && s.wet > 0:
		g.publisher.Everywhere(l.level, &out.Event{Code: eventRain})
	case wet > 0 && s.wet == 0:
		g.publisher.Everywhere(l.level, &out.Event{Code: eventNoRain})
	}
	if wet != s.wet {
		g.publisher.Everywhere(l.level, &out.Event{Code: eventRainLevel, Value: s.wet})
	}
	if dark != s.dark {
		g.publisher.Everywhere(l.level, &out.Event{Code: eventThunderLevel, Value: s.dark})
	}
	if wet != s.wet || dark != s.dark {
		g.drawCurtains(g.drawWeather)
	}
}

// askWeather takes back what plugins do not want of a change that has just been made.
func (g *Game) askWeather(l *land, was *sky, cause string) {
	s := &l.sky
	if g.api == nil || l.level == nil {
		return
	}
	if on := s.raining; on != was.raining && !g.api.Raining(l.level, false, on, cause) && s.raining == on {
		s.raining, s.clear = was.raining, was.clear
	}
	if on := s.thundering; on != was.thundering && !g.api.Raining(l.level, true, on, cause) && s.thundering == on {
		s.thundering, s.clear = was.thundering, was.clear
	}
}

type weather struct{ *Game }

func (w weather) SetWeather(l *tick.Level, to cmds.Sky, ticks int32) {
	at := w.land(l)
	if !at.sky.open {
		at = w.main()
	}
	s, was := &at.sky, at.sky
	defer func() { w.askWeather(at, &was, "COMMAND") }()
	s.clear, s.rain, s.thunder = 0, ticks, ticks
	s.raining, s.thundering = to != cmds.Clear, to == cmds.Thunder
	if to == cmds.Clear {
		s.clear, s.rain, s.thunder = ticks, 0, 0
	}
}
