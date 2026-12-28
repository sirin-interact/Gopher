package main

import (
	"bytes"
	"encoding/hex"
	"reflect"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// sameText compares two packets that begin with a text, for which there is more than one way to write it.
func sameText(sent []byte, again string) bool {
	b, err := hex.DecodeString(again)
	if err != nil {
		return false
	}
	one, two := wire.NewReader(sent), wire.NewReader(b)
	if one.VarInt() != two.VarInt() {
		return false
	}
	return reflect.DeepEqual(shortest(one.NBT()), shortest(two.NBT())) && one.Err() == nil && bytes.Equal(one.Rest(), two.Rest())
}

// shortest returns a text without what the game adds or leaves out: the wrapping of strings in lists and the count of a single item.
func shortest(v any) any {
	switch v := v.(type) {
	case *nbt.List:
		list := make([]any, len(v.Items))
		for i := range list {
			list[i] = shortest(v.Items[i])
		}
		return list
	case *nbt.Compound:
		if v.Len() == 1 {
			for name, content := range v.All() {
				if name == "" || name == "text" {
					return shortest(content)
				}
			}
		}
		fields := map[string]any{}
		for name, content := range v.All() {
			fields[name] = shortest(content)
		}
		if fields["action"] == "show_item" && fields["count"] == int32(1) {
			delete(fields, "count")
		}
		return fields
	}
	return v
}
