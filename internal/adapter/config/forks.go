package config

import (
	"errors"
	"io/fs"
	"path"
)

// forks are other servers that run plugins, by the files with the settings that only they have.
var forks = []struct{ name, file string }{
	{"Purpur", "purpur.yml"},
	{"Pufferfish", "pufferfish.yml"},
	{"Gale", "config/gale-global.yml"},
	{"Gale", "config/gale-world-defaults.yml"},
	{"Leaf", "config/leaf-global.yml"},
	{"Leaves", "leaves.yml"},
	{"Luminol", "luminol_config/luminol_global_config.toml"},
	{"Tuinity", "tuinity.yml"},
	{"Airplane", "airplane.air"},
	{"Yatopia", "yatopia.yml"},
	{"Mohist", "mohist-config/mohist.yml"},
	{"Arclight", "arclight.conf"},
}

// reportForks names the files that this server does not read, because their settings look as if they still counted.
func (c *Config) reportForks() {
	for _, f := range forks {
		file := f.file
		if dir, name := path.Split(file); dir == "config/" {
			file = c.paperFile(name)
		}
		if _, err := c.read(c.path(file)); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		c.warnf("%s has settings that only %s knows. Gopher does not read it, so nothing that was changed there has an effect", file, f.name)
	}
}
