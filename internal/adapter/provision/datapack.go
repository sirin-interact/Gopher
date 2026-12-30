package provision

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

const (
	datapackMagic   = "GVPD"
	datapackVersion = 1
	versionFile     = "version.json" // what the version says about itself
)

// writeDatapack bundles the server's data and language files and what it says about its version with documents of our own into one uncompressed file.
func writeDatapack(jarPath string, documents map[string]string, out string) error {
	files, err := readDatapack(jarPath)
	if err != nil {
		return fmt.Errorf("read datapack: %w", err)
	}
	for name, text := range documents {
		files[name] = []byte(text)
	}
	le := binary.LittleEndian
	index := le.AppendUint32([]byte(datapackMagic), datapackVersion)
	index = le.AppendUint32(index, uint32(len(files)))
	var names, bodies []byte
	for _, name := range slices.Sorted(maps.Keys(files)) {
		index = le.AppendUint32(index, uint32(len(names)))
		index = le.AppendUint32(index, uint32(len(bodies)))
		names = append(names, name...)
		bodies = append(bodies, files[name]...)
	}
	index = le.AppendUint32(index, uint32(len(names)))
	index = le.AppendUint32(index, uint32(len(bodies)))
	return writeFile(out, io.MultiReader(bytes.NewReader(index), bytes.NewReader(names), bytes.NewReader(bodies)))
}

func readDatapack(jarPath string) (map[string][]byte, error) {
	jar, err := zip.OpenReader(jarPath)
	if err != nil {
		return nil, err
	}
	defer jar.Close()
	files := map[string][]byte{}
	for _, f := range jar.File {
		if strings.HasSuffix(f.Name, "/") || f.Name != versionFile && !strings.HasPrefix(f.Name, "data/") && !strings.HasPrefix(f.Name, "assets/") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		body, err := io.ReadAll(r)
		if closeErr := r.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		if strings.HasSuffix(f.Name, ".json") {
			var compact bytes.Buffer
			if err := json.Compact(&compact, body); err != nil {
				return nil, fmt.Errorf("%s: %w", f.Name, err)
			}
			body = compact.Bytes()
		}
		files[f.Name] = body
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s has no data files", jarPath)
	}
	return files, nil
}
