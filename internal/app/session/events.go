package session

import (
	"context"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Events lets plugins take part. The tick goroutine calls the methods without a context, and afterwards the world may look different.
// A message whose value is nil is not shown to anybody.
type Events interface {
	// Ping, PreLogin, Chatting and Completing run on goroutines of the connection. An error means that no plugin could be asked.
	Ping(context.Context, port.StatusQuery, *port.StatusReply)
	Greeter() func(context.Context, *port.Greeting) (heard bool, err error) // as in port.Door
	PreLogin(context.Context, port.LoginAttempt, *port.Admission) error
	Chatting(context.Context, *Player, *Said) error
	Completing(ctx context.Context, p *Player, line string, c *Completion) error
	// Suggesting is asked before a client gets words for a line.
	Suggesting(p *Player, line string, words *out.Suggestions) bool

	// Linking may change the links that a client gets. ask runs something on the tick goroutine.
	Linking(v *Visitor, links []out.Link, ask func(func()) error) ([]out.Link, error)
	// Configuring lets plugins deal with somebody whose client is being configured, for as long as they like. An error sends him away.
	Configuring(context.Context, *Visitor) error
	// Binding returns the rules that he has to agree to, an empty text for none. ask is as in Linking.
	Binding(v *Visitor, usual string, ask func(func()) error) string
	// Arriving asks whether he may come into the world then, and where. A reason sends him away. find tells where he would begin,
	// and bring changes that later in the tick goroutine; it may be nil.
	Arriving(ctx context.Context, v *Visitor, fresh bool, find func() (Place, error)) (bring func(*Place), reason text.Text, err error)
	// Heard tells what a visitor says meanwhile. Departed comes when he has joined or is gone.
	Heard(*Visitor, in.Message)
	Departed(v *Visitor, joined bool)

	// Login may turn the verdict of the access lists around.
	Login(context.Context, port.LoginAttempt, *port.Admission)
	Joined(p *Player, message *text.Text)
	Left(p *Player, message *text.Text)
	// Changed is called when the player is in another level than before.
	Changed(p *Player, from *tick.Level)

	// Settling may change where a player begins, before it is in the world.
	Settling(p *Player, to *Place)
	// Shown is called when the client shows the world. late says that it never told, and nobody waits any longer.
	Shown(p *Player, late bool)
	// Jumping is asked before a player leaves the ground upwards. It returns where to put the player instead.
	Jumping(p *Player, to *Place) (back Place, ok bool)
	// Failing is asked when a player cannot go where its client says. It returns whether it may all the same.
	Failing(p *Player, to geom.Vec3, x *Mistake) bool
	// Adjusting tells of new settings of a client before anything else knows them.
	Adjusting(p *Player, next in.Settings)
	// ClientTicks reports whether anybody wants to hear when a client's tick ends.
	ClientTicks() bool
	ClientTick(p *Player)

	// False stops what is about to happen.
	Kicking(p *Player, reason *text.Text) bool
	Moving(p *Player, to *Place) bool
	// Follows reports whether Moving has anybody to ask in this tick.
	Follows() bool
	Teleporting(p *Player, to *Place, cause string) bool
	Command(p *Player, line *string) bool
}

// Mistake is why somebody cannot go somewhere, in the order of the plugin API. Warns says whether that gets into the log.
type Mistake struct {
	Why   uint8
	Warns bool
}

const (
	IntoTheUnknown uint8 = iota // a chunk that is not loaded
	TooQuickly
	Wrongly
	IntoBlock
)

// Said is a chat message on its way to the players.
type Said struct {
	Content   text.Text
	To        []*Player
	Line      *text.Text // shown instead of the name and the content
	Unlogged  bool
	Cancelled bool
	Proof     *signed.Message // nil when nobody can be sure who said it
}

// Completion is the answer of plugins to an unfinished command.
type Completion struct {
	List []string    // for the last word
	Tips []text.Text // what clients show beside each of them, unless it is empty
	Done bool        // nobody else is asked
}

// Tip returns what a client shows beside a word, or nil.
func (c *Completion) Tip(i int) *text.Text {
	if i >= len(c.Tips) || c.Tips[i].Value == nil || c.Tips[i].Value == "" {
		return nil
	}
	return &c.Tips[i]
}

// NoEvents is for servers without plugins.
type NoEvents struct{}

var _ Events = NoEvents{}

func (NoEvents) Ping(context.Context, port.StatusQuery, *port.StatusReply)          {}
func (NoEvents) Greeter() func(context.Context, *port.Greeting) (bool, error)       { return nil }
func (NoEvents) PreLogin(context.Context, port.LoginAttempt, *port.Admission) error { return nil }
func (NoEvents) Chatting(context.Context, *Player, *Said) error                     { return nil }
func (NoEvents) Completing(context.Context, *Player, string, *Completion) error     { return nil }
func (NoEvents) Suggesting(*Player, string, *out.Suggestions) bool                  { return true }
func (NoEvents) Login(context.Context, port.LoginAttempt, *port.Admission)          {}
func (NoEvents) Joined(*Player, *text.Text)                                         {}
func (NoEvents) Left(*Player, *text.Text)                                           {}
func (NoEvents) Changed(*Player, *tick.Level)                                       {}
func (NoEvents) Configuring(context.Context, *Visitor) error                        { return nil }
func (NoEvents) Linking(_ *Visitor, links []out.Link, _ func(func()) error) ([]out.Link, error) {
	return links, nil
}
func (NoEvents) Heard(*Visitor, in.Message)                                    {}
func (NoEvents) Departed(*Visitor, bool)                                       {}
func (NoEvents) Binding(_ *Visitor, usual string, _ func(func()) error) string { return usual }
func (NoEvents) Arriving(context.Context, *Visitor, bool, func() (Place, error)) (func(*Place), text.Text, error) {
	return nil, text.Text{}, nil
}
func (NoEvents) Settling(*Player, *Place)                  {}
func (NoEvents) Shown(*Player, bool)                       {}
func (NoEvents) Jumping(*Player, *Place) (Place, bool)     { return Place{}, true }
func (NoEvents) Failing(*Player, geom.Vec3, *Mistake) bool { return false }
func (NoEvents) Adjusting(*Player, in.Settings)            {}
func (NoEvents) ClientTicks() bool                         { return false }
func (NoEvents) ClientTick(*Player)                        {}
func (NoEvents) Kicking(*Player, *text.Text) bool          { return true }
func (NoEvents) Moving(*Player, *Place) bool               { return true }
func (NoEvents) Follows() bool                             { return false }
func (NoEvents) Teleporting(*Player, *Place, string) bool  { return true }
func (NoEvents) Command(*Player, *string) bool             { return true }
