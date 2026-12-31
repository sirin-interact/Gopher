//go:build !amd64

package crypt

func onEachPath(f func(name string)) { f("generic") }
