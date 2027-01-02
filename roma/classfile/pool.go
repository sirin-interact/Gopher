package classfile

import (
	"encoding/binary"
	"fmt"
	"unsafe"
)

// Tags of the constant pool.
const (
	TagUtf8               = 1
	TagInteger            = 3
	TagFloat              = 4
	TagLong               = 5
	TagDouble             = 6
	TagClass              = 7
	TagString             = 8
	TagFieldref           = 9
	TagMethodref          = 10
	TagInterfaceMethodref = 11
	TagNameAndType        = 12
	TagMethodHandle       = 15
	TagMethodType         = 16
	TagDynamic            = 17
	TagInvokeDynamic      = 18
	TagModule             = 19
	TagPackage            = 20
)

// Entry of the constant pool. A and B are the indices in it, for a MethodHandle the kind and the index. Bits is the value of a number,
// an Integer with its sign extended.
type Entry struct {
	Tag  uint8
	A, B uint16
	Bits uint64
}

// Pool is the constant pool where it is in the class file, so that it costs little memory. Parse has checked all indices in it, and only
// those from elsewhere can be wrong.
type Pool struct {
	data []byte
	at   []uint32 // where each entry begins, 0 for none
}

// Move puts the index of the pool into other memory, which room gives.
func (p *Pool) Move(room func(n int) []byte) {
	at := unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(room(4*len(p.at))))), len(p.at))
	copy(at, p.at)
	p.at = at
}

// Len is one more than the last index.
func (p Pool) Len() int { return len(p.at) }

// At takes an entry apart. It is zero when there is none.
func (p Pool) At(i uint16) (e Entry) {
	if int(i) >= len(p.at) || p.at[i] == 0 {
		return Entry{}
	}
	b := p.data[p.at[i]:]
	be := binary.BigEndian
	switch e.Tag = b[0]; e.Tag {
	case TagInteger:
		e.Bits = uint64(int64(int32(be.Uint32(b[1:]))))
	case TagFloat:
		e.Bits = uint64(be.Uint32(b[1:]))
	case TagLong, TagDouble:
		e.Bits = be.Uint64(b[1:])
	case TagClass, TagString, TagMethodType, TagModule, TagPackage:
		e.A = be.Uint16(b[1:])
	case TagFieldref, TagMethodref, TagInterfaceMethodref, TagNameAndType, TagDynamic, TagInvokeDynamic:
		e.A, e.B = be.Uint16(b[1:]), be.Uint16(b[3:])
	case TagMethodHandle:
		e.A, e.B = uint16(b[1]), be.Uint16(b[2:])
	}
	return e
}

func (p Pool) has(i uint16, tags uint32) bool { return tags>>p.Tag(i)&1 != 0 && p.Tag(i) != 0 }

// Tag of an entry, 0 when there is none.
func (p Pool) Tag(i uint16) uint8 {
	if int(i) >= len(p.at) || p.at[i] == 0 {
		return 0
	}
	return p.data[p.at[i]]
}

// Utf8 is the text of an entry, "" when it is none. Texts without special letters are parts of the class file.
func (p Pool) Utf8(i uint16) string {
	if p.Tag(i) != TagUtf8 {
		return ""
	}
	b := p.data[p.at[i]+1:]
	n := int(binary.BigEndian.Uint16(b))
	if b = b[2 : 2+n]; n == 0 {
		return ""
	}
	for _, c := range b {
		if c >= 0x80 || c == 0 {
			s, _ := DecodeMUTF8(b)
			return s
		}
	}
	return unsafe.String(&b[0], n) // nobody writes to a class file
}

// Name is the text that a Class, String, MethodType, Module or Package entry points to, "" when i is none of these.
func (p Pool) Name(i uint16) string {
	if !p.has(i, 1<<TagClass|1<<TagString|1<<TagMethodType|1<<TagModule|1<<TagPackage) {
		return ""
	}
	return p.Utf8(p.At(i).A)
}

// NameAndType of an entry of that kind.
func (p Pool) NameAndType(i uint16) (name, desc string) {
	if p.Tag(i) != TagNameAndType {
		return "", ""
	}
	e := p.At(i)
	return p.Utf8(e.A), p.Utf8(e.B)
}

// Ref takes a field, method or interface method apart. For dynamic entries class is "".
func (p Pool) Ref(i uint16) (class, name, desc string) {
	e := p.At(i)
	switch e.Tag {
	case TagFieldref, TagMethodref, TagInterfaceMethodref:
		class = p.Name(e.A)
	case TagDynamic, TagInvokeDynamic:
	default:
		return "", "", ""
	}
	name, desc = p.NameAndType(e.B)
	return class, name, desc
}

func (r *reader) pool(data []byte) Pool {
	n := int(r.u2())
	if n == 0 || n > len(r.b)/3+2 {
		r.fail("constant pool of %d entries", n)
		return Pool{}
	}
	p := Pool{data, make([]uint32, n)}
	for i := 1; i < n && r.err == nil; i++ {
		p.at[i] = uint32(len(data) - len(r.b))
		switch tag := r.u1(); tag {
		case TagUtf8:
			b := r.take(int(r.u2()))
			for _, c := range b {
				if c >= 0x80 || c == 0 {
					if _, ok := DecodeMUTF8(b); !ok {
						r.fail("text of constant %d", i)
					}
					break
				}
			}
		case TagInteger, TagFloat:
			r.take(4)
		case TagLong, TagDouble:
			r.take(8)
			if i++; i >= n {
				r.fail("constant %d has no room for its second half", i-1)
			}
		case TagClass, TagString, TagMethodType, TagModule, TagPackage:
			r.take(2)
		case TagFieldref, TagMethodref, TagInterfaceMethodref, TagNameAndType, TagDynamic, TagInvokeDynamic:
			r.take(4)
		case TagMethodHandle:
			r.take(3)
		default:
			r.fail("Unknown constant tag %d in class file \x00", tag)
		}
	}
	for i := 1; i < n && r.err == nil; i++ {
		if e := p.At(uint16(i)); !p.valid(e) {
			r.fail("constant %d of kind %d points to a wrong one", i, e.Tag)
		}
	}
	return p
}

func (p Pool) valid(e Entry) bool {
	const text, pair = 1 << TagUtf8, 1 << TagNameAndType
	switch e.Tag {
	case TagClass, TagString, TagMethodType, TagModule, TagPackage:
		return p.has(e.A, text)
	case TagNameAndType:
		return p.has(e.A, text) && p.has(e.B, text)
	case TagFieldref, TagMethodref, TagInterfaceMethodref:
		return p.has(e.A, 1<<TagClass) && p.has(e.B, pair)
	case TagDynamic, TagInvokeDynamic:
		return p.has(e.B, pair) // A counts bootstrap methods, which come at the end of the file
	case TagMethodHandle:
		tags := uint32(1<<TagMethodref | 1<<TagInterfaceMethodref)
		if e.A <= 4 {
			tags = 1 << TagFieldref
		}
		return e.A >= 1 && e.A <= 9 && p.has(e.B, tags)
	}
	return true
}

// reader goes through the file. After an error it gives zeros, so that only loops have to look at it.
type reader struct {
	b   []byte
	err error
}

func (r *reader) fail(format string, a ...any) {
	if r.err == nil {
		r.err = fmt.Errorf(format, a...)
	}
	r.b = nil
}

func (r *reader) take(n int) []byte {
	if n < 0 || n > len(r.b) {
		r.fail("Truncated class file")
		return nil
	}
	b := r.b[:n:n]
	r.b = r.b[n:]
	return b
}

func (r *reader) u1() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u2() uint16 {
	if b := r.take(2); b != nil {
		return binary.BigEndian.Uint16(b)
	}
	return 0
}

func (r *reader) u4() uint32 {
	if b := r.take(4); b != nil {
		return binary.BigEndian.Uint32(b)
	}
	return 0
}
