package classfile

import "encoding/binary"

// unused are attributes that neither the VM nor the reflection of the library reads.
var unused = map[string]bool{"StackMapTable": true, "LocalVariableTypeTable": true, "RuntimeInvisibleAnnotations": true,
	"RuntimeInvisibleParameterAnnotations": true, "RuntimeInvisibleTypeAnnotations": true}

// Strip returns a copy of a class file without the attributes that nobody needs while the class is loaded. What it does not understand it
// leaves as it is, for Parse.
func Strip(data []byte) []byte {
	r := &reader{b: data}
	r.take(8)
	p := r.pool(data)
	s := &stripper{p: p, out: make([]byte, 0, len(data))}
	r.take(6)
	r.take(2 * int(r.u2()))
	s.copied(data, r)
	for range 2 {
		n := r.u2()
		s.copied(data, r)
		for ; n > 0 && r.err == nil; n-- {
			r.take(6)
			s.copied(data, r)
			s.attributes(r, false)
		}
	}
	if s.attributes(r, false); r.err != nil || len(r.b) > 0 {
		return append([]byte(nil), data...)
	}
	return append([]byte(nil), s.out...)
}

type stripper struct {
	p    Pool
	out  []byte
	done int // how much of the data is dealt with
}

// copied adds what the reader has passed.
func (s *stripper) copied(data []byte, r *reader) {
	if r.err == nil {
		at := len(data) - len(r.b)
		s.out = append(s.out, data[s.done:at]...)
		s.done = at
	}
}

// attributes writes those that are kept. The reader begins at their number.
func (s *stripper) attributes(r *reader, code bool) {
	n, count, kept := r.u2(), len(s.out), uint16(0)
	s.out = binary.BigEndian.AppendUint16(s.out, 0)
	s.done += 2
	for ; n > 0 && r.err == nil; n-- {
		name := r.u2()
		size := r.u4()
		b := r.take(int(size))
		if r.err != nil {
			return
		}
		s.done += 6 + len(b)
		what := s.p.Utf8(name)
		if unused[what] {
			continue
		}
		kept++
		s.out = binary.BigEndian.AppendUint16(s.out, name)
		at := len(s.out)
		s.out = binary.BigEndian.AppendUint32(s.out, size)
		if what != "Code" || code {
			s.out = append(s.out, b...)
			continue
		}
		c := &reader{b: b}
		c.take(4)
		c.take(int(c.u4()))
		c.take(8 * int(c.u2()))
		t := &stripper{p: s.p, out: s.out}
		t.copied(b, c)
		t.attributes(c, true)
		if c.err != nil || len(c.b) > 0 {
			r.fail("code")
			return
		}
		s.out = t.out
		binary.BigEndian.PutUint32(s.out[at:], uint32(len(s.out)-at-4))
	}
	binary.BigEndian.PutUint16(s.out[count:], kept)
}
