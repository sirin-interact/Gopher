// Package key holds namespaced identifiers.
package key

// Key is canonical "namespace:path". The zero value means none.
type Key string

func MC(path string) Key { return Key("minecraft:" + path) }
