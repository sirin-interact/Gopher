package container

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	songRegistry   = "minecraft:jukebox_song"
	ticksPerSecond = 20
	songPause      = 20 // ticks between the end of a song and that of its signal
	playedTicks    = "ticks_since_song_started"
)

// Jukebox is the state of one jukebox. It has no window.
type Jukebox struct {
	Slots *inventory.Inventory

	items  *item.Catalog
	rev    uint64      // of the slots that the rest holds for
	song   registry.ID // None while it is silent
	ticks  int64       // of the song so far
	length int64
	reach  []inventory.Slot
}

func NewJukebox(c *item.Catalog) *Jukebox {
	j := &Jukebox{Slots: inventory.New(c, 1), items: c, song: registry.None}
	j.Slots.Limit(1)
	j.reach = []inventory.Slot{{
		Inv:    j.Slots,
		Accept: func(x item.Stack) bool { return !j.HasRecord() && c.Has(x, c.Types.JukeboxPlayable) },
		// A record that has just come stays until the hopper below has felt the signal of its song.
		Locked: func() bool { return j.rev != j.Slots.Rev() },
	}}
	return j
}

// about returns what the version knows about the song of a record. The song is None for one it does not know.
func (j *Jukebox) about(record item.Stack) (song registry.ID, ticks int64, signal int) {
	v, _ := j.items.Get(record, j.items.Types.JukeboxPlayable)
	name, _ := v.(string)
	song = j.items.ID(songRegistry, key.Key(item.Canonical(name)))
	songs := j.items.Data.Reg[songRegistry]
	if song < 0 || songs == nil || int(song) >= len(songs.Values) {
		return registry.None, 0, 0
	}
	seconds, _ := songs.Values[song].Float64("length_in_seconds")
	n, _ := songs.Values[song].Int32("comparator_output")
	return song, int64(math.Ceil(seconds * ticksPerSecond)), int(min(max(n, 0), fullSignal))
}

func (j *Jukebox) load() {
	j.rev, j.ticks = j.Slots.Rev(), 0
	j.song, j.length, _ = j.about(j.Slots.Get(0))
}

// Tick plays for one tick. It returns the song that begins with it, or None, and whether the one before is over.
func (j *Jukebox) Tick() (begins registry.ID, ends bool) {
	was := j.Playing()
	if j.rev != j.Slots.Rev() {
		j.load()
		return j.song, was
	}
	if was {
		if j.ticks++; j.ticks >= j.length+songPause {
			j.song = registry.None
		}
	}
	return registry.None, was != j.Playing()
}

// HasRecord is also true for a saved record that this version cannot read, so that no other one takes its place.
func (j *Jukebox) HasRecord() bool { return !j.Slots.Get(0).Empty() || j.Slots.Unread() }

// Song returns what clients hear, or None.
func (j *Jukebox) Song() registry.ID { return j.song }

func (j *Jukebox) Playing() bool { return j.song != registry.None }

// Signal is what a comparator reads, also after the song has ended.
func (j *Jukebox) Signal() int {
	_, _, signal := j.about(j.Slots.Get(0))
	return signal
}

// Reach returns the slots hoppers use, the same through every face.
func (j *Jukebox) Reach(geom.Face) []inventory.Slot { return j.reach }

// Read takes the state out of saved.
func (j *Jukebox) Read(saved *nbt.Compound) {
	readOne(j.Slots, saved, "RecordItem")
	j.load()
	n, ok := saved.Int64(playedTicks)
	if j.ticks = min(max(n, 0), j.length+songPause); j.ticks == 0 {
		j.song = registry.None
		if ok {
			j.rev-- // the song begins with the next tick
		}
	}
	saved.Delete(playedTicks)
}

// Write adds the saved state to into.
func (j *Jukebox) Write(into *nbt.Compound) {
	writeOne(j.Slots, into, "RecordItem")
	if j.HasRecord() && j.rev != j.Slots.Rev() {
		into.Put(playedTicks, int64(0)) // the song has not begun
	} else if j.Playing() {
		into.Put(playedTicks, max(j.ticks, 1))
	}
}
