package classfile

import (
	"fmt"
	"math/bits"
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
	Text string // of a Utf8 entry
}

// Pool is indexed like the class file. Parse has checked all indices in it, so only those from elsewhere can be wrong.
type Pool []Entry

func (p Pool) has(i uint16, tags uint32) bool {
	return int(i) < len(p) && p[i].Tag != 0 && tags>>p[i].Tag&1 != 0
}

// Tag of an entry, 0 when there is none.
func (p Pool) Tag(i uint16) uint8 {
	if int(i) >= len(p) {
		return 0
	}
	return p[i].Tag
}

// Utf8 is the text of an entry, "" when it is none.
func (p Pool) Utf8(i uint16) string {
	if !p.has(i, 1<<TagUtf8) {
		return ""
	}
	return p[i].Text
}

// Name is the text that a Class, String, MethodType, Module or Package entry points to, "" when i is none of these.
func (p Pool) Name(i uint16) string {
	if !p.has(i, 1<<TagClass|1<<TagString|1<<TagMethodType|1<<TagModule|1<<TagPackage) {
		return ""
	}
	return p[p[i].A].Text
}

// NameAndType of an entry of that kind.
func (p Pool) NameAndType(i uint16) (name, desc string) {
	if !p.has(i, 1<<TagNameAndType) {
		return "", ""
	}
	return p[p[i].A].Text, p[p[i].B].Text
}

// Ref takes a field, method or interface method apart. For dynamic entries class is "".
func (p Pool) Ref(i uint16) (class, name, desc string) {
	switch p.Tag(i) {
	case TagFieldref, TagMethodref, TagInterfaceMethodref:
		class = p.Name(p[i].A)
	case TagDynamic, TagInvokeDynamic:
	default:
		return "", "", ""
	}
	name, desc = p.NameAndType(p[i].B)
	return class, name, desc
}

func (r *reader) pool() Pool {
	n := int(r.u2())
	if n == 0 || n > len(r.b)/3+2 {
		r.fail("constant pool of %d entries", n)
		return nil
	}
	p := make(Pool, n)
	for i := 1; i < n && r.err == nil; i++ {
		e := &p[i]
		e.Tag = r.u1()
		switch e.Tag {
		case TagUtf8:
			var ok bool
			if e.Text, ok = DecodeMUTF8(r.take(int(r.u2()))); !ok {
				r.fail("text of constant %d", i)
			}
		case TagInteger:
			e.Bits = uint64(int64(int32(r.u4())))
		case TagFloat:
			e.Bits = uint64(r.u4())
		case TagLong, TagDouble:
			e.Bits = uint64(r.u4())<<32 | uint64(r.u4())
			if i++; i >= n {
				r.fail("constant %d has no room for its second half", i-1)
			}
		case TagClass, TagString, TagMethodType, TagModule, TagPackage:
			e.A = r.u2()
		case TagFieldref, TagMethodref, TagInterfaceMethodref, TagNameAndType, TagDynamic, TagInvokeDynamic:
			e.A, e.B = r.u2(), r.u2()
		case TagMethodHandle:
			e.A, e.B = uint16(r.u1()), r.u2()
		default:
			r.fail("constant %d has the unknown tag %d", i, e.Tag)
		}
	}
	for i := 1; i < n && r.err == nil; i++ {
		if e := &p[i]; !p.valid(e) {
			r.fail("constant %d of kind %d points to a wrong one", i, e.Tag)
		}
	}
	return p
}

func (p Pool) valid(e *Entry) bool {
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
		r.fail("the file ends too early")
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
		return uint16(b[0])<<8 | uint16(b[1])
	}
	return 0
}

func (r *reader) u4() uint32 {
	if b := r.take(4); b != nil {
		return bits.ReverseBytes32(uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24)
	}
	return 0
}
