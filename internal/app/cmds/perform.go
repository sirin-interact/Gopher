package cmds

import (
	"errors"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	ruleRegistry = "minecraft:game_rule"
	sequenceRule = "minecraft:max_command_sequence_length"
	forkRule     = "minecraft:max_command_forks"
	usualLimit   = 1 << 16
	mostSources  = 1 << 18 // of all lines together, unless the rule allows one line more
	deepest      = 1 << 15 // functions inside each other, which only counts when the sequence may be longer than usual
	mostCopied   = 1 << 27 // bytes of data
	usualEffort  = 1 << 22 // a step for one source is one, a rule for more commands allows more

	copiedPerWork = 1 << 7 // bytes or elements that are copied with the effort of one step
	movedPerWork  = 1 << 3 // elements of a list that make room for others or are put into another list
	askedPerWork  = 1 << 5 // characters of a written condition that are asked with it
)

// tooLarge is a text of our own, because no version has one for it any more.
const tooLarge = "This is more data than can be stored"

// budget is what the line that somebody typed may still do, with everything it leads to.
type budget struct {
	running     bool
	length      int // commands that it began with
	left, forks int
	depth       int // functions inside each other
	waiting     int // sources of all lines that are not done yet
	copied      int
	effort      int       // left for work that is no command of its own
	blames      *function // whose fault the end is, nil for a line that somebody typed
}

// begin starts a budget unless one is in use. The function it returns ends it.
func (c *Commands) begin(src *Source) (end func()) {
	if c.running {
		return func() {}
	}
	c.budget = c.unused(src)
	return func() {
		c.running = false
		c.closeTrace()
	}
}

// unused is a budget that nothing has been taken from.
func (c *Commands) unused(src *Source) budget {
	left := max(c.limit(src, sequenceRule), 1)
	return budget{running: true, length: left, left: left, forks: c.limit(src, forkRule), effort: max(usualEffort, usualEffort/usualLimit*left)}
}

func (c *Commands) limit(src *Source, name key.Key) int {
	if c.env.Rules == nil || src.Level == nil || c.id(ruleRegistry, name) == registry.None {
		return usualLimit
	}
	return int(c.env.Rules.Rule(src.Level, name))
}

// spend takes one command from the budget. What comes after its end is dropped, which the log hears once.
func (c *Commands) spend() bool {
	c.left--
	if c.left == -1 {
		c.tellEnd("Command execution stopped due to limit (executed " + strconv.Itoa(c.length) + " commands)")
	}
	return c.left >= 0
}

// afford is spend for a step or a command, some of which are free as long as anything is left.
func (c *Commands) afford(stage *command.Context) bool {
	return stage.Bare() && c.left > 0 || c.spend()
}

func (c *Commands) tellEnd(line string) {
	if c.blames != nil {
		c.blame(c.blames, "Function "+string(c.blames.name)+cutShort)
	} else {
		c.env.Print(line)
	}
}

const cutShort = " was stopped because it led to too much, see the game rules max_command_sequence_length and max_command_forks"

// work takes effort from the budget. Without any left everything that comes later is dropped, too.
func (c *Commands) work(n int) bool {
	if c.effort -= n; c.effort >= 0 {
		return true
	}
	c.stop()
	return false
}

// stop ends the budget for a reason of our own.
func (c *Commands) stop() {
	if c.left >= 0 {
		c.left = -1
		c.tellEnd("A command" + cutShort)
	}
}

// keep returns a copy of data that is about to be stored inside of a number of compounds and lists.
func (c *Commands) keep(v any, inside int) (any, error) {
	size := command.Size(v)
	if !c.work(size / copiedPerWork) {
		return nil, errVoid
	}
	if inside+command.Depth(v) > command.Deepest {
		return nil, command.Fail("arguments.nbtpath.too_deep")
	}
	if !command.Storable(v) {
		return nil, command.Fail(tooLarge)
	}
	if err := c.room(size); err != nil {
		return nil, err
	}
	return nbt.Clone(v), nil
}

// room takes a number of bytes that are about to be stored from the budget.
func (c *Commands) room(size int) error {
	if c.copied += size; c.copied > mostCopied {
		return command.Fail(tooLarge)
	}
	return nil
}

// claim is room for data that a line gives to a number of blocks or entities. It may be nil.
func (c *Commands) claim(data *nbt.Compound, times int) error {
	if data == nil {
		return nil
	}
	if err := c.weigh(data); err != nil {
		return err
	}
	return c.room(command.Size(data) * times)
}

var (
	// errVoid is the end of a function that returned nothing. It is no failure, but there is no result either.
	errVoid = errors.New("nothing was returned")
	// errFailed is a failure on purpose, which nobody has to be told about.
	errFailed = errors.New("failed on purpose")
	// errLater means that the rest of a command is in body.
	errLater = errors.New("there is more to do")
	// errLeap means that the rest is the function in leap.
	errLeap = errors.New("a function goes on in another one")
)

// body is the part of a command that waits until the command has begun for all sources of the line.
type body func() (int, error)

// leap is a function that takes the place of the one that calls it, so that those which call themselves at their end are never too deep.
type leap struct {
	f       *function
	lines   []funcLine
	src     *Source
	in      *frame
	returns bool // what the function returns, its caller returns
}

// put is the end of a command that has a body.
func (c *Commands) put(b body) (int, error) {
	c.body, c.leap = b, leap{}
	return 0, errLater
}

// told is a failure that the source knows already.
type told struct{ error }

func (t told) Unwrap() error { return t.error }

// seat is where a line stands.
type seat uint8

const (
	alone seat = iota // in no function
	among             // in a function, before other lines
	final             // at the end of a function
)

// perform runs every step of a line for all sources before the next one, then the command for each of them. A function that nothing of
// the one around it comes after is left to whoever gets errLeap.
func (c *Commands) perform(stages []command.Context, src *Source, at seat) (total int, err error) {
	sources, waiting := []*Source{src}, c.waiting
	defer func() { c.waiting = waiting }()
	last := len(stages) - 1
	for _, stage := range stages[:last] {
		if !c.afford(&stage) {
			return 0, errVoid
		}
		var next []*Source
		most := max(c.forks, 1)
		for _, s := range sources {
			if !c.work(1) {
				return 0, errVoid
			}
			stage.Source = s.now()
			err := stage.Step(func(to command.Source) {
				if len(next) < most {
					next = append(next, to.(*Source))
				}
			})
			switch {
			case len(next) == most:
				err = command.Fail("command.forkLimit", c.forks)
				if c.trace.failure(err); next[0].forked {
					return 0, errVoid
				}
				c.traceAnswer(s, stage.Line, err)
				return 0, err
			case c.effort < 0 && isFailure(err): // what is cut does not know why it failed
				return 0, errVoid
			case err != nil && (!s.forked || !isFailure(err)):
				c.trace.failure(err)
				c.traceAnswer(s, stage.Line, err)
				return 0, err
			}
		}
		sources = next
		if c.waiting = waiting + len(next); c.waiting > max(mostSources, c.forks) { // each of them may run a function that forks again
			c.stop()
			return 0, errVoid
		}
	}
	stage, void := stages[last], true
	settle := func(s *Source, result int, err error) error {
		switch {
		case err == nil:
			void = false
			total += result
			s.tell(true, result)
		case errors.Is(err, errVoid), c.effort < 0 && isFailure(err):
			return nil
		case isFailure(err):
			s.tell(false, 0)
		}
		if c.tripped {
			c.tripped, err = false, misread{command.Fail("command.failed")}
		}
		c.traceEnd(s, &stage, result, err)
		if s.forked && isFailure(err) {
			return nil
		}
		return err
	}
	type begun struct {
		by   *Source
		body body
	}
	var bodies []begun
	for _, s := range sources {
		if !c.afford(&stage) {
			break
		}
		stage.Source = s.now()
		result, err := stage.Execute()
		if err == errLater {
			if len(sources) > 1 {
				bodies = append(bodies, begun{s, c.body})
				continue
			}
			if c.leap.f != nil && c.trace == nil && (at == final && len(s.wants) == 0 || at != alone && s.gives && len(s.wants) == 1) {
				c.leap.returns = s.gives
				return 0, errLeap
			}
			result, err = c.body()
		}
		if err := settle(s, result, err); err != nil {
			return 0, err
		}
		if s.gives { // return run takes the first answer, other words return for each source
			break
		}
	}
	for _, b := range bodies {
		result, err := b.body()
		if err := settle(b.by, result, err); err != nil {
			return 0, err
		}
		if b.by.gives {
			break
		}
	}
	if void {
		return 0, errVoid
	}
	return total, nil
}

// misread is a failure that ends a line for all sources, as if it had not been understood.
type misread struct{ error }

func (m misread) Unwrap() error { return m.error }

// isFailure tells what a line did wrong from what went wrong in the server.
func isFailure(err error) bool {
	var failure *command.Error
	var whole misread
	return !errors.As(err, &whole) && (errors.Is(err, errFailed) || errors.As(err, &failure))
}

// outside hands what follows execute or return to the plugins.
func (c *Commands) outside(src *Source, line *command.Context) (int, error) {
	if src.Outside == nil {
		return 0, misread{line.Blame("command.unknown.command")}
	}
	switch known, err := src.Outside(command.Value[string](line, "command")); {
	case err != nil:
		return 0, err
	case !known:
		return 0, misread{line.Blame("command.unknown.command")}
	}
	return 1, nil
}

func (s *Source) tell(ok bool, result int) {
	for _, want := range s.wants {
		want(ok, result)
	}
}

// want asks for the result of the command at the end of the line.
func (s *Source) want(f func(ok bool, result int)) {
	s.wants = append(s.wants[:len(s.wants):len(s.wants)], f)
}

// turn is a step that changes the source.
func (c *Commands) turn(change func(src *Source, line *command.Context) error) command.Step {
	return func(line *command.Context, next func(command.Source)) error {
		s := *line.Source.(*Source)
		err := change(&s, line)
		if err == nil {
			next(&s)
		}
		return err
	}
}

// fork is a step after which any number of sources go on.
func (c *Commands) fork(run func(src *Source, line *command.Context, next func(Source)) error) command.Step {
	return func(line *command.Context, next func(command.Source)) error {
		err := run(line.Source.(*Source), line, func(s Source) {
			s.forked = true
			next(&s)
		})
		if isFailure(err) { // those that would come behind it are on their own, and there are none
			return nil
		}
		return err
	}
}
