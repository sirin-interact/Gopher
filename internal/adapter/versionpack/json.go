package versionpack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// NBT converts a data file to the form that the game saves and that clients accept in registry_data. Key order is kept.
func NBT(doc []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(doc))
	d.UseNumber()
	v, err := readJSON(d, 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after the document")
	}
	return v, nil
}

func readJSON(d *json.Decoder, depth int) (any, error) {
	if depth > nbt.MaxDepth {
		return nil, nbt.ErrDepth
	}
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t := t.(type) {
	case bool:
		if t {
			return int8(1), nil
		}
		return int8(0), nil
	case string:
		return t, nil
	case json.Number:
		return readNumber(string(t))
	case json.Delim:
		if t == '[' {
			return readArray(d, depth)
		}
		return readObject(d, depth)
	}
	return nil, nil
}

func readNumber(s string) (any, error) {
	if !strings.ContainsAny(s, ".eE") {
		if v, err := strconv.ParseInt(s, 10, 64); err == nil {
			if int64(int32(v)) == v {
				return int32(v), nil
			}
			return v, nil
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil, fmt.Errorf("number %s: %w", s, err)
	}
	return v, nil
}

func readObject(d *json.Decoder, depth int) (any, error) {
	c := nbt.NewCompound()
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return nil, err
		}
		v, err := readJSON(d, depth+1)
		if err != nil {
			return nil, err
		}
		if v != nil {
			c.Put(k.(string), v)
		}
	}
	_, err := d.Token()
	return c, err
}

func readArray(d *json.Decoder, depth int) (any, error) {
	var items []any
	mixed := false
	for d.More() {
		v, err := readJSON(d, depth+1)
		if err != nil {
			return nil, err
		}
		if v == nil {
			return nil, errors.New("null inside an array")
		}
		items = append(items, v)
		mixed = mixed || kindOf(v) != kindOf(items[0])
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	l := nbt.NewList(nbt.End)
	for _, v := range items {
		if mixed {
			v = wrapMixed(v)
		}
		l.Append(v)
	}
	return l, nil
}

func kindOf(v any) nbt.Kind {
	k, _ := nbt.KindOf(v)
	return k
}

// wrapMixed puts an element of a list with mixed kinds under an empty key, because NBT lists hold one kind only.
func wrapMixed(v any) any {
	if c, ok := v.(*nbt.Compound); ok && !(c.Len() == 1 && c.Has("")) {
		return c
	}
	return nbt.NewCompound().Put("", v)
}
