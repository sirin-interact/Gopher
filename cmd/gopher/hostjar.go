//go:build !release

package main

// hostJar is the program that runs plugins. Only releases have it, because it is built from Java sources.
var hostJar []byte
