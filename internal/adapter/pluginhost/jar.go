package pluginhost

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Jar is the program of the host.
type Jar []byte

// Main is the class that starts it.
const Main = "gopher.boot.launch.Launcher"

const jarPrefix = "gopher-host-"

// Library is a jar that the host needs besides its own. Path is the one in a Maven repository.
type Library struct {
	Path, URL, SHA256 string
	Size              int64
}

// Libraries lists what the host needs to run plugins for a version of Minecraft.
func (j Jar) Libraries(version string) ([]Library, error) {
	files, err := zip.NewReader(bytes.NewReader(j), int64(len(j)))
	if err != nil {
		return nil, fmt.Errorf("read the plugin host: %w", err)
	}
	f, err := files.Open("gopher/classpath/" + version + ".txt")
	if err != nil {
		return nil, fmt.Errorf("the plugin host does not support Minecraft %s", version)
	}
	defer f.Close()
	text, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read the plugin host: %w", err)
	}
	var list []Library
	for line := range strings.Lines(string(text)) {
		fields := strings.Fields(line)
		if len(fields) != 4 {
			return nil, fmt.Errorf("the plugin host has a wrong list of libraries: %q", line)
		}
		size, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("the plugin host has a wrong list of libraries: %w", err)
		}
		list = append(list, Library{Path: fields[2], URL: fields[3] + fields[2], SHA256: fields[0], Size: size})
	}
	return list, nil
}

// Unpack puts the program into dir unless it is there already, removes older ones and returns its path.
func (j Jar) Unpack(dir string) (string, error) {
	sum := sha256.Sum256(j)
	name := filepath.Join(dir, fmt.Sprintf("%s%x.jar", jarPrefix, sum[:6]))
	if there, err := os.ReadFile(name); err == nil && bytes.Equal(there, j) {
		return name, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	old, err := filepath.Glob(filepath.Join(dir, jarPrefix+"*.jar"))
	if err != nil {
		return "", err
	}
	for _, path := range old {
		_ = os.Remove(path) // another server may still run it
	}
	return name, replaceFile(name, j)
}

func replaceFile(name string, content []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), filepath.Base(name)+".*")
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), name)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}
