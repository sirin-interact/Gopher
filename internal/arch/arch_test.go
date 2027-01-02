package arch

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/sirin-interact/gopher/"

// rules: the longest matching prefix wins. A package may always import its own subtree.
var rules = map[string][]string{
	"internal/domain":             {"internal/domain"},
	"internal/platform":           {"internal/platform"},
	"internal/app":                {"internal/app", "internal/domain", "internal/platform/buf", "internal/platform/clock", "internal/platform/work", "internal/platform/log"},
	"internal/app/in":             {"internal/domain"},
	"internal/app/out":            {"internal/domain"},
	"internal/app/event":          {"internal/domain"},
	"internal/app/port":           {"internal/app/in", "internal/app/out", "internal/app/event", "internal/domain", "internal/platform/buf"},
	"internal/adapter":            {"internal/app/port", "internal/app/in", "internal/app/out", "internal/app/event", "internal/domain", "internal/platform"},
	"internal/adapter/network":    {"internal/adapter/protocol", "internal/app/port", "internal/app/in", "internal/app/out", "internal/domain", "internal/platform"},
	"internal/adapter/rawpipe":    {"internal/adapter/pluginhost/ring", "internal/adapter/protocol", "internal/domain", "internal/platform"},
	"internal/adapter/pluginhost": {"internal/app/plugapi", "internal/app/port", "internal/app/event", "internal/domain", "internal/platform"},
	"internal/adapter/migrate":    {"internal/adapter/anvil", "internal/adapter/store", "internal/adapter/config", "internal/app/port", "internal/domain", "internal/platform"},
	"cmd/gopher":                  {"internal", "roma"},
}

// only these packages may import unsafe
var unsafeOK = []string{"internal/domain/world", "internal/platform/offheap", "internal/platform/shm", "internal/platform/proc", "internal/platform/clock", "internal/platform/mem", "internal/adapter/network", "internal/adapter/pluginhost", "internal/adapter/protocol/crypt"}

func rule(pkg string) (string, []string) {
	best := ""
	for p := range rules {
		if (pkg == p || strings.HasPrefix(pkg, p+"/")) && len(p) > len(best) {
			best = p
		}
	}
	return best, rules[best]
}

func inside(pkg, prefix string) bool { return pkg == prefix || strings.HasPrefix(pkg, prefix+"/") }

func TestImports(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			pkg := path.Dir(filepath.ToSlash(rel))
			own, allowed := rule(pkg)
			f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range f.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				local, isLocal := strings.CutPrefix(imp, module)
				switch {
				case isLocal && !(own != "internal/adapter" && inside(local, own)) && !inside(local, pkg) &&
					!(own == "internal/adapter" && adapterOf(local) != "" && adapterOf(local) == adapterOf(pkg)) &&
					!slices.ContainsFunc(allowed, func(a string) bool { return inside(local, a) }):
					t.Errorf("%s must not import %s", pkg, local)
				case !isLocal && inside(pkg, "internal/domain") && strings.Contains(strings.Split(imp, "/")[0], "."):
					t.Errorf("%s must not import third-party package %s", pkg, imp)
				case imp == "unsafe" && !slices.ContainsFunc(unsafeOK, func(a string) bool { return inside(pkg, a) }):
					t.Errorf("%s must not import unsafe", pkg)
				}
			}
			return nil
		})
		if err != nil && !strings.Contains(err.Error(), "cannot find") {
			t.Fatal(err)
		}
	}
}

// adapterOf returns "network" for internal/adapter/network/...
func adapterOf(pkg string) string {
	rest, ok := strings.CutPrefix(pkg, "internal/adapter/")
	if !ok {
		return ""
	}
	return strings.Split(rest, "/")[0]
}
