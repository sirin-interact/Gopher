package game

import "testing"

func TestEmptyServerPauses(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) { o.PauseAfter = 1 })
	paused := func() (on bool) { r.do(func() { on = r.rest.paused }); return on }
	tock := func() (now int64) { r.do(func() { now = r.levels.info.GameTime }); return now }
	r.until("a pause", paused)
	before, seen := tock(), r.opt.Engine.Progress()
	r.until("a few ticks", func() bool { return r.opt.Engine.Progress() > seen+500 })
	if now := tock(); now != before {
		t.Errorf("the time went on from %d to %d", before, now)
	}
	if r.log.count("Server empty for 1 seconds, pausing") != 1 {
		t.Error("the log does not tell")
	}
	r.join("Alice")
	r.until("time that goes on", func() bool { return !paused() && tock() > before+2 })
}

func TestDeathsOfNamedBeings(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) { o.Obituaries = Obituaries{Named: true} })
	r.join("Alice")
	r.run(`execute at Alice run summon minecraft:cow ~ ~ ~ {CustomName:"Rex",Tags:["x"]}`)
	r.run(`execute at Alice run summon minecraft:cow ~ ~ ~ {Tags:["x"]}`)
	r.run("kill @e[tag=x]")
	r.until("the obituary", func() bool { return r.log.count("Named entity ") == 1 && r.log.count("['Rex'/") == 1 })
}
