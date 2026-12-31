package cmds

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (c *Commands) addData() {
	x := builtin("data", command.Gamemaster)
	add := func(name string, change bool, next func(at *command.Node, find finder)) {
		if targets := c.holders("target", "targetPos", change, next); len(targets) > 0 {
			x.Then(command.Word(name).Then(targets...))
		}
	}
	add("get", false, func(at *command.Node, find finder) {
		run := c.do(func(src *Source, line *command.Context) (int, error) { return c.getData(src, line, find) })
		at.Do(run).Then(command.Arg("path", command.Paths()).Do(run).Then(command.Arg("scale", command.Double()).Do(run)))
	})
	add("merge", true, func(at *command.Node, find finder) {
		at.Then(command.Arg("nbt", command.Compound()).Do(c.changeData(find, c.mergeData)))
	})
	add("modify", true, func(at *command.Node, find finder) {
		at.Then(command.Arg("targetPath", command.Paths()).Then(c.modifications(find)...))
	})
	add("remove", true, func(at *command.Node, find finder) {
		at.Then(command.Arg("path", command.Paths()).Do(c.changeData(find, c.removeData)))
	})
	c.add(x)
}

func (c *Commands) getData(src *Source, line *command.Context, find finder) (int, error) {
	h, err := find(src, line)
	if err != nil {
		return 0, err
	}
	data, err := h.read()
	if err != nil {
		return 0, err
	}
	path, ok := command.Optional[*command.Path](line, "path")
	if !ok {
		return 1, c.showData(src, h, data)
	}
	v, err := c.findOne(data, path)
	if err != nil {
		return 0, err
	}
	scale, ok := command.Optional[float64](line, "scale")
	if !ok {
		if s, ok := v.(string); ok && !c.work(len(s)/copiedPerWork) {
			return 0, errVoid
		}
		return c.measure(v), c.showData(src, h, v)
	}
	n, ok := nbt.AsFloat64(v)
	if !ok {
		return 0, command.Fail("commands.data.get.invalid", path)
	}
	result := c.rounded(n * scale)
	key, args := h.says("get", []any{path}, fixed(scale, 2), result)
	c.answer(src, key, args...)
	return result, nil
}

// findData returns what a path leads to, at least one value. They belong to data.
func (c *Commands) findData(data *nbt.Compound, path *command.Path) ([]any, error) {
	if err := c.walk(data, path); err != nil {
		return nil, err
	}
	found := path.Find(data)
	if len(found) == 0 {
		return nil, command.Fail("arguments.nbtpath.nothing_found", path.Until(data))
	}
	return found, nil
}

// findOne is findData for a path that may only lead to one value.
func (c *Commands) findOne(data *nbt.Compound, path *command.Path) (any, error) {
	found, err := c.findData(data, path)
	if err != nil {
		return nil, err
	}
	if len(found) > 1 {
		return nil, command.Fail("commands.data.get.multiple")
	}
	return found[0], nil
}

const reachedPerWork = 1 << 2 // values that are looked at with the effort of one step

// walk counts the work it is to follow a path.
func (c *Commands) walk(data *nbt.Compound, path *command.Path) error {
	if !c.work(path.Reach(data, c.effort*reachedPerWork) / reachedPerWork) {
		return errVoid
	}
	return nil
}

func (c *Commands) showData(src *Source, h *holder, v any) error {
	if src.mute {
		return nil
	}
	shown := (&dataPrinter{gap: " ", loud: c.env.Data.Version.Protocol < protocol26_1}).print(v)
	if !c.work(command.Size(shown.Value) / askedPerWork) {
		return errVoid
	}
	key, args := h.says("query", nil, shown)
	c.answer(src, key, args...)
	return nil
}

// measure is the result of reading a value: the number itself, or how long a text, a list or a compound is.
func (c *Commands) measure(v any) int {
	switch v := v.(type) {
	case string:
		return text.Units(v)
	case *nbt.Compound:
		return v.Len()
	}
	if n, ok := listLen(v); ok {
		return n
	}
	n, _ := nbt.AsFloat64(v)
	return c.rounded(n)
}

const protocol26_1 = 775

// rounded rounds a result down. Before 26.1 what is too far below zero became the largest number.
func (c *Commands) rounded(n float64) int {
	if n < math.MinInt32 && c.env.Data.Version.Protocol < protocol26_1 {
		return math.MaxInt32
	}
	return command.Floor(n)
}

// dataChange works on the data of a holder and returns how much is different then.
type dataChange func(data *nbt.Compound) (changed int, err error)

// changeData makes the command that changes what find names. plan reads what the line wants while the data is untouched.
func (c *Commands) changeData(find finder, plan func(src *Source, line *command.Context) (dataChange, error)) command.Run {
	return c.do(func(src *Source, line *command.Context) (int, error) {
		h, err := find(src, line)
		if err != nil {
			return 0, err
		}
		change, err := plan(src, line)
		if err != nil {
			return 0, err
		}
		changed := 0
		err = h.edit(func(data *nbt.Compound) (err error) {
			if changed, err = change(data); err == nil && changed == 0 {
				err = command.Fail("commands.data.merge.failed")
			}
			return err
		})
		if err != nil {
			return 0, err
		}
		key, args := h.says("modified", nil)
		c.report(src, key, args...)
		return changed, nil
	})
}

func (c *Commands) mergeData(_ *Source, line *command.Context) (dataChange, error) {
	with, err := c.keep(command.Value[*nbt.Compound](line, "nbt"), 0)
	return func(data *nbt.Compound) (int, error) { return min(command.Merge(data, with.(*nbt.Compound)), 1), nil }, err
}

func (c *Commands) removeData(_ *Source, line *command.Context) (dataChange, error) {
	path := command.Value[*command.Path](line, "path")
	return func(data *nbt.Compound) (int, error) {
		if err := c.walk(data, path); err != nil {
			return 0, err
		}
		removed, moved := path.Remove(data)
		c.work(moved / movedPerWork)
		return removed, nil
	}, nil
}
