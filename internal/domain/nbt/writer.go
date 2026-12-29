package nbt

import (
	"encoding/binary"
	"math"
)

func AppendByte(b []byte, v int8) []byte   { return append(b, byte(v)) }
func AppendShort(b []byte, v int16) []byte { return binary.BigEndian.AppendUint16(b, uint16(v)) }
func AppendInt(b []byte, v int32) []byte   { return binary.BigEndian.AppendUint32(b, uint32(v)) }
func AppendLong(b []byte, v int64) []byte  { return binary.BigEndian.AppendUint64(b, uint64(v)) }

func AppendFloat(b []byte, v float32) []byte {
	return binary.BigEndian.AppendUint32(b, math.Float32bits(v))
}

func AppendDouble(b []byte, v float64) []byte {
	return binary.BigEndian.AppendUint64(b, math.Float64bits(v))
}

// AppendString writes a length-prefixed modified UTF-8 string. Input beyond 65535 bytes is cut at a character boundary.
func AppendString(b []byte, s string) []byte {
	at := len(b)
	b = append(b, 0, 0)
	b = appendMUTF8(b, s, math.MaxUint16)
	binary.BigEndian.PutUint16(b[at:], uint16(len(b)-at-2))
	return b
}

// AppendHeader writes the kind and name that precede a compound entry.
func AppendHeader(b []byte, k Kind, name string) []byte {
	return AppendString(append(b, byte(k)), name)
}

func AppendListHeader(b []byte, k Kind, n int) []byte {
	if n == 0 {
		k = End
	}
	return AppendInt(append(b, byte(k)), int32(n))
}

func AppendLongs(b []byte, v []uint64) []byte {
	b = AppendInt(b, int32(len(v)))
	for _, x := range v {
		b = binary.BigEndian.AppendUint64(b, x)
	}
	return b
}

// deepest is how far the content of one value is written. Readers give up at MaxDepth, and then the whole file around it is lost.
const deepest = MaxDepth - 32

// AppendValue writes the payload of v without kind or name. What is nested too deep is left empty.
func AppendValue(b []byte, v any) []byte { return appendValue(b, v, 0) }

func appendValue(b []byte, v any, depth int) []byte {
	switch v := v.(type) {
	case int8:
		return AppendByte(b, v)
	case int16:
		return AppendShort(b, v)
	case int32:
		return AppendInt(b, v)
	case int64:
		return AppendLong(b, v)
	case float32:
		return AppendFloat(b, v)
	case float64:
		return AppendDouble(b, v)
	case []byte:
		return append(AppendInt(b, int32(len(v))), v...)
	case string:
		return AppendString(b, v)
	case []int32:
		b = AppendInt(b, int32(len(v)))
		for _, x := range v {
			b = AppendInt(b, x)
		}
		return b
	case []int64:
		b = AppendInt(b, int32(len(v)))
		for _, x := range v {
			b = AppendLong(b, x)
		}
		return b
	case Raw:
		return append(b, v.Data...)
	case *List:
		if depth >= deepest {
			return AppendListHeader(b, End, 0)
		}
		b = AppendInt(append(b, byte(v.Kind)), int32(len(v.Items)))
		for _, x := range v.Items {
			b = appendValue(b, x, depth+1)
		}
		return b
	case *Compound:
		if depth >= deepest {
			return append(b, byte(End))
		}
		for k, x := range v.All() {
			kind, _ := KindOf(x)
			b = appendValue(AppendHeader(b, kind, k), x, depth+1)
		}
		return append(b, byte(End))
	}
	panic("nbt: unsupported value type")
}

// Encode appends a named root compound, the form used in files.
func Encode(b []byte, name string, c *Compound) []byte {
	return AppendValue(AppendHeader(b, CompoundKind, name), c)
}

// EncodeNetwork appends a nameless root value. A nil value becomes a single end tag.
func EncodeNetwork(b []byte, v any) []byte {
	k, ok := KindOf(v)
	if !ok {
		return append(b, byte(End))
	}
	return AppendValue(append(b, byte(k)), v)
}
