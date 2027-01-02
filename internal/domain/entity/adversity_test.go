package entity_test

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestAdversity compares with what the game says to the last bit, for a part of the cases that it was asked for.
func TestAdversity(t *testing.T) {
	for _, c := range []struct {
		difficulty             uint8
		day, lived             int64
		moon, adversity, harsh float32
	}{
		{0, 500000, 7200000, 0, 0, 0},
		{1, 0, 7200000, 1, 1.125, 0},
		{1, 71999, 7200000, 0.25, 1.125, 0},
		{1, 72001, 3600000, 0.75, 1.1250002, 0},
		{1, 240000, 3600000, 0, 1.1541667, 0},
		{1, 792000, 360000, 0.5, 0.975, 0},
		{1, 1511999, 0, 1, 1.1249998, 0},
		{1, 2000000, 0, 0.25, 1.03125, 0},
		{1, 10000000, 7200000, 0.75, 1.46875, 0},
		{2, 24000, 7200000, 0, 3, 0.5},
		{2, 72000, 3600000, 0.5, 3, 0.5},
		{2, 100000, 360000, 1, 1.6694444, 0},
		{2, 500000, 360000, 0.25, 1.923611, 0},
		{2, 1000000, 0, 0.75, 2.1444445, 0.07222223},
		{2, 1512000, 0, 0, 2, 0},
		{2, 2000000, 7200000, 0.5, 3.75, 0.875},
		{3, 0, 3600000, 1, 5.25, 1},
		{3, 71999, 3600000, 0.25, 5.25, 1},
		{3, 72001, 360000, 0.75, 2.5500011, 0.27500057},
		{3, 240000, 360000, 0, 2.6375, 0.31875002},
		{3, 792000, 0, 0.5, 3, 0.5},
		{3, 1000000, 7200000, 1, 6.2166667, 1},
		{3, 1512000, 7200000, 0.25, 6.1875, 1},
		{3, 10000000, 3600000, 0.75, 6.5625, 1},
	} {
		if got := entity.Adversity(c.difficulty, c.day, c.lived, c.moon); got != c.adversity || entity.Harshness(got) != c.harsh {
			t.Errorf("%+v: %v and %v", c, got, entity.Harshness(got))
		}
	}
}
