package config

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// parseProperties reads the format of java.util.Properties into a mapping, so that both kinds of files are read alike.
func parseProperties(data []byte) *yaml.Node {
	text := strings.TrimPrefix(string(data), "\ufeff")
	if !utf8.ValidString(text) {
		text = fromLatin1(text)
	}
	root := &yaml.Node{Kind: yaml.MappingNode}
	for text != "" {
		var line string
		line, text = logicalLine(text)
		if line == "" || line[0] == '#' || line[0] == '!' {
			continue
		}
		key, value := splitProperty(line)
		root.Content = append(root.Content, scalar(unescape(key)), scalar(unescape(value)))
	}
	return root
}

func scalar(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func fromLatin1(s string) string {
	runes := make([]rune, len(s))
	for i := range len(s) {
		runes[i] = rune(s[i])
	}
	return string(runes)
}

// logicalLine takes one line without leading blanks. A backslash at its end joins the next one, except in a comment.
func logicalLine(text string) (line, rest string) {
	line, rest = physicalLine(text)
	if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") || !openEnded(line) {
		return line, rest
	}
	var joined strings.Builder
	for openEnded(line) {
		joined.WriteString(line[:len(line)-1])
		line, rest = physicalLine(rest)
	}
	joined.WriteString(line)
	return joined.String(), rest
}

// physicalLine ends at a line feed, a carriage return or both.
func physicalLine(text string) (line, rest string) {
	line = text
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		line, rest = text[:i], text[i+1:]
		if text[i] == '\r' {
			rest = strings.TrimPrefix(rest, "\n")
		}
	}
	return strings.TrimLeft(line, " \t\f"), rest
}

func openEnded(line string) bool {
	return (len(line)-len(strings.TrimRight(line, `\`)))%2 == 1
}

func splitProperty(line string) (key, value string) {
	end := 0
	for end < len(line) && !strings.ContainsRune("=: \t\f", rune(line[end])) {
		if line[end] == '\\' {
			end++
		}
		end++
	}
	end = min(end, len(line))
	key, value = line[:end], strings.TrimLeft(line[end:], " \t\f")
	if value != "" && (value[0] == '=' || value[0] == ':') {
		value = strings.TrimLeft(value[1:], " \t\f")
	}
	return key, value
}

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	var units []uint16 // a character outside the basic plane takes two escapes
	flush := func() {
		b.WriteString(string(utf16.Decode(units)))
		units = units[:0]
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			flush()
			b.WriteByte(s[i])
			continue
		}
		i++
		if s[i] == 'u' && i+4 < len(s) {
			if unit, err := strconv.ParseUint(s[i+1:i+5], 16, 16); err == nil {
				units = append(units, uint16(unit))
				i += 4
				continue
			}
		}
		flush()
		switch s[i] {
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 'f':
			b.WriteByte('\f')
		default:
			b.WriteByte(s[i])
		}
	}
	flush()
	return b.String()
}

var propertyEscapes = strings.NewReplacer(`\`, `\\`, ":", `\:`, "=", `\=`, "#", `\#`, "!", `\!`, "\n", `\n`, "\t", `\t`, "\r", `\r`, "\f", `\f`)

func appendProperty(b []byte, key, value string) []byte {
	b = append(b, key...)
	b = append(b, '=')
	return append(b, propertyEscapes.Replace(value)...)
}
