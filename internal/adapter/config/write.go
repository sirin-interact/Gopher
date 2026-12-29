package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

const javaDate = "Mon Jan 02 15:04:05 MST 2006"

// WriteMissing creates files that do not exist and appends missing settings to server.properties. Nothing that is there changes.
func (c *Config) WriteMissing() error {
	err := c.appendProperties()
	world := settings{warnf: c.opt.Log.Warnf}
	world.world(c.Properties)
	if !atLeast(c.opt.Version, "26.4") {
		return errors.Join(err, c.createOld(world.known))
	}
	// Files for the settings of bukkit.yml and spigot.yml would make Paper ignore the old ones.
	if !c.hasOld {
		if !c.hasGlobal {
			known := slices.Clone(c.global.known)
			for i := range known {
				if known[i].key == "misc.enable-nether" { // the new file hides allow-nether of server.properties
					known[i].value = c.Nether
				}
			}
			err = errors.Join(err, c.create(c.paperFile("paper-global.yml"), globalVersion, withUnsupported(known, unsupported.global)))
		}
		err = errors.Join(err, c.create(c.paperFile("paper-world-defaults.yml"), worldVersion, withUnsupported(world.known, unsupported.world)), c.createCommands())
	}
	return err
}

func (c *Config) appendProperties() error {
	path := c.path(c.opt.PropertiesFile)
	old, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return createFile(path, string(c.missingProperties(nil)))
	}
	if err != nil {
		return fmt.Errorf("config: add missing settings: %w", err)
	}
	missing := c.missingProperties(old)
	if len(missing) == 0 {
		return nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return fmt.Errorf("config: add missing settings: %w", err)
	}
	_, err = f.Write(missing)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return fmt.Errorf("config: add missing settings: %w", err)
	}
	return nil
}

func (c *Config) missingProperties(old []byte) []byte {
	end := "\n"
	if strings.Contains(string(old), "\r\n") {
		end = "\r\n"
	}
	var b []byte
	if len(old) == 0 {
		b = fmt.Appendf(b, "#Minecraft server properties%s", end)
	}
	present := parseProperties(old)
	known := withUnsupported(slices.Clone(c.properties.known), unsupported.properties)
	for _, s := range append(known, silentProperties...) {
		if slices.Contains(newProperties, s.key) && !atLeast(c.opt.Version, "26.4") {
			continue
		}
		if child(present, s.key) == nil {
			value := fmt.Sprint(s.value)
			if n, ok := s.value.(*yaml.Node); ok {
				value = n.Value
			}
			b = append(appendProperty(b, s.key, value), end...)
		}
	}
	if len(b) == 0 || len(old) == 0 {
		return b
	}
	before := ""
	if old[len(old)-1] != '\n' {
		before = end
	}
	if openEnded(strings.TrimRight(string(old), "\r\n")) {
		before += end
	}
	return append([]byte(before), b...)
}

func (c *Config) create(name string, version int, known []setting) error {
	return c.createSettings(name, "", "_version", version, known)
}

func (c *Config) createSettings(name, about, versionName string, version int, known []setting) error {
	root := map[string]any{}
	if versionName != "" {
		root[versionName] = version
	}
	for _, s := range known {
		put(root, strings.Split(s.key, "."), s.value)
	}
	var text strings.Builder
	encoder := yaml.NewEncoder(&text)
	encoder.SetIndent(2)
	if err := encoder.Encode(root); err != nil {
		return fmt.Errorf("config: create %s: %w", name, err)
	}
	path := c.path(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return createFile(path, about+text.String())
}

func put(root map[string]any, path []string, value any) {
	for _, name := range path[:len(path)-1] {
		next, ok := root[name].(map[string]any)
		if !ok {
			next = map[string]any{}
			root[name] = next
		}
		root = next
	}
	root[path[len(path)-1]] = value
}

// createFile leaves an existing file alone and never leaves a part of a new one.
func createFile(path, content string) error {
	if _, err := os.Lstat(path); err == nil {
		return nil
	}
	return replaceFile(path, content)
}

func replaceFile(path, content string) error {
	temporary, mode := path+".tmp", fs.FileMode(0o644)
	if about, err := os.Stat(path); err == nil {
		mode = about.Mode().Perm() // it may hold passwords
	}
	f, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	_, err = f.WriteString(content)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(temporary, path)
	}
	if err != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("config: %w", err)
	}
	return nil
}

// EULA reports whether the operator has agreed to the Minecraft EULA. A missing file is created without an agreement.
func EULA(dir string) (bool, error) {
	path := filepath.Join(dir, "eula.txt")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, createFile(path, "#By changing the setting below to TRUE you are indicating your agreement to our EULA (https://aka.ms/MinecraftEULA).\n#"+
			time.Now().Format(javaDate)+"\neula=false\n")
	}
	if err != nil {
		return false, fmt.Errorf("config: %w", err)
	}
	return agreed(data), nil
}

func agreed(data []byte) bool {
	v := child(parseProperties(data), "eula")
	return v != nil && strings.EqualFold(strings.TrimSpace(v.Value), "true")
}
