package bind

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func (s *shop) startOf(song key.Key) string {
	return fmt.Sprint("SOUND_PLAY_JUKEBOX_SONG ", s.d.ID("minecraft:jukebox_song", song))
}

func (s *shop) startOf13() string { return s.startOf("minecraft:13") }

func TestJukeboxPlays(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		lamp, wire, meter := block.Next(at, geom.East), block.Next(at, geom.West), block.Next(at, geom.South)
		s.put(at, "jukebox")
		s.put(lamp, "redstone_lamp")
		s.put(wire, "redstone_wire")
		s.put(meter, "comparator[facing=north]")
		s.hold("stone")
		s.me.SetHeld(true, item.Stack{})
		s.hold("music_disc_13")
		s.click(at)
		s.ticks(3)
		s.shows(at, "has_record", "true")
		s.shows(lamp, "lit", "true")
		s.shows(wire, "power", "15")
		if n := s.signal(meter); n != 1 {
			t.Errorf("a comparator gives %d for disc 13", n)
		}
		s.hears(s.startOf13())
		s.marksChunk()
		s.ents.Players()[0].Mode = entities.Spectator
		if s.click(at); s.held(at, 0) != 1 {
			t.Error("a spectator takes the disc out")
		}
		s.ents.Players()[0].Mode = entities.Survival
		s.click(at)
		s.ticks(8)
		s.hears("SOUND_STOP_JUKEBOX_SONG 0")
		s.shows(at, "has_record", "false")
		s.shows(lamp, "lit", "false")
		if got := s.lying(); got["music_disc_13"] != 1 || !s.me.Held(false).Empty() {
			t.Errorf("%v lies there", got)
		}
		s.clean()
		s.hold("music_disc_13")
		s.click(at)
		s.tick()
		s.blocks.BreakAt(s.level, at, true, nil)
		if got := s.lying(); got["music_disc_13"] != 1 || got["jukebox"] != 1 {
			t.Errorf("a broken jukebox leaves %v", got)
		}
		s.hears(s.startOf13(), "SOUND_STOP_JUKEBOX_SONG 0")
	})
}

// Clients play a song to its end unless they are told that the jukebox is gone.
func TestSongsEndWithTheirJukebox(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		air := []blocks.Change{{Pos: at, State: block.Air}}
		place := func(name string, strict bool) func() {
			return func() { s.blocks.Place(s.level, at, command.Block{State: s.state(name)}, strict) }
		}
		for what, remove := range map[string]func(){
			"broken":                          func() { s.blocks.BreakAt(s.level, at, true, nil) },
			"set":                             func() { s.blocks.Set(s.level, at, block.Air, true) },
			"set without physics":             func() { s.blocks.Set(s.level, at, block.Air, false) },
			"set with others":                 func() { s.blocks.SetAll(s.level, air, true) },
			"set with others without physics": func() { s.blocks.SetAll(s.level, air, false) },
			"replaced by air":                 place("air", false),
			"replaced by stone":               place("stone", false),
			"replaced by a jukebox":           place("jukebox", false),
			"replaced by strict air":          place("air", true),
		} {
			s.put(at, "jukebox")
			s.hold("music_disc_13")
			s.click(at)
			s.ticks(3)
			remove()
			s.ticks(3)
			if s.hears(s.startOf13(), "SOUND_STOP_JUKEBOX_SONG 0"); t.Failed() {
				t.Fatalf("after a jukebox was %s", what)
			}
			s.put(at, "air")
		}
	})
}

// A client takes the color of a single note from its spread, but only when the count is 0.
func TestNotesHaveColors(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "jukebox")
		s.hold("music_disc_13")
		s.click(at)
		s.ticks(800)
		seen := map[float32]int{}
		for _, m := range s.hall.near {
			if m, ok := m.(out.Particles); ok {
				if m.Type != s.d.ID("minecraft:particle_type", "minecraft:note") || m.Count != 0 || m.Speed != 1 {
					t.Fatalf("a jukebox shows %+v", m)
				}
				seen[m.Spread[0]*24]++
			}
		}
		if len(seen) != 4 || seen[0]+seen[1]+seen[2]+seen[3] != 40 {
			t.Errorf("notes by color: %v", seen)
		}
	})
}

func TestPluginsReplaceTheDataOfAJukebox(t *testing.T) {
	const ticks = "ticks_since_song_started"
	eachWorkshop(t, func(t *testing.T, s *shop) {
		lamp, down := block.Next(at, geom.East), block.Next(at, geom.Down)
		for _, c := range []struct {
			without []string // keys of the old data
			song    string   // of another record
			lit     string
			pulled  int32 // by the hopper below
			heard   []string
		}{
			{nil, "", "true", 0, nil},
			{nil, "minecraft:cat", "true", 0, []string{"SOUND_STOP_JUKEBOX_SONG 0", s.startOf("minecraft:cat")}},
			{[]string{ticks}, "", "false", 1, []string{"SOUND_STOP_JUKEBOX_SONG 0"}},
			{[]string{ticks, "RecordItem"}, "", "false", 0, []string{"SOUND_STOP_JUKEBOX_SONG 0"}},
		} {
			s.put(at, "jukebox")
			s.put(lamp, "redstone_lamp")
			s.put(down, "hopper[facing=down]")
			s.hold("music_disc_13")
			s.click(at)
			s.ticks(3)
			s.hears(s.startOf13())
			d := s.blocks.EntityData(s.level, at)
			for _, name := range c.without {
				d.Delete(name)
			}
			if record, ok := d.Compound("RecordItem"); ok && c.song != "" {
				record.Put("components", nbt.NewCompound().Put("minecraft:jukebox_playable", c.song))
			}
			s.blocks.SetEntityData(s.level, at, d)
			s.ticks(20)
			s.shows(lamp, "lit", c.lit)
			s.hears(c.heard...)
			if n := s.held(down, 0); n != c.pulled {
				t.Errorf("without %v: %d discs are in the hopper", c.without, n)
			}
			if n, _ := s.blocks.EntityData(s.level, at).Int64(ticks); c.song != "" && n != 19 {
				t.Errorf("the song of another record is at %d after 20 ticks", n)
			}
			for _, p := range []geom.BlockPos{at, lamp, down} {
				s.put(p, "air")
			}
			s.hall.near = nil
		}
	})
}

// A song that was saved goes on where it was.
func TestSilentJukeboxGetsASong(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		lamp := block.Next(at, geom.East)
		s.put(at, "jukebox")
		s.put(lamp, "redstone_lamp")
		s.hold("music_disc_13")
		s.click(at)
		s.ticks(5)
		song := s.blocks.EntityData(s.level, at)
		silent := song.Clone()
		silent.Delete("ticks_since_song_started")
		s.blocks.SetEntityData(s.level, at, silent)
		s.ticks(10)
		s.shows(lamp, "lit", "false")
		s.hall.near = nil
		s.blocks.SetEntityData(s.level, at, song)
		s.ticks(3)
		s.shows(lamp, "lit", "true")
		s.hears()
	})
}

func TestHoppersWaitForTheSong(t *testing.T) {
	up, down := block.Next(at, geom.Up), block.Next(at, geom.Down)
	kinds := map[geom.BlockPos]string{at: "jukebox", up: "hopper[facing=down]", down: "hopper[facing=down]"}
	// The blocks work in the order in which they were placed.
	for _, order := range [][3]geom.BlockPos{{at, down, up}, {up, down, at}, {up, at, down}, {down, up, at}} {
		eachWorkshop(t, func(t *testing.T, s *shop) {
			for _, p := range order {
				s.put(p, kinds[p])
			}
			s.fill(up, 0, "music_disc_13", 1)
			for n := range 200 {
				if s.tick(); s.held(down, 0) != 0 {
					t.Fatalf("placed as %v: the disc is pulled out after %d ticks", order, n)
				}
			}
			if s.held(at, 0) != 1 {
				t.Fatal("no disc in the jukebox")
			}
			s.ticks(178 * 20)
			if s.held(at, 0) != 0 || s.held(down, 0) != 1 {
				t.Error("the disc stays after its song")
			}
		})
	}
}

// A plugin that takes the disc out of the hand comes too late.
func TestHandIsEmptyBeforeOthersHear(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		east := block.Next(at, geom.East)
		s.put(block.Next(east, geom.Down), "stone")
		s.put(at, "jukebox")
		s.put(east, "comparator[facing=west]")
		s.bus.On(event.KindBlockPhysics, func(event.Event) {
			if x := s.me.Held(false); !x.Empty() {
				s.own.Set(20, x)
				s.me.SetHeld(false, item.Stack{})
			}
		})
		s.tick() // which looks for listeners
		s.hold("music_disc_13")
		s.click(at)
		if n := s.held(at, 0) + s.carried("music_disc_13"); n != 1 {
			t.Errorf("one disc became %d", n)
		}
	})
}

func TestTakenDiscStaysAway(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "jukebox")
		s.hold("music_disc_13")
		s.click(at)
		s.staysAway()
	})
}
