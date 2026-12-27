package remap

import (
	"encoding/binary"
	"fmt"
	"strings"
)

func (w *classWriter) u16(pos int) uint16             { return binary.BigEndian.Uint16(w.body[pos:]) }
func (w *classWriter) u32(pos int) int                { return int(binary.BigEndian.Uint32(w.body[pos:])) }
func (w *classWriter) put(pos int, value uint16)      { binary.BigEndian.PutUint16(w.body[pos:], value) }
func (w *classWriter) textAt(pos int) string          { return w.class.text(w.u16(pos)) }
func (w *classWriter) replaceText(pos int, to string) { w.put(pos, w.addText(to)) }

func (w *classWriter) fieldsMethodsAttributes() {
	pos := 6
	pos += 2 + 2*int(w.u16(pos))
	for _, method := range []bool{false, true} {
		count := int(w.u16(pos))
		pos += 2
		for range count {
			w.declaration(pos+2, method)
			pos = w.attributes(pos + 6)
		}
	}
	if end := w.attributes(pos); end != len(w.body) {
		fail(fmt.Errorf("%d bytes after the last attribute", len(w.body)-end))
	}
}

// declaration renames a member whose name and descriptor indexes start at pos.
func (w *classWriter) declaration(pos int, method bool) {
	m := member{w.textAt(pos), w.textAt(pos + 2)}
	w.replaceText(pos, w.hierarchy.memberName(w.class.name, m, method))
	w.replaceText(pos+2, w.descriptor(m.desc))
}

func (w *classWriter) attributes(pos int) int {
	count := int(w.u16(pos))
	pos += 2
	for range count {
		name, length := w.textAt(pos), w.u32(pos+2)
		pos += 6
		w.attribute(name, pos)
		pos += length
	}
	return pos
}

func (w *classWriter) attribute(name string, pos int) {
	switch name {
	case "Signature":
		w.replaceText(pos, w.signature(w.textAt(pos)))
	case "Code":
		handlers := pos + 8 + w.u32(pos+4)
		w.attributes(handlers + 2 + 8*int(w.u16(handlers)))
	case "Record":
		component := pos + 2
		for range w.u16(pos) {
			w.declaration(component, false)
			component = w.attributes(component + 4)
		}
	case "InnerClasses":
		for i := range int(w.u16(pos)) {
			w.innerClass(pos + 2 + 8*i)
		}
	case "EnclosingMethod":
		if method := w.u16(pos + 2); method != 0 {
			m := w.class.nameAndType(method)
			official := w.hierarchy.memberName(w.class.className(w.u16(pos)), m, true)
			w.put(pos+2, w.addNameAndType(member{official, w.descriptor(m.desc)}))
		}
	case "LocalVariableTable":
		for i := range int(w.u16(pos)) {
			at := pos + 2 + 10*i + 6
			w.replaceText(at, w.descriptor(w.textAt(at)))
		}
	case "LocalVariableTypeTable":
		for i := range int(w.u16(pos)) {
			at := pos + 2 + 10*i + 6
			w.replaceText(at, w.signature(w.textAt(at)))
		}
	case "RuntimeVisibleAnnotations", "RuntimeInvisibleAnnotations":
		w.annotations(pos)
	case "RuntimeVisibleParameterAnnotations", "RuntimeInvisibleParameterAnnotations":
		at := pos + 1
		for range w.body[pos] {
			at = w.annotations(at)
		}
	case "RuntimeVisibleTypeAnnotations", "RuntimeInvisibleTypeAnnotations":
		at := pos + 2
		for range w.u16(pos) {
			at = w.typeAnnotation(at)
		}
	case "AnnotationDefault":
		w.elementValue(pos)
	case "SourceFile":
		official := w.hierarchy.names.class(w.class.name)
		official, _, _ = strings.Cut(official[strings.LastIndexByte(official, '/')+1:], "$")
		w.replaceText(pos, official+".java")
	case "BootstrapMethods", "ConstantValue", "Deprecated", "Exceptions", "LineNumberTable", "MethodParameters", "NestHost", "NestMembers",
		"PermittedSubclasses", "SourceDebugExtension", "StackMapTable", "Synthetic":
	default:
		fail(fmt.Errorf("unknown attribute %s", name))
	}
}

func (w *classWriter) innerClass(pos int) {
	if w.u16(pos+4) == 0 {
		return
	}
	official := w.hierarchy.names.class(w.class.className(w.u16(pos)))
	if i := strings.LastIndexByte(official, '$'); i >= 0 {
		w.replaceText(pos+4, strings.TrimLeft(official[i+1:], "0123456789"))
	}
}

func (w *classWriter) annotations(pos int) int {
	count := int(w.u16(pos))
	pos += 2
	for range count {
		pos = w.annotation(pos)
	}
	return pos
}

func (w *classWriter) annotation(pos int) int {
	desc := w.textAt(pos)
	w.replaceText(pos, w.descriptor(desc))
	pairs := int(w.u16(pos + 2))
	pos += 4
	for range pairs {
		w.replaceText(pos, w.elementName(desc, w.textAt(pos)))
		pos = w.elementValue(pos + 2)
	}
	return pos
}

// elementName maps an annotation element, which is stored without the descriptor of its method.
func (w *classWriter) elementName(annotation, name string) string {
	if c := w.hierarchy.names[strings.Trim(annotation, "L;")]; c != nil {
		for m, official := range c.methods {
			if m.name == name && strings.HasPrefix(m.desc, "()") {
				return official
			}
		}
	}
	return name
}

func (w *classWriter) elementValue(pos int) int {
	switch w.body[pos] {
	case 'e':
		desc := w.textAt(pos + 1)
		constant := w.hierarchy.memberName(strings.Trim(desc, "L;"), member{w.textAt(pos + 3), desc}, false)
		w.replaceText(pos+1, w.descriptor(desc))
		w.replaceText(pos+3, constant)
		return pos + 5
	case 'c':
		w.replaceText(pos+1, w.descriptor(w.textAt(pos+1)))
		return pos + 3
	case '@':
		return w.annotation(pos + 1)
	case '[':
		count := int(w.u16(pos + 1))
		pos += 3
		for range count {
			pos = w.elementValue(pos)
		}
		return pos
	default:
		return pos + 3
	}
}

// typeAnnotation skips the target description (JVMS 4.7.20.1) and the type path in front of the annotation.
func (w *classWriter) typeAnnotation(pos int) int {
	switch target := w.body[pos]; {
	case target <= 0x01, target == 0x16:
		pos += 2
	case target >= 0x13 && target <= 0x15:
		pos++
	case target == 0x40, target == 0x41:
		pos += 3 + 6*int(w.u16(pos+1))
	case target >= 0x47:
		pos += 4
	default:
		pos += 3
	}
	return w.annotation(pos + 1 + 2*int(w.body[pos]))
}
