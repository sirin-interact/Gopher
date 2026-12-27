// Package remap gives an obfuscated server jar its official names back, using Mojang's mapping file.
package remap

import (
	"bytes"
	"fmt"
	"strings"
)

type member struct{ name, desc string }

type classMapping struct {
	official        string
	fields, methods map[member]string
}

func (c *classMapping) members(method bool) map[member]string {
	if method {
		return c.methods
	}
	return c.fields
}

// mapping is keyed by obfuscated internal class names.
type mapping map[string]*classMapping

// declaration is a member line whose descriptor still uses official class names.
type declaration struct {
	class      *classMapping
	method     bool
	official   string
	obfuscated string
	desc       string
}

var primitives = map[string]string{
	"void": "V", "boolean": "Z", "byte": "B", "char": "C", "short": "S", "int": "I", "long": "J", "float": "F", "double": "D",
}

// typeDescriptor turns a source type such as "java.lang.String[]" into its descriptor.
func typeDescriptor(source string) string {
	dimensions := 0
	for strings.HasSuffix(source, "[]") {
		source, dimensions = source[:len(source)-2], dimensions+1
	}
	desc, ok := primitives[source]
	if !ok {
		desc = "L" + strings.ReplaceAll(source, ".", "/") + ";"
	}
	return strings.Repeat("[", dimensions) + desc
}

func parseMapping(text []byte) (mapping, error) {
	m := mapping{}
	obfuscated := map[string]string{}
	var declarations []declaration
	var current *classMapping
	number := 0
	for raw := range bytes.Lines(text) {
		number++
		line := strings.TrimRight(string(raw), "\r\n ")
		if line == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		left, right, ok := strings.Cut(line, " -> ")
		if !ok {
			return nil, fmt.Errorf("mapping line %d: no arrow", number)
		}
		if line[0] != ' ' {
			name := strings.ReplaceAll(strings.TrimSuffix(right, ":"), ".", "/")
			if m[name] != nil {
				return nil, fmt.Errorf("mapping line %d: class %s is mapped twice", number, name)
			}
			current = &classMapping{official: strings.ReplaceAll(left, ".", "/"), fields: map[member]string{}, methods: map[member]string{}}
			m[name], obfuscated[current.official] = current, name
			continue
		}
		if current == nil {
			return nil, fmt.Errorf("mapping line %d: member before the first class", number)
		}
		d, inlined, err := parseMember(strings.TrimSpace(left))
		if err != nil {
			return nil, fmt.Errorf("mapping line %d: %w", number, err)
		}
		if !inlined {
			d.class, d.obfuscated = current, right
			declarations = append(declarations, d)
		}
	}
	toObfuscated := func(official string) string {
		if name, ok := obfuscated[official]; ok {
			return name
		}
		return official
	}
	for _, d := range declarations {
		desc, err := mapDescriptor(d.desc, toObfuscated)
		if err != nil {
			return nil, fmt.Errorf("mapping of %s.%s: %w", d.class.official, d.official, err)
		}
		members, key := d.class.members(d.method), member{d.obfuscated, desc}
		if known, ok := members[key]; ok && known != d.official {
			return nil, fmt.Errorf("mapping of %s: %s%s is both %s and %s", d.class.official, key.name, key.desc, known, d.official)
		}
		members[key] = d.official
	}
	return m, nil
}

// parseMember reads "[from:to:]type name[(arguments)][:lines]". Frames inlined from other classes carry a dotted name.
func parseMember(text string) (d declaration, inlined bool, err error) {
	if text != "" && text[0] >= '0' && text[0] <= '9' {
		parts := strings.SplitN(text, ":", 3)
		if len(parts) != 3 {
			return d, false, fmt.Errorf("bad line numbers in %q", text)
		}
		text = parts[2]
	}
	result, rest, ok := strings.Cut(text, " ")
	if !ok {
		return d, false, fmt.Errorf("no member name in %q", text)
	}
	d.official, d.desc = rest, typeDescriptor(result)
	if name, tail, ok := strings.Cut(rest, "("); ok {
		arguments, _, _ := strings.Cut(tail, ")")
		var desc strings.Builder
		if arguments != "" {
			for argument := range strings.SplitSeq(arguments, ",") {
				desc.WriteString(typeDescriptor(argument))
			}
		}
		d.method, d.official, d.desc = true, name, "("+desc.String()+")"+d.desc
	}
	return d, strings.Contains(d.official, "."), nil
}

func (m mapping) class(obfuscated string) string {
	if c := m[obfuscated]; c != nil {
		return c.official
	}
	return obfuscated
}

// mapDescriptor rewrites every class name in a field or method descriptor.
func mapDescriptor(desc string, class func(string) string) (string, error) {
	if !strings.Contains(desc, "L") {
		return desc, nil
	}
	var out strings.Builder
	for i := 0; i < len(desc); i++ {
		out.WriteByte(desc[i])
		if desc[i] != 'L' {
			continue
		}
		length := strings.IndexByte(desc[i:], ';')
		if length < 0 {
			return "", fmt.Errorf("unterminated class name in descriptor %q", desc)
		}
		out.WriteString(class(desc[i+1 : i+length]))
		out.WriteByte(';')
		i += length
	}
	return out.String(), nil
}
