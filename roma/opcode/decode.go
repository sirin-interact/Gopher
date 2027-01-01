package opcode

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// Inst is an instruction. A is the local, the index of a constant, the value or the pc of the target; B the constant of iinc, the
// dimensions of multianewarray or the count of invokeinterface. For switches A is the default target.
type Inst struct {
	PC, Len int32
	A, B    int32
	Op      uint8
	Wide    bool
}

var errEnd = errors.New("the code ends inside of an instruction")

// Decode reads the instruction at pc.
func Decode(code []byte, pc int) (Inst, error) {
	if pc < 0 || pc >= len(code) {
		return Inst{}, errEnd
	}
	in := Inst{PC: int32(pc), Op: code[pc]}
	b := code[pc+1:]
	need := func(n int) bool { in.Len = int32(n) + 1; return len(b) >= n }
	u2 := func(i int) int32 { return int32(binary.BigEndian.Uint16(b[i:])) }
	ok := true
	switch Table[in.Op].Kind {
	case None:
		if in.Op >= Count {
			return in, fmt.Errorf("unknown instruction %#x at %d", in.Op, pc)
		}
		in.Len = 1
	case Local, Pool1, Type:
		if ok = need(1); ok {
			in.A = int32(b[0])
		}
	case Byte:
		if ok = need(1); ok {
			in.A = int32(int8(b[0]))
		}
	case Short:
		if ok = need(2); ok {
			in.A = int32(int16(u2(0)))
		}
	case Pool:
		if ok = need(2); ok {
			in.A = u2(0)
		}
	case PoolCount, PoolZero:
		if ok = need(4); ok {
			in.A, in.B = u2(0), int32(b[2])
		}
	case PoolDims:
		if ok = need(3); ok {
			in.A, in.B = u2(0), int32(b[2])
		}
	case Inc:
		if ok = need(2); ok {
			in.A, in.B = int32(b[0]), int32(int8(b[1]))
		}
	case Branch:
		if ok = need(2); ok {
			in.A = in.PC + int32(int16(u2(0)))
		}
	case Branch4:
		if ok = need(4); ok {
			in.A = in.PC + int32(binary.BigEndian.Uint32(b))
		}
	case WideKind:
		in.Wide = true
		if ok = need(3); !ok {
			break
		}
		in.Op, in.A = b[0], u2(1)
		switch Table[in.Op].Kind {
		case Local:
		case Inc:
			if ok = need(5); ok {
				in.B = int32(int16(u2(3)))
			}
		default:
			return in, fmt.Errorf("instruction %#x cannot be wide at %d", in.Op, pc)
		}
	default:
		s, n, err := readSwitch(code, pc)
		if err != nil {
			return in, err
		}
		in.A, in.Len = s, int32(n)
	}
	if !ok {
		return in, errEnd
	}
	return in, nil
}

// readSwitch returns the default target and the length of a switch, after checking that it is whole.
func readSwitch(code []byte, pc int) (def int32, n int, err error) {
	at := pc&^3 + 4
	if len(code)-at < 8 {
		return 0, 0, errEnd
	}
	def = int32(pc) + int32(binary.BigEndian.Uint32(code[at:]))
	first := int64(int32(binary.BigEndian.Uint32(code[at+4:])))
	var end int64
	if code[pc] == Lookupswitch {
		if first < 0 {
			return 0, 0, fmt.Errorf("switch with %d keys at %d", first, pc)
		}
		end = int64(at) + 8 + 8*first
	} else {
		if len(code)-at < 12 {
			return 0, 0, errEnd
		}
		last := int64(int32(binary.BigEndian.Uint32(code[at+8:])))
		if last < first {
			return 0, 0, fmt.Errorf("switch from %d to %d at %d", first, last, pc)
		}
		end = int64(at) + 12 + 4*(last-first+1)
	}
	if end > int64(len(code)) {
		return 0, 0, errEnd
	}
	return def, int(end) - pc, nil
}

// SwitchTable has the targets for the keys, as pcs. The keys are sorted; those of a tableswitch follow each other.
type SwitchTable struct {
	Default int32
	Keys    []int32
	Targets []int32
}

// Switch reads the table of the switch at pc.
func Switch(code []byte, pc int) (SwitchTable, error) {
	def, n, err := readSwitch(code, pc)
	if err != nil {
		return SwitchTable{}, err
	}
	s := SwitchTable{Default: def}
	at, end := pc&^3+4, pc+n
	word := func(i int) int32 { return int32(binary.BigEndian.Uint32(code[i:])) }
	if code[pc] == Tableswitch {
		for k, i := word(at+4), at+12; i < end; k, i = k+1, i+4 {
			s.Keys = append(s.Keys, k)
			s.Targets = append(s.Targets, int32(pc)+word(i))
		}
		return s, nil
	}
	for i := at + 8; i < end; i += 8 {
		if k := word(i); len(s.Keys) > 0 && k <= s.Keys[len(s.Keys)-1] {
			return s, fmt.Errorf("the keys of the switch at %d are not in order", pc)
		} else {
			s.Keys = append(s.Keys, k)
		}
		s.Targets = append(s.Targets, int32(pc)+word(i+4))
	}
	return s, nil
}

// IsBranch reports whether A of an instruction is a pc.
func (in *Inst) IsBranch() bool {
	k := Table[in.Op].Kind
	return k == Branch || k == Branch4
}

// IsSwitch reports whether it is a tableswitch or lookupswitch.
func (in *Inst) IsSwitch() bool { return in.Op == Tableswitch || in.Op == Lookupswitch }

// Scan reads a whole method. All targets are at the beginning of an instruction.
func Scan(code []byte) ([]Inst, error) {
	l := make([]Inst, 0, len(code)/2+1)
	for pc := 0; pc < len(code); {
		in, err := Decode(code, pc)
		if err != nil {
			return nil, err
		}
		l = append(l, in)
		pc += int(in.Len)
	}
	if len(l) == 0 {
		return nil, errEnd
	}
	for i := range l {
		switch in := &l[i]; {
		case in.IsBranch():
			if Find(l, in.A) < 0 {
				return nil, fmt.Errorf("the instruction at %d jumps to %d", in.PC, in.A)
			}
		case in.IsSwitch():
			s, err := Switch(code, int(in.PC))
			if err != nil {
				return nil, err
			}
			for _, to := range append(s.Targets, s.Default) {
				if Find(l, to) < 0 {
					return nil, fmt.Errorf("the switch at %d jumps to %d", in.PC, to)
				}
			}
		}
	}
	return l, nil
}

// Find returns the index of the instruction that begins at pc, -1 when none does.
func Find(l []Inst, pc int32) int {
	i := sort.Search(len(l), func(i int) bool { return l[i].PC >= pc })
	if i < len(l) && l[i].PC == pc {
		return i
	}
	return -1
}
