package cmds

import (
	"strconv"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
)

// Pace changes how time passes.
type Pace interface {
	Pace() tick.Pace
	SetRate(perSecond float64)
	Freeze(on bool)
	Step(ticks int) bool
	StopStep() bool
	Sprint(ticks int) bool
	StopSprint() bool
	Percentiles() (half, most, nearly time.Duration, sample int)
}

func (c *Commands) addPace() {
	if c.env.Pace == nil {
		return
	}
	p := c.env.Pace
	words := func(list ...string) func(*command.Completion) {
		return func(q *command.Completion) { q.Words(list...) }
	}
	freeze := func(on bool) command.Run {
		return c.do(func(src *Source, _ *command.Context) (int, error) { return c.freeze(src, on) })
	}
	step := c.do(c.step)
	stop := func(what string, end func() bool) command.Run {
		return c.do(func(src *Source, _ *command.Context) (int, error) {
			if !end() {
				return 0, command.Fail("commands.tick." + what + ".stop.fail")
			}
			c.report(src, "commands.tick."+what+".stop.success")
			return 1, nil
		})
	}
	c.add(builtin("tick", command.Admin).Then(
		command.Word("query").Do(c.do(c.askPace)),
		command.Word("rate").Then(command.Arg("rate", command.Float(tick.SlowRate, tick.FastRate)).Hint(words("20")).Do(c.do(func(src *Source, line *command.Context) (int, error) {
			rate := command.Value[float32](line, "rate")
			p.SetRate(float64(rate))
			c.report(src, "commands.tick.rate.success", oneDigit(float64(rate)))
			return int(rate), nil
		}))),
		command.Word("step").Do(step).Then(command.Word("stop").Do(stop("step", p.StopStep)), command.Arg("time", command.Time(1)).Hint(words("1t", "1s")).Do(step)),
		command.Word("sprint").Then(command.Word("stop").Do(stop("sprint", p.StopSprint)), command.Arg("time", command.Time(1)).Hint(words("60s", "1d", "3d")).Do(c.do(c.sprint))),
		command.Word("unfreeze").Do(freeze(false)), command.Word("freeze").Do(freeze(true))))
}

func oneDigit(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

func millis(d time.Duration) string { return oneDigit(float64(d) / float64(time.Millisecond)) }

func (c *Commands) freeze(src *Source, on bool) (int, error) {
	p := c.env.Pace
	if on {
		p.StopSprint()
		p.StopStep()
	}
	if p.Freeze(on); on {
		c.report(src, "commands.tick.status.frozen")
		return 1, nil
	}
	c.report(src, "commands.tick.status.running")
	return 0, nil
}

func (c *Commands) step(src *Source, line *command.Context) (int, error) {
	n, ok := command.Optional[int32](line, "time")
	if !ok {
		n = 1
	}
	if !c.env.Pace.Step(int(n)) {
		return 0, command.Fail("commands.tick.step.fail")
	}
	c.report(src, "commands.tick.step.success", n)
	return 1, nil
}

func (c *Commands) sprint(src *Source, line *command.Context) (int, error) {
	if c.env.Pace.Sprint(int(command.Value[int32](line, "time"))) {
		c.report(src, "commands.tick.sprint.stop.success")
	}
	c.report(src, "commands.tick.status.sprinting")
	return 1, nil
}

func (c *Commands) askPace(src *Source, _ *command.Context) (int, error) {
	now, rates := c.env.Pace.Pace(), Rates{}
	if c.env.Rates != nil {
		rates = c.env.Rates()
	}
	usual, rate, wanted := rates.MSPT[0], oneDigit(now.Rate), time.Duration(float64(time.Second)/now.Rate)
	switch {
	case now.Sprint > 0:
		c.answer(src, "commands.tick.status.sprinting")
		c.answer(src, "commands.tick.query.rate.sprinting", rate, millis(usual))
	default:
		status := "commands.tick.status.running"
		if now.Frozen {
			status = "commands.tick.status.frozen"
		} else if usual > wanted {
			status = "commands.tick.status.lagging"
		}
		c.answer(src, status)
		c.answer(src, "commands.tick.query.rate.running", rate, millis(usual), millis(wanted))
	}
	half, most, nearly, n := c.env.Pace.Percentiles()
	c.answer(src, "commands.tick.query.percentiles", millis(half), millis(most), millis(nearly), n)
	return int(now.Rate), nil
}

// Sprinted tells operators and the console that a sprint is over.
func (c *Commands) Sprinted(ticks int, took time.Duration) {
	ticks = max(ticks, 1)
	each := float64(took) / float64(time.Millisecond) / float64(ticks)
	perSecond := int(1000 / max(each, 1e-6))
	c.report(c.ConsoleSource(false), "commands.tick.sprint.report", perSecond, strconv.FormatFloat(each, 'f', 2, 64))
}
