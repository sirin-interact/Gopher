package recipe

import (
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	maxBannerLayers = 6
	maxFlight       = 3
	maxRocketStars  = 7
	uncopyableBook  = 2
	repairBonus     = 5 // percent of the full durability
)

type dyeColors struct{ texture, firework int32 }

var colors = map[string]dyeColors{
	"white": {0xF9FFFE, 0xF0F0F0}, "orange": {0xF9801D, 0xEB8844}, "magenta": {0xC74EBD, 0xC354CD}, "light_blue": {0x3AB3DA, 0x6689D3},
	"yellow": {0xFED83D, 0xDECF2A}, "lime": {0x80C71F, 0x41CD34}, "pink": {0xF38BAA, 0xD88198}, "gray": {0x474F52, 0x434343},
	"light_gray": {0x9D9D97, 0xABABAB}, "cyan": {0x169C9C, 0x287697}, "purple": {0x8932B8, 0x7B2FBE}, "blue": {0x3C44AA, 0x253192},
	"brown": {0x835432, 0x51301A}, "green": {0x5E7C16, 0x3B511A}, "red": {0xB02E26, 0xB3312C}, "black": {0x1D1D21, 0x1E1B1B},
}

// dye mixes dyes into the colour of one item.
type dye struct {
	target, dyes Ingredient
	result       Result
}

func (r *dye) ingredients() ([]Ingredient, bool) { return []Ingredient{r.target, r.dyes}, true }

func (r *dye) craft(b *Book, g *Grid) item.Stack {
	target, _, ok := oneAndMany(g, r.target, r.dyes)
	if !ok {
		return item.Stack{}
	}
	var names []string
	for _, s := range g.used() {
		if name := b.Items.Color(s); name != "" && !r.target.Has(s) {
			names = append(names, name)
		}
	}
	return Dye(b.Items, r.result.from(b.Items, target), names)
}

// Dye mixes dye colours into the colour of s.
func Dye(c *item.Catalog, s item.Stack, names []string) item.Stack {
	var mix colorMix
	if v, ok := c.Get(s, c.Types.DyedColor); ok {
		rgb, _ := nbt.AsInt64(v)
		mix.add(int32(rgb))
	}
	for _, name := range names {
		mix.add(colors[name].texture)
	}
	return c.With(s, c.Types.DyedColor, mix.color())
}

// colorMix averages colours and keeps them as bright as the average of the brightest channels.
type colorMix struct{ r, g, b, brightest, n int32 }

func (m *colorMix) add(rgb int32) {
	r, g, b := rgb>>16&0xFF, rgb>>8&0xFF, rgb&0xFF
	m.r, m.g, m.b, m.n = m.r+r, m.g+g, m.b+b, m.n+1
	m.brightest += max(r, g, b)
}

func (m *colorMix) color() int32 {
	if m.n == 0 {
		return 0
	}
	r, g, b := m.r/m.n, m.g/m.n, m.b/m.n
	most := float32(max(r, g, b))
	if most == 0 {
		return 0
	}
	target := float32(m.brightest) / float32(m.n)
	scale := func(v int32) int32 { return int32(float32(v) * target / most) }
	return scale(r)<<16 | scale(g)<<8 | scale(b)
}

type fireworkStar struct {
	dyes, fuel, trail, twinkle Ingredient
	shapes                     map[string]Ingredient
	result                     item.Stack
}

func (r *fireworkStar) ingredients() ([]Ingredient, bool) {
	all := []Ingredient{r.dyes, r.fuel, r.trail, r.twinkle}
	for _, in := range r.shapes {
		all = append(all, in)
	}
	return all, true
}

func (r *fireworkStar) craft(b *Book, g *Grid) item.Stack {
	var fuel, trail, twinkle bool
	shape := ""
	dyes := nbt.NewList(nbt.Int)
	once := func(seen *bool) bool { again := *seen; *seen = true; return !again }
	for _, s := range g.used() {
		ok := true
		switch {
		case s.Empty():
		case r.dyes.Has(s):
			dyes.Append(colors[b.Items.Color(s)].firework)
		case r.fuel.Has(s):
			ok = once(&fuel)
		case r.trail.Has(s):
			ok = once(&trail)
		case r.twinkle.Has(s):
			ok = once(&twinkle)
		default:
			ok = false
			for name, in := range r.shapes {
				if shape == "" && in.Has(s) {
					shape, ok = name, true
					break
				}
			}
		}
		if !ok {
			return item.Stack{}
		}
	}
	if !fuel || dyes.Len() == 0 {
		return item.Stack{}
	}
	if shape == "" {
		shape = "small_ball"
	}
	explosion := nbt.NewCompound().Put("shape", shape).Put("colors", dyes)
	if trail {
		explosion.PutBool("has_trail", true)
	}
	if twinkle {
		explosion.PutBool("has_twinkle", true)
	}
	return b.Items.With(r.result, b.Items.Types.FireworkExplosion, explosion)
}

type fireworkFade struct {
	target, dyes Ingredient
	result       Result
}

func (r *fireworkFade) ingredients() ([]Ingredient, bool) {
	return []Ingredient{r.target, r.dyes}, true
}

func (r *fireworkFade) craft(b *Book, g *Grid) item.Stack {
	target, _, ok := oneAndMany(g, r.target, r.dyes)
	if !ok {
		return item.Stack{}
	}
	fade := nbt.NewList(nbt.Int)
	for _, s := range g.used() {
		if r.dyes.Has(s) {
			fade.Append(colors[b.Items.Color(s)].firework)
		}
	}
	v, _ := b.Items.Get(target, b.Items.Types.FireworkExplosion)
	explosion, ok := v.(*nbt.Compound)
	if ok {
		explosion = explosion.Clone()
	} else {
		explosion = nbt.NewCompound().Put("shape", "small_ball")
	}
	return b.Items.With(r.result.from(b.Items, target), b.Items.Types.FireworkExplosion, explosion.Put("fade_colors", fade))
}

type fireworkRocket struct {
	shell, fuel, star Ingredient
	result            item.Stack
}

func (r *fireworkRocket) ingredients() ([]Ingredient, bool) {
	return []Ingredient{r.shell, r.fuel, r.star}, true
}

func (r *fireworkRocket) craft(b *Book, g *Grid) item.Stack {
	shells, flight, stars := 0, 0, 0
	explosions := &nbt.List{}
	for _, s := range g.used() {
		switch {
		case s.Empty():
		case r.shell.Has(s):
			shells++
		case r.fuel.Has(s):
			flight++
		case r.star.Has(s):
			stars++
			if v, _ := b.Items.Get(s, b.Items.Types.FireworkExplosion); v != nil {
				if explosion, ok := v.(*nbt.Compound); ok {
					explosions.Append(explosion)
				}
			}
		default:
			return item.Stack{}
		}
	}
	if shells != 1 || flight < 1 || flight > maxFlight || stars > maxRocketStars {
		return item.Stack{}
	}
	fireworks := nbt.NewCompound().Put("flight_duration", int8(flight))
	if explosions.Len() > 0 {
		fireworks.Put("explosions", explosions)
	}
	return b.Items.With(r.result, b.Items.Types.Fireworks, fireworks)
}

// mapExtending wants a map in the middle of eight sheets. The new map is made when somebody takes the result.
type mapExtending struct {
	chart, material Ingredient
	result          Result
}

func (r *mapExtending) ingredients() ([]Ingredient, bool) {
	return []Ingredient{r.chart, r.material}, true
}

func (r *mapExtending) craft(b *Book, g *Grid) item.Stack {
	const middle = maxCells / 2
	if g.Filled != maxCells {
		return item.Stack{}
	}
	cells := g.used()
	for i, s := range cells {
		if want := r.material; i != middle && !want.Has(s) {
			return item.Stack{}
		}
	}
	if old := cells[middle]; r.chart.Has(old) && b.Grows != nil && b.Grows(old) {
		return b.Items.With(r.result.from(b.Items, old), b.Items.Types.MapPostProcessing, "scale")
	}
	return item.Stack{}
}

type bookCloning struct {
	source, material Ingredient
	result           Result
}

func (r *bookCloning) ingredients() ([]Ingredient, bool) {
	return []Ingredient{r.source, r.material}, true
}

func (r *bookCloning) keeps(_ *Book, s item.Stack) bool { return r.source.Has(s) }

func (r *bookCloning) craft(b *Book, g *Grid) item.Stack {
	source, copies, ok := oneAndMany(g, r.source, r.material)
	if !ok {
		return item.Stack{}
	}
	v, _ := b.Items.Get(source, b.Items.Types.WrittenBookContent)
	content, ok := v.(*nbt.Compound)
	generation, _ := content.Int32("generation")
	if !ok || generation >= uncopyableBook {
		return item.Stack{}
	}
	out := r.result.from(b.Items, source)
	out.Count = copies
	return b.Items.With(out, b.Items.Types.WrittenBookContent, content.Clone().Put("generation", generation+1))
}

type bannerDuplicate struct{ banner Ingredient }

func (r *bannerDuplicate) ingredients() ([]Ingredient, bool) { return []Ingredient{r.banner}, true }

func (r *bannerDuplicate) keeps(b *Book, s item.Stack) bool { return b.layers(s) > 0 }

func (r *bannerDuplicate) craft(b *Book, g *Grid) item.Stack {
	if g.Filled != 2 {
		return item.Stack{}
	}
	var pattern, blank item.Stack
	for _, s := range g.used() {
		switch n := b.layers(s); {
		case s.Empty():
		case !r.banner.Has(s) || n > maxBannerLayers:
			return item.Stack{}
		case n > 0 && pattern.Empty():
			pattern = s
		case n == 0 && blank.Empty():
			blank = s
		default:
			return item.Stack{}
		}
	}
	if pattern.Empty() || pattern.Item != blank.Item {
		return item.Stack{}
	}
	return pattern.WithCount(1)
}

func (b *Book) layers(s item.Stack) int {
	v, _ := b.Items.Get(s, b.Items.Types.BannerPatterns)
	l, _ := v.(*nbt.List)
	return l.Len()
}

type shieldDecoration struct {
	banner, target Ingredient
	result         Result
}

func (r *shieldDecoration) ingredients() ([]Ingredient, bool) {
	return []Ingredient{r.banner, r.target}, true
}

func (r *shieldDecoration) craft(b *Book, g *Grid) item.Stack {
	shield, n, ok := oneAndMany(g, r.target, r.banner)
	if !ok || n != 1 || b.layers(shield) > 0 {
		return item.Stack{}
	}
	out := r.result.from(b.Items, shield)
	for _, s := range g.used() {
		if !r.banner.Has(s) {
			continue
		}
		if v, ok := b.Items.Get(s, b.Items.Types.BannerPatterns); ok {
			out = b.Items.With(out, b.Items.Types.BannerPatterns, v)
		}
		out = b.Items.With(out, b.Items.Types.BaseColor, b.Items.BlockColor(s))
	}
	return out
}

type decoratedPot struct {
	back, left, right, front Ingredient
	result                   item.Stack
}

func (r *decoratedPot) ingredients() ([]Ingredient, bool) {
	return []Ingredient{r.back, r.left, r.right, r.front}, true
}

func (r *decoratedPot) craft(b *Book, g *Grid) item.Stack {
	back, left, right, front := g.Cells[1], g.Cells[3], g.Cells[5], g.Cells[7]
	if g.Filled != 4 || g.Width != 3 || g.Height != 3 || !r.back.Has(back) || !r.left.Has(left) || !r.right.Has(right) || !r.front.Has(front) {
		return item.Stack{}
	}
	name := func(s item.Stack) string { return string(b.Items.Name("minecraft:item", s.Item)) }
	sides := b.Items.PotSides([4]string{name(back), name(left), name(right), name(front)})
	return b.Items.With(r.result, b.Items.Types.PotDecorations, sides)
}

// repair joins two worn items of the same kind. Only curses survive.
type repair struct{}

func (repair) ingredients() ([]Ingredient, bool) { return nil, false }

func (repair) craft(b *Book, g *Grid) item.Stack {
	if g.Filled != 2 {
		return item.Stack{}
	}
	var pair [2]item.Stack
	n := 0
	for _, s := range g.used() {
		if !s.Empty() {
			pair[n] = s
			n++
		}
	}
	c := b.Items
	wears := func(s item.Stack) bool {
		return s.Count == 1 && c.Has(s, c.Types.MaxDamage) && c.Has(s, c.Types.Damage)
	}
	if pair[0].Item != pair[1].Item || !wears(pair[0]) || !wears(pair[1]) {
		return item.Stack{}
	}
	full := max(c.MaxDamage(pair[0]), c.MaxDamage(pair[1]))
	left := c.MaxDamage(pair[0]) - c.Damage(pair[0]) + c.MaxDamage(pair[1]) - c.Damage(pair[1]) + full*repairBonus/100
	out := c.With(item.Stack{Item: pair[0].Item, Count: 1}, c.Types.MaxDamage, full)
	out = c.WithDamage(out, full-left)
	var curses []enchant.Level
	for _, s := range pair {
		for _, l := range b.Enchantments.On(s) {
			if b.Enchantments.Curse(l.ID) {
				curses = enchant.Raise(curses, l)
			}
		}
	}
	if len(curses) == 0 {
		return out
	}
	return b.Enchantments.With(out, curses)
}
