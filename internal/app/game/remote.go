package game

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// How long somebody outside waits for plugins, which often answer from other threads: for the first answer, for one more, and at most.
const (
	firstAnswer = 500 * time.Millisecond
	nextAnswer  = 100 * time.Millisecond
	allAnswers  = 2 * time.Second
)

// remote is somebody who sends a command from outside and reads the answers. Plugins send them from any goroutine.
type remote struct {
	game *Game
	news chan struct{}

	mu   sync.Mutex
	said strings.Builder
}

func (*remote) May(int, string) bool { return true }
func (*remote) Name() text.Text      { return text.Plain("Rcon") }

func (r *remote) Send(t text.Text) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.said.WriteString(r.game.lang.Plain(t))
	r.said.WriteByte('\n')
	select {
	case r.news <- struct{}{}:
	default:
	}
}

func (r *remote) answers() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.said.String()
}

// listen returns when nobody seems to have more to say.
func (r *remote) listen(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, allAnswers)
	defer cancel()
	silence := time.NewTimer(firstAnswer)
	defer silence.Stop()
	for {
		select {
		case <-r.news:
			silence.Reset(nextAnswer)
		case <-silence.C:
			return
		case <-ctx.Done():
			return
		}
	}
}

// Census answers a monitoring program that gave its address. The names of plugins are only told with listed. Any goroutine but the one of the ticks.
func (g *Game) Census(ctx context.Context, from string, full, listed bool, x port.Census) port.Census {
	set := g.sessions.Settings()
	x.Online, x.Max, x.Names = len(g.sessions.Players()), set.Max, g.sessions.Names()
	x.MOTD, _ = set.MOTD.Value.(string)
	if g.api != nil {
		g.api.Query(ctx, from, full, listed, set.MOTD, &x)
	}
	return x
}

// Remote runs a line and returns the answers. Any goroutine but the one of the ticks.
func (g *Game) Remote(ctx context.Context, line string) string {
	r := &remote{game: g, news: make(chan struct{}, 1)}
	var leave func() // when plugins may answer
	err := g.opt.Engine.Ask(ctx, func() {
		if g.api != nil && labelOf(line) != stopCommand {
			leave = g.api.RemoteRun(r, line)
			return
		}
		src := g.commands.ConsoleSource(false)
		src.Sender, src.Quiet = r, g.opt.QuietRemote
		g.commands.Run(src, line)
	})
	if err != nil {
		return "The server is stopping"
	}
	if leave != nil {
		r.listen(ctx)
		leave()
	}
	return r.answers()
}
