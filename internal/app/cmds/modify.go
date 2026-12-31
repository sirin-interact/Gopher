package cmds

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// modification puts values where the path of a line leads to, and returns how many places are different then.
type modification func(src *Source, line *command.Context, data *nbt.Compound, values []any) (int, error)

func (c *Commands) modifications(find finder) []*command.Node {
	with := func(at *command.Node, modify modification) *command.Node {
		return at.Then(c.valueSources(func(read valueReader) command.Run {
			return c.changeData(find, func(src *Source, line *command.Context) (dataChange, error) {
				values, err := read(src, line)
				return func(data *nbt.Compound) (int, error) {
					if err := c.walk(data, targetPath(line)); err != nil {
						return 0, err
					}
					return modify(src, line, data, values)
				}, err
			})
		})...)
	}
	return []*command.Node{
		with(command.Word("append"), c.insertValues),
		command.Word("insert").Then(with(command.Arg("index", command.Int()), c.insertValues)),
		with(command.Word("merge"), c.mergeValues),
		with(command.Word("prepend"), c.insertValues),
		with(command.Word("set"), c.setValue),
	}
}

func targetPath(line *command.Context) *command.Path {
	return command.Value[*command.Path](line, "targetPath")
}

// changePath is path.Change, whose work ends the line after it when it was too much.
func (c *Commands) changePath(path *command.Path, data *nbt.Compound, room func(int) error, change func(old any) (any, error)) (int, error) {
	changed, moved, err := path.Change(data, room, change)
	c.work(moved / movedPerWork)
	return changed, err
}

func (c *Commands) setValue(_ *Source, line *command.Context, data *nbt.Compound, values []any) (int, error) {
	path := targetPath(line)
	if path.Root() {
		return 0, nil
	}
	changed, moved, err := path.Set(data, c.room, func() (any, error) { return c.keep(values[len(values)-1], path.Len()) })
	c.work(moved / movedPerWork)
	return changed, err
}

func (c *Commands) mergeValues(src *Source, line *command.Context, data *nbt.Compound, values []any) (int, error) {
	path := targetPath(line)
	for _, v := range values {
		if _, ok := v.(*nbt.Compound); !ok {
			return 0, command.Fail("commands.data.modify.expected_object", excerpt(src, v))
		}
	}
	var failed error
	return c.changePath(path, data, c.room, func(old any) (any, error) {
		if old == nil {
			old = nbt.NewCompound()
		}
		into, ok := old.(*nbt.Compound)
		if !ok && failed == nil {
			failed = command.Fail("commands.data.modify.expected_object", excerpt(src, old))
		}
		if failed != nil {
			return old, failed
		}
		if !c.work(command.Size(into) / copiedPerWork) {
			return nil, errVoid
		}
		into = into.Clone()
		for _, v := range values {
			with, err := c.keep(v, path.Len())
			if err != nil {
				return nil, err
			}
			command.Merge(into, with.(*nbt.Compound))
		}
		return into, nil
	})
}

// insertValues puts them in front of an element. A negative index counts from the end, -1 is behind the last element.
func (c *Commands) insertValues(src *Source, line *command.Context, data *nbt.Compound, values []any) (int, error) {
	index := 0
	if n, ok := command.Optional[int32](line, "index"); ok {
		index = int(n)
	} else if line.Has("append") {
		index = -1
	}
	path := targetPath(line)
	var failed error
	return c.changePath(path, data, c.room, func(old any) (any, error) {
		if old == nil {
			old = &nbt.List{}
		}
		n, ok := listLen(old)
		if !ok && failed == nil {
			failed = command.Fail("commands.data.modify.expected_list", excerpt(src, old))
		}
		if failed != nil {
			return old, failed
		}
		at := index
		if at < 0 {
			at += n + 1
		}
		if at != n && !c.work(n/movedPerWork) { // also outside, where the list is compared with itself
			return nil, errVoid
		}
		if at < 0 || at > n {
			if slices.ContainsFunc(values, func(v any) bool { _, ok := command.Held(old, v); return ok }) {
				failed = command.Fail("commands.data.modify.invalid_index", at)
			}
			return old, failed
		}
		added := make([]any, len(values))
		for i, v := range values {
			var err error
			if added[i], err = c.keep(v, path.Len()+1); err != nil {
				return nil, err
			}
		}
		now, err := c.withValues(old, at, added)
		if m, _ := listLen(now); err == nil && m == n && !c.work(n/movedPerWork) { // an array that held none
			err = errVoid
		}
		return now, err
	})
}

func listLen(v any) (n int, ok bool) {
	switch v := v.(type) {
	case *nbt.List:
		return len(v.Items), true
	case []byte:
		return len(v), true
	case []int32:
		return len(v), true
	case []int64:
		return len(v), true
	}
	return 0, false
}

// withValues returns a list with more values, or an array with those it can hold, which may share the memory of the old one.
func (c *Commands) withValues(list any, at int, values []any) (any, error) {
	switch old := list.(type) {
	case []byte:
		return inserted(old, at, held(old, values, func(n int8) byte { return byte(n) })), nil
	case []int32:
		return inserted(old, at, held(old, values, func(n int32) int32 { return n })), nil
	case []int64:
		return inserted(old, at, held(old, values, func(n int64) int64 { return n })), nil
	case *nbt.List:
		if likeOthers(old, values) {
			return &nbt.List{Kind: old.Kind, Items: inserted(old.Items, at, values)}, nil
		}
	}
	items, _ := command.Elements(list)
	if !c.work(len(items) / movedPerWork) {
		return nil, errVoid
	}
	list, _ = command.WithElements(list, inserted(items, at, values))
	return list, nil
}

// likeOthers prepares values for a list that does not have to change for them.
func likeOthers(l *nbt.List, values []any) bool {
	for i, v := range values {
		if k, _ := nbt.KindOf(v); k == l.Kind {
			continue
		}
		if l.Kind != nbt.CompoundKind {
			return false
		}
		values[i] = nbt.NewCompound().Put("", v)
	}
	return len(l.Items) > 0
}

// held returns those values that an array can hold.
func held[V, T any](array []T, values []any, turn func(V) T) (fitting []T) {
	for _, v := range values {
		if v, ok := command.Held(array, v); ok {
			fitting = append(fitting, turn(v.(V)))
		}
	}
	return fitting
}

// inserted copies the list, unless the values come behind all others.
func inserted[T any](list []T, at int, values []T) []T {
	if at == len(list) {
		return append(list, values...)
	}
	return slices.Concat(list[:at], values, list[at:])
}
