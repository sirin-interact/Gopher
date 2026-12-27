// Package nbt implements the Named Binary Tag format.
package nbt

import (
	"errors"
	"fmt"
)

type Kind byte

const (
	End Kind = iota
	Byte
	Short
	Int
	Long
	Float
	Double
	ByteArray
	String
	ListKind
	CompoundKind
	IntArray
	LongArray
)

const (
	MaxDepth = 512
	MaxSize  = 2 << 20 // of a value from the network, see DecodeUntrusted
)

var (
	ErrTruncated = errors.New("nbt: unexpected end of data")
	ErrDepth     = errors.New("nbt: nesting too deep")
	ErrString    = errors.New("nbt: malformed string")
	ErrLength    = errors.New("nbt: invalid length")
	ErrSize      = errors.New("nbt: value too large")
)

var kindNames = [...]string{"end", "byte", "short", "int", "long", "float", "double", "byte array", "string", "list", "compound", "int array", "long array"}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return fmt.Sprintf("kind(%d)", byte(k))
}

func (k Kind) Valid() bool { return k <= LongArray }

// Raw is an undecoded payload that is written back unchanged.
type Raw struct {
	Kind Kind
	Data []byte
}

// KindOf reports the tag kind for a value held in a tree.
// Values are int8, int16, int32, int64, float32, float64, []byte, string, *List, *Compound, []int32, []int64 or Raw.
func KindOf(v any) (Kind, bool) {
	switch v := v.(type) {
	case int8:
		return Byte, true
	case int16:
		return Short, true
	case int32:
		return Int, true
	case int64:
		return Long, true
	case float32:
		return Float, true
	case float64:
		return Double, true
	case []byte:
		return ByteArray, true
	case string:
		return String, true
	case *List:
		return ListKind, v != nil
	case *Compound:
		return CompoundKind, v != nil
	case []int32:
		return IntArray, true
	case []int64:
		return LongArray, true
	case Raw:
		return v.Kind, true
	}
	return End, false
}
