package vm

import (
	"encoding/binary"
	"testing"

	"github.com/sirin-interact/gopher/roma/classfile"
	"github.com/sirin-interact/gopher/roma/opcode"
)

// testPool builds the constant pool of a test, the way a class file would.
type testPool struct {
	bytes []byte
	at    map[string]uint16
}

func newPool() *testPool { return &testPool{at: map[string]uint16{}} }

func (b *testPool) put(e []byte) uint16 {
	if i, ok := b.at[string(e)]; ok {
		return i
	}
	i := uint16(len(b.at) + 1)
	b.at[string(e)], b.bytes = i, append(b.bytes, e...)
	return i
}

func (b *testPool) utf8(s string) uint16 {
	return b.put(append(binary.BigEndian.AppendUint16([]byte{classfile.TagUtf8}, uint16(len(s))), s...))
}

func (b *testPool) add(e classfile.Entry) uint16 {
	l := binary.BigEndian.AppendUint16([]byte{e.Tag}, e.A)
	switch e.Tag {
	case classfile.TagInteger:
		l = binary.BigEndian.AppendUint32(l[:1], uint32(e.Bits))
	case classfile.TagNameAndType, classfile.TagFieldref, classfile.TagMethodref, classfile.TagInterfaceMethodref:
		l = binary.BigEndian.AppendUint16(l, e.B)
	}
	return b.put(l)
}

func (b *testPool) class(name string) uint16 {
	return b.add(classfile.Entry{Tag: classfile.TagClass, A: b.utf8(name)})
}

func (b *testPool) nameAndType(name, desc string) uint16 {
	return b.add(classfile.Entry{Tag: classfile.TagNameAndType, A: b.utf8(name), B: b.utf8(desc)})
}

func (b *testPool) method(cls, name, desc string) uint16 {
	return b.add(classfile.Entry{Tag: classfile.TagMethodref, A: b.class(cls), B: b.nameAndType(name, desc)})
}

func (b *testPool) field(cls, name, desc string) uint16 {
	return b.add(classfile.Entry{Tag: classfile.TagFieldref, A: b.class(cls), B: b.nameAndType(name, desc)})
}

// npeMethod makes a class file with one method, and of its Method only what NullMessage reads.
func npeMethod(desc string, static bool, pool *testPool, code []byte, handlers []classfile.Handler) *Method {
	m := &Method{Desc: desc, Access: AccPublic}
	if static {
		m.Access |= AccStatic
	}
	self, super, name, typ, attr := pool.class("T"), pool.class("java/lang/Object"), pool.utf8("m"), pool.utf8(desc), pool.utf8("Code")
	u2 := func(b []byte, l ...uint16) []byte {
		for _, v := range l {
			b = binary.BigEndian.AppendUint16(b, v)
		}
		return b
	}
	b := u2([]byte{0xca, 0xfe, 0xba, 0xbe}, 0, 69, uint16(len(pool.at)+1))
	b = u2(append(b, pool.bytes...), AccPublic, self, super, 0, 0, 1, m.Access, name, typ, 1, attr)
	b = binary.BigEndian.AppendUint32(b, uint32(12+len(code)+8*len(handlers)))
	b = binary.BigEndian.AppendUint32(u2(b, 20, 20), uint32(len(code)))
	b = u2(append(b, code...), uint16(len(handlers)))
	for _, h := range handlers {
		b = u2(b, h.Start, h.End, h.Target, h.Type)
	}
	f, err := classfile.Parse(u2(b, 0, 0))
	if err != nil {
		panic(err)
	}
	m.Class, m.Info = &Class{File: f}, &f.Methods[0]
	return m
}

func concat(parts ...any) []byte {
	var b []byte
	for _, p := range parts {
		switch q := p.(type) {
		case []byte:
			b = append(b, q...)
		case uint8:
			b = append(b, q)
		case int:
			b = append(b, byte(q))
		}
	}
	return b
}

func ref3(i uint16) []byte { return []byte{byte(i >> 8), byte(i)} }

func invokeOp(op uint8, i uint16) []byte { return append([]byte{op}, ref3(i)...) }

func aload(slot byte) []byte          { return []byte{0x19, slot} }
func iload(slot byte) []byte          { return []byte{0x15, slot} }
func branch(op uint8, off int) []byte { return []byte{op, byte(off >> 8), byte(off)} }

func TestNullMessage(t *testing.T) {
	hash := func(p *testPool) uint16 { return p.method("java/lang/Object", "hashCode", "()I") }
	popRet := []byte{0x57, 0xb1}

	// A null parameter of a static method: the placeholder names it.
	p1 := newPool()
	h1 := hash(p1)
	m1 := npeMethod("(Ljava/lang/Object;)V", true, p1, concat(aload(0), invokeOp(opcode.Invokevirtual, h1), popRet), nil)

	// An instance method: slot 0 is this.
	p3 := newPool()
	h3 := hash(p3)
	m3 := npeMethod("()V", false, p3, concat([]byte{0x2a}, invokeOp(opcode.Invokevirtual, h3), popRet), nil)

	// A slot that is neither parameter nor this.
	p4 := newPool()
	h4 := hash(p4)
	m4 := npeMethod("(Ljava/lang/Object;J)V", false, p4, concat(aload(4), invokeOp(opcode.Invokevirtual, h4), popRet), nil)

	// The second parameter of an instance method.
	p5 := newPool()
	h5 := hash(p5)
	m5 := npeMethod("(Ljava/lang/Object;Ljava/lang/Object;)V", false, p5, concat(aload(2), invokeOp(opcode.Invokevirtual, h5), popRet), nil)

	// Two branches push different locals, so the source of the joined stack is unknown.
	p6 := newPool()
	h6 := hash(p6)
	m6 := npeMethod("()V", true, p6, concat(
		iload(0), branch(opcode.Ifne, 10), // 0: if the condition holds go to 10
		aload(1), branch(opcode.Goto, 3), // 5: the other local
		aload(2), // 10
		invokeOp(opcode.Invokevirtual, h6), popRet,
	), nil)

	// An exception handler begins with one unknown slot.
	p7 := newPool()
	h7 := hash(p7)
	m7 := npeMethod("()V", true, p7, concat(
		aload(1), invokeOp(opcode.Invokevirtual, h7), popRet, // 0: the body that may throw
		invokeOp(opcode.Invokevirtual, h7), popRet, // 7: the handler
	), []classfile.Handler{{Start: 0, End: 6, Target: 7}})

	// A static field of another class.
	p8 := newPool()
	out := p8.field("java/lang/System", "out", "Ljava/io/PrintStream;")
	flush := p8.method("java/io/PrintStream", "flush", "()V")
	m8 := npeMethod("()V", true, p8, concat(
		invokeOp(opcode.Getstatic, out), invokeOp(opcode.Invokevirtual, flush), []byte{0xb1},
	), nil)

	// The null constant itself.
	p9 := newPool()
	h9 := hash(p9)
	m9 := npeMethod("()V", true, p9, concat([]byte{0x01}, invokeOp(opcode.Invokevirtual, h9), popRet), nil)

	// An element of an array, with a constant index and with one read from a field.
	p10 := newPool()
	h10 := hash(p10)
	n10 := p10.field("a/B", "n", "I")
	m10 := npeMethod("([Ljava/lang/Object;La/B;)V", false, p10, concat(
		aload(1),                                                // 0: the array
		aload(2), invokeOp(opcode.Getfield, n10), opcode.Aaload, // 2: the index from a field
		invokeOp(opcode.Invokevirtual, h10), popRet,
	), nil)

	// The result of a call that returns null.
	p11 := newPool()
	h11 := hash(p11)
	get := p11.method("a/B", "get", "()La/B;")
	m11 := npeMethod("()V", true, p11, concat(
		invokeOp(opcode.Invokestatic, get), invokeOp(opcode.Invokevirtual, h11), popRet,
	), nil)

	// An element of an array whose index cannot be told.
	p12 := newPool()
	h12 := hash(p12)
	int12 := p12.method("a/B", "int", "()I")
	m12 := npeMethod("()V", true, p12, concat(
		[]byte{0x01}, invokeOp(opcode.Invokestatic, int12), opcode.Aaload,
		invokeOp(opcode.Invokevirtual, h12), popRet,
	), nil)

	// checkcast gives the element of the array, so baload knows byte from boolean.
	p13 := newPool()
	h13 := hash(p13)
	zs := p13.class("[Z")
	m13 := npeMethod("()V", true, p13, concat(
		[]byte{0x01}, invokeOp(opcode.Checkcast, zs), []byte{0x03}, opcode.Baload,
		invokeOp(opcode.Invokevirtual, h13), popRet,
	), nil)

	// Seven fields in a row are deeper than the message goes.
	p14 := newPool()
	h14 := hash(p14)
	b14 := p14.field("a/B", "f", "La/B;")
	chain := []byte{0x2a}
	for i := 0; i < 7; i++ {
		chain = append(chain, invokeOp(opcode.Getfield, b14)...)
	}
	m14 := npeMethod("()V", false, p14, concat(chain, invokeOp(opcode.Invokevirtual, h14), popRet), nil)

	// A field of a field.
	p15 := newPool()
	h15 := hash(p15)
	bb := p15.field("a/B", "b", "La/B;")
	m15 := npeMethod("(La/B;)V", false, p15, concat(
		aload(1), invokeOp(opcode.Getfield, bb), invokeOp(opcode.Invokevirtual, h15), popRet,
	), nil)

	// putfield, arraylength, athrow and monitorenter name the same sources.
	p16 := newPool()
	x16 := p16.field("a/B", "x", "Ljava/lang/Object;")
	m16 := npeMethod("(Ljava/lang/Object;)V", false, p16, concat(
		aload(1), aload(1), invokeOp(opcode.Putfield, x16),
		aload(1), opcode.Arraylength, []byte{0x57},
		aload(1), opcode.Athrow,
		aload(1), opcode.Monitorenter, []byte{0xb1},
	), nil)

	// A constructor cannot meet a null: its receiver comes from new.
	p17 := newPool()
	init := p17.method("a/B", "<init>", "()V")
	m17 := npeMethod("()V", true, p17, concat(
		invokeOp(opcode.New, p17.class("a/B")), []byte{0x59}, invokeOp(opcode.Invokespecial, init), []byte{0xb1},
	), nil)

	// An interface call names the interface.
	p18 := newPool()
	size := p18.method("java/util/List", "size", "()I")
	m18 := npeMethod("()V", true, p18, concat(
		[]byte{0x01}, append([]byte{opcode.Invokeinterface}, ref3(size)...), []byte{0x00, 0x01}, popRet,
	), nil)

	// A private method goes through invokespecial like any other.
	p19 := newPool()
	priv := p19.method("a/B", "priv", "()V")
	m19 := npeMethod("()V", true, p19, concat(
		[]byte{0x01}, invokeOp(opcode.Invokespecial, priv), []byte{0xb1},
	), nil)

	// An instruction that cannot throw has no message.
	p20 := newPool()
	m20 := npeMethod("()V", true, p20, concat(aload(0), []byte{0xb1}), nil)

	// A float store with a conversion before it.
	p21 := newPool()
	m21 := npeMethod("([F)V", false, p21, concat(
		aload(1), []byte{0x10, 0x00}, []byte{0x03}, opcode.I2f, opcode.Fastore,
	), nil)

	// The same store as a value expression, the shape javac writes for it.
	p22 := newPool()
	m22 := npeMethod("([F)V", false, p22, concat(
		aload(1), []byte{0x10, 0x00}, opcode.Fconst1, opcode.DupX2, opcode.Fastore,
	), nil)

	for _, tc := range []struct {
		name string
		m    *Method
		pc   int32
		want string
	}{
		{"float-store", m21, 6, `Cannot store to float array because "<parameter1>" is null`},
		{"float-store-value", m22, 6, `Cannot store to float array because "<parameter1>" is null`},
		{"parameter", m1, 2, `Cannot invoke "Object.hashCode()" because "<parameter1>" is null`},
		{"this", m3, 1, `Cannot invoke "Object.hashCode()" because "this" is null`},
		{"local", m4, 2, `Cannot invoke "Object.hashCode()" because "<local4>" is null`},
		{"second-parameter", m5, 2, `Cannot invoke "Object.hashCode()" because "<parameter2>" is null`},
		{"merged-branches", m6, 12, `Cannot invoke "Object.hashCode()"`},
		{"exception-handler", m7, 7, `Cannot invoke "Object.hashCode()"`},
		{"getstatic", m8, 3, `Cannot invoke "java.io.PrintStream.flush()" because "java.lang.System.out" is null`},
		{"aconst-null", m9, 1, `Cannot invoke "Object.hashCode()" because "null" is null`},
		{"array-index", m10, 8, `Cannot invoke "Object.hashCode()" because "<parameter1>[<parameter2>.n]" is null`},
		{"result-of-call", m11, 3, `Cannot invoke "Object.hashCode()" because the return value of "a.B.get()" is null`},
		{"unknown-index", m12, 5, `Cannot invoke "Object.hashCode()" because "null[...]" is null`},
		{"boolean-array", m13, 6, `Cannot invoke "Object.hashCode()" because "null[0]" is null`},
		{"too-deep", m14, 22, `Cannot invoke "Object.hashCode()" because "f.f.f.f.f" is null`},
		{"field-of-field", m15, 5, `Cannot invoke "Object.hashCode()" because "<parameter1>.b" is null`},
		{"putfield", m16, 4, `Cannot assign field "x" because "<parameter1>" is null`},
		{"arraylength", m16, 9, `Cannot read the array length because "<parameter1>" is null`},
		{"athrow", m16, 13, `Cannot throw exception because "<parameter1>" is null`},
		{"monitorenter", m16, 16, `Cannot enter synchronized block because "<parameter1>" is null`},
		{"constructor", m17, 4, ""},
		{"invokeinterface", m18, 1, `Cannot invoke "java.util.List.size()" because "null" is null`},
		{"private", m19, 1, `Cannot invoke "a.B.priv()" because "null" is null`},
		{"not-null", m20, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := NullMessage(tc.m, tc.pc); got != tc.want {
				t.Errorf("NullMessage = %q, want %q", got, tc.want)
			}
		})
	}
}
