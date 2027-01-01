// Package older turns the worldgen files of Minecraft 1.21.11 to 26.3 into the form of 26.4.1 when they are read, so that the generator
// knows only one. How the forms belong together was read from the files that several versions have, and the land that comes out was compared
// with the game: see NOTES-end.md of the oracle.
package older

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/angle"
)

// ErrUnsupported is wrapped by every error about a form that nobody has measured yet.
var ErrUnsupported = errors.New("not supported in this version")

// Files finds the JSON of data packs, as chunks.Files does.
type Files interface {
	JSON(kind, id string) ([]byte, error)
	Structure(id string) ([]byte, error)
}

// form is how the files of a version are written.
type form uint8

const (
	now       form = iota // as in 26.4.1
	beforeNow             // 26.3
	first                 // 1.21.11 to 26.2
)

// Open gives the files in the form of 26.4.1. Files that have it already come back as they are. The noise settings are those of the dimension: the oldest form
// says only there how large the cells of its density functions are.
func Open(f Files, settings string) (Files, error) {
	raw, err := f.JSON("noise_settings", settings)
	if err != nil {
		return nil, err
	}
	var s struct {
		Block  json.RawMessage `json:"default_block"`
		Legacy bool            `json:"legacy_random_source"`
		Noise  struct {
			Wide int `json:"size_horizontal"`
			Tall int `json:"size_vertical"`
		} `json:"noise"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", settings, err)
	}
	switch {
	case s.Noise.Wide > 0 && s.Noise.Tall > 0:
		return &files{f, first, 4 * s.Noise.Wide, 4 * s.Noise.Tall, s.Legacy}, nil
	case s.Block != nil:
		return &files{f, beforeNow, 0, 0, s.Legacy}, nil
	}
	return f, nil
}

type files struct {
	Files
	form       form
	wide, tall int // blocks of a cell, in the oldest form
	legacy     bool
}

// Is reports whether Open found files of a version before 26.4.
func Is(f Files) bool { _, ok := f.(*files); return ok }

// Angles says how the versions before 26.4 look up a sine.
func (f *files) Angles() angle.Way { return angle.Cut }

// Doubles reports whether the game computes the density of the ground with doubles in the version of these files. 26.3 was the first that did not.
func (f *files) Doubles() bool { return f.form == first }

// folders are those that had another name in the oldest form.
var folders = map[string]string{"feature": "configured_feature", "carver": "configured_carver"}

// The climate of the nether had the noises of the overworld in the files of 1.21.11, but the game made them as the two noises that later versions have for it,
// and did not shift them: 1.21.11 and 26.1.2 give the same number at all of 3000 places.
const netherClimate = `{"firstOctave":-7,"amplitudes":[1.0,1.0]}`

var (
	ofNether = map[string]bool{"minecraft:nether/temperature": true, "minecraft:nether/vegetation": true}
	toNether = map[any]string{"minecraft:temperature": "minecraft:nether/temperature", "minecraft:vegetation": "minecraft:nether/vegetation"}
)

// JSON returns a file in the form of 26.4.1.
func (f *files) JSON(kind, id string) ([]byte, error) {
	folder := kind
	if old, ok := folders[kind]; ok && f.form == first {
		folder = old
	}
	raw, err := f.Files.JSON(folder, id)
	if kind == "noise" && ofNether[id] && errors.Is(err, fs.ErrNotExist) {
		raw, err = []byte(netherClimate), nil
	}
	if err != nil {
		return nil, err
	}
	var v any
	in := json.NewDecoder(bytes.NewReader(raw))
	in.UseNumber() // no number is rounded on the way
	if err := in.Decode(&v); err != nil {
		return nil, fmt.Errorf("%s %s: %w", folder, id, err)
	}
	if v, err = f.turn(kind, v); err != nil {
		return nil, fmt.Errorf("%s %s: %w", folder, id, err)
	}
	return json.Marshal(v)
}

func (f *files) turn(kind string, v any) (any, error) {
	switch kind {
	case "density_function":
		return f.density(v)
	case "noise_settings":
		return f.settings(v)
	}
	if f.form != first {
		if kind == "feature" || kind == "placed_feature" {
			return v, widen(v)
		}
		return v, nil
	}
	switch kind {
	case "noise":
		return noise(v)
	case "carver":
		return carver(v)
	case "feature", "placed_feature", "processor_list", "structure", "template_pool":
		return feature(v)
	}
	return v, nil
}

// object is a JSON object whose fields are taken one after the other. The first mistake stays.
type object map[string]any

// take removes a field and returns it.
func (o object) take(name string) any {
	v := o[name]
	delete(o, name)
	return v
}

// must takes a field that has to be there.
func (o object) must(name string) (any, error) {
	if _, ok := o[name]; !ok {
		return nil, fmt.Errorf("%w: %v without %s", ErrUnsupported, o["type"], name)
	}
	return o.take(name), nil
}

// left reports fields that nobody took.
func (o object) left() error {
	for name := range o {
		if name != "type" {
			return fmt.Errorf("%w: %v with %s", ErrUnsupported, o["type"], name)
		}
	}
	return nil
}

// moved renames fields of an object, given as pairs of an old and a new name. All have to be there.
func (o object) moved(names ...string) error {
	for i := 0; i < len(names); i += 2 {
		v, err := o.must(names[i])
		if err != nil {
			return err
		}
		o[names[i+1]] = v
	}
	return nil
}

// isZero reports whether a value is the number 0.
func isZero(v any) bool {
	n, ok := v.(json.Number)
	if !ok {
		return false
	}
	x, err := n.Float64()
	return err == nil && x == 0
}
