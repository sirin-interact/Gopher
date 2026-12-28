package client

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const (
	maxChat       = 256
	maxMessages   = 64
	seenMessages  = 20 // bits that acknowledge signed messages, which a bot never keeps
	emptyChecksum = 1
)

// Message is a line in the chat of the bot.
type Message struct {
	From string // empty when the server speaks
	Text string
}

func (b *Bot) onPlayerInfo(r *layout.Reader) error {
	const add = 1
	mask := r.U8()
	for range r.VarInt() {
		id := r.UUID()
		if mask&add != 0 {
			name := r.String(maxName)
			if id == b.uuid && !strings.EqualFold(name, b.options.Name) {
				return fmt.Errorf("lists the bot as %q", name)
			}
			b.players[id] = name
			for range r.VarInt() {
				r.String(64)
				r.String(wire.MaxString)
				if r.Bool() {
					r.String(1024)
				}
			}
		} else if _, known := b.players[id]; !known {
			return fmt.Errorf("%w: player %x is not in the list", errOrder, id)
		}
		r.SkipInfo(mask &^ add)
	}
	return nil
}

func (b *Bot) onPlayerInfoRemove(r *layout.Reader) error {
	for range r.VarInt() {
		id := r.UUID()
		if _, known := b.players[id]; !known {
			return fmt.Errorf("%w: player %x is not in the list", errOrder, id)
		}
		delete(b.players, id)
	}
	return nil
}

func (b *Bot) onPlayerChat(r *layout.Reader) error {
	index := r.VarInt()
	if index != b.chatIndex {
		return fmt.Errorf("%w: message %d instead of %d", errOrder, index, b.chatIndex)
	}
	b.chatIndex++
	sender := r.UUID()
	name, known := b.players[sender]
	if !known {
		return fmt.Errorf("%w: sender %x is not in the player list", errOrder, sender)
	}
	r.VarInt()
	if r.Bool() {
		r.Take(signatureSize)
	}
	b.heard(Message{name, r.String(maxChat)})
	return nil
}

func (b *Bot) onServerChat(r *layout.Reader) error {
	b.heard(Message{Text: r.Text()})
	return nil
}

func (b *Bot) onDeleteChat(*layout.Reader) error {
	return errors.New("deletes a signed message, but no message was signed")
}

func (b *Bot) heard(m Message) {
	if len(b.messages) == maxMessages {
		b.messages = append(b.messages[:0], b.messages[1:]...)
	}
	b.messages = append(b.messages, m)
	b.messageCount++
}

// Chat says something as a player.
func (b *Bot) Chat(text string) error {
	if err := checkLine(text); err != nil {
		return err
	}
	if wire.UTF16Len(text) > maxChat {
		return fmt.Errorf("chat message of %d characters, allowed are %d", wire.UTF16Len(text), maxChat)
	}
	return b.act(func() error {
		at := time.Now().UnixMilli()
		salt := rand.Int64()
		b.send("chat", func(w *wire.Writer) {
			w.String(text)
			w.I64(at)
			w.I64(salt)
			w.Bool(b.online)
			if b.online {
				w.Raw(messageSignature(text, at, salt))
			}
			writeLastSeen(w)
		})
		return nil
	})
}

// Message sends data of a plugin or a modified client.
func (b *Bot) Message(channel string, data []byte) error {
	return b.act(func() error {
		b.send("custom_payload", func(w *wire.Writer) {
			w.String(channel)
			w.Raw(data)
		})
		return nil
	})
}

// Command runs a command, written without the slash.
func (b *Bot) Command(line string) error {
	if err := checkLine(line); err != nil {
		return err
	}
	return b.act(func() error {
		b.send("chat_command", func(w *wire.Writer) { w.String(line) })
		return nil
	})
}

// SignedCommand is Command in the form that clients use when an argument of the command is a chat message.
func (b *Bot) SignedCommand(line string) error {
	if err := checkLine(line); err != nil {
		return err
	}
	return b.act(func() error {
		b.send("chat_command_signed", func(w *wire.Writer) {
			w.String(line)
			w.I64(time.Now().UnixMilli())
			w.I64(rand.Int64())
			w.VarInt(0)
			writeLastSeen(w)
		})
		return nil
	})
}

// Payload sends a message on a channel of plugins.
func (b *Bot) Payload(channel string, data []byte) error {
	return b.act(func() error {
		b.send("custom_payload", func(w *wire.Writer) {
			w.String(channel)
			w.Raw(data)
		})
		return nil
	})
}

// Complete asks for the words that can follow a command, written with its slash.
func (b *Bot) Complete(ctx context.Context, line string) ([]string, error) {
	if err := checkLine(line); err != nil {
		return nil, err
	}
	var id int32
	q := &question{}
	err := b.act(func() error {
		b.lastQuestion++
		id = b.lastQuestion
		b.questions[id] = q
		b.send("command_suggestion", func(w *wire.Writer) {
			w.VarInt(id)
			w.String(line)
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = b.await(ctx, func() (bool, error) {
		if !q.answered && b.questions[id] != q {
			return false, fmt.Errorf("complete %q: %w", line, ErrInterrupted)
		}
		return q.answered, nil
	})
	if err != nil {
		return nil, err
	}
	return q.words, nil
}

func writeLastSeen(w *wire.Writer) {
	w.VarInt(0)
	w.Raw(make([]byte, (seenMessages+7)/8))
	w.I8(emptyChecksum)
}

func checkLine(s string) error {
	if s == "" || strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7F || r == '§' }) {
		return fmt.Errorf("%q cannot be said", s)
	}
	return nil
}

// Hear waits for a message that matches, starting with the oldest one that no earlier call has returned or skipped.
func (b *Bot) Hear(ctx context.Context, match func(Message) bool) (found Message, err error) {
	err = b.await(ctx, func() (bool, error) {
		first := max(b.nextMessage, b.messageCount-len(b.messages))
		for i := first; i < b.messageCount; i++ {
			m := b.messages[len(b.messages)-(b.messageCount-i)]
			b.nextMessage = i + 1
			if match(m) {
				found = m
				return true, nil
			}
		}
		return false, nil
	})
	return found, err
}

func (b *Bot) onSuggestions(r *layout.Reader) error {
	id := r.VarInt()
	q := b.questions[id]
	if q == nil {
		return fmt.Errorf("%w: no question with id %d", errOrder, id)
	}
	delete(b.questions, id)
	q.answered = true
	r.VarInt()
	r.VarInt()
	for range r.VarInt() {
		q.words = append(q.words, r.String(wire.MaxString))
		if r.Bool() {
			r.Text()
		}
	}
	return nil
}

const (
	listAdd = iota
	listRemove
	listChange
	teamJoin
	teamLeave
)

func (b *Bot) onBossBar(r *layout.Reader) error {
	id, operation := r.UUID(), r.VarInt()
	if b.bossBars[id] == (operation == listAdd) {
		return fmt.Errorf("%w: operation %d on boss bar %x", errOrder, operation, id)
	}
	b.bossBars[id] = true
	if operation == listRemove {
		delete(b.bossBars, id)
	}
	return nil
}

func (b *Bot) onObjective(r *layout.Reader) error {
	name, method := r.String(wire.MaxString), r.U8()
	if b.objectives[name] == (method == listAdd) {
		return fmt.Errorf("%w: method %d on objective %q", errOrder, method, name)
	}
	b.objectives[name] = true
	if method == listRemove {
		delete(b.objectives, name)
		maps.DeleteFunc(b.scores, func(s score, _ int32) bool { return s.objective == name })
	}
	return nil
}

const sidebar = 1 // the slot

func (b *Bot) onShownObjective(r *layout.Reader) error {
	slot, name := r.VarInt(), r.String(wire.MaxString)
	if name != "" && !b.objectives[name] {
		return fmt.Errorf("%w: no objective %q", errOrder, name)
	}
	if slot == sidebar {
		b.sidebar = name
	}
	return nil
}

func (b *Bot) onScore(r *layout.Reader) error {
	owner, name := r.String(wire.MaxString), r.String(wire.MaxString)
	if !b.objectives[name] {
		return fmt.Errorf("%w: no objective %q", errOrder, name)
	}
	b.scores[score{name, owner}] = r.VarInt()
	return nil
}

func (b *Bot) onResetScore(r *layout.Reader) error {
	owner := r.String(wire.MaxString)
	if r.Bool() {
		delete(b.scores, score{r.String(wire.MaxString), owner})
		return nil
	}
	maps.DeleteFunc(b.scores, func(s score, _ int32) bool { return s.owner == owner })
	return nil
}

// Sidebar returns the scores that the client shows at the side of the screen, nil when there are none.
func (b *Bot) Sidebar() map[string]int32 {
	b.mu.Lock()
	defer b.mu.Unlock()
	var shown map[string]int32
	for s, value := range b.scores {
		if s.objective == b.sidebar {
			if shown == nil {
				shown = map[string]int32{}
			}
			shown[s.owner] = value
		}
	}
	return shown
}

// Team returns the team of somebody, empty for none.
func (b *Bot) Team(member string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	for name, members := range b.teams {
		if members[member] {
			return name
		}
	}
	return ""
}

func (b *Bot) onTeam(r *layout.Reader) error {
	name, method := r.String(wire.MaxString), r.U8()
	team := b.teams[name]
	if (team == nil) != (method == listAdd) {
		return fmt.Errorf("%w: method %d on team %q", errOrder, method, name)
	}
	if method == listAdd {
		team = map[string]bool{}
		b.teams[name] = team
	}
	if method == listAdd || method == listChange {
		r.SkipTeam()
	}
	switch method {
	case listRemove:
		delete(b.teams, name)
	case listAdd, teamJoin:
		for range r.VarInt() {
			member := r.String(wire.MaxString)
			for _, other := range b.teams {
				delete(other, member)
			}
			team[member] = true
		}
	case teamLeave:
		for range r.VarInt() {
			member := r.String(wire.MaxString)
			if !team[member] {
				return fmt.Errorf("%w: %q is not in team %q", errOrder, member, name)
			}
			delete(team, member)
		}
	}
	return nil
}
