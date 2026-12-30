package cmds

import (
	"unicode/utf16"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// valueReader returns what a line wants to put into data, at least one value. They may still belong to other data.
type valueReader func(src *Source, line *command.Context) ([]any, error)

func (c *Commands) valueSources(end func(read valueReader) command.Run) []*command.Node {
	from := command.Word("from").Then(c.holders("source", "sourcePos", false, func(at *command.Node, find finder) {
		run := end(c.valuesFrom(find))
		at.Do(run).Then(command.Arg("sourcePath", command.Paths()).Do(run))
	})...)
	str := command.Word("string").Then(c.holders("source", "sourcePos", false, func(at *command.Node, find finder) {
		run := end(c.stringsFrom(find))
		at.Do(run).Then(command.Arg("sourcePath", command.Paths()).Do(run).Then(
			command.Arg("start", command.Int()).Do(run).Then(
				command.Arg("end", command.Int()).Do(run))))
	})...)
	nodes := []*command.Node{from, str, command.Word("value").Then(command.Arg("value", command.Tag()).Do(end(valueInLine)))}
	if c.env.Loot != nil && command.HasType(c.env.Data, wholeNumber) {
		nodes = append(nodes, c.computed(end))
	}
	return nodes
}

func valueInLine(_ *Source, line *command.Context) ([]any, error) {
	return []any{command.Value[any](line, "value")}, nil
}

func (c *Commands) valuesFrom(find finder) valueReader {
	return func(src *Source, line *command.Context) ([]any, error) {
		h, err := find(src, line)
		if err != nil {
			return nil, err
		}
		data, err := h.read()
		if err != nil {
			return nil, err
		}
		path, ok := command.Optional[*command.Path](line, "sourcePath")
		if !ok {
			return []any{data}, nil
		}
		return c.findData(data, path)
	}
}

func (c *Commands) stringsFrom(find finder) valueReader {
	from := c.valuesFrom(find)
	return func(src *Source, line *command.Context) ([]any, error) {
		found, err := from(src, line)
		for i, v := range found {
			s, ok := v.(string)
			if _, number := nbt.AsFloat64(v); number {
				digits, suffix := numberText(v)
				s, ok = digits+suffix, true
			}
			if !ok {
				return nil, command.Fail("commands.data.modify.expected_value", excerpt(src, v))
			}
			if !c.work(len(s) / reachedPerWork) {
				return nil, errVoid
			}
			if found[i], err = piece(s, line); err != nil {
				return nil, err
			}
		}
		return found, err
	}
}

// piece cuts a text from the start to the end in the line, counted in UTF-16 and from behind when they are negative.
func piece(s string, line *command.Context) (string, error) {
	start, ok := command.Optional[int32](line, "start")
	if !ok {
		return s, nil
	}
	chars := utf16.Encode([]rune(s))
	n := int32(len(chars))
	end, ok := command.Optional[int32](line, "end")
	if !ok {
		end = n
	}
	from, to := start, end
	if from < 0 {
		from += n
	}
	if to < 0 {
		to += n
	}
	if from < 0 || to > n || from > to {
		return "", command.Fail("commands.data.modify.invalid_substring", start, end)
	}
	return string(utf16.Decode(chars[from:to])), nil
}

// The argument types for numbers, which are also the folders with those that have a name.
const (
	wholeNumber = "context_int_provider"
	realNumber  = "context_float_provider"
)

// amount is a number that is rolled anew for every use.
type amount struct {
	whole func(*loot.Context) (int32, error)
	real  func(*loot.Context) (float32, error)
	name  key.Key // of its file, "" when it is written out
	work  int
}

func (c *Commands) amountArg(kind, context string) *command.Node {
	number := c.written(kind, context, kind, structured(func(v any, given ...string) (any, error) {
		before := c.bytesRead()
		whole, real, err := c.env.Loot.Number(v, kind, given...)
		size := c.bytesRead() - before
		name, named := v.(key.Key)
		if !named {
			size = command.Size(v)
		}
		return amount{whole, real, name, size / 8}, err
	}))
	number.Numeric = true
	return command.Arg("provider", command.Documents(number))
}

// occasion is what a number that is rolled may ask about.
type occasion func(src *Source, line *command.Context) (*loot.Context, error)

// computed has the words for numbers that are rolled.
func (c *Commands) computed(end func(read valueReader) command.Run) *command.Node {
	amounts := func(at *command.Node, context string, find occasion) *command.Node {
		run := end(func(src *Source, line *command.Context) ([]any, error) {
			x, err := find(src, line)
			if err != nil {
				return nil, err
			}
			n := command.Value[amount](line, "provider")
			if !c.work(n.work) {
				return nil, errVoid
			}
			var v any // which is 0 when the number cannot be worked out
			if line.Has("float") {
				v, _ = n.real(x)
			} else {
				v, _ = n.whole(x)
			}
			if !c.work(x.Effort() / drawsPerWork) {
				return nil, errVoid
			}
			return []any{v}, nil
		})
		return at.Then(
			command.Word("float").Then(c.amountArg(realNumber, context).Do(run)),
			command.Word("integer").Then(c.amountArg(wholeNumber, context).Do(run)))
	}
	return c.occasions(command.Word("compute"), amounts)
}

// occasions adds the words for what a number may be about.
func (c *Commands) occasions(compute *command.Node, amounts func(at *command.Node, context string, find occasion) *command.Node) *command.Node {
	here := func(src *Source, _ *command.Context) (*loot.Context, error) { return c.occasion(src, src.Pos), nil }
	atBlock := func(src *Source, line *command.Context) (*loot.Context, error) {
		at, err := c.loaded(src, line, "computePos")
		if err != nil {
			return nil, err
		}
		x := c.occasion(src, src.Pos)
		if state, ok := src.Level.Blocks.Get(at); ok {
			c.showBlock(x, at, state)
		}
		return x, nil
	}
	aboutEntity := func(src *Source, line *command.Context) (*loot.Context, error) {
		e, err := c.entity(src, line, "computeTarget")
		x := c.occasion(src, src.Pos)
		if err == nil && c.env.Subject != nil {
			x.Target = seenFrom(src.Pos, c.env.Subject(e))
		}
		return x, err
	}
	return compute.Then(
		amounts(command.Word("default"), "command_compute_default", here),
		command.Word("block").Then(amounts(command.Arg("computePos", command.BlockPos()), "command_compute_position", atBlock)),
		command.Word("entity").Then(amounts(command.Arg("computeTarget", command.Entity(c.env.Data)), "command_compute_entity", aboutEntity)))
}
