package publish

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// listener is a client that remembers the lines it got and those it should have got.
type listener struct {
	*Viewer
	picky     bool // refuses some chat messages
	link      *fake.Link
	body      *entity.Entity
	got, want []string
}

type watchedLink struct{ *fake.Link }

func (watchedLink) Watched() bool { return true }

type retainingLink struct {
	*fake.Link
	held []*buf.Frame
}

func (l *retainingLink) QueueShared(f *buf.Frame) {
	f.Retain(1)
	l.held = append(l.held, f)
}

func TestSharedFramesReachTheWriter(t *testing.T) {
	r := newRig(t, 1, nil)
	c := r.join(r.addLevel(1), 0, 0, 2)
	l := &retainingLink{Link: c.link}
	c.Viewer.link = l
	first := r.Frame(&out.SystemChat{Text: text.Plain("all")})
	second := r.Frame(&out.SystemChat{Text: text.Plain("one")})
	r.share(shared{frame: first})
	c.Viewer.Queue(second)
	second.Release()
	r.unshare()
	if !slices.Equal(l.held, []*buf.Frame{first, second}) {
		t.Fatal("the writer did not get the original frames in order")
	}
	for _, f := range l.held {
		if f.Refs.Load() != 1 || len(f.B) == 0 {
			t.Error("the writer should own the last reference")
		}
		f.Release()
	}
}

func (l *listener) read(r *rig) {
	for _, b := range l.link.Take() {
		for _, m := range r.tape.Read(b) {
			switch m := m.(type) {
			case *out.SystemChat:
				l.got = append(l.got, m.Text.Value.(string))
			case *out.PlayerChat:
				l.got = append(l.got, m.Content)
			}
		}
	}
}

func TestSharedMessagesKeepTheirOrder(t *testing.T) {
	r := newRig(t, 4, nil)
	levels := []*tick.Level{r.addLevel(1), r.addLevel(1)}
	for _, l := range levels {
		r.loadAround(l, 3)
	}
	dice := rand.New(rand.NewPCG(7, 8))
	var all []*listener
	line, lines := 0, 0
	next := func(kind string) string { line++; return fmt.Sprint(kind, line) }
	say := func(s string) out.Message { return &out.SystemChat{Text: text.Plain(s)} }
	expect := func(s string, who func(*listener) bool) {
		for _, x := range all {
			if who(x) {
				x.want = append(x.want, s)
			}
		}
	}
	check := func(x *listener) {
		t.Helper()
		if x.read(r); !slices.Equal(x.got, x.want) {
			t.Fatalf("got\n%s\nwant\n%s", strings.Join(x.got, " "), strings.Join(x.want, " "))
		}
		lines += len(x.got)
		x.got, x.want = nil, nil
	}
	for range 20_000 {
		var who *listener
		if len(all) > 0 {
			who = all[dice.IntN(len(all))]
		}
		switch n := dice.IntN(40); {
		case who == nil || n == 0 && len(all) < 30:
			l := levels[dice.IntN(2)]
			x := &listener{body: r.spawn(l, playerType, 0, 0)}
			x.link = &fake.Link{Num: uint32(x.body.ID)}
			if dice.IntN(4) == 0 {
				x.Viewer = r.Add(watchedLink{x.link}, x.body, 2)
			} else {
				x.Viewer = r.Add(x.link, x.body, 2)
			}
			if dice.IntN(3) == 0 {
				x.picky = true
				x.SetAccepts(func(m *out.PlayerChat) bool { return m.Salt == 0 })
			}
			x.Enter(l)
			all = append(all, x)
		case n == 1:
			r.Publisher.Remove(who.Viewer)
			r.tick.Levels[who.levelIndex(levels)].Ents.Remove(who.body.ID, entity.Quit)
			all = slices.DeleteFunc(all, func(o *listener) bool { return o == who })
			check(who)
		case n == 2:
			who.SetReading(Reading(dice.IntN(3)))
		case n == 3:
			who.SetListed()
		case n == 4:
			who.Hide(all[dice.IntN(len(all))].body.UUID)
		case n == 5:
			who.Show(all[dice.IntN(len(all))].body.UUID)
		case n == 6:
			who.CatchUp()
			check(who)
		case n < 10:
			r.publish()
			for _, x := range all {
				check(x)
			}
			if len(r.shared) != 0 {
				t.Fatal("frames are left after a tick")
			}
		case n < 20:
			s := next("own")
			who.Send(say(s))
			who.want = append(who.want, s)
		case n < 23:
			s := next("all")
			r.Everyone(say(s))
			expect(s, func(*listener) bool { return true })
		case n < 26:
			s, l := next("level"), levels[dice.IntN(2)]
			r.Everywhere(l, say(s))
			expect(s, func(x *listener) bool { return x.level.Level == l })
		case n < 29:
			s := next("read")
			r.Readers(say(s))
			expect(s, func(x *listener) bool { return x.reading < ReadsNothing })
		case n < 32:
			s := next("about")
			r.Acquainted(who.body.UUID, say(s))
			expect(s, func(x *listener) bool { return x.listed && !x.Hides(who.body.UUID) })
		default:
			s, words, sender := next("chat"), next("words"), who.body.UUID
			if n == 39 {
				sender = entity.UUID{}
			}
			chat := &out.PlayerChat{Content: s, Salt: int64(n % 2)}
			knows := func(x *listener) bool {
				return sender != entity.UUID{} && x.listed && !x.Hides(sender) && (!x.picky || chat.Salt == 0)
			}
			some := func(*listener) bool { return true }
			if n%3 == 0 {
				some = func(x *listener) bool { return x == who || x.level == who.level }
				r.ChatTo(func(yield func(*Viewer) bool) {
					for _, x := range all {
						if some(x) && !yield(x.Viewer) {
							return
						}
					}
				}, sender, chat, say(words))
			} else {
				r.Chat(sender, chat, say(words))
			}
			expect(s, func(x *listener) bool { return some(x) && x.reading == ReadsAll && knows(x) })
			expect(words, func(x *listener) bool { return some(x) && x.reading == ReadsAll && !knows(x) })
		}
	}
	if lines < 100_000 {
		t.Errorf("only %d lines", lines)
	}
}

func (l *listener) levelIndex(levels []*tick.Level) int {
	return slices.IndexFunc(levels, func(o *tick.Level) bool { return o.Dim.Key == l.body.Dim })
}

func TestManySharedMessagesDoNotPileUp(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	c := r.join(l, 0, 0, 2)
	long := strings.Repeat("x", 1<<20)
	for range 9 {
		r.Everyone(&out.SystemChat{Text: text.Plain(long)})
	}
	if r.sharedBytes > mostShared {
		t.Errorf("%d bytes wait", r.sharedBytes)
	}
	r.publish()
	if n := len(c.link.Take()); n < 9 {
		t.Errorf("%d frames, want at least 9", n)
	}
	f := buf.Get(4)
	f.B = append(f.B, 1)
	r.leave(c)
	r.Everyone(&out.SystemChat{Text: text.Plain("late")})
	if c.Viewer.Queue(f); len(c.link.Take()) != 1 {
		t.Error("somebody who has left gets what others get")
	}
	f.Release()
}

func TestSharedMessagesBetweenTheStepsAreNotLost(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(1)
	var all []*listener
	for range 20 {
		c := r.join(l, 0, 0, 2)
		all = append(all, &listener{Viewer: c.Viewer, link: c.link, body: c.body})
	}
	var want []string
	for _, s := range r.steps {
		if n := s.items(&r.tick); n > 0 {
			r.pool.Do(n, r.pool.Workers(), s.run)
		}
		s.Settle(&r.tick)
		want = append(want, s.name)
		r.Everyone(&out.SystemChat{Text: text.Plain(s.name)})
	}
	r.publish()
	for _, x := range all {
		if x.read(r); !slices.Equal(x.got, want) {
			t.Fatalf("got %q, want %q", x.got, want)
		}
	}
}

func TestHiddenFromSomebody(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	a, b, cow := r.join(l, 0, 0, 2), r.join(l, 0, 0, 2), entity.UUID{9}
	for i, x := range []struct {
		do   func()
		want bool
	}{
		{func() {}, false}, {func() { a.Show(cow) }, false}, {func() { a.Hide(cow) }, true}, {func() { a.Hide(cow); b.Hide(cow) }, true},
		{func() { a.Show(cow); a.Show(cow) }, true}, {func() { r.leave(b) }, false}, {func() { b.Hide(cow); b.Show(cow); b.Show(cow) }, false},
		{func() { a.Hide(cow) }, true}, {func() { a.Show(cow) }, false},
	} {
		if x.do(); r.Hidden(cow) != x.want {
			t.Errorf("step %d: hidden %t", i, !x.want)
		}
	}
}
