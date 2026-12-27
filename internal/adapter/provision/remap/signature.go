package remap

import (
	"fmt"
	"strings"
)

// signatureMapper rewrites class names in a generic signature (JVMS 4.7.9.1).
type signatureMapper struct {
	names mapping
	in    string
	pos   int
	out   strings.Builder
}

func (m mapping) signature(text string) (string, error) {
	s := &signatureMapper{names: m, in: text}
	if s.peek() == '<' {
		s.typeParameters()
	}
	for s.pos < len(s.in) {
		switch s.peek() {
		case '(', ')', '^':
			s.copy()
		default:
			s.typeSignature()
		}
	}
	if s.pos > len(s.in) {
		return "", fmt.Errorf("signature %q ends early", text)
	}
	return s.out.String(), nil
}

// peek returns 0 at the end. Reading past the end moves pos beyond the input, which signature reports.
func (s *signatureMapper) peek() byte {
	if s.pos >= len(s.in) {
		return 0
	}
	return s.in[s.pos]
}

func (s *signatureMapper) copy() {
	if c := s.peek(); c != 0 {
		s.out.WriteByte(c)
	}
	s.pos++
}

func (s *signatureMapper) identifier(stop string) string {
	start := min(s.pos, len(s.in))
	length := strings.IndexAny(s.in[start:], stop)
	if length < 0 {
		s.pos = len(s.in) + 1
		return ""
	}
	s.pos = start + length
	return s.in[start:s.pos]
}

func (s *signatureMapper) typeParameters() {
	s.copy()
	for s.pos < len(s.in) && s.peek() != '>' {
		s.out.WriteString(s.identifier(":"))
		for s.peek() == ':' {
			s.copy()
			if s.peek() != ':' && s.peek() != '>' {
				s.typeSignature()
			}
		}
	}
	s.copy()
}

func (s *signatureMapper) typeArguments() {
	if s.peek() != '<' {
		return
	}
	s.copy()
	for s.pos < len(s.in) && s.peek() != '>' {
		switch s.peek() {
		case '*':
			s.copy()
		case '+', '-':
			s.copy()
			s.typeSignature()
		default:
			s.typeSignature()
		}
	}
	s.copy()
}

func (s *signatureMapper) typeSignature() {
	kind := s.peek()
	s.copy()
	switch kind {
	case '[':
		s.typeSignature()
	case 'T':
		s.out.WriteString(s.identifier(";"))
		s.copy()
	case 'L':
		s.classType()
	}
}

func (s *signatureMapper) classType() {
	class := s.identifier("<;.")
	s.out.WriteString(s.names.class(class))
	s.typeArguments()
	for s.peek() == '.' {
		outer := s.names.class(class)
		s.copy()
		class += "$" + s.identifier("<;.")
		s.out.WriteString(strings.TrimPrefix(s.names.class(class), outer+"$"))
		s.typeArguments()
	}
	s.copy()
}
