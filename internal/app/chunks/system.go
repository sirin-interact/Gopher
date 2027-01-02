package chunks

import (
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/light"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	unloadBudget = time.Millisecond
	saveBudget   = time.Millisecond
	settleBudget = time.Millisecond
	tidyBudget   = time.Millisecond / 2

	tidyEvery = 1200 // ticks in which every chunk has one turn
)

type system struct {
	name string
	run  func(*tick.Tick)
}

func (s system) Name() string     { return s.name }
func (s system) Run(t *tick.Tick) { s.run(t) }

// Began says whether there has been a tick, so whether the server has started.
func (s *Service) Began() bool { return s.now > 0 }

func (s *Service) startTick(t *tick.Tick) {
	if s.main == nil {
		return
	}
	s.now++
	s.watchMemory() // now, because slots that are freed in a tick count until its end
	for _, lv := range s.open {
		if !t.Still {
			lv.world.Time++
		}
	}
	if !t.Still {
		s.agePassed()
	}
	s.info.GameTime = s.main.world.Time
	s.settleSome(s.opt.Clock() + settleBudget)
}

func (s *Service) endTick(*tick.Tick) {
	s.nextJoins()
	s.probe()
	s.giveBackLate()
	s.unloadSome(s.opt.Clock() + unloadBudget)
	s.saveSome(s.opt.Clock() + saveBudget)
	s.tidySome(s.opt.Clock() + tidyBudget)
	s.retryFailed()
	s.loadStarts()
}

// loadStarts has the chunks made in which structures begin that reach into new land, once somebody asks what those are. They go again as
// soon as the world has seen them.
func (s *Service) loadStarts() {
	for _, lv := range s.open {
		for _, p := range lv.world.Sought() {
			s.Request(lv.Level, p, true, func(error) {})
		}
	}
}

// tidySome takes back the memory for blocks that are not there any more, also where nothing is ever saved. Otherwise a place where much was
// built and removed would need more of it for as long as it is loaded, and light and searches would look there for what has gone. A
// chunk for which there is no time has to wait for its next turn.
func (s *Service) tidySome(until time.Duration) {
	turn := int(s.now % tidyEvery)
	for _, lv := range s.open {
		for _, c := range lv.loaded[len(lv.loaded)*turn/tidyEvery : len(lv.loaded)*(turn+1)/tidyEvery] {
			if s.opt.Clock() >= until {
				return
			}
			c.column.Compact()
		}
	}
}

// nextJoins decides how many chunks may join before the next light phase, by what the last ones have cost.
func (s *Service) nextJoins() {
	if s.joined > 0 && len(s.jobs) > 0 {
		end := s.litFrom
		for i := range s.jobs {
			end = max(end, s.jobs[i].end)
		}
		cost := (end - s.litFrom) / time.Duration(s.joined)
		s.joinCost = max(cost, (7*s.joinCost+cost)/8, time.Microsecond)
	}
	s.joined = 0
	s.quota = min(max(int(joinLight/s.joinCost), fewestJoins), mostJoins)
	if s.held {
		s.held = false
		s.inbox.again()
	}
}

// watchMemory pauses loading before blocks that change during a tick could find no memory.
func (s *Service) watchMemory() {
	used, limit := s.opt.Memory()
	percent, open := used*100/limit, s.pressed && !s.empty
	switch {
	case !s.pressed && percent >= 90:
		s.pressed = true
		s.loads.pause(true)
	case s.pressed && percent < 85:
		s.pressed = false
		s.loads.pause(false)
	}
	if s.empty = percent >= 97; s.pressed && !s.empty && !open {
		for _, v := range s.viewers {
			for _, t := range v.tickets {
				s.land(t)
			}
		}
	}
	if s.pressed && (s.loading > 0 || percent >= 95) {
		s.narrow()
		s.warnMemory()
	} else if !s.pressed && percent < 70 {
		s.widen()
	}
}

func (s *Service) warnMemory() {
	if s.warned > 0 && s.now < s.warned+repeatWarning {
		return
	}
	s.warned = max(s.now, 1)
	n := 0
	for _, lv := range s.open {
		n += len(lv.loaded)
	}
	used, limit := s.opt.Memory()
	s.log.Warnf("The memory for chunks is nearly full (%d of %d MiB for %d chunks), so other chunks have to wait%s. More memory or a lower view-distance and simulation-distance helps",
		used>>20, limit>>20, n, s.sight)
}

// lighting shares islands and strips of large islands among the workers.
type lighting struct{ s *Service }

type lightJob struct {
	world *world.World
	task  light.Task
	end   time.Duration // 0 until it is done
}

func (lighting) Name() string { return "light" }

func (l lighting) Items(*tick.Tick) int { return l.group(l.s.open) }

func (l lighting) group(levels []*level) int {
	s := l.s
	if s.interrupted() {
		panic("the light cannot be trusted any more")
	}
	clear(s.jobs)
	s.jobs = s.jobs[:0]
	s.litFrom = s.opt.Clock()
	for _, lv := range levels {
		for _, task := range lv.islands.Tasks(lv.world.Changed(), len(s.lights)) {
			s.jobs = append(s.jobs, lightJob{world: lv.world, task: task})
		}
	}
	return len(s.jobs)
}

func (l lighting) Run(_ *tick.Tick, worker, item int) {
	s, k := l.s, l.s.lights[worker]
	if k == nil {
		k = light.NewWorker(s.rules)
	}
	s.lights[worker] = nil // one that panics is half finished, and more jobs follow
	job := &s.jobs[item]
	k.Run(job.world, job.task)
	s.lights[worker] = k
	job.end = s.opt.Clock()
}

// interrupted reports whether a panic has left some light half finished.
func (s *Service) interrupted() bool {
	return slices.ContainsFunc(s.jobs, func(j lightJob) bool { return j.end == 0 })
}

// settleLight lights what has changed since the last tick, because none may follow before the process ends.
// Chunks whose light cannot be computed are marked, so that it is done when they are loaded again.
func (s *Service) settleLight(levels ...*level) {
	defer func() {
		if v := recover(); v != nil {
			s.log.Errorf("Some light could not be computed and is left to the next start: %v", v)
			s.distrustLight()
		}
	}()
	l := lighting{s}
	if n := l.group(levels); n > 0 {
		s.opt.Pool.Do(n, s.opt.Pool.Workers(), func(worker, item int) { l.Run(nil, worker, item) })
	}
}

// distrustLight marks all chunks whose light is out of date, and those that an interrupted job may have written to.
func (s *Service) distrustLight() {
	for _, job := range s.jobs {
		if job.end != 0 {
			continue
		}
		for _, c := range job.task.Island {
			around(c.Pos, 1, func(p geom.ChunkPos, _ int) {
				if n := job.world.Column(p); n != nil {
					n.Unlit()
				}
			})
		}
	}
	for _, lv := range s.open {
		for _, c := range lv.loaded {
			if c.column.NeedsLight() {
				c.column.Unlit()
			}
		}
	}
}
