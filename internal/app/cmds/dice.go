package cmds

import (
	"crypto/md5"
	"encoding/binary"
	"maps"
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const sequencesFile key.Key = "minecraft:random_sequences"

// sequence is a source of random numbers with a name, which gives the same numbers in every world with the same seed: xoroshiro128++.
type sequence struct{ low, high uint64 }

const (
	goldenRatio = 0x9E3779B97F4A7C15
	silverRatio = 0x6A09E667F3BCC909
)

// stafford mixes the bits of a seed, by the 13th variant of David Stafford.
func stafford(v uint64) uint64 {
	v = (v ^ v>>30) * 0xBF58476D1CE4E5B9
	v = (v ^ v>>27) * 0x94D049BB133111EB
	return v ^ v>>31
}

func (s *sequence) next() uint64 {
	a, b := s.low, s.high
	v := bits.RotateLeft64(a+b, 17) + a
	b ^= a
	s.low, s.high = bits.RotateLeft64(a, 49)^b^b<<21, bits.RotateLeft64(b, 28)
	return v
}

// below returns a number from 0 to n-1, all of them equally often.
func (s *sequence) below(n uint32) uint32 {
	product := uint64(uint32(s.next())) * uint64(n)
	if low := uint32(product); low < n {
		for least := -n % n; low < least; low = uint32(product) {
			product = uint64(uint32(s.next())) * uint64(n)
		}
	}
	return uint32(product >> 32)
}

func (s *sequence) IntN(n int) int { return int(s.below(uint32(n))) }

func (s *sequence) Float32() float32 { return float32(s.next()>>40) / (1 << 24) }

// dice holds all sequences that somebody has used, and how new ones begin.
type dice struct {
	sequences     map[key.Key]*sequence
	salt          int32
	seeded, named bool // new ones depend on the seed of the world, and on their name
	read, changed bool
}

func (c *Commands) sequences() *dice {
	d := &c.dice
	if d.read {
		return d
	}
	*d = dice{sequences: map[key.Key]*sequence{}, seeded: true, named: true, read: true}
	if c.env.Saved == nil {
		return d
	}
	file, err := c.env.Saved(sequencesFile)
	if err != nil {
		c.env.Print("Random sequences begin again: " + err.Error())
		return d
	}
	d.salt, _ = file.Int32("salt")
	if v, ok := file.Bool("include_world_seed"); ok {
		d.seeded = v
	}
	if v, ok := file.Bool("include_sequence_id"); ok {
		d.named = v
	}
	list, _ := file.Compound("sequences")
	if list == nil {
		return d
	}
	for name, v := range list.All() {
		c, _ := v.(*nbt.Compound)
		source, _ := c.Get("source")
		if seed, ok := source.([]int64); ok && len(seed) == 2 {
			d.sequences[key.Key(name)] = sequenceAt(uint64(seed[0]), uint64(seed[1]))
		}
	}
	return d
}

// sequence returns the one with this name, whose numbers somebody is about to use.
func (c *Commands) sequence(name key.Key) *sequence {
	d := c.sequences()
	d.changed = true
	s := d.sequences[name]
	if s == nil {
		s = newSequence(name, c.worldSeed(), d.salt, d.seeded, d.named)
		d.sequences[name] = s
	}
	return s
}

func (d *dice) save() *nbt.Compound {
	list := nbt.NewCompound()
	for _, name := range slices.Sorted(maps.Keys(d.sequences)) {
		s := d.sequences[name]
		list.Put(string(name), nbt.NewCompound().Put("source", []int64{int64(s.low), int64(s.high)}))
	}
	return nbt.NewCompound().Put("salt", d.salt).PutBool("include_world_seed", d.seeded).PutBool("include_sequence_id", d.named).Put("sequences", list)
}

func newSequence(name key.Key, world int64, salt int32, seeded, named bool) *sequence {
	seed := uint64(int64(salt))
	if seeded {
		seed ^= uint64(world)
	}
	low := seed ^ silverRatio
	high := low + goldenRatio
	if named {
		sum := md5.Sum([]byte(name))
		low ^= binary.BigEndian.Uint64(sum[:8])
		high ^= binary.BigEndian.Uint64(sum[8:])
	}
	return sequenceAt(stafford(low), stafford(high))
}

// sequenceAt goes on from a state. Nothing but zeros would ever follow two zeros, and a search for a number in a range would not end.
func sequenceAt(low, high uint64) *sequence {
	if low|high == 0 {
		low, high = goldenRatio, silverRatio
	}
	return &sequence{low, high}
}

func (c *Commands) worldSeed() int64 {
	if levels := c.env.Levels(); c.env.Seed != nil && len(levels) > 0 {
		return c.env.Seed(levels[0])
	}
	return 0
}

func (c *Commands) addRandom() {
	sequences := func(q *command.Completion) { q.Keys(slices.Sorted(maps.Keys(c.sequences().sequences))) }
	name := func() *command.Node { return command.Arg("sequence", command.Key()).Hint(sequences) }
	roll := func(word string) *command.Node {
		return command.Word(word).Then(command.Arg("range", command.IntRange()).Do(c.do(c.random)).Then(
			name().Need(command.Gamemaster, "minecraft.command.random").Do(c.do(c.random))))
	}
	reset := c.do(c.resetRandom)
	seeds := func(n *command.Node) *command.Node {
		return n.Do(reset).Then(command.Arg("seed", command.Int()).Do(reset).Then(
			command.Arg("includeWorldSeed", command.Bool()).Do(reset).Then(command.Arg("includeSequenceId", command.Bool()).Do(reset))))
	}
	c.add(builtin("random", command.Everyone).Then(roll("value"), roll("roll"),
		command.Word("reset").Need(command.Gamemaster, "minecraft.command.random").Then(seeds(command.Word("*")), seeds(name()))))
}

func (c *Commands) random(src *Source, line *command.Context) (int, error) {
	low, high := int32(math.MinInt32), int32(math.MaxInt32)
	span := command.Value[command.Bounds[int32]](line, "range")
	if span.Min != nil {
		low = *span.Min
	}
	if span.Max != nil {
		high = *span.Max
	}
	n := int64(high) - int64(low) + 1
	switch {
	case n < 2:
		return 0, command.Fail("commands.random.error.range_too_small")
	case n > math.MaxInt32:
		return 0, command.Fail("commands.random.error.range_too_large")
	}
	v := low
	if name, ok := command.Optional[key.Key](line, "sequence"); ok {
		v += int32(c.sequence(name).below(uint32(n)))
	} else {
		v += rand.Int32N(int32(n))
	}
	if !line.Has("roll") {
		c.answer(src, "commands.random.sample.success", v)
		return int(v), nil
	}
	said := command.Translate("commands.random.roll", src.Name(), v, low, high)
	for _, p := range c.env.Players.Online() {
		p.Send(said)
	}
	c.env.Print(c.env.Lang.Plain(said))
	return int(v), nil
}

func (c *Commands) resetRandom(src *Source, line *command.Context) (int, error) {
	d := c.sequences()
	salt, own := command.Optional[int32](line, "seed")
	seeded, named := true, true
	if v, ok := command.Optional[bool](line, "includeWorldSeed"); ok {
		seeded = v
	}
	if v, ok := command.Optional[bool](line, "includeSequenceId"); ok {
		named = v
	}
	d.changed = true
	if name, one := command.Optional[key.Key](line, "sequence"); one {
		if !own {
			salt, seeded, named = d.salt, d.seeded, d.named
		}
		d.sequences[name] = newSequence(name, c.worldSeed(), salt, seeded, named)
		c.report(src, "commands.random.reset.success", name)
		return 1, nil
	}
	n := len(d.sequences)
	if own {
		d.salt, d.seeded, d.named = salt, seeded, named
	}
	clear(d.sequences)
	c.report(src, "commands.random.reset.all.success", n)
	return n, nil
}
