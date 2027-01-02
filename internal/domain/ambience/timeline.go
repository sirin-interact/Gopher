package ambience

import (
	"encoding/json"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

// track is what a timeline makes of an attribute.
type track struct {
	clock  key.Key
	period int64 // 0 for one that does not begin again
	ease   func(float64) float64
	frames []frame // by their ticks, at least one
}

type frame struct {
	ticks int64
	change
}

func (a *trait) readTrack(said json.RawMessage) (t track, ok bool) {
	var x struct {
		Ease      any
		Modifier  string
		Keyframes []struct {
			Ticks int64
			Value any
		}
	}
	if json.Unmarshal(said, &x) != nil {
		return t, false
	}
	if x.Modifier == "" {
		x.Modifier = "override"
	}
	for _, k := range x.Keyframes {
		t.frames = append(t.frames, frame{k.Ticks, a.changeOf(x.Modifier, k.Value)})
	}
	slices.SortStableFunc(t.frames, func(a, b frame) int { return int(a.ticks - b.ticks) })
	if a.smooth {
		t.ease = easing(x.Ease)
	}
	return t, len(t.frames) > 0
}

func (t *track) on(v value, now int64) value {
	c := t.now(now)
	return c.on(v)
}

// reached returns the time in the period and the last keyframe before it, or -1.
func (t *track) reached(now int64) (int64, int) {
	if t.period > 0 {
		now = (now%t.period + t.period) % t.period
	}
	at := -1
	for at+1 < len(t.frames) && t.frames[at+1].ticks <= now {
		at++
	}
	return now, at
}

// now returns what holds at a time. Before the first keyframe that is the last one of the period before, or the first one if there is none.
func (t *track) now(now int64) change {
	last := len(t.frames) - 1
	now, at := t.reached(now)
	next, wait := at+1, int64(0)
	switch {
	case t.period > 0 && at < 0:
		at, now = last, now+t.period
		wait = t.period
	case t.period > 0 && at == last:
		next, wait = 0, t.period
	case at < 0:
		return t.frames[0].change
	case at == last:
		return t.frames[last].change
	}
	a, b := &t.frames[at], &t.frames[next]
	if t.ease == nil || a.with.kind != numeric || b.with.kind != numeric {
		return a.change
	}
	long := b.ticks + wait - a.ticks
	if long <= 0 {
		return a.change
	}
	c, share := a.change, t.ease(float64(now-a.ticks)/float64(long))
	c.with.number, c.share = mixed(a.with.number, b.with.number, share), mixed(a.share, b.share, share)
	return c
}

// easing returns how a value goes from one keyframe to the next, or nil if it jumps.
func easing(said any) func(float64) float64 {
	if m, ok := said.(map[string]any); ok {
		list, _ := m["cubic_bezier"].([]any)
		var p [4]float64
		for i := range min(len(list), len(p)) {
			p[i], _ = list[i].(float64)
		}
		return bezier(p[0], p[1], p[2], p[3])
	}
	name, _ := said.(string)
	name = strings.TrimPrefix(name, "minecraft:")
	if name == "constant" {
		return nil
	}
	if kind, ok := strings.CutPrefix(name, "in_out_"); ok && out[kind] != nil {
		half := out[kind]
		if own := both[kind]; own != nil {
			half = own
		}
		return func(x float64) float64 {
			if x < 0.5 {
				return (1 - half(1-2*x)) / 2
			}
			return (1 + half(2*x-1)) / 2
		}
	}
	if kind, ok := strings.CutPrefix(name, "in_"); ok && out[kind] != nil {
		return func(x float64) float64 { return 1 - out[kind](1-x) }
	}
	if kind, ok := strings.CutPrefix(name, "out_"); ok && out[kind] != nil {
		return out[kind]
	}
	return func(x float64) float64 { return x }
}

func powered(n float64) func(float64) float64 {
	return func(x float64) float64 { return 1 - math.Pow(1-x, n) }
}

func pulled(back float64) func(float64) float64 {
	return func(x float64) float64 { return 1 + (back+1)*math.Pow(x-1, 3) + back*math.Pow(x-1, 2) }
}

func swung(turn, from float64) func(float64) float64 {
	return func(x float64) float64 {
		if x == 0 || x == 1 {
			return x
		}
		return math.Pow(2, -10*x)*math.Sin((10*x-from)*2*math.Pi/turn) + 1
	}
}

const pull = 1.70158

var out = map[string]func(float64) float64{
	"back": pulled(pull), "elastic": swung(3, 0.75), "quad": powered(2), "cubic": powered(3), "quart": powered(4), "quint": powered(5),
	"circ": func(x float64) float64 { return math.Sqrt(1 - (x-1)*(x-1)) },
	"sine": func(x float64) float64 { return math.Sin(x * math.Pi / 2) },
	"expo": func(x float64) float64 {
		if x == 1 {
			return 1
		}
		return 1 - math.Pow(2, -10*x)
	},
	"bounce": func(x float64) float64 {
		const wide, steep = 2.75, 7.5625
		switch {
		case x < 1/wide:
			return steep * x * x
		case x < 2/wide:
			x -= 1.5 / wide
			return steep*x*x + 0.75
		case x < 2.5/wide:
			x -= 2.25 / wide
			return steep*x*x + 0.9375
		}
		x -= 2.625 / wide
		return steep*x*x + 0.984375
	},
}

// both are those whose halves are not the whole ones made smaller when they ease in and out.
var both = map[string]func(float64) float64{"back": pulled(pull * 1.525), "elastic": swung(4.5, 1.125)}

// bezier returns the curve from (0, 0) to (1, 1) with two control points.
func bezier(x1, y1, x2, y2 float64) func(float64) float64 {
	along := func(a, b, t float64) float64 {
		return 3*a*t*(1-t)*(1-t) + 3*b*t*t*(1-t) + t*t*t
	}
	return func(x float64) float64 {
		low, high := 0.0, 1.0
		for range 40 {
			if middle := (low + high) / 2; along(x1, x2, middle) < x {
				low = middle
			} else {
				high = middle
			}
		}
		return along(y1, y2, (low+high)/2)
	}
}
