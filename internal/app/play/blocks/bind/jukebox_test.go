package bind

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (s *shop) startOf(song key.Key) string {
	return fmt.Sprint("SOUND_PLAY_JUKEBOX_SONG ", s.d.ID("minecraft:jukebox_song", song))
}

func (s *shop) startOf13() string { return s.startOf("minecraft:13") }

func TestAllaysDanceToDiscs(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		allay := s.d.ID("minecraft:entity_type", "minecraft:allay")
		if allay == registry.None {
			t.Skip("no allays")
		}
		s.put(at, "jukebox")
		e := s.ents.Spawn(s.level, allay, geom.Vec3{X: float64(at.X) + 2.5, Y: float64(at.Y), Z: float64(at.Z) + 0.5}, "COMMAND")
		dances := func() bool { on, _ := e.Meta[s.ents.Types.Of(e.Type, "Allay", "DATA_DANCING")].(bool); return on }
		s.ticks(30)
		if dances() {
			t.Error("dances without a disc")
		}
		s.hold("music_disc_13")
		s.click(at)
		if s.ticks(25); !dances() {
			t.Error("does not dance to a disc")
		}
	})
}

// TestParrotsDanceToNewDiscs: those who come while it plays do not.
func TestParrotsDanceToNewDiscs(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		kind := s.d.ID("minecraft:entity_type", "minecraft:parrot")
		if kind == registry.None {
			t.Skip("no parrots")
		}
		s.ents.SetFeeling(s.blocks)
		s.put(at, "jukebox")
		parrot := func() *entity.Entity {
			e := s.ents.Spawn(s.level, kind, geom.Vec3{X: float64(at.X) + 1.5, Y: float64(at.Y), Z: float64(at.Z) + 0.5}, "COMMAND")
			s.ents.Mute(e, 0, true)
			return e
		}
		dances := func(e *entity.Entity) bool { now, _ := s.ents.ParrotDances(e); return now }
		first := parrot()
		if s.ticks(5); dances(first) {
			t.Error("dances without a disc")
		}
		s.hold("music_disc_13")
		s.click(at)
		second := parrot()
		if s.ticks(25); !dances(first) || dances(second) {
			t.Errorf("one that was there dances: %t, one that came later: %t", dances(first), dances(second))
		}
	})
}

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
		for e := range s.items() {
			if x := e.Body.Pos; math.Abs(x.Y-float64(at.Y)-1.01) > 1e-9 || math.Abs(x.X-float64(at.X)-0.5) > 0.35 || math.Abs(x.Z-float64(at.Z)-0.5) > 0.35 {
				t.Errorf("the disc comes out at %v", x)
			}
		}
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
		s.hears(s.startOf13(), "SOUND_STOP_JUKEBOX_SONG 0", "SOUND_STOP_JUKEBOX_SONG 0")
	})
}

// Clients play a song to its end unless they are told that the jukebox is gone.
// One word that the song is over comes for every jukebox that goes, and one more for a record that falls out while it plays.
func TestSongsEndWithTheirJukebox(t *testing.T) {
	stop := "SOUND_STOP_JUKEBOX_SONG 0"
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
			"replaced by strict air":          place("air", true),
		} {
			s.put(at, "jukebox")
			s.hold("music_disc_13")
			s.click(at)
			s.ticks(3)
			remove()
			s.ticks(3)
			want := []string{s.startOf13(), stop}
			if what == "broken" {
				want = append(want, stop)
			}
			if s.hears(want...); t.Failed() {
				t.Fatalf("after a jukebox was %s", what)
			}
			s.put(at, "air")
			s.hall.near = nil
			s.put(at, "jukebox")
			if what == "replaced by a jukebox" { // which is the same block
				place("jukebox[has_record=true]", false)()
				s.hears()
				s.put(at, "air")
				s.hall.near = nil
				continue
			}
			remove()
			if s.hears(stop); t.Failed() {
				t.Fatalf("after an empty jukebox was %s", what)
			}
			s.put(at, "air")
			s.hall.near = nil
		}
		s.put(at, "jukebox")
		s.hold("music_disc_13")
		s.click(at)
		s.ticks(3)
		place("jukebox", false)() // the same block keeps its record, and the song goes on
		s.ticks(3)
		s.hears(s.startOf13())
		if d, _ := s.blocks.EntityData(s.level, at).Compound("RecordItem"); d == nil {
			t.Error("the record is gone")
		}
		s.blocks.Set(s.level, at, block.Air, true)
		s.hears("SOUND_STOP_JUKEBOX_SONG 0")
	})
}

// A client takes the color of a single note from its spread, but only when the count is 0.
func TestNotesHaveColors(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "jukebox")
		s.ticks(7) // the song counts and not the time of the world
		s.hold("music_disc_13")
		s.click(at)
		s.tick()
		if len(s.hall.near) != 2 {
			t.Errorf("the song begins with %+v", s.hall.near)
		}
		s.ticks(799)
		seen := map[float32]int{}
		for _, m := range s.hall.near {
			if m, ok := m.(out.Particles); ok {
				if m.Type != s.d.ID("minecraft:particle_type", "minecraft:note") || m.Count != 0 || m.Speed != 1 || m.At.Y != float64(at.Y)+1.2 || m.Spread[1] != 0 || m.Spread[2] != 0 {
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
			if n, _ := s.blocks.EntityData(s.level, at).Int64(ticks); c.song != "" && n != 20 {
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

// With a single chest on it a jukebox plays what is in there, one record after the other.
func TestJukeboxPlaysAPlaylist(t *testing.T) {
	const ticks, slot = "ticks_since_song_started", "playlist_position"
	up, lamp, stop := block.Next(at, geom.Up), block.Next(at, geom.East), "SOUND_STOP_JUKEBOX_SONG 0"
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "jukebox")
		if s.put(up, "chest"); !s.blocks.Table().Has(s.state("jukebox"), block.PlaylistMode) {
			s.fill(up, 0, "music_disc_13", 1)
			if s.tick(); s.held(at, 0) != 0 {
				t.Error("a jukebox takes a record out of the chest above")
			}
			return
		}
		s.shows(at, "playlist_mode", "true")
		for _, c := range []struct{ above, list string }{{"stone", "false"}, {"trapped_chest", "true"}, {"chest[type=left]", "false"}, {"chest", "true"}, {"air", "false"}} {
			s.put(up, c.above)
			s.shows(at, "playlist_mode", c.list)
		}
		source := geom.BlockPos{X: at.X - 3, Y: at.Y, Z: at.Z}
		// A chest that came or went in silence, or before 26.4, counts once something else changes.
		for what, change := range map[string]func(){
			"a block beside": func() { s.put(lamp, "stone") },
			"a wire nearby":  func() { s.put(source, "redstone_block") },
		} {
			s.put(at, "jukebox")
			s.put(block.Next(source, geom.East), "redstone_wire")
			for _, c := range []struct{ above, before, after string }{{"chest", "false", "true"}, {"air", "true", "false"}} {
				s.blocks.Set(s.level, up, s.state(c.above), false)
				if s.shows(at, "playlist_mode", c.before); t.Failed() {
					t.Fatal("a chest is noticed too early")
				}
				change()
				if s.shows(at, "playlist_mode", c.after); t.Failed() {
					t.Fatalf("after %s with %s above", what, c.above)
				}
				s.put(lamp, "air")
				s.put(source, "air")
			}
		}
		s.put(up, "chest")
		s.blocks.BreakAt(s.level, at, false, nil)
		s.hold("jukebox")
		s.click(block.Next(at, geom.Down))
		s.shows(at, "playlist_mode", "true")
		s.put(lamp, "redstone_lamp")
		s.hall.near = nil

		s.fill(up, 3, "music_disc_13", 1)
		s.fill(up, 4, "stone", 1)
		s.fill(up, 5, "music_disc_13", 1)
		s.ticks(2)
		s.shows(at, "has_record", "true")
		s.shows(lamp, "lit", "true")
		s.hears(s.startOf13())
		data := s.blocks.EntityData(s.level, at)
		if n, _ := data.Get(slot); n != int32(3) || s.held(at, 0) != 1 || s.held(up, 3) != 0 {
			t.Errorf("the jukebox saves %s", nbt.Format(data))
		}
		s.blocks.SetEntityData(s.level, at, data.Put(ticks, int64(178*20+18)))
		s.ticks(2)
		s.hears()
		s.tick()
		s.hears(stop, s.startOf13())
		s.ticks(5)
		s.shows(lamp, "lit", "true")
		if s.held(at, 0) != 1 || s.held(up, 3) != 0 || s.held(up, 5) != 1 {
			t.Errorf("the jukebox leaves %v", s.stored(up))
		}

		s.hold("")
		s.click(at)
		s.hears(stop)
		s.shows(at, "has_record", "false")
		for e := range s.items() {
			if x := e.Body.Pos; x != (geom.Vec3{X: float64(at.X) + 0.5, Y: float64(at.Y) + 2.2, Z: float64(at.Z) + 0.5}) {
				t.Errorf("the record comes out at %v", x)
			}
		}
		if got := s.lying(); got["music_disc_13"] != 1 {
			t.Errorf("%v lies there", got)
		}
		s.tick()
		s.shows(at, "has_record", "true")
		s.hears(s.startOf13())

		s.fill(up, 0, "music_disc_13", 1)
		s.fill(at, 0, "air", 0) // as a hopper cart does
		s.tick()
		s.shows(at, "has_record", "true")
		s.hears(stop, s.startOf13())
	})
}

// A plugin that ejects a record empties the slot first and then writes the data without a record.
func TestEjectedRecordTakesNoOtherOneAlong(t *testing.T) {
	up := block.Next(at, geom.Up)
	eachWorkshop(t, func(t *testing.T, s *shop) {
		if !s.blocks.Table().Has(s.state("jukebox"), block.PlaylistMode) {
			return
		}
		s.put(at, "jukebox")
		s.fill(at, 0, "music_disc_13", 1)
		s.put(up, "chest")
		s.fill(up, 0, "music_disc_13", 1)
		s.ticks(2)
		s.fill(at, 0, "air", 0)
		data := s.blocks.EntityData(s.level, at)
		data.Delete("RecordItem")
		data.Delete("ticks_since_song_started")
		s.blocks.SetEntityData(s.level, at, data)
		if s.held(at, 0) != 0 || s.held(up, 0) != 1 {
			t.Errorf("%d records are in the jukebox and %d above before the tick", s.held(at, 0), s.held(up, 0))
		}
		s.ticks(2)
		if s.held(at, 0) != 1 || s.held(up, 0) != 0 {
			t.Errorf("%d records are in the jukebox and %d above", s.held(at, 0), s.held(up, 0))
		}
	})
}

// The client marks the record that was played last, so that players see which one comes next.
func TestChestShowsWhereThePlaylistIs(t *testing.T) {
	up := block.Next(at, geom.Up)
	eachWorkshop(t, func(t *testing.T, s *shop) {
		shows := func(what string, kind key.Key, want ...int16) {
			t.Helper()
			s.screen.Sync()
			var got []int16
			for _, m := range s.hall.heard {
				if m, ok := m.(*out.ContainerProperty); ok && m.Prop == 0 {
					got = append(got, m.Value)
				}
			}
			if s.hall.heard = nil; s.screen.Window().Kind != kind || !slices.Equal(got, want) {
				t.Errorf("%s: the window %q shows %v, not %q with %v", what, s.screen.Window().Kind, got, kind, want)
			}
		}
		// Versions before 26.4 have no such window.
		single, start, third, fifth := key.Key("minecraft:jukebox"), []int16{-1}, []int16{3}, []int16{5}
		if s.d.ID("minecraft:menu", single) < 0 {
			single, start, third, fifth = "minecraft:generic_9x3", nil, nil, nil
		}
		for _, name := range []string{"chest", "trapped_chest", "copper_chest", "waxed_oxidized_copper_chest", "chest[type=left]"} {
			if s.d.ID("minecraft:block", key.MC(strings.TrimSuffix(name, "[type=left]"))) < 0 {
				continue // made by hand
			}
			s.put(at, "jukebox")
			s.blocks.Set(s.level, up, s.state(name), false)
			s.click(up)
			shows("an empty "+name, single, start...)
		}
		s.put(up, "chest")
		s.fill(up, 3, "music_disc_13", 1)
		s.fill(up, 5, "music_disc_13", 1)
		s.click(up)
		shows("before the first song", single, start...)
		s.ticks(2)
		shows("the first song", single, third...)
		s.ticks(2)
		shows("the same song", single)
		if start == nil {
			return
		}
		s.blocks.SetEntityData(s.level, at, s.blocks.EntityData(s.level, at).Put("ticks_since_song_started", int64(178*20+20)))
		shows("new data", single)
		s.tick()
		shows("the next song", single, fifth...)
		s.click(up)
		shows("opened again", single, fifth...)
		s.fill(up, 3, "air", 0)
		s.fill(up, 5, "air", 0)
		s.blocks.SetEntityData(s.level, at, s.blocks.EntityData(s.level, at).Put("ticks_since_song_started", int64(178*20+20)))
		s.tick()
		shows("a record that is alone", single, start...)
		s.put(at, "stone")
		s.put(at, "jukebox")
		s.fill(up, 7, "music_disc_13", 1)
		s.ticks(2)
		shows("another jukebox", single)

		s.put(at, "stone")
		s.click(up)
		s.put(at, "jukebox")
		shows("a jukebox that comes later", "minecraft:generic_9x3")
		s.put(up, "barrel")
		s.click(up)
		shows("a barrel", "minecraft:generic_9x3")
		s.blocks.Set(s.level, up, s.state("chest[type=left]"), false)
		s.blocks.Set(s.level, block.Next(up, geom.East), s.state("chest[type=right]"), false)
		s.click(up)
		shows("a double chest", "minecraft:generic_9x6")
	})
}

// A sculk sensor feels when somebody puts something in or takes it out, but not when a jukebox helps itself.
func TestMusicAndBooksAreFelt(t *testing.T) {
	up := block.Next(at, geom.Up)
	eachShop(t, func(t *testing.T, s *shop) {
		var felt []string
		s.bus.On(event.KindGameNoise, func(e event.Event) {
			x := e.(*event.GameNoise)
			name := string(s.d.Reg["minecraft:game_event"].Keys[x.What])
			if x.At.X != float64(at.X)+0.5 || x.At.Y != float64(at.Y)+0.5 || x.At.Z != float64(at.Z)+0.5 {
				return
			}
			if x.By != nobody {
				name += " by a player"
			}
			felt = append(felt, name)
		})
		feels := func(what string, do func(), want ...string) {
			t.Helper()
			felt = nil
			do()
			s.ticks(3)
			if !slices.Equal(felt, want) {
				t.Errorf("%s makes %q", what, felt)
			}
		}
		const change = "minecraft:block_change"
		s.tick() // which looks for listeners
		s.put(at, "jukebox")
		s.hold("music_disc_13")
		feels("a record in the hand", func() { s.click(at) }, change)
		feels("a record that comes out", func() { s.click(at) }, change)
		feels("a record that a plugin puts in", func() { s.fill(at, 0, "music_disc_13", 1) }, change)
		if s.blocks.Table().Has(s.state("jukebox"), block.PlaylistMode) {
			s.fill(at, 0, "air", 0)
			s.ticks(2)
			feels("a playlist", func() { s.put(up, "chest"); s.fill(up, 0, "music_disc_13", 1) })
			s.put(up, "air")
		}
		s.put(at, "lectern")
		var turn func(int32)
		feels("a book", func() { turn = s.read() }, change+" by a player")
		feels("a page", func() { turn(2) })
		feels("a book that is taken", func() { s.screen.Button(in.ContainerButton{Container: s.screen.Window().ID(), Button: 3}) }, change)
	})
}

// choosy decides about the records of playlists.
type choosy struct {
	blocks.Quiet
	said []string
	act  func() bool
}

func (c *choosy) Advancing(at, list blocks.Place, slot int, next, now item.Stack) bool {
	c.said = append(c.said, fmt.Sprint(at.Pos, list.Pos, slot, next.Count, now.Count))
	return c.act()
}

func TestListenerHearsOfPlaylists(t *testing.T) {
	up := block.Next(at, geom.Up)
	eachWorkshop(t, func(t *testing.T, s *shop) {
		if !s.blocks.Table().Has(s.state("jukebox"), block.PlaylistMode) {
			return
		}
		c := &choosy{act: func() bool { return false }}
		g := newGame(t, s.d, func(e *blocks.Env) { e.Items, e.Goods, e.Spoils, e.Listener = s.goods, s.goods, s.goods, c })
		s = &shop{game: g, goods: s.goods, me: s.me}
		s.put(at, "jukebox")
		s.put(up, "chest")
		s.fill(up, 3, "music_disc_13", 1)
		s.fill(up, 5, "music_disc_13", 1)
		s.ticks(3)
		first := fmt.Sprint(at, up, 3, 1, 0)
		if s.held(at, 0) != 0 || !slices.Equal(c.said, []string{first, first, first}) {
			t.Errorf("against refusals %d records are in the jukebox, asked was %q", s.held(at, 0), c.said)
		}
		c.said, c.act = nil, func() bool {
			if len(c.said) < 20 {
				s.fill(at, 0, "air", 0)
			}
			return false
		}
		if s.ticks(3); s.held(at, 0) != 0 || !slices.Equal(c.said, []string{first, first, first}) {
			t.Errorf("a listener that empties the jukebox was asked %d times in 3 ticks", len(c.said))
		}
		c.act = func() bool { s.fill(up, 3, "stone", 1); return true }
		if s.tick(); s.held(at, 0) != 0 || s.held(up, 3) != 1 {
			t.Error("a stone that came meanwhile gets into the jukebox")
		}
		c.said, c.act = nil, func() bool { return true }
		s.ticks(3)
		if s.held(at, 0) != 1 || s.held(up, 5) != 0 || !slices.Equal(c.said, []string{fmt.Sprint(at, up, 5, 1, 0)}) {
			t.Errorf("%d records are in the jukebox, asked was %q", s.held(at, 0), c.said)
		}
	})
}

// A song begins and ends together with the change of its record, before the next tick.
func TestSongsBeginAtOnce(t *testing.T) {
	stop := "SOUND_STOP_JUKEBOX_SONG 0"
	eachWorkshop(t, func(t *testing.T, s *shop) {
		wire := block.Next(at, geom.East)
		s.put(at, "jukebox")
		s.put(wire, "redstone_wire")
		s.hold("music_disc_13")
		s.click(at)
		s.shows(at, "has_record", "true")
		s.shows(wire, "power", "15")
		s.hears(s.startOf13())
		s.ticks(3)
		s.hears()
		s.click(at)
		s.shows(at, "has_record", "false")
		s.shows(wire, "power", "0")
		s.hears(stop)
		s.fill(at, 0, "music_disc_13", 1) // as a hopper does
		s.shows(at, "has_record", "true")
		s.hears(s.startOf13())
		if n, _ := s.blocks.EntityData(s.level, at).Int64("ticks_since_song_started"); n != 0 {
			t.Errorf("the song begins at %d", n)
		}
		s.ticks(178*20 + 20)
		s.shows(wire, "power", "15")
		s.tick()
		s.shows(wire, "power", "0")
		s.hears(stop)
		s.blocks.BreakAt(s.level, at, false, nil)
		s.hears(stop) // also from a silent one
		s.put(at, "jukebox")
		s.put(at, "air")
		s.hears(stop)
		s.put(at, "jukebox")
		s.fill(at, 0, "music_disc_13", 1)
		s.blocks.BreakAt(s.level, at, false, nil)
		s.hears(s.startOf13(), stop, stop) // for the record and for the block
	})
}

// TestPluginsStartSongsAtOnce writes a record into the data of a jukebox, as BlockState.update() does. Its signal is there before the next tick, as
// on Paper 1.21.11 and 26.4.1, and the song begins once.
func TestPluginsStartSongsAtOnce(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		wire := block.Next(at, geom.East)
		s.put(at, "jukebox")
		s.put(wire, "redstone_wire")
		writes := func(name string) {
			d := s.blocks.EntityData(s.level, at)
			if d.Delete("RecordItem"); name != "" {
				d.Put("RecordItem", nbt.NewCompound().Put("id", name).Put("count", int32(1))).Put("ticks_since_song_started", int64(0))
			} else {
				d.Delete("ticks_since_song_started")
			}
			s.blocks.SetEntityData(s.level, at, d)
		}
		writes("minecraft:music_disc_13")
		s.shows(wire, "power", "15")
		s.hears(s.startOf13())
		s.ticks(20)
		s.hears()
		if n, _ := s.blocks.EntityData(s.level, at).Int64("ticks_since_song_started"); n != 20 {
			t.Errorf("the song is at %d after 20 ticks", n)
		}
		writes("")
		s.shows(wire, "power", "0")
		s.hears("SOUND_STOP_JUKEBOX_SONG 0")
	})
}
