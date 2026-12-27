package session

import (
	"encoding/binary"
	"encoding/hex"
	"errors"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func compound(key string, with ...text.Text) *nbt.Compound {
	c := nbt.NewCompound().Put("translate", key)
	if len(with) > 0 {
		list := &nbt.List{}
		for _, t := range with {
			list.Append(whole(t))
		}
		c.Put("with", list)
	}
	return c
}

// whole returns t as a compound, because all elements of a list have the same type.
func whole(t text.Text) *nbt.Compound {
	if c, ok := t.Value.(*nbt.Compound); ok {
		return c
	}
	s, _ := t.Value.(string)
	return nbt.NewCompound().Put("text", s)
}

func translate(key string, with ...text.Text) text.Text {
	return text.Text{Value: compound(key, with...)}
}

func coloured(color, key string, with ...text.Text) text.Text {
	return text.Text{Value: compound(key, with...).Put("color", color)}
}

// joined shows several texts one after the other.
func joined(first text.Text, rest ...text.Text) text.Text {
	extra := &nbt.List{}
	for _, t := range rest {
		extra.Append(whole(t))
	}
	return text.Text{Value: whole(first).Clone().Put("extra", extra)}
}

// or returns t, or the usual text when t is not set.
func or(t text.Text, key string) text.Text {
	if t.Value == nil {
		return translate(key)
	}
	return t
}

func dashed(id [16]byte) string {
	s := hex.EncodeToString(id[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

// clickable is the name of a player that shows more under the mouse and starts a whisper when it is clicked.
func clickable(name string, id [16]byte) text.Text {
	parts := make([]int32, 4)
	for i := range parts {
		parts[i] = int32(binary.BigEndian.Uint32(id[4*i:]))
	}
	return text.Text{Value: nbt.NewCompound().Put("text", name).Put("insertion", name).
		Put("click_event", nbt.NewCompound().Put("action", "suggest_command").Put("command", "/tell "+name+" ")).
		Put("hover_event", nbt.NewCompound().Put("action", "show_entity").Put("id", "minecraft:player").Put("uuid", parts).Put("name", name))}
}

// ending is an error with a message for the player.
type ending struct {
	message text.Text
	cause   error
}

func (e *ending) Error() string     { return "session: " + e.cause.Error() }
func (e *ending) Unwrap() error     { return e.cause }
func (e *ending) Reason() text.Text { return e.message }

func refusal(cause, key string) *ending { return &ending{translate(key), errors.New(cause)} }
