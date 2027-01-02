package provision

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Roma is the virtual machine inside of Gopher. This program is Roma when it is started as "java", and lib/jdk beside it names the Java
// whose class library it uses. Nothing else of that Java runs.

const romaHome = "roma"

// Roma is the Source of a Java that is this program.
const Roma = "roma"

// roma returns a Java that is this program.
func (p *Provisioner) roma(java Java) (Java, error) {
	self, err := os.Executable()
	if err != nil {
		return Java{}, err
	}
	library := filepath.Dir(filepath.Dir(java.Path))
	if _, err := os.Stat(filepath.Join(library, "lib", "modules")); err != nil {
		return Java{}, fmt.Errorf("the class library of %s is missing: %w", java.Path, err)
	}
	home := filepath.Join(p.javaDir(), romaHome)
	if home, err = filepath.Abs(home); err != nil {
		return Java{}, err
	}
	program := filepath.Join(home, "bin", javaExecutable)
	for _, dir := range []string{filepath.Dir(program), filepath.Join(home, "lib")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Java{}, err
		}
	}
	if library, err = filepath.Abs(library); err != nil {
		return Java{}, err
	}
	if err := os.WriteFile(filepath.Join(home, "lib", "jdk"), []byte(library), 0o644); err != nil {
		return Java{}, err
	}
	if err := sameProgram(self, program); err != nil {
		return Java{}, err
	}
	java.Path, java.Source = program, Roma
	return java, nil
}

// sameProgram gives a program a second name. Links do not work everywhere, and a copy does.
func sameProgram(from, to string) error {
	a, err := os.Stat(from)
	if err != nil {
		return err
	}
	if b, err := os.Stat(to); err == nil && os.SameFile(a, b) {
		return nil
	}
	next := to + ".new"
	if err := os.Remove(next); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if os.Symlink(from, next) != nil && os.Link(from, next) != nil {
		if err := copyProgram(from, next); err != nil {
			return err
		}
	}
	return os.Rename(next, to) // another server may just be starting the old one
}

func copyProgram(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
