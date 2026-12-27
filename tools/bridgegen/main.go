// Command bridgegen writes the Go and Java code of the plugin bridge from its IDL.
package main

import (
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

const (
	idlPath  = "bridge/idl/bridge.idl"
	javaPath = "bridge/host/src/gen/java/gopher/gen"
)

// render returns the generated files by path, relative to the root of the repository.
func render(idl []byte) (map[string][]byte, error) {
	s, err := parse(string(idl))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", idlPath, err)
	}
	files := map[string][]byte{}
	for path, f := range map[string]func() ([]byte, error){
		"internal/app/event/gen.go":              s.goEvents,
		"internal/app/plugapi/gen.go":            s.goAPI,
		"internal/adapter/pluginhost/gen/gen.go": s.goCodec,
	} {
		if files[path], err = f(); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	java, err := s.javaFiles()
	if err != nil {
		return nil, err
	}
	for name, src := range java {
		files[javaPath+"/"+name] = src
	}
	return files, nil
}

func run(root string) error {
	idl, err := os.ReadFile(filepath.Join(root, idlPath))
	if err != nil {
		return err
	}
	files, err := render(idl)
	if err != nil {
		return err
	}
	stale, err := filepath.Glob(filepath.Join(root, javaPath, "*.java"))
	if err != nil {
		return err
	}
	for _, path := range stale {
		if _, ok := files[javaPath+"/"+filepath.Base(path)]; !ok {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, files[name], 0o644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	root := flag.String("root", ".", "root of the repository")
	flag.Parse()
	if err := run(*root); err != nil {
		fmt.Fprintln(os.Stderr, "bridgegen:", err)
		os.Exit(1)
	}
}
