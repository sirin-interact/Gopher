package chart

import "math/bits"

// Changes are the pixels that have changed, as a range of rows for each column.
type Changes struct {
	columns   [2]uint64
	from, end [Side]uint8
}

// Area is a part of a picture.
type Area struct{ X, Y, W, H uint8 }

func (c *Changes) Any() bool { return c.columns != [2]uint64{} }

func (c *Changes) Clear() { c.columns = [2]uint64{} }

func (c *Changes) Add(x, y int) { c.rows(x, y, y+1) }

// AddArea adds a part of the picture that must lie inside of it.
func (c *Changes) AddArea(a Area) {
	if a.H == 0 {
		return
	}
	for x := int(a.X); x < int(a.X)+int(a.W); x++ {
		c.rows(x, int(a.Y), int(a.Y)+int(a.H))
	}
}

func (c *Changes) rows(x, from, end int) {
	word, bit := x>>6, uint64(1)<<(x&63)
	if c.columns[word]&bit == 0 {
		c.columns[word] |= bit
		c.from[x], c.end[x] = uint8(from), uint8(end)
		return
	}
	c.from[x], c.end[x] = min(c.from[x], uint8(from)), max(c.end[x], uint8(end))
}

const areaCost = 24 // bytes that a packet of its own costs

// Areas appends areas that cover everything that has changed. Far apart ones stay apart, so that little is sent twice.
func (c *Changes) Areas(dst []Area) []Area {
	first := len(dst)
	for word, set := range c.columns {
		for ; set != 0; set &= set - 1 {
			x := word<<6 + bits.TrailingZeros64(set)
			from, end := int(c.from[x]), int(c.end[x])
			if len(dst) > first {
				last := &dst[len(dst)-1]
				top, low := min(from, int(last.Y)), max(end, int(last.Y)+int(last.H))
				if width := x + 1 - int(last.X); width*(low-top) <= int(last.W)*int(last.H)+end-from+areaCost {
					last.Y, last.W, last.H = uint8(top), uint8(width), uint8(low-top)
					continue
				}
			}
			dst = append(dst, Area{X: uint8(x), Y: uint8(from), W: 1, H: uint8(end - from)})
		}
	}
	return dst
}
