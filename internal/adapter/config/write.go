package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

const javaDate = "Mon Jan 02 15:04:05 MST 2006"

// WriteMissing creates files that do not exist and appends missing settings to server.properties. Nothing that is there changes.
func (c *Config) WriteMissing() error {
	err := c.appendProperties()
	// Files for the settings of bukkit.yml and spigot.yml would make Paper ignore the old ones.
	if !c.hasOld && atLeast(c.opt.Version, "26.4") {
		world := settings{warnf: c.opt.Log.Warnf}
		world.world(c.Properties)
		if !c.hasGlobal {
			err = errors.Join(err, c.create(c.paperFile("paper-global.yml"), globalVersion, c.global.known))
		}
		err = errors.Join(err, c.create(c.paperFile("paper-world-defaults.yml"), worldVersion, world.known))
	}
	return err
}

func (c *Config) appendProperties() error {
	path := c.path(c.opt.PropertiesFile)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("config: add missing settings: %w", err)
	}
	defer f.Close()
	old, err := io.ReadAll(f)
	if err != nil {
		return fmt.Errorf("config: add missing settings: %w", err)
	}
	missing := c.missingProperties(old)
	if len(missing) == 0 {
		return nil
	}
	if _, err := f.Write(missing); err != nil {
		return fmt.Errorf("config: add missing settings: %w", err)
	}
	if err := f.Sync(); err != nil {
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
	for _, s := range c.properties.known {
		if child(present, s.key) == nil {
			b = append(appendProperty(b, s.key, fmt.Sprint(s.value)), end...)
		}
	}
	if len(b) > 0 && len(old) > 0 && old[len(old)-1] != '\n' {
		b = append([]byte(end), b...)
	}
	return b
}

func (c *Config) create(name string, version int, known []setting) error {
	root := map[string]any{"_version": version}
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
	return createFile(path, text.String())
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

// createFile leaves an existing file alone.
func createFile(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	_, err = f.WriteString(content)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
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
	return v != nil && strings.EqualFold(v.Value, "true")
}
