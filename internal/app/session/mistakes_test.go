package session

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// lenient lets players go where they cannot.
type lenient struct {
	NoEvents
	heard  []string
	allows bool
	quiet  bool
}

func (l *lenient) Failing(_ *Player, to geom.Vec3, x *Mistake) bool {
	l.heard = append(l.heard, fmt.Sprintf("%d to %v %v", x.Why, to.X, x.Warns))
	x.Warns = x.Warns && !l.quiet
	return l.allows
}

func (l *lenient) Adjusting(p *Player, next in.Settings) {
	l.heard = append(l.heard, fmt.Sprintf("%s after %s", next.Locale, p.Settings().Locale))
}

func TestPluginsForgiveMoves(t *testing.T) {
	l := &lenient{quiet: true}
	r := newRig(t, func(o *Options) { o.Events = l })
	c := r.ready("Steve")
	c.moveTo(60, 64, 8)
	r.step()
	if want := []string{"1 to 60 true"}; !slices.Equal(l.heard, want) || r.log.count("Steve moved too quickly!") != 0 {
		t.Errorf("heard %q, want %q", l.heard, want)
	}
	if c.pos().X != 8 {
		t.Errorf("at %v", c.pos())
	}
	r = newRig(t, func(o *Options) { o.Events = &lenient{allows: true} })
	c = r.ready("Steve")
	c.moveTo(40, 64, 8)
	r.step()
	if c.pos().X != 40 || r.log.count("Steve moved too quickly!") != 1 {
		t.Errorf("at %v after a move that was forgiven", c.pos())
	}
}

func TestPluginsHearOfSettings(t *testing.T) {
	l := &lenient{}
	r := newRig(t, func(o *Options) { o.Events = l })
	c := r.ready("Steve")
	now := c.Settings()
	was := now.Locale
	now.Locale = "xx_yy"
	c.push(now, now)
	r.step()
	if want := []string{"xx_yy after " + was}; !slices.Equal(l.heard, want) {
		t.Errorf("heard %q, want %q", l.heard, want)
	}
}
