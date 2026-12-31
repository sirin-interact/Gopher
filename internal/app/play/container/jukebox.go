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
	noteEvery      = 20 // ticks
	playedTicks    = "ticks_since_song_started"
	playlistSlot   = "playlist_position"
)

// Jukebox is the state of one jukebox. It has no window of its own.
type Jukebox struct {
	Slots *inventory.Inventory
	// Playlist is where Tick finds other records, or nil.
	Playlist *inventory.Inventory

	items  *item.Catalog
	rev    uint64      // of the slots that the rest holds for
	song   registry.ID // None while it is silent
	ticks  int64       // of the song so far
	length int64
	turn   int  // slot of the playlist that gave the last record, or -1
	trades bool // with its playlist right now
	reach  []inventory.Slot
}

func NewJukebox(c *item.Catalog) *Jukebox {
	j := &Jukebox{Slots: inventory.New(c, 1), items: c, song: registry.None, turn: -1}
	j.Slots.Limit(1)
	j.reach = []inventory.Slot{{
		Inv:    j.Slots,
		Accept: func(x item.Stack) bool { return !j.HasRecord() && j.plays(x) },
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
	switch {
	case j.rev != j.Slots.Rev():
		j.load()
		j.ticks = 1
		return j.song, was
	case j.Playlist != nil && j.Waiting() && j.change():
		return j.song, was
	case !was:
	case j.ticks >= j.length+songPause:
		j.song = registry.None
	default:
		j.ticks++
	}
	return registry.None, was != j.Playing()
}

// Changed starts or ends the song at once after somebody changed the record. ok is false when nobody did.
func (j *Jukebox) Changed() (begins registry.ID, ends, ok bool) {
	if j.trades || j.rev == j.Slots.Rev() {
		return registry.None, false, false
	}
	ends = j.Playing()
	j.load()
	return j.song, ends, true
}

// Waiting tells whether the next tick has use for a playlist.
func (j *Jukebox) Waiting() bool {
	switch {
	case j.rev != j.Slots.Rev():
		return false
	case j.Playing():
		return j.ticks >= j.length+songPause
	}
	return !j.HasRecord() || j.plays(j.Slots.Get(0))
}

func (j *Jukebox) plays(x item.Stack) bool { return j.items.Has(x, j.items.Types.JukeboxPlayable) }

// Next returns the slot of a playlist that has the next record, or -1.
func (j *Jukebox) Next(list *inventory.Inventory) int {
	for i := range list.Len() {
		if slot := (j.turn + 1 + i) % list.Len(); j.plays(list.Get(slot)) {
			return slot
		}
	}
	return -1
}

// change swaps the record for the next one of the playlist. When there is no other it plays again.
func (j *Jukebox) change() bool {
	if j.turn = j.Next(j.Playlist); j.turn >= 0 {
		j.trades = true
		inventory.Exchange(j.Slots, 0, j.Playlist, j.turn)
		j.trades = false
	}
	j.load()
	return j.HasRecord()
}

// Beat tells whether a note rises after a tick.
func (j *Jukebox) Beat() bool { return j.Playing() && j.ticks%noteEvery == 1 }

// HasRecord is also true for a saved record that this version cannot read, so that no other one takes its place.
func (j *Jukebox) HasRecord() bool { return !j.Slots.Get(0).Empty() || j.Slots.Unread() }

// Song returns what clients hear, or None.
func (j *Jukebox) Song() registry.ID { return j.song }

// Turn returns the slot of the playlist that gave the record, or -1.
func (j *Jukebox) Turn() int { return j.turn }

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
	j.turn = -1
	if slot, ok := saved.Int32(playlistSlot); ok {
		j.turn = int(max(slot, -1))
	}
	saved.Delete(playlistSlot)
}

// Write adds the saved state to into.
func (j *Jukebox) Write(into *nbt.Compound) {
	writeOne(j.Slots, into, "RecordItem")
	if j.HasRecord() && j.rev != j.Slots.Rev() {
		into.Put(playedTicks, int64(0)) // the song has not begun
	} else if j.Playing() {
		into.Put(playedTicks, j.ticks)
	}
	if j.turn >= 0 {
		into.Put(playlistSlot, int32(j.turn))
	}
}
