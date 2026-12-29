package console

import (
	"bytes"
	"unicode/utf8"
)

type key rune

// Editing keys are negative, everything else is the typed character.
const (
	keyNone key = -1 - iota
	keyEnter
	keyInterrupt
	keyTab
	keyLeft
	keyRight
	keyWordLeft
	keyWordRight
	keyHome
	keyEnd
	keyUp
	keyDown
	keyBackspace
	keyDelete
	keyCutWord
	keyCutBefore
	keyCutAfter
	keyClear
	keySearch
	keyLeave
)

const escape = 0x1b

var controlKeys = map[byte]key{
	0x01: keyHome, 0x02: keyLeft, 0x03: keyInterrupt, 0x04: keyDelete, 0x05: keyEnd, 0x06: keyRight, 0x08: keyBackspace, 0x09: keyTab,
	0x0a: keyEnter, 0x0b: keyCutAfter, 0x0c: keyClear, 0x0d: keyEnter, 0x07: keyLeave, 0x0e: keyDown, 0x10: keyUp, 0x12: keySearch, 0x15: keyCutBefore, 0x17: keyCutWord, 0x7f: keyBackspace,
}

// The final byte of a sequence, or its number when the final byte is '~'.
var (
	sequenceKeys = map[byte]key{'A': keyUp, 'B': keyDown, 'C': keyRight, 'D': keyLeft, 'H': keyHome, 'F': keyEnd}
	numberedKeys = map[string]key{"1": keyHome, "7": keyHome, "3": keyDelete, "4": keyEnd, "8": keyEnd}
	altKeys      = map[byte]key{'b': keyWordLeft, 'f': keyWordRight, 0x7f: keyCutWord, 0x08: keyCutWord}
)

// decoder turns the bytes of a terminal into keys. It keeps what is incomplete for the next call.
type decoder struct {
	pending []byte
	after   byte // the byte before, to take CR LF as one key
}

func (d *decoder) decode(input []byte, handle func(key)) {
	d.pending = append(d.pending, input...)
	for len(d.pending) > 0 {
		k, size := d.next()
		if size == 0 {
			break
		}
		d.after = d.pending[size-1]
		d.pending = d.pending[size:]
		if k != keyNone {
			handle(k)
		}
	}
	d.pending = append([]byte(nil), d.pending...)
}

func (d *decoder) next() (key, int) {
	first := d.pending[0]
	switch {
	case first == escape:
		return d.sequence()
	case first == '\n' && d.after == '\r':
		return keyNone, 1
	case first < ' ' || first == 0x7f:
		if k, ok := controlKeys[first]; ok {
			return k, 1
		}
		return keyNone, 1
	case !utf8.FullRune(d.pending):
		return keyNone, 0
	}
	r, size := utf8.DecodeRune(d.pending)
	if r == utf8.RuneError || r >= 0x80 && r < 0xa0 {
		return keyNone, size
	}
	return key(r), size
}

func (d *decoder) sequence() (key, int) {
	if len(d.pending) < 2 {
		return keyNone, 0
	}
	switch d.pending[1] {
	case escape:
		return keyNone, 1
	case 'O':
		if len(d.pending) < 3 {
			return keyNone, 0
		}
		return known(sequenceKeys[d.pending[2]]), 3
	case '[':
	default:
		return known(altKeys[d.pending[1]]), 2
	}
	end := 2
	for end < len(d.pending) && d.pending[end] >= ' ' && d.pending[end] < '@' {
		end++
	}
	if end == len(d.pending) {
		return keyNone, 0
	}
	if d.pending[end] < ' ' || d.pending[end] > '~' {
		return keyNone, end
	}
	number, modifier, _ := bytes.Cut(d.pending[2:end], []byte{';'})
	k := known(sequenceKeys[d.pending[end]])
	if d.pending[end] == '~' {
		k = known(numberedKeys[string(number)])
	}
	if len(modifier) > 0 {
		switch k {
		case keyLeft:
			k = keyWordLeft
		case keyRight:
			k = keyWordRight
		}
	}
	return k, end + 1
}

func known(k key) key {
	if k == 0 {
		return keyNone
	}
	return k
}
