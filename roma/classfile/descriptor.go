package classfile

import "strings"

// TypeLen is the length of the type at the beginning of s, 0 when there is none. V is not a type here.
func TypeLen(s string) int {
	for i := 0; i < len(s) && i < 256; i++ {
		switch s[i] {
		case '[':
		case 'B', 'C', 'D', 'F', 'I', 'J', 'S', 'Z':
			return i + 1
		case 'L':
			if n := strings.IndexByte(s[i:], ';'); n > 1 {
				return i + n + 1
			}
			return 0
		default:
			return 0
		}
	}
	return 0
}

// ArgSlots counts the slots of the arguments in the descriptor of a method, without the receiver. It is -1 for a wrong descriptor.
func ArgSlots(desc string) int {
	if desc == "" || desc[0] != '(' {
		return -1
	}
	n, i := 0, 1
	for i < len(desc) && desc[i] != ')' {
		l := TypeLen(desc[i:])
		if l == 0 {
			return -1
		}
		if n++; desc[i] == 'J' || desc[i] == 'D' {
			n++
		}
		i += l
	}
	if r := i + 1; r >= len(desc) || desc[r:] != "V" && TypeLen(desc[r:]) != len(desc)-r {
		return -1
	}
	return n
}

// Params returns the types of the parameters and of the result of a valid descriptor.
func Params(desc string) (params []string, ret string) {
	s := desc[1:]
	for s[0] != ')' {
		n := TypeLen(s)
		params = append(params, s[:n])
		s = s[n:]
	}
	return params, s[1:]
}

// ReturnKind is the first letter of the type that a valid descriptor returns.
func ReturnKind(desc string) byte { return desc[strings.IndexByte(desc, ')')+1] }
