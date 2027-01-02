// Package wasm writes WebAssembly modules. It knows only what the compiler of Roma needs.
package wasm

import (
	"encoding/binary"
)

// Types of values.
const (
	I32     byte = 0x7f
	I64     byte = 0x7e
	F32     byte = 0x7d
	F64     byte = 0x7c
	Funcref byte = 0x70
	Void    byte = 0x40
)

// Instructions, as the specification calls them.
const (
	Unreachable  byte = 0x00
	Block        byte = 0x02
	Loop         byte = 0x03
	If           byte = 0x04
	Else         byte = 0x05
	End          byte = 0x0b
	Br           byte = 0x0c
	BrIf         byte = 0x0d
	BrTable      byte = 0x0e
	Return       byte = 0x0f
	Call         byte = 0x10
	CallIndirect byte = 0x11
	Drop         byte = 0x1a
	Select       byte = 0x1b
	LocalGet     byte = 0x20
	LocalSet     byte = 0x21
	LocalTee     byte = 0x22

	I32Load    byte = 0x28
	I64Load    byte = 0x29
	F32Load    byte = 0x2a
	F64Load    byte = 0x2b
	I32Load8S  byte = 0x2c
	I32Load8U  byte = 0x2d
	I32Load16S byte = 0x2e
	I32Load16U byte = 0x2f
	I32Store   byte = 0x36
	I64Store   byte = 0x37
	F32Store   byte = 0x38
	F64Store   byte = 0x39
	I32Store8  byte = 0x3a
	I32Store16 byte = 0x3b

	I32Const byte = 0x41
	I64Const byte = 0x42
	F32Const byte = 0x43
	F64Const byte = 0x44

	I32Eqz byte = 0x45
	I32Eq  byte = 0x46
	I32Ne  byte = 0x47
	I32LtS byte = 0x48
	I32LtU byte = 0x49
	I32GtS byte = 0x4a
	I32GtU byte = 0x4b
	I32LeS byte = 0x4c
	I32LeU byte = 0x4d
	I32GeS byte = 0x4e
	I32GeU byte = 0x4f
	I64LeS byte = 0x57
	I64LeU byte = 0x58
	I64GeS byte = 0x59
	I64GeU byte = 0x5a
	I64Eqz byte = 0x50
	I64Eq  byte = 0x51
	I64Ne  byte = 0x52
	I64LtS byte = 0x53
	I64GtS byte = 0x55
	F32Eq  byte = 0x5b
	F32Ne  byte = 0x5c
	F32Lt  byte = 0x5d
	F32Gt  byte = 0x5e
	F32Le  byte = 0x5f
	F32Ge  byte = 0x60
	F64Eq  byte = 0x61
	F64Ne  byte = 0x62
	F64Lt  byte = 0x63
	F64Gt  byte = 0x64
	F64Le  byte = 0x65
	F64Ge  byte = 0x66

	I32Clz  byte = 0x67
	I32Ctz  byte = 0x68
	I32Pop  byte = 0x69
	I32Add  byte = 0x6a
	I32Sub  byte = 0x6b
	I32Mul  byte = 0x6c
	I32DivS byte = 0x6d
	I32RemS byte = 0x6f
	I32And  byte = 0x71
	I32Or   byte = 0x72
	I32Xor  byte = 0x73
	I32Shl  byte = 0x74
	I32ShrS byte = 0x75
	I32ShrU byte = 0x76
	I64Clz  byte = 0x79
	I64Ctz  byte = 0x7a
	I64Pop  byte = 0x7b
	I64Add  byte = 0x7c
	I64Sub  byte = 0x7d
	I64Mul  byte = 0x7e
	I64DivS byte = 0x7f
	I64RemS byte = 0x81
	I64And  byte = 0x83
	I64Or   byte = 0x84
	I64Xor  byte = 0x85
	I64Shl  byte = 0x86
	I64ShrS byte = 0x87
	I64ShrU byte = 0x88

	F32Abs   byte = 0x8b
	F32Neg   byte = 0x8c
	F32Sqrt  byte = 0x91
	F32Add   byte = 0x92
	F32Sub   byte = 0x93
	F32Mul   byte = 0x94
	F32Div   byte = 0x95
	F64Abs   byte = 0x99
	F64Neg   byte = 0x9a
	F64Ceil  byte = 0x9b
	F64Floor byte = 0x9c
	F64Near  byte = 0x9e
	F64Sqrt  byte = 0x9f
	F64Add   byte = 0xa0
	F64Sub   byte = 0xa1
	F64Mul   byte = 0xa2
	F64Div   byte = 0xa3

	I32WrapI64     byte = 0xa7
	I64ExtendI32S  byte = 0xac
	I64ExtendI32U  byte = 0xad
	F32ConvertI32S byte = 0xb2
	F32ConvertI64S byte = 0xb4
	F32DemoteF64   byte = 0xb6
	F64ConvertI32S byte = 0xb7
	F64ConvertI64S byte = 0xb9
	F64PromoteF32  byte = 0xbb
	I32FromF32     byte = 0xbc
	I64FromF64     byte = 0xbd
	F32FromI32     byte = 0xbe
	F64FromI64     byte = 0xbf
	I32Extend8S    byte = 0xc0
	I32Extend16S   byte = 0xc1
)

// Code is the body of a function while it is written.
type Code struct {
	B      []byte
	params int
	locals []byte
}

// NewCode begins a function with a number of parameters.
func NewCode(params int) *Code { return &Code{params: params} }

// Local adds a local and returns its index.
func (c *Code) Local(typ byte) uint32 {
	c.locals = append(c.locals, typ)
	return uint32(c.params + len(c.locals) - 1)
}

// Op writes instructions without operands.
func (c *Code) Op(ops ...byte) { c.B = append(c.B, ops...) }

// Seldom says at the beginning of an If or an Else that the code seldom goes there. The compiler puts it elsewhere.
func (c *Code) Seldom() { c.Op(0x01) }

func (c *Code) u(v uint32) { c.B = binary.AppendUvarint(c.B, uint64(v)) }

// signed LEB128
func (c *Code) s(v int64) {
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v == 0 && b&0x40 == 0 || v == -1 && b&0x40 != 0 {
			c.B = append(c.B, b)
			return
		}
		c.B = append(c.B, b|0x80)
	}
}

// With writes an instruction with an index: a local, a function or the depth of a label.
func (c *Code) With(op byte, i uint32) { c.Op(op); c.u(i) }

func (c *Code) Get(i uint32) { c.With(LocalGet, i) }
func (c *Code) Set(i uint32) { c.With(LocalSet, i) }
func (c *Code) Tee(i uint32) { c.With(LocalTee, i) }

// Begin opens a block, loop or if. typ is Void or the type of its result.
func (c *Code) Begin(op, typ byte) { c.Op(op, typ) }

func (c *Code) Int(v int32)  { c.Op(I32Const); c.s(int64(v)) }
func (c *Code) Long(v int64) { c.Op(I64Const); c.s(v) }
func (c *Code) Float(bits uint32) {
	c.Op(F32Const)
	c.B = binary.LittleEndian.AppendUint32(c.B, bits)
}
func (c *Code) Double(bits uint64) {
	c.Op(F64Const)
	c.B = binary.LittleEndian.AppendUint64(c.B, bits)
}

// Mem writes an access to memory. The alignment is a hint, so the smallest is always right.
func (c *Code) Mem(op byte, offset uint32) { c.Op(op, 0); c.u(offset) }

// Copy moves bytes: to, from, count.
func (c *Code) Copy() { c.B = append(c.B, 0xfc, 10, 0, 0) }

// Atomic accesses need their natural alignment.
const (
	AtomicI32Load   byte = 0x10
	AtomicI64Load   byte = 0x11
	AtomicI32Store  byte = 0x17
	AtomicI64Store  byte = 0x18
	AtomicI32CAS    byte = 0x48
	AtomicI64CAS    byte = 0x49
	AtomicI32Add    byte = 0x1e
	AtomicI64Add    byte = 0x1f
	AtomicI32Swap   byte = 0x41
	AtomicI64Swap   byte = 0x42
	AtomicI32Load8  byte = 0x12
	AtomicI32Load16 byte = 0x13
	AtomicI32Store8 byte = 0x19
	AtomicI32Store6 byte = 0x1a
)

// Pause tells the processor that a loop waits. It is a fence in the format, which the compiler takes for this.
func (c *Code) Pause() { c.Op(0xfe, 3, 0) }

// Wanted pushes whether Go wants the goroutine to stop. It is memory.size in the format, which the compiler takes for this.
func (c *Code) Wanted() { c.Op(0x3f, 0) }

func (c *Code) Atomic(op byte, offset uint32) {
	align := byte(2)
	switch op {
	case AtomicI64Load, AtomicI64Store, AtomicI64CAS, AtomicI64Add, AtomicI64Swap:
		align = 3
	case AtomicI32Load8, AtomicI32Store8:
		align = 0
	case AtomicI32Load16, AtomicI32Store6:
		align = 1
	}
	c.Op(0xfe, op, align)
	c.u(offset)
}

// Saturating conversions, as Java wants them.
const (
	I32FromF32S byte = 0
	I32FromF64S byte = 2
	I64FromF32S byte = 4
	I64FromF64S byte = 6
)

func (c *Code) Trunc(op byte) { c.Op(0xfc, op) }

// Indirect calls a function of table 0.
func (c *Code) Indirect(typ uint32) { c.Op(CallIndirect); c.u(typ); c.u(0) }

// Table writes a br_table.
func (c *Code) Table(targets []uint32, def uint32) {
	c.Op(BrTable)
	c.u(uint32(len(targets)))
	for _, t := range targets {
		c.u(t)
	}
	c.u(def)
}

// Module is written as a whole at the end.
type Module struct {
	types   [][]byte
	byType  map[string]uint32
	imports [][]byte
	funcs   uint32 // imported ones
	decl    []uint32
	bodies  []*Code
	exports [][]byte
	elems   []elem
	memory  []byte
	table   []byte
}

type elem struct{ slot, fn uint32 }

// Type returns the index of the type of a function.
func (m *Module) Type(params []byte, results ...byte) uint32 {
	b := append([]byte{0x60}, binary.AppendUvarint(nil, uint64(len(params)))...)
	b = append(b, params...)
	b = append(binary.AppendUvarint(b, uint64(len(results))), results...)
	if i, ok := m.byType[string(b)]; ok {
		return i
	}
	if m.byType == nil {
		m.byType = map[string]uint32{}
	}
	m.types = append(m.types, b)
	m.byType[string(b)] = uint32(len(m.types) - 1)
	return uint32(len(m.types) - 1)
}

func name(s string) []byte { return append(binary.AppendUvarint(nil, uint64(len(s))), s...) }

func imported(module, field string, kind byte, rest ...byte) []byte {
	return append(append(append(name(module), name(field)...), kind), rest...)
}

// ImportFunc comes before the first Func.
func (m *Module) ImportFunc(module, field string, typ uint32) uint32 {
	m.imports = append(m.imports, imported(module, field, 0, binary.AppendUvarint(nil, uint64(typ))...))
	m.funcs++
	return m.funcs - 1
}

func limits(shared bool, from, to uint32) []byte {
	b := []byte{1}
	if shared {
		b[0] = 3
	}
	return binary.AppendUvarint(binary.AppendUvarint(b, uint64(from)), uint64(to))
}

// ImportMemory imports a shared memory.
func (m *Module) ImportMemory(module, field string, from, to uint32) {
	m.imports = append(m.imports, imported(module, field, 2, limits(false, from, to)...))
}

func (m *Module) ImportTable(module, field string, from, to uint32) {
	m.imports = append(m.imports, imported(module, field, 1, append([]byte{Funcref}, limits(false, from, to)...)...))
}

// Memory and Table define and export what other modules import.
func (m *Module) Memory(export string, from, to uint32) {
	m.memory = limits(false, from, to)
	m.exports = append(m.exports, append(name(export), 2, 0))
}

func (m *Module) Table(export string, size uint32) {
	m.table = append([]byte{Funcref}, limits(false, size, size)...)
	m.exports = append(m.exports, append(name(export), 1, 0))
}

// Func adds a function and returns its index.
func (m *Module) Func(typ uint32, c *Code) uint32 {
	m.decl = append(m.decl, typ)
	m.bodies = append(m.bodies, c)
	return m.funcs + uint32(len(m.bodies)) - 1
}

func (m *Module) Export(field string, fn uint32) {
	m.exports = append(m.exports, binary.AppendUvarint(append(name(field), 0), uint64(fn)))
}

// Elem puts a function into a slot of the imported table when the module is instantiated.
func (m *Module) Elem(slot, fn uint32) { m.elems = append(m.elems, elem{slot, fn}) }

// Bytes is the module.
func (m *Module) Bytes() []byte {
	b := []byte{0, 'a', 's', 'm', 1, 0, 0, 0}
	section := func(id byte, n int, c []byte) {
		if n == 0 {
			return
		}
		h := binary.AppendUvarint(nil, uint64(n))
		b = append(b, id)
		b = binary.AppendUvarint(b, uint64(len(h)+len(c)))
		b = append(append(b, h...), c...)
	}
	join := func(l [][]byte) (o []byte) {
		for _, x := range l {
			o = append(o, x...)
		}
		return o
	}
	section(1, len(m.types), join(m.types))
	section(2, len(m.imports), join(m.imports))
	var d []byte
	for _, t := range m.decl {
		d = binary.AppendUvarint(d, uint64(t))
	}
	section(3, len(m.decl), d)
	if m.table != nil {
		section(4, 1, m.table)
	}
	if m.memory != nil {
		section(5, 1, m.memory)
	}
	section(7, len(m.exports), join(m.exports))
	var e []byte
	for _, x := range m.elems {
		e = append(e, 0)
		c := Code{}
		c.Int(int32(x.slot))
		c.Op(End)
		e = append(e, c.B...)
		e = binary.AppendUvarint(append(e, 1), uint64(x.fn))
	}
	section(9, len(m.elems), e)
	var code []byte
	for _, c := range m.bodies {
		var l []byte
		runs := 0
		for i := 0; i < len(c.locals); {
			j := i
			for j < len(c.locals) && c.locals[j] == c.locals[i] {
				j++
			}
			l = append(binary.AppendUvarint(l, uint64(j-i)), c.locals[i])
			runs++
			i = j
		}
		f := append(binary.AppendUvarint(nil, uint64(runs)), l...)
		f = append(append(f, c.B...), End)
		code = append(binary.AppendUvarint(code, uint64(len(f))), f...)
	}
	section(10, len(m.bodies), code)
	return b
}
