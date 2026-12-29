package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	noteEvery  = 20 // ticks
	noteColors = 4  // of the 24 that notes have
)

// Jukebox is the machine of a jukebox.
type Jukebox interface {
	Machine
	// Song is None while it is silent.
	Song() registry.ID
}

// song returns what a jukebox plays, or None.
func (d *Storage) song() registry.ID {
	if d != nil {
		if m, ok := d.Machine.(Jukebox); ok {
			return m.Song()
		}
	}
	return registry.None
}

func useJukeboxWith(l *level, p pos, _ state, c *Click) result {
	if d := l.peek(p); d == nil || d.Machine == nil || !l.stow(c, d.Machine.Reach(geom.Up)) {
		return passed
	}
	l.b.env.Count.Once(c.By.Body(), "minecraft:play_record")
	return done
}

func useJukebox(l *level, p pos, _ state, c *Click) result {
	d := l.peek(p)
	if d == nil || isEmpty(d.Inventory) || c.By.Spectator() {
		return passed
	}
	l.toss(block.Next(p, geom.Up), d.Inventory.Take(0, 1))
	return done
}

func runJukebox(l *level, p pos, s state, e blockEntity) {
	if l.work(p, s, e).Power {
		l.around(p, l.b.table.Block(s), noFace)
	}
	if l.world.Time%noteEvery == 0 && jukeboxPower(l, p, s, noFace) > 0 {
		above := block.Middle(p)
		above.Y += 0.7
		l.smoke(above, "note", 0, float32(l.b.rand.IntN(noteColors))/24, 1) // with a count of 0 the spread is the color
	}
}

func jukeboxPower(l *level, p pos, _ state, _ face) int {
	if l.peek(p).song() != registry.None {
		return fullPower
	}
	return 0
}

// songChanged lets others know that a jukebox got new data. before is the song it played with the old, or None.
func (l *level) songChanged(p pos, before registry.ID) {
	d := l.peek(p)
	now := d.song()
	if now == before {
		return
	}
	if before != registry.None {
		l.happen(p, "SOUND_STOP_JUKEBOX_SONG", 0, 0)
	}
	if now == registry.None || before == registry.None {
		l.around(p, l.b.table.Block(l.get(p)), noFace)
	} else {
		d.Inventory.Set(0, d.Inventory.Get(0)) // the next tick begins the song from the start
	}
}
