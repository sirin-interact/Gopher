package config

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/text"
	"go.yaml.in/yaml/v3"
)

// Int is a number that an operator may leave to the game or switch off, in which case Set is false.
type Int struct {
	Value int
	Set   bool
}

const (
	byGame   = "default"
	disabled = "disabled"
)

// layer is one file with its own names for the settings.
type layer struct {
	file   string
	root   *yaml.Node
	flat   bool              // names contain dots instead of being nested
	keys   map[string]string // from the current name to the name in this file; nil when they are equal
	former map[string]string // names that count when there is nothing under the current one
	prefix string            // where root is inside the file
	adapt  func(key, value string) (string, bool)
	markup markup
}

type value struct {
	*yaml.Node
	in  *layer
	key string
}

func (l *layer) find(key string) (value, bool) {
	if l.keys != nil {
		if key = l.keys[key]; key == "" {
			return value{}, false
		}
	}
	var n *yaml.Node
	if l.flat {
		n = child(l.root, key)
	} else {
		n = at(l.root, key)
	}
	if n == nil && l.former != nil {
		if old, was := former(l.root, l.former, key); old != nil {
			n, key = old, was
		}
	}
	if n == nil {
		return value{}, false
	}
	if l.adapt != nil && n.Kind == yaml.ScalarNode {
		adapted, ok := l.adapt(key, n.Value)
		if !ok {
			return value{}, false
		}
		n = scalar(adapted)
	}
	return value{n, l, l.prefix + key}, true
}

// settings reads values from several files, the last one that has the setting wins.
type settings struct {
	layers []layer
	warnf  func(format string, args ...any)
	known  []setting
}

type setting struct {
	key   string
	value any
}

func (s *settings) find(key string) (value, bool) {
	for i := range slices.Backward(s.layers) {
		if v, ok := s.layers[i].find(key); ok {
			return v, true
		}
	}
	return value{}, false
}

// read returns the fallback and complains when the value is not usable.
func read[T any](s *settings, key string, fallback T, written any, parse func(value) (T, error)) T {
	s.known = append(s.known, setting{key, written})
	v, ok := s.find(key)
	if !ok || v.Kind == yaml.ScalarNode && v.Value == "" {
		return fallback
	}
	parsed, err := parse(v)
	if err != nil {
		s.warnf("%s: %s: %v, so %v is used", v.in.file, v.key, err, written)
		return fallback
	}
	return parsed
}

func (s *settings) flag(key string, fallback bool) bool {
	return read(s, key, fallback, fallback, func(v value) (bool, error) {
		word := strings.ToLower(strings.TrimSpace(v.Value))
		switch {
		case v.Kind != yaml.ScalarNode:
		case word == "true", !v.in.flat && (word == "yes" || word == "on"):
			return true, nil
		case word == "false", !v.in.flat && (word == "no" || word == "off"):
			return false, nil
		case v.in.flat: // the game takes everything but "true" for false, and servers run like that
			s.warnf("%s: %s: %q is neither true nor false and counts as false", v.in.file, v.key, v.Value)
			return false, nil
		}
		return false, fmt.Errorf("%s is neither true nor false", v)
	})
}

// flagElsewhere is flag for something that new files have in another place.
func (s *settings) flagElsewhere(key string, fallback bool) bool {
	n := len(s.known)
	on := s.flag(key, fallback)
	s.known = s.known[:n]
	return on
}

// number accepts everything but moves it into the given range.
func (s *settings) number(key string, fallback, low, high int) int {
	return read(s, key, fallback, fallback, func(v value) (int, error) {
		n, err := v.number()
		if err != nil {
			return 0, err
		}
		if n < low || n > high {
			s.warnf("%s: %s: %d is outside %d to %d, so %d is used", v.in.file, v.key, n, low, high, min(max(n, low), high))
		}
		return min(max(n, low), high), nil
	})
}

func (s *settings) decimal(key string, fallback float64) float64 {
	return read(s, key, fallback, fallback, value.decimal)
}

// numberOff and decimalOff read a number for which the word for a setting that is off stands for another one.
func (s *settings) numberOff(key string, usual, off int) int {
	return unlessOff(s, key, usual, off, value.number)
}

func (s *settings) decimalOff(key string, usual, off float64) float64 {
	return unlessOff(s, key, usual, off, value.decimal)
}

func unlessOff[T any](s *settings, key string, usual, off T, parse func(value) (T, error)) T {
	return read(s, key, usual, usual, func(v value) (T, error) {
		if v.Value == disabled {
			return off, nil
		}
		return parse(v)
	})
}

// decimalOr reads a number that can be replaced by a word for the usual one.
func (s *settings) decimalOr(key, word string, usual float64) float64 {
	return read(s, key, usual, word, func(v value) (float64, error) {
		if v.Value == word {
			return usual, nil
		}
		return v.decimal()
	})
}

// optional reads a number that can be replaced by a word.
func (s *settings) optional(key, word string, low int) Int {
	return read(s, key, Int{}, word, func(v value) (Int, error) {
		if v.Value == word {
			return Int{}, nil
		}
		n, err := v.number()
		if err == nil && n < low {
			err = fmt.Errorf("%d is less than %d", n, low)
		}
		return Int{n, true}, err
	})
}

// reach reads a distance that may be another one for the height.
func (s *settings) reach(key string) (side, up Int) {
	if v, ok := s.find(key); ok && v.Kind == yaml.MappingNode {
		s.known = append(s.known, setting{key, byGame})
		return s.part(key + ".horizontal"), s.part(key + ".vertical")
	}
	side = s.optional(key, byGame, 0)
	return side, side
}

// part is optional for something that is not in new files.
func (s *settings) part(key string) Int {
	n := len(s.known)
	x := s.optional(key, byGame, 0)
	s.known = s.known[:n]
	return x
}

// times reads numbers of ticks by free names. The usual names have none.
func (s *settings) times(key string, usual ...string) map[string]int {
	written := map[string]any{}
	for _, name := range usual {
		written[name] = disabled
	}
	return read(s, key, map[string]int{}, written, func(v value) (map[string]int, error) {
		if v.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s is not a list of names with numbers", v)
		}
		times := map[string]int{}
		var failure error
		entries(v.Node, func(name string, n *yaml.Node) {
			if n.Value == disabled {
				return
			}
			ticks, err := (value{Node: n, in: v.in, key: v.key + "." + name}).number()
			if err != nil {
				failure = cmp.Or(failure, err)
				return
			}
			times[name] = ticks
		})
		return times, failure
	})
}

// duration reads a time such as 1d12h. A number without a unit counts seconds, and the word for a setting that is off is no time at all.
func (s *settings) duration(key, usual string) time.Duration {
	fallback, _ := parseDuration(usual)
	return read(s, key, fallback, usual, func(v value) (time.Duration, error) {
		word, err := v.text()
		if err != nil {
			return 0, err
		}
		d, ok := parseDuration(word)
		if !ok {
			return 0, fmt.Errorf("%s is not a time such as 12h", v)
		}
		return d, nil
	})
}

const longestTime = 100 * 365 * 24 * time.Hour

func parseDuration(word string) (sum time.Duration, ok bool) {
	word = strings.ToLower(strings.TrimSpace(word))
	if word == disabled {
		return 0, true
	}
	for rest := word; rest != ""; ok = true {
		digits := strings.TrimLeft(rest, "0123456789.")
		n, err := strconv.ParseFloat(rest[:len(rest)-len(digits)], 64)
		unit := time.Second
		if digits != "" {
			if unit = units[digits[0]]; unit == 0 {
				return 0, false
			}
			digits = digits[1:]
		}
		if err != nil || n > float64(longestTime/unit) {
			return 0, false
		}
		sum += time.Duration(n * float64(unit))
		rest = strings.TrimSpace(digits)
	}
	return min(sum, longestTime), ok
}

var units = map[byte]time.Duration{'s': time.Second, 'm': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour}

func (s *settings) text(key, fallback string) string {
	return read(s, key, fallback, fallback, value.text)
}

// word reads a text in which spaces around it are a mistake.
func (s *settings) word(key, fallback string) string {
	return cmp.Or(strings.TrimSpace(s.text(key, fallback)), fallback)
}

// free reads a text that may be empty.
func (s *settings) free(key, fallback string) string {
	s.known = append(s.known, setting{key, fallback})
	if v, ok := s.find(key); ok && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return fallback
}

// choice reads one of the words or its position among them.
func (s *settings) choice(key string, fallback int, words ...string) int {
	return read(s, key, fallback, words[fallback], func(v value) (int, error) {
		if i := slices.IndexFunc(words, func(w string) bool { return strings.EqualFold(w, strings.TrimSpace(v.Value)) }); i >= 0 {
			return i, nil
		}
		if n, err := v.number(); err == nil && n >= 0 && n < len(words) {
			return n, nil
		}
		return 0, fmt.Errorf("%s is not one of %s", v, strings.Join(words, ", "))
	})
}

func (s *settings) list(key string, fallback ...string) []string {
	return read(s, key, fallback, fallback, func(v value) ([]string, error) {
		if v.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("%s is not a list", v)
		}
		words := make([]string, 0, len(v.Content))
		for _, n := range v.Content {
			if n = resolve(n); n.Kind == yaml.ScalarNode {
				words = append(words, n.Value)
			}
		}
		return words, nil
	})
}

// words reads a list of some words that are allowed, in any case.
func (s *settings) words(key string, allowed []string, fallback ...string) []string {
	return read(s, key, fallback, fallback, func(v value) ([]string, error) {
		if v.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("%s is not a list", v)
		}
		words := make([]string, 0, len(v.Content))
		for _, n := range v.Content {
			word := strings.ToUpper(strings.TrimSpace(resolve(n).Value))
			if !slices.Contains(allowed, word) {
				return nil, fmt.Errorf("%q is not one of %s", word, strings.Join(allowed, ", "))
			}
			words = append(words, word)
		}
		return words, nil
	})
}

// numbers reads numbers with names of the owner's choice.
func (s *settings) numbers(key string, fallback map[string]int) map[string]int {
	return read(s, key, fallback, fallback, func(v value) (map[string]int, error) {
		if v.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s is not a group of settings", v)
		}
		out := map[string]int{}
		var broken error
		entries(v.Node, func(name string, n *yaml.Node) {
			number, err := value{n, v.in, name}.number()
			if out[name] = number; err != nil {
				broken = fmt.Errorf("%s: %w", name, err)
			}
		})
		return out, broken
	})
}

// message reads a styled text, which may be empty. A version replaces the mark that the file has for it.
func (s *settings) message(key, fallback, version string) text.Text {
	parse := func(source string, m markup) text.Text {
		if version != "" {
			source = strings.NewReplacer("%s", version, "{0}", version).Replace(source)
		}
		t, lost := m.parse(source)
		if len(lost) > 0 {
			s.warnf("%s is shown without %s, which is not supported yet", key, strings.Join(lost, ", "))
		}
		return t
	}
	if v, ok := s.find(key); ok && v.Kind == yaml.ScalarNode && v.Value == "" {
		s.known = append(s.known, setting{key, fallback})
		return text.Plain("")
	}
	return read(s, key, parse(fallback, miniMessage), fallback, func(v value) (text.Text, error) {
		source, err := v.text()
		return parse(source, v.in.markup), err
	})
}

func (v value) String() string {
	switch v.Kind {
	case yaml.ScalarNode:
		return strconv.Quote(v.Value)
	case yaml.SequenceNode:
		return "a list"
	}
	return "a group of settings"
}

func (v value) text() (string, error) {
	if v.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("%s is not a text", v)
	}
	return v.Value, nil
}

func (v value) decimal() (float64, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v.Value), 64)
	if v.Kind != yaml.ScalarNode || err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("%s is not a number", v)
	}
	return f, nil
}

func (v value) number() (int, error) {
	f, err := v.decimal()
	if err != nil {
		return 0, err
	}
	if f != math.Trunc(f) || math.Abs(f) > math.MaxInt32 {
		return 0, fmt.Errorf("%s is not a whole number", v)
	}
	return int(f), nil
}
