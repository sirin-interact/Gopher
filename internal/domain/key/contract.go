// Package key holds namespaced identifiers.
package key

import "strings"

// Key is canonical "namespace:path". The zero value means none.
type Key string

func MC(path string) Key { return Key("minecraft:" + path) }

// Named adds the namespace of the game to a name without one. It is simple enough to be inlined, so that a lookup with the result
// allocates nothing.
func Named(name string) Key {
	for i := range len(name) {
		if name[i] == ':' {
			return Key(name)
		}
	}
	return Key("minecraft:" + name)
}

// Full is Named for what may have no name, which stays none.
func Full(name string) Key {
	if name == "" {
		return ""
	}
	return Named(name)
}

// Valid reports whether a key has a namespace and only characters that the game accepts.
func (k Key) Valid() bool {
	namespace, path, ok := strings.Cut(string(k), ":")
	if !ok {
		return false
	}
	for i := range len(namespace) {
		if !allowed(namespace[i]) {
			return false
		}
	}
	for i := range len(path) {
		if !allowed(path[i]) && path[i] != '/' {
			return false
		}
	}
	return true
}

func allowed(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.'
}
