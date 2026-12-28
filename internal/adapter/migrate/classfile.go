package migrate

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// constants is the constant pool of a class file. It names everything that the class refers to.
type constants struct {
	kinds []byte
	at    []int // of the content of each entry
	class []byte
}

const classMagic = 0xCAFEBABE

const (
	utf8Entry   = 1
	classEntry  = 7
	stringEntry = 8
)

// entrySizes are those of the class file format, without the kind and without the text of utf8Entry.
var entrySizes = [...]int{
	utf8Entry: 2, 3: 4, 4: 4, 5: 8, 6: 8, classEntry: 2, stringEntry: 2, 9: 4, 10: 4, 11: 4, 12: 4, 15: 3, 16: 2, 17: 4, 18: 4, 19: 2, 20: 2,
}

var errClassFile = errors.New("not a class file")

func readConstants(class []byte) (constants, error) {
	c := constants{class: class}
	if len(class) < 10 || binary.BigEndian.Uint32(class) != classMagic {
		return c, errClassFile
	}
	count, at := int(binary.BigEndian.Uint16(class[8:])), 10
	c.kinds, c.at = make([]byte, count), make([]int, count)
	for i := 1; i < count; i++ {
		if at >= len(class) {
			return c, errClassFile
		}
		kind := class[at]
		at++
		if int(kind) >= len(entrySizes) || entrySizes[kind] == 0 || at+entrySizes[kind] > len(class) {
			return c, errClassFile
		}
		c.kinds[i], c.at[i] = kind, at
		size := entrySizes[kind]
		if kind == utf8Entry {
			size += int(binary.BigEndian.Uint16(class[at:]))
		}
		if at += size; at > len(class) {
			return c, errClassFile
		}
		if entrySizes[kind] == 8 {
			i++ // long and double take two places
		}
	}
	return c, nil
}

// text returns the text of a utf8Entry, nil when there is none at that place.
func (c *constants) text(entry int) []byte {
	if entry >= len(c.kinds) || c.kinds[entry] != utf8Entry {
		return nil
	}
	at := c.at[entry]
	return c.class[at+2 : at+2+int(binary.BigEndian.Uint16(c.class[at:]))]
}

// name returns the text that a classEntry or a stringEntry points to.
func (c *constants) name(entry int) []byte {
	return c.text(int(binary.BigEndian.Uint16(c.class[c.at[entry]:])))
}

// internals are packages of the server itself, which no API covers.
var internals = [][]byte{[]byte("net/minecraft/"), []byte("org/bukkit/craftbukkit/")}

var internalNames = [][]byte{[]byte("net.minecraft."), []byte("org.bukkit.craftbukkit")}

func startsWithAny(text []byte, prefixes [][]byte) bool {
	for _, p := range prefixes {
		if bytes.HasPrefix(text, p) {
			return true
		}
	}
	return false
}

// use says how a class refers to the inside of the server.
type use struct {
	links bool // it cannot work without its classes
	names bool // it looks for its classes at run time and may do without them
}

func (u *use) add(o use) { u.links, u.names = u.links || o.links, u.names || o.names }

func inspectClass(class []byte) (u use, err error) {
	c, err := readConstants(class)
	if err != nil {
		return u, err
	}
	for i, kind := range c.kinds {
		switch kind {
		case classEntry:
			name := bytes.TrimPrefix(bytes.TrimLeft(c.name(i), "["), []byte("L"))
			u.links = u.links || startsWithAny(name, internals)
		case stringEntry:
			u.names = u.names || startsWithAny(c.name(i), internalNames)
		}
	}
	return u, nil
}
