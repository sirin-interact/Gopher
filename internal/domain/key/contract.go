// Package key holds namespaced identifiers.
package key

import "strings"

// Key is canonical "namespace:path". The zero value means none.
type Key string

func MC(path string) Key { return Key("minecraft:" + path) }

// Named adds the namespace of the game to a name without one.
func Named(name string) Key {
	if strings.IndexByte(name, ':') >= 0 {
		return Key(name)
	}
	return MC(name)
}

// Full is Named for what may have no name, which stays none.
func Full(name string) Key {
	if name == "" {
		return ""
	}
	return Named(name)
}
