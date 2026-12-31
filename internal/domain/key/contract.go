// Package key holds namespaced identifiers.
package key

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
