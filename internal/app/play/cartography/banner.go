package cartography

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

func canonical(name string) string {
	if strings.IndexByte(name, ':') < 0 {
		return "minecraft:" + name
	}
	return name
}

// Banner returns the mark of the banner at a place.
func (a *Atlas) Banner(l *tick.Level, at geom.BlockPos) (chart.Banner, bool) {
	c := l.Blocks.Column(at.Chunk())
	if c == nil {
		return chart.Banner{}, false
	}
	b := &a.opt.Data.Blocks[a.opt.Data.States[c.Get(at.X, at.Y, at.Z)].Block]
	if b.Class != "BannerBlock" && b.Class != "WallBannerBlock" {
		return chart.Banner{}, false
	}
	color := strings.TrimPrefix(string(b.Key), "minecraft:")
	color = strings.TrimSuffix(strings.TrimSuffix(color, "_banner"), "_wall")
	mark := chart.Banner{At: at, Color: color}
	if e := c.Entity(at); e != nil {
		mark.Name, _ = e.Extra.Get("CustomName")
	}
	return mark, true
}

// MarkBanner puts the banner at a place on the map of an item, or takes it away. on tells whether there is a banner and a map at all, done
// whether the map has changed.
func (a *Atlas) MarkBanner(st item.Stack, l *tick.Level, at geom.BlockPos) (on, done bool) {
	banner, ok := a.Banner(l, at)
	if !ok {
		return false, false
	}
	m := a.Of(st)
	if m == nil {
		return false, false
	}
	if done = m.SetBanner(banner); done {
		a.sheets[m.ID].stale = true
	}
	return true, done
}
