package helper

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	trimFolder = "packs"
	trimPack   = "~gopher" // comes after all others, because datapacks that nobody has put in order count by their names

	biomeFiles    = "biome"
	noiseFiles    = "noise_settings"
	materialRules = "material_rule"
)

// inDatapacks are the parts of new land that the files of datapacks describe.
const inDatapacks = port.Surface | port.Caves | port.Decorations | port.Mobs

// Trim has the game leave out parts of the land that it makes for a dimension from now on.
func (h *Helper) Trim(dim key.Key, without port.Parts) error {
	h.trims.Lock()
	defer h.trims.Unlock()
	h.mu.Lock()
	known := h.places[dim]
	h.mu.Unlock()
	if known == nil {
		return ErrNoWorld
	}
	w := known.world
	if w.Without == without {
		return nil
	}
	if w.Name == "" { // the level has other dimensions as well
		w.Kind = dim
	}
	w.Name, w.Without = dim, without
	return h.open(w, known)
}

// trimmed writes a folder with datapacks like another one, and one more that leaves parts of the land out.
func (h *Helper) trimmed(folder, packs string, without port.Parts) error {
	if err := os.RemoveAll(folder); err != nil {
		return err
	}
	if err := os.CopyFS(folder, os.DirFS(packs)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("copy the datapacks: %w", err)
	}
	own := filepath.Join(folder, trimPack)
	write := func(name string, content any) error {
		name = filepath.Join(own, filepath.FromSlash(name))
		b, err := json.Marshal(content)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		return os.WriteFile(name, b, 0o644)
	}
	format := strings.Replace(h.o.Data.Version.Packs, ".", ",", 1)
	about := json.RawMessage(fmt.Sprintf(`{"description":"","min_format":[%s],"max_format":[%[1]s]}`, format))
	if err := write("pack.mcmeta", map[string]any{"pack": about}); err != nil {
		return err
	}
	for _, name := range h.o.Data.List("data/") {
		_, rest, _ := strings.Cut(name, "/worldgen/")
		kind, _, _ := strings.Cut(rest, "/")
		if kind != biomeFiles && kind != noiseFiles || !strings.HasSuffix(name, ".json") {
			continue
		}
		file, err := h.worldgen(name)
		if err != nil {
			return err
		}
		h.leaveOut(kind, file, without)
		if err := write(name, file); err != nil {
			return err
		}
	}
	return nil
}

func (h *Helper) worldgen(name string) (file map[string]any, err error) {
	b, ok := h.o.Data.File(name)
	if !ok {
		return nil, fmt.Errorf("there is no file %s", name)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return file, nil
}

func (h *Helper) leaveOut(kind string, file map[string]any, without port.Parts) {
	nothing := []any{}
	switch kind {
	case biomeFiles:
		if without&port.Caves != 0 {
			file["carvers"] = nothing
		}
		if without&port.Decorations != 0 {
			file["features"] = nothing
		}
	case noiseFiles:
		if without&port.Mobs != 0 {
			file["disable_mob_generation"] = true
		}
		if without&port.Surface != 0 {
			for _, field := range [...]string{"surface_rule", "material_rule"} { // the second one since 26.3
				if rule, ok := file[field]; ok {
					file[field] = map[string]any{"type": "minecraft:sequence", "sequence": h.bare(rule)}
				}
			}
		}
	}
}

// bare returns what makes the ground itself: the large veins of ore, and the block that is left for everything else.
func (h *Helper) bare(rule any) []any {
	kept := []any{}
	all := []any{rule}
	if whole := h.ruleOf(rule); typeOf(whole) == "minecraft:sequence" {
		all, _ = whole["sequence"].([]any)
	}
	for _, one := range all {
		if kind := typeOf(h.ruleOf(one)); kind == "minecraft:block" || kind == "minecraft:ore_vein" {
			kept = append(kept, one)
		}
	}
	return kept
}

func typeOf(rule map[string]any) key.Key {
	name, _ := rule["type"].(string)
	return key.Full(name)
}

// ruleOf also takes the name of a rule.
func (h *Helper) ruleOf(rule any) map[string]any {
	if name, ok := rule.(string); ok {
		namespace, path, _ := strings.Cut(string(key.Full(name)), ":")
		file, _ := h.worldgen("data/" + namespace + "/worldgen/" + materialRules + "/" + path + ".json")
		return file
	}
	file, _ := rule.(map[string]any)
	return file
}
