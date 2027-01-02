package native

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/roma/classfile"
	"github.com/sirin-interact/gopher/roma/jimage"
)

// TestMissing says which native methods of the class library in ROMA_JDK nobody has written, for the modules in ROMA_MODULES.
func TestMissing(t *testing.T) {
	home := os.Getenv("ROMA_JDK")
	if home == "" {
		t.Skip("ROMA_JDK is not set")
	}
	image, err := jimage.Open(filepath.Join(home, "lib", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	m := newVM(t)
	modules := strings.Fields(os.Getenv("ROMA_MODULES"))
	if len(modules) == 0 {
		modules = []string{"java.base"}
	}
	var missing []string
	for _, module := range modules {
		image.Each(module, func(name string) bool {
			if !strings.HasSuffix(name, ".class") {
				return true
			}
			b, _, err := image.Find(module, name)
			if err != nil {
				t.Error(err)
				return true
			}
			f, err := classfile.Parse(b)
			if err != nil {
				t.Error(name, err)
				return true
			}
			for _, x := range f.Methods {
				if n := f.Name + "." + x.Name() + x.Desc(); x.Access&0x100 != 0 && !m.HasNative(n) && x.Name() != "registerNatives" && !strings.HasPrefix(x.Name(), "init") {
					missing = append(missing, n)
				}
			}
			return true
		})
	}
	slices.Sort(missing)
	t.Logf("%d are missing:\n%s", len(missing), strings.Join(missing, "\n"))
}
