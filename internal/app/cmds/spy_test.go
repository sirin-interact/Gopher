package cmds

import (
	"errors"

	"github.com/sirin-interact/gopher/internal/domain/command"
)

// spy remembers who ran the command spy, as they were then.
type spy struct{ ran []Source }

var errBroken = errors.New("broken")

// spyOn adds the command spy, which ends in the way that is written behind it: a number, fail, quiet, void or broken.
func spyOn(c *Commands) *spy {
	s := &spy{}
	node := builtin("spy", command.Everyone)
	end := func(n *command.Node, err error) {
		node.Then(n.Do(c.do(func(src *Source, line *command.Context) (int, error) {
			s.ran = append(s.ran, *src)
			result, _ := command.Optional[int32](line, "result")
			return int(result), err
		})))
	}
	end(command.Arg("result", command.Int()), nil)
	end(command.Word("fail"), command.Fail("command.failed"))
	end(command.Word("quiet"), errFailed)
	end(command.Word("void"), errVoid)
	end(command.Word("broken"), errBroken)
	c.add(node)
	c.readFunctions() // some may use it
	return s
}

// names are of those who ran it since the last call.
func (s *spy) names() []string {
	var names []string
	for i := range s.ran {
		names = append(names, lang.Plain(s.ran[i].Name()))
	}
	s.ran = nil
	return names
}
