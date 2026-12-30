package command

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Error is a failure the user of a command should read. It carries a translation key of the client.
type Error struct {
	Key  string
	Args []any
	Line string
	At   int // byte offset in Line, -1 when no place in the line is to blame
}

// Fail reports a failure of a command that was understood.
func Fail(key string, args ...any) *Error { return &Error{Key: key, Args: args, At: -1} }

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.Key)
	for _, a := range e.Args {
		b.WriteByte(' ')
		b.WriteString(plainArg(a))
	}
	return b.String()
}

func (e *Error) Text() text.Text { return Translate(e.Key, e.Args...) }

func (r *Reader) fail(key string, args ...any) *Error { return r.failAt(r.pos, key, args...) }

func (r *Reader) failAt(at int, key string, args ...any) *Error {
	return &Error{Key: key, Args: args, Line: r.line, At: at}
}

const (
	shownBefore = 10
	hereKey     = "command.context.here"
)

// Context shows where in the line the failure is, or returns false when the error has no place.
func (e *Error) Context() (text.Text, bool) {
	if e.At < 0 {
		return text.Text{}, false
	}
	before, after := e.Line[:e.At], e.Line[e.At:]
	parts := make([]any, 0, 4)
	if cut := tail(before, shownBefore); cut > 0 {
		parts = append(parts, literal("..."))
		before = before[cut:]
	}
	if before != "" {
		parts = append(parts, literal(before))
	}
	if after != "" {
		parts = append(parts, literal(after).Put("color", "red").PutBool("underlined", true))
	}
	parts = append(parts, nbt.NewCompound().Put("translate", hereKey).Put("color", "red").PutBool("italic", true))
	click := nbt.NewCompound().Put("action", "suggest_command").Put("command", "/"+e.Line)
	return text.Text{Value: literal("").Put("extra", nbt.NewList(nbt.CompoundKind, parts...)).Put("color", "gray").Put("click_event", click)}, true
}

// Spelled is the failure with its place in the line, as the game writes it inside of other messages.
func (e *Error) Spelled(l *Lang) string {
	why := l.Plain(e.Text())
	if e.At < 0 {
		return why
	}
	before, at := e.Line[:e.At], 0
	for _, r := range before {
		at += utf16.RuneLen(r)
	}
	if cut := tail(before, shownBefore); cut > 0 {
		before = "..." + before[cut:]
	}
	return why + " at position " + strconv.Itoa(at) + ": " + before + "<--[HERE]"
}

// tail returns where the last n characters of s start.
func tail(s string, n int) int {
	at := len(s)
	for ; n > 0 && at > 0; n-- {
		_, size := utf8.DecodeLastRuneInString(s[:at])
		at -= size
	}
	return at
}
