package session

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	longestChat = 256                 // that clients accept from another player, in UTF-16 units
	keyTime     = 30 * ticksPerSecond // that a client has after the login to fetch its key
	mostWaiting = 4096                // signed messages that a client may leave without an answer
	quotable    = 1024                // messages that plugins can still send to somebody else
)

// proof is what a player needs to say something signed and to read what others have signed. The publisher uses window, lost, flooded
// and read when it sends the messages of a tick.
type proof struct {
	asked   bool            // the client was told that all chat is signed
	excused bool            // the account service could not be asked about its key
	since   uint64          // the tick of the login
	session *signed.Session // that others know, nil before the first one
	expired bool            // so newcomers do not hear of the session
	window  signed.Window
	lost    bool // nobody knows any more what the client has seen, so it gets nothing signed
	flooded bool // it does not answer to signed messages, so it has to go
	read    map[[16]byte]lastRead

	checks  errands
	waiting int           // for checks
	chain   *signed.Chain // belongs to checks
	word    *word         // of the command that runs
}

type lastRead struct {
	session [16]byte
	index   int32
	shown   *text.Text
}

// word is the chat message in a command.
type word struct {
	proof    *signed.Message // nil when nobody can be sure
	signable bool
	refused  bool
}

// speaks reports whether clients sign the message in a command. They do not when it is within another one, such as execute.
func speaks(line string) bool {
	name, _, _ := strings.Cut(line, " ")
	switch strings.TrimPrefix(name, "minecraft:") {
	case "say", "me", "msg", "tell", "w", "teammsg", "tm":
		return true
	}
	return false
}

func (s *Service) checksChat() bool { return s.Settings().Online && s.opt.Notary != nil }

// Enforced reports whether clients that log in now have to sign what they say.
func (s *Service) Enforced() bool {
	return s.Settings().Secure && s.checksChat() && s.opt.Notary.Ready()
}

// secure takes the key of a client. Until the account service has vouched for it, what the player says has to wait.
func (p *Player) secure(session *signed.Session) {
	if !p.s.checksChat() {
		return
	}
	id := p.profile.ID
	p.after(func() error {
		p.proof.chain = nil
		err := p.s.opt.Notary.Vouches(p.ctx, session.Claim(id), session.Voucher)
		if err == nil {
			if p.proof.chain, err = signed.NewChain(id, session); err != nil {
				err = fmt.Errorf("%w: %w", port.ErrForged, err)
			}
		}
		return err
	}, func(err error) {
		switch {
		case p.gone:
		case err == nil && !session.Expired(time.Now().UnixMilli()):
			p.proof.session, p.proof.expired = session, false
			p.tabChanged(tabSession)
		case err == nil:
		case p.proof.asked && errors.Is(err, port.ErrForged):
			p.fault("multiplayer.disconnect.invalid_public_key_signature")
		default:
			p.proof.excused = true
			p.s.log.Warnf("Nobody can check what %s says: %v", p.profile.Name, err)
		}
	})
}

// after calls then on the tick goroutine when check and everything before it is done.
func (p *Player) after(check func() error, then func(error)) {
	p.proof.waiting++
	p.proof.checks.add(func() {
		err := check()
		p.s.opt.Loop.Post(func() {
			p.proof.waiting--
			then(err)
		})
	})
}

// sees takes in which messages the client has seen. It returns false when that ends the session.
func (p *Player) sees(s signed.Seen) ([]*signed.Signature, bool) {
	if p.proof.lost {
		return nil, true
	}
	list, ok := p.proof.window.Take(s)
	return list, ok || p.lose()
}

func (p *Player) passes(n int32) {
	if !p.proof.lost && !p.proof.window.Pass(n) {
		p.lose()
	}
}

// lose is for a client that has not seen what it was sent, for example because a plugin holds back packets.
func (p *Player) lose() bool {
	if p.proof.asked {
		p.fault("multiplayer.disconnect.chat_validation_failed")
		return false
	}
	p.proof.lost, p.proof.window = true, signed.Window{}
	return true
}

var refusals = map[error]string{
	signed.ErrMissing: "chat.disabled.missingProfileKey",
	signed.ErrExpired: "chat.disabled.expiredProfileKey",
	signed.ErrBroken:  "chat.disabled.chain_broken",
	signed.ErrOrder:   "chat.disabled.out_of_order_chat",
	signed.ErrInvalid: "chat.disabled.invalid_signature",
}

// prove calls then when it is clear who has said m, with nil when nobody can be sure and that is allowed. command is the line that
// m is a part of, if any. What a player says stays in order.
func (p *Player) prove(m *signed.Message, command string, then func(*signed.Message)) {
	accept := func(err error) {
		switch {
		case err == nil:
			if m.Late(time.Now().UnixMilli()) {
				p.s.log.Warnf("%s has signed a message more than 5 minutes ago. Is the clock of the player or of the server wrong?", p.profile.Name)
			}
			p.s.said.add(m)
			then(m)
		case p.mustSign(err):
			why := coloured("red", refusals[err])
			p.s.log.Warnf("%s cannot chat: %s", p.profile.Name, p.s.opt.Plain(why))
			p.Send(why)
		default:
			then(nil)
		}
	}
	if m.Signature == nil && p.proof.waiting == 0 {
		accept(signed.ErrMissing)
		return
	}
	p.after(func() error {
		now := time.Now().UnixMilli()
		switch chain := p.proof.chain; {
		case chain == nil:
			return signed.ErrMissing
		case command == "":
			return chain.Check(m, now)
		default:
			return chain.CheckEnd(m, command, now)
		}
	}, accept)
}

// mustSign reports whether a player may not go on without a signature, for this reason.
func (p *Player) mustSign(why error) bool {
	if why != signed.ErrMissing && p.s.Settings().Direct {
		return !p.proof.lost
	}
	fetching := why == signed.ErrMissing && p.proof.session == nil && p.s.now-p.proof.since < keyTime
	return p.proof.asked && !p.proof.excused && !fetching
}

// chat takes a line that everybody should read.
func (p *Player) chat(m in.Chat) {
	seen, ok := p.sees(m.Seen)
	if !ok {
		return
	}
	if p.settings.ChatMode == chatHidden {
		p.viewer.Send(&out.SystemChat{Text: coloured("red", "chat.disabled.options")})
		return
	}
	if p.typed(m.Text, &p.talk.chatHeat, p.s.Settings().ChatLines) {
		said := &signed.Message{Content: m.Text, Time: m.Time, Salt: m.Salt, Seen: seen, Signature: m.Signature}
		p.prove(said, "", func(proof *signed.Message) { p.speak(m.Text, m.Time, m.Salt, proof) })
	}
}

// Speak sends a line to the chat as if the player had typed it.
func (p *Player) Speak(line string) {
	if !p.gone {
		p.speak(line, time.Now().UnixMilli(), 0, nil)
	}
}

func (p *Player) speak(line string, at, salt int64, proof *signed.Message) {
	line = strings.Join(strings.Fields(line), " ")
	if line == "" {
		return
	}
	m := &out.PlayerChat{Name: p.Name(), Sender: p.profile.ID, Content: line, Time: at, Salt: salt, Proof: proof}
	if p.s.opt.TeamNames != nil && p.s.opt.TeamNames(p) { // now, because the player may have left when the line is shown
		m.Name = p.s.opt.NameOf(p)
	}
	said := &Said{Content: text.Plain(line), To: p.s.Players(), Proof: proof}
	if p.s.opt.Events == nil {
		p.say(m, said)
		return
	}
	p.errands.add(func() {
		if err := p.s.events.Chatting(p.ctx, p, said); err != nil || said.Cancelled {
			return
		}
		p.s.opt.Loop.Post(func() { p.say(m, said) })
	})
}

func (p *Player) say(m *out.PlayerChat, said *Said) {
	m.Type = p.s.opt.Data.ID("minecraft:chat_type", "minecraft:chat")
	if said.Line != nil {
		if !said.Unlogged {
			p.s.log.Infof("%s%s", Mark(m.Proof), p.s.opt.Plain(*said.Line))
		}
		if m.Proof == nil {
			p.s.toEach(said.To, &out.SystemChat{Text: *said.Line})
			return
		}
		m.Shown, m.Type = said.Line, registry.None
	} else {
		if !said.Unlogged {
			p.s.log.Infof("%s<%s> %s", Mark(m.Proof), p.s.opt.Plain(m.Name), p.s.opt.Plain(said.Content))
		}
		if shown, plain := said.Content.Value.(string); !plain || shown != m.Content || m.Proof != nil && shown != m.Proof.Content {
			m.Shown = &said.Content
		}
	}
	p.s.Chat(m, said.To)
}

// Mark is what stands in the log before a line of chat, depending on the proof of who has said it.
func Mark(proof *signed.Message) string {
	if proof == nil || proof.Late(time.Now().UnixMilli()) {
		return "[Not Secure] "
	}
	return ""
}

func (p *Player) reading() publish.Reading {
	return publish.Reading(min(p.settings.ChatMode, chatHidden))
}

// all reports whether a list is that of everybody who is in the game now.
func (s *Service) all(list []*Player) bool {
	now := s.Players()
	return len(list) == len(now) && (len(list) == 0 || &list[0] == &now[0])
}

func (s *Service) toEach(to []*Player, m out.Message) {
	if s.all(to) {
		s.opt.Publisher.Readers(m)
		return
	}
	f := s.opt.Publisher.Frame(m)
	if f == nil {
		return
	}
	defer f.Release()
	for _, p := range to {
		if !p.gone && p.settings.ChatMode != chatHidden {
			p.viewer.Queue(f)
		}
	}
}

// Chat sends a message of a player to those who want to read any. Clients count and check these messages, so there is no other way.
// Those who would not accept it from the player get the same words without the claim that they are from it.
func (s *Service) Chat(m *out.PlayerChat, to []*Player) {
	var sender entity.UUID
	if from := s.byID[m.Sender]; from != nil && from.tab.ready && from.claims(m) {
		sender = from.profile.ID
	}
	s.utter(sender, m, to)
}

// Tell is Chat for what a player says with a command. Without a signature clients hear only the words, as from the official server.
func (s *Service) Tell(m *out.PlayerChat, to []*Player) {
	if m.Proof == nil {
		s.utter(entity.UUID{}, m, to)
	} else {
		s.Chat(m, to)
	}
}

// utter gives the words alone to those who do not accept them from the sender, which may be nobody.
func (s *Service) utter(sender entity.UUID, m *out.PlayerChat, to []*Player) {
	words := disguise(m)
	if s.all(to) {
		s.opt.Publisher.Chat(sender, m, words)
		return
	}
	s.opt.Publisher.ChatTo(func(yield func(*publish.Viewer) bool) {
		for _, p := range to {
			if !p.gone && !yield(p.viewer) {
				return
			}
		}
	}, sender, m, words)
}

func disguise(m *out.PlayerChat) *out.DisguisedChat {
	content := text.Plain(m.Content)
	if m.Shown != nil {
		content = *m.Shown
	}
	return &out.DisguisedChat{Text: content, Type: m.Type, Name: m.Name, Target: m.Target}
}

// claims reports whether clients may hear that a message is from p, as far as that is the same for all of them.
func (p *Player) claims(m *out.PlayerChat) bool {
	session := p.proof.session
	if m.Proof == nil {
		return session == nil && text.Units(m.Content) <= longestChat
	}
	return session != nil && !p.proof.expired && session.ID == m.Proof.Session
}

// accepts reports whether the client takes a message for what somebody has said, and notes it then. A client that gets a wrong one
// shows nothing any more of what its sender says. The publisher calls it when the message goes out, from any goroutine.
func (p *Player) accepts(m *out.PlayerChat) bool {
	if m.Proof == nil {
		return !p.proof.asked
	}
	if p.proof.lost || p.proof.window.Waiting() > mostWaiting { // a plugin lets the client stay, which may answer yet
		return false
	}
	last, known := p.proof.read[m.Sender]
	if known && last.session == m.Proof.Session && (m.Proof.Index < last.index || m.Proof.Index == last.index && m.Shown != last.shown) {
		return false
	}
	if p.proof.read == nil {
		p.proof.read = map[[16]byte]lastRead{}
	}
	p.proof.read[m.Sender] = lastRead{m.Proof.Session, m.Proof.Index, m.Shown}
	if p.proof.window.Add(m.Proof.Signature); p.proof.window.Waiting() > mostWaiting {
		if p.proof.asked {
			p.proof.flooded = true
			return true
		}
		p.proof.lost, p.proof.window = true, signed.Window{}
		return false
	}
	return true
}

// Signed returns the proof that the player itself has typed this message in the command that runs now, or nil.
func (p *Player) Signed(content string) *signed.Message {
	if w := p.proof.word; w != nil && w.proof != nil && w.proof.Content == content {
		return w.proof
	}
	return nil
}

// Vouched is Signed for a message that others will read. It returns false and tells the player when there has to be a proof.
func (p *Player) Vouched(content string) (*signed.Message, bool) {
	proof, w := p.Signed(content), p.proof.word
	switch {
	case proof != nil, w == nil, !w.signable, !p.mustSign(signed.ErrMissing):
		return proof, true
	case !w.refused:
		w.refused = true
		p.s.log.Warnf("%s has sent a command without the signature that it needs", p.profile.Name)
		p.Send(coloured("red", "chat.disabled.invalid_command_signature"))
	}
	return nil, false
}

// Quote sends a message to p that somebody has signed not long ago. m is how it looks.
func (p *Player) Quote(signature []byte, m *out.PlayerChat) {
	if p.gone {
		return
	}
	if m.Proof = p.s.said.find(signature); m.Proof != nil {
		m.Sender, m.Content = m.Proof.Sender, m.Proof.Content
		if m.Shown != nil && m.Shown.Value == m.Proof.Content {
			m.Shown = nil
		}
	}
	p.s.Chat(m, []*Player{p})
}

// said keeps the last signed messages, by the beginning of their signatures.
type said struct {
	known map[[16]byte]*signed.Message
	order []*signed.Message
	next  int
}

func (s *said) add(m *signed.Message) {
	if s.known == nil {
		s.known, s.order = make(map[[16]byte]*signed.Message, quotable), make([]*signed.Message, quotable)
	}
	if old := s.order[s.next]; old != nil && s.known[[16]byte(old.Signature[:])] == old {
		delete(s.known, [16]byte(old.Signature[:]))
	}
	s.order[s.next], s.known[[16]byte(m.Signature[:])] = m, m
	s.next = (s.next + 1) % quotable
}

func (s *said) find(signature []byte) *signed.Message {
	if len(signature) != signed.Size {
		return nil
	}
	if m := s.known[[16]byte(signature)]; m != nil && slices.Equal(m.Signature[:], signature) {
		return m
	}
	return nil
}
