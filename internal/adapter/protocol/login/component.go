package login

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func translate(key string, args ...any) text.Text {
	c := nbt.NewCompound().Put("translate", key)
	if len(args) > 0 {
		c.Put("with", nbt.NewList(nbt.String, args...))
	}
	return text.Text{Value: c}
}

// NBT has no booleans, but the JSON form of a component insists on them here.
var flags = map[string]bool{
	"bold": true, "italic": true, "underlined": true, "strikethrough": true, "obfuscated": true, "interpret": true, "hat": true,
}

// appendJSON writes a component in the JSON form of the login and status states.
func appendJSON(b []byte, v any) []byte {
	switch v := v.(type) {
	case string:
		quoted, _ := json.Marshal(v)
		return append(b, quoted...)
	case float32:
		return appendFloat(b, float64(v), 32)
	case float64:
		return appendFloat(b, v, 64)
	case []byte:
		return appendArray(b, len(v), func(b []byte, i int) []byte { return strconv.AppendInt(b, int64(int8(v[i])), 10) })
	case []int32:
		return appendArray(b, len(v), func(b []byte, i int) []byte { return strconv.AppendInt(b, int64(v[i]), 10) })
	case []int64:
		return appendArray(b, len(v), func(b []byte, i int) []byte { return strconv.AppendInt(b, v[i], 10) })
	case *nbt.List:
		return appendArray(b, v.Len(), func(b []byte, i int) []byte { return appendJSON(b, unwrap(v.Items[i])) })
	case *nbt.Compound:
		b = append(b, '{')
		for i := range v.Len() {
			name, field := v.At(i)
			if i > 0 {
				b = append(b, ',')
			}
			b = append(appendJSON(b, name), ':')
			if n, ok := field.(int8); ok && flags[name] {
				b = strconv.AppendBool(b, n != 0)
			} else {
				b = appendJSON(b, field)
			}
		}
		return append(b, '}')
	}
	if n, ok := nbt.AsInt64(v); ok {
		return strconv.AppendInt(b, n, 10)
	}
	return append(b, `""`...)
}

func appendArray(b []byte, n int, item func([]byte, int) []byte) []byte {
	b = append(b, '[')
	for i := range n {
		if i > 0 {
			b = append(b, ',')
		}
		b = item(b, i)
	}
	return append(b, ']')
}

func appendFloat(b []byte, v float64, bits int) []byte {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	return strconv.AppendFloat(b, v, 'g', -1, bits)
}

// unwrap undoes {"": value}, the form of list elements when a list mixes types.
func unwrap(v any) any {
	if c, ok := v.(*nbt.Compound); ok && c.Len() == 1 {
		if inner, ok := c.Get(""); ok {
			return inner
		}
	}
	return v
}

// plain is the text without styles, for logs and for clients that know no components.
func plain(v any) string {
	switch v := unwrap(v).(type) {
	case string:
		return v
	case *nbt.List:
		var b strings.Builder
		for _, item := range v.Items {
			b.WriteString(plain(item))
		}
		return b.String()
	case *nbt.Compound:
		s, ok := v.String("text")
		if !ok {
			if s, ok = v.String("fallback"); !ok {
				s, _ = v.String("translate")
			}
		}
		if extra, ok := v.List("extra"); ok {
			s += plain(extra)
		}
		return s
	}
	return ""
}
