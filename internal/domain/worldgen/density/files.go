// Package density reads the density functions of Minecraft from the JSON of a
// data pack and computes them for single blocks, exact to the last bit of every
// float32.
//
// Every product is converted to float32 before it is added to something, so that
// no compiler fuses two operations into one, and the order of the operations is
// the order of the game.
package density

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnsupported is wrapped by every error that says a density function holds
// something this package does not know.
var ErrUnsupported = errors.New("unsupported density function")

// ErrCircle is wrapped by the error of a function that refers to itself.
var ErrCircle = errors.New("circular density function")

// Kinds of files a density function reads.
const (
	kindNoise = "noise"
	kindFunc  = "density_function"
)

// Files is a set of files of a data pack. kind is "noise", "density_function" or
// another folder of worldgen, id is a namespaced id such as "minecraft:overworld/offset", without the ".json".
type Files interface {
	JSON(kind, id string) ([]byte, error)
}

// Dir is a folder that holds a data pack: data/<namespace>/worldgen/<kind>/<path>.json.
type Dir string

// JSON returns the bytes of one file of the folder.
func (d Dir) JSON(kind, id string) ([]byte, error) {
	ns, path, err := splitID(kind, id)
	if err != nil {
		return nil, err
	}
	name := filepath.Join(string(d), "data", ns, "worldgen", kind, filepath.FromSlash(path)+".json")

	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// Structure returns a file with blocks: data/<namespace>/structure/<path>.nbt.
func (d Dir) Structure(id string) ([]byte, error) {
	ns, path, err := splitID("structure", id)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(string(d), "data", ns, "structure", filepath.FromSlash(path)+".nbt"))
}

// splitID splits an id into a namespace, a path, and checks both.
func splitID(kind, id string) (ns, path string, err error) {
	if !validName(kind) || kind == "" || strings.Contains(kind, "..") {
		return "", "", fmt.Errorf("the kind %q", kind)
	}
	i := strings.Index(id, ":")
	if i < 0 {
		return "", "", fmt.Errorf("the id %q has no namespace", id)
	}
	ns, path = id[:i], id[i+1:]
	if !validName(ns) || !validName(path) || path == "" {
		return "", "", fmt.Errorf("the id %q holds a character outside a-z0-9_.-/", id)
	}
	if strings.Contains(path, "..") {
		return "", "", fmt.Errorf("the id %q goes above the folder", id)
	}
	return ns, path, nil
}

// validName says whether every character of s is allowed in a file name.
func validName(s string) bool {
	for _, c := range []byte(s) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '_', c == '.', c == '-', c == '/':
		default:
			return false
		}
	}
	return true
}
