package building

import (
	"encoding/json"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// anchor is a height that may count from the lowest or the highest block.
type anchor struct{ Absolute, AboveBottom, BelowTop *int32 }

func (a *anchor) UnmarshalJSON(raw []byte) error {
	var f struct {
		Absolute *int32 `json:"absolute"`
		Above    *int32 `json:"above_bottom"`
		Below    *int32 `json:"below_top"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	if f.Absolute == nil && f.Above == nil && f.Below == nil {
		return fmt.Errorf("%w: the height %s", ErrUnsupported, raw)
	}
	*a = anchor{f.Absolute, f.Above, f.Below}
	return nil
}

func (a *anchor) in(bottom, top int32) int32 {
	switch {
	case a.Absolute != nil:
		return *a.Absolute
	case a.AboveBottom != nil:
		return bottom + *a.AboveBottom
	}
	return top - 1 - *a.BelowTop
}

// height is a number between two heights, or always the same.
type height struct {
	low, high anchor
	uniform   bool
}

func readHeight(raw json.RawMessage) (h height, err error) {
	var f struct {
		Type string
		Low  *anchor `json:"min_inclusive"`
		High *anchor `json:"max_inclusive"`
	}
	if json.Unmarshal(raw, &h.low) == nil {
		return h, nil
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return h, err
	}
	if f.Type != "minecraft:uniform" || f.Low == nil || f.High == nil {
		return h, fmt.Errorf("%w: the height %s", ErrUnsupported, raw)
	}
	return height{*f.Low, *f.High, true}, nil
}

func (h *height) draw(r random.Source, bottom, top int32) int32 {
	low := h.low.in(bottom, top)
	if !h.uniform {
		return low
	}
	if high := h.high.in(bottom, top); high >= low {
		return random.Between(r, low, high)
	}
	return low
}
