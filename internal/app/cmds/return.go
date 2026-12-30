package cmds

import "github.com/sirin-interact/gopher/internal/domain/command"

// returning is the command that ends a function.
func (c *Commands) returning() *command.Node {
	return builtin("return", command.Gamemaster).Then(
		command.Word("fail").DoBare(c.do(func(src *Source, _ *command.Context) (int, error) {
			c.returns(src.frame, false, 0)
			return 0, errFailed
		})),
		command.Word("run").Via(c.root, c.turn(func(s *Source, _ *command.Context) error {
			f := s.frame
			f.end(false, 0) // until the command says something else
			s.want(func(ok bool, result int) { c.returns(f, ok, result) })
			return nil
		})),
		command.Arg("value", command.Int()).DoBare(c.do(func(src *Source, line *command.Context) (int, error) {
			n := int(command.Value[int32](line, "value"))
			c.returns(src.frame, true, n)
			return n, nil
		})))
}
