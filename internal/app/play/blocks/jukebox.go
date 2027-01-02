package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const noteColors = 4 // of the 24 that notes have

// Jukebox is the machine of a jukebox.
type Jukebox interface {
	Machine
	// Song is None while it is silent.
	Song() registry.ID
	// Beat tells whether a note rises after a tick.
	Beat() bool
	// Waiting tells whether the next tick has use for a playlist. Queue names one, or nil.
	Waiting() bool
	Queue(Inventory)
	// Next returns the slot of a playlist that has the next record, or -1.
	Next(Inventory) int
	// Changed starts or ends the song when there is another record or none any more. ok is false when there is not.
	Changed() (work Work, ok bool)
}

// jukebox returns the machine of a jukebox, or nil.
func (d *Storage) jukebox() Jukebox {
	if d == nil {
		return nil
	}
	m, _ := d.Machine.(Jukebox)
	return m
}

// song returns what a jukebox plays, or None.
func (d *Storage) song() registry.ID {
	if m := d.jukebox(); m != nil {
		return m.Song()
	}
	return registry.None
}

// Plays reports whether a jukebox plays a song.
func (b *Blocks) Plays(l *tick.Level, at geom.BlockPos) bool {
	return b.of(l).peek(at).song() != registry.None
}

func useJukeboxWith(l *level, p pos, _ state, c *Click) result {
	if d := l.peek(p); d == nil || d.Machine == nil || !l.stow(c, d.Machine.Reach(geom.Up)) {
		return passed
	}
	l.b.env.Count.Once(c.By.Body(), "minecraft:play_record")
	return done
}

func useJukebox(l *level, p pos, s state, c *Click) result {
	d := l.peek(p)
	if d == nil || isEmpty(d.Inventory) || c.By.Spectator() {
		return passed
	}
	l.throwRecord(p, s, d.Inventory.Take(0, d.Inventory.Get(0).Count))
	return done
}

func spillJukebox(l *level, p pos, s state, e blockEntity) {
	if d, _ := e.Data.(*Storage); d.song() != registry.None {
		l.happen(p, "SOUND_STOP_JUKEBOX_SONG", 0, 0) // as when somebody takes the record. Another one follows for the block
	}
	l.clear(p, e, func(record item.Stack) { l.throwRecord(p, s, record) })
}

func (l *level) throwRecord(p pos, s state, record item.Stack) {
	at := l.aboveJukebox(p, s)
	if r := l.b.rand; !l.b.table.Is(s, block.PlaylistMode) {
		at.X, at.Y, at.Z = at.X+r.Float64()*0.7-0.35, at.Y-0.19, at.Z+r.Float64()*0.7-0.35
	}
	l.throw(at, record)
}

// aboveJukebox is where notes and records come out, above the chest with the playlist.
func (l *level) aboveJukebox(p pos, s state) geom.Vec3 {
	at := block.Middle(p)
	if at.Y += 0.7; l.b.table.Is(s, block.PlaylistMode) {
		at.Y++
	}
	return at
}

func runJukebox(l *level, p pos, s state, e blockEntity) {
	d, _ := e.Data.(*Storage)
	m := d.jukebox()
	if m == nil {
		return
	}
	playlist := l.b.table.Is(s, block.PlaylistMode)
	if playlist && m.Waiting() {
		if above := l.storageAt(block.Next(p, geom.Up)); above != nil && l.advances(p, s, d, above, m.Next(above.Inventory)) {
			if m.Song() != registry.None {
				l.happen(p, "SOUND_STOP_JUKEBOX_SONG", 0, 0)
			}
			m.Queue(above.Inventory)
		}
	}
	l.play(p, s, d, m.Tick())
	if m.Queue(nil); m.Beat() {
		color := float32(l.b.rand.IntN(noteColors)) / 24
		l.particles(l.aboveJukebox(p, s), "note", 0, [3]float32{color}, 1) // with a count of 0 the first spread is the color
		l.b.env.Beings.HearMusic(l.Level, p)
	}
	if !playlist && m.Song() == registry.None {
		l.waitForChange()
	}
}

// storedRecord lets a song begin or end as soon as somebody puts a record in or takes it out.
// The next one of a playlist comes with the tick, because whoever took this one may still be at work.
func storedRecord(l *level, p pos, s state, _ int) { l.changesSong(p, s) }

func (l *level) changesSong(p pos, s state) bool {
	d := l.peek(p)
	m := d.jukebox()
	if m == nil {
		return false
	}
	work, ok := m.Changed()
	if !ok {
		return false
	}
	defer l.b.acting(nil, p)() // sculk does not feel who it was
	d.fired = true
	turns := l.b.table.Is(s, block.HasRecord) != (m.Working() != 0)
	if l.play(p, s, d, work); turns { // whoever hears of it may take the record out again, which ends a song that has begun
		l.noiseAt(noise.BlockChange, p, nil, s)
	}
	return true
}

// advances asks the listener whether a jukebox may trade its record for the one in a slot of the container above.
func (l *level) advances(p pos, s state, d, above *Storage, slot int) bool {
	if slot < 0 {
		return true
	}
	up, next, now := block.Next(p, geom.Up), above.Inventory.Get(slot), d.Inventory.Get(0)
	return l.b.env.Listener.Advancing(l.place(p, s), l.place(up, l.get(up)), slot, next, now) &&
		l.get(p) == s && l.peek(p) == d && l.peek(up) == above && item.Equal(above.Inventory.Get(slot), next) && item.Equal(d.Inventory.Get(0), now)
}

// play lets others hear and see what a jukebox did.
func (l *level) play(p pos, s state, d *Storage, work Work) {
	if l.showWork(p, s, d, work); work.Event != "" && d.song() != registry.None {
		l.b.env.Beings.HearSong(l.Level, p)
	}
	if work.Power {
		l.around(p, l.b.table.Block(s), noFace)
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
	if now != before && before != registry.None {
		l.happen(p, "SOUND_STOP_JUKEBOX_SONG", 0, 0)
	}
	if l.changesSong(p, l.get(p)) || now == before { // a song that has not begun yet does so at once
		return
	}
	if now == registry.None || before == registry.None {
		l.around(p, l.b.table.Block(l.get(p)), noFace)
	} else {
		d.Inventory.Set(0, d.Inventory.Get(0)) // which begins the song from the start
	}
}

func placeJukebox(l *level, c *placing, s state) (state, bool) { return l.withPlaylist(c.at, s), true }

func shapeJukebox(l *level, p pos, s state, _ face, _ state) state { return l.withPlaylist(p, s) }

// updateJukebox finds a chest that was there before jukeboxes had playlists, as soon as anything around changes.
func updateJukebox(l *level, p pos, s state, _ registry.ID, _ bool) {
	l.set(p, l.withPlaylist(p, s), 0)
}

// withPlaylist gives a jukebox a playlist if there is a single chest above.
func (l *level) withPlaylist(p pos, s state) state {
	t, up := l.b.table, block.Next(p, geom.Up)
	above := l.get(up)
	tagged := l.b.data.Tagged("minecraft:block", "minecraft:jukebox_containers", t.Block(above))
	return t.Put(s, block.PlaylistMode, tagged && l.peek(up) != nil && t.Get(above, block.Type) == block.ChestSingle)
}
