package terrain

import (
	"errors"
	"testing"
)

// files is a pack that a test makes.
type files map[string]string

func (f files) JSON(kind, id string) ([]byte, error) {
	if s, ok := f[kind+" "+id]; ok {
		return []byte(s), nil
	}
	return nil, errors.New("there is no " + kind + " " + id)
}

func TestRulesWithMistakes(t *testing.T) {
	w, _ := open(t, "overworld")
	real := w.files
	for name, rule := range map[string]string{
		"an unknown rule":      `{"type":"minecraft:magic"}`,
		"an unknown condition": `{"type":"minecraft:condition","if_true":{"type":"minecraft:luck"},"then_run":{"type":"minecraft:block","result_state":"minecraft:stone"}}`,
		"an unknown block":     `{"type":"minecraft:block","result_state":"minecraft:cheese"}`,
		"a circle":             `"test:round"`,
	} {
		w.files = both{files{"material_rule test:round": `{"type":"minecraft:sequence","sequence":["test:round"]}`}, real}
		w.material = []byte(rule)
		if _, err := w.rules(nil); err == nil {
			t.Errorf("%s is no mistake", name)
		}
	}
}

type both [2]Files

func (b both) JSON(kind, id string) ([]byte, error) {
	if raw, err := b[0].JSON(kind, id); err == nil {
		return raw, nil
	}
	return b[1].JSON(kind, id)
}
