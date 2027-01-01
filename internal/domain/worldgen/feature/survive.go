package feature

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// need is what a block has to have around it to stay. It is asked about the block of a state at a place.
type need func(a *Area, s State, x, y, z int32) bool

// survives reports whether a block may stand at a place. There is no light yet while the land is made.
func (a *Area) survives(s State, x, y, z int32) bool {
	n := a.needs[a.Block(s)]
	return n == nil || n(a, s, x, y, z)
}

// near returns the state beside a place.
func (a *Area) near(x, y, z int32, f geom.Face) State {
	p := block.Next(geom.BlockPos{X: x, Y: y, Z: z}, f)
	return a.Get(p.X, p.Y, p.Z)
}

// holds reports whether the neighbour at a side has a face that something can stand or hang on.
func (a *Area) holds(x, y, z int32, side geom.Face, h block.Hold) bool {
	return a.Table.Sturdy(registry.State(a.near(x, y, z, side)), block.Opposite(side), h)
}

func (a *Area) get(s State, p block.Property) int { return a.Table.Get(registry.State(s), p) }

func (a *Area) facing(s State) geom.Face { return a.Table.Facing(registry.State(s)) }

// lowerHalf reports whether below a place is the lower half of the same plant.
func (a *Area) lowerHalf(s State, x, y, z int32) bool {
	b := a.Get(x, y-1, z)
	return a.Block(b) == a.Block(s) && a.get(b, block.Half) == block.Lower
}

// group returns the states of a tag. Versions without it have others that stand for it: # for a tag, @ for classes of blocks, or a name.
func (f *Facts) group(tag string, substitutes ...string) *Set {
	name := key.MC(tag)
	if _, ok := f.Data.TagsOf(blocks)[name]; ok || len(substitutes) == 0 {
		return f.Tag(name)
	}
	s := f.Blocks(nil)
	for _, n := range substitutes {
		var more *Set
		switch n[0] {
		case '#':
			more = f.Tag(key.MC(n[1:]))
		case '@':
			more = f.Classes(strings.Split(n[1:], "/")...)
		default:
			b := f.Data.ID(blocks, key.MC(n))
			if b == registry.None {
				continue
			}
			more = f.Blocks([]registry.ID{b})
		}
		s = f.merge(s, more, func(a, b uint64) uint64 { return a | b })
	}
	return s
}

// Classes returns the states of all blocks of some classes.
func (f *Facts) Classes(names ...string) *Set {
	var ids []registry.ID
	for i := range f.Data.Blocks {
		for _, n := range names {
			if f.Data.Blocks[i].Class == n {
				ids = append(ids, registry.ID(i))
			}
		}
	}
	return f.Blocks(ids)
}

// soils says what the blocks of a class grow on, for those that differ from most plants.
// What the plants of the Nether do without a tag was measured with 1.21.11 on 32 kinds of ground (src/measure/n_soil.py of the oracle): fungi are not on soul sand.
var soils = map[string][]string{
	"AzaleaBlock":            {"supports_azalea", "#dirt", "@FarmlandBlock", "clay"},
	"BambooSaplingBlock":     {"supports_bamboo", "#bamboo_plantable_on"},
	"BambooStalkBlock":       {"supports_bamboo", "#bamboo_plantable_on"},
	"BigDripleafBlock":       {"supports_big_dripleaf", "#big_dripleaf_placeable"},
	"BigDripleafStemBlock":   {"supports_big_dripleaf", "#big_dripleaf_placeable"},
	"CactusBlock":            {"supports_cactus", "#sand"},
	"CactusFlowerBlock":      {"support_override_cactus_flower", "@CactusBlock/FarmlandBlock"},
	"ChorusFlowerBlock":      {"supports_chorus_flower", "end_stone"},
	"ChorusPlantBlock":       {"supports_chorus_plant", "end_stone"},
	"CocoaBlock":             {"supports_cocoa", "#jungle_logs"},
	"DryVegetationBlock":     {"supports_dry_vegetation", "#dry_vegetation_may_place_on"},
	"ShortDryGrassBlock":     {"supports_dry_vegetation", "#dry_vegetation_may_place_on"},
	"TallDryGrassBlock":      {"supports_dry_vegetation", "#dry_vegetation_may_place_on"},
	"MangrovePropaguleBlock": {"supports_mangrove_propagule", "#dirt", "@FarmlandBlock", "clay"},
	"NetherFungusBlock":      {"supports_warped_fungus", "#nylium", "#dirt", "@MyceliumBlock/FarmlandBlock", "soul_soil"},
	"NetherRootsBlock":       {"supports_warped_roots", "#nylium", "#dirt", "@FarmlandBlock", "soul_soil"},
	"NetherSproutsBlock":     {"supports_nether_sprouts", "#nylium", "#dirt", "@FarmlandBlock", "soul_soil"},
	"SmallDripleafBlock":     {"supports_small_dripleaf", "#small_dripleaf_placeable"},
	"SugarCaneBlock":         {"supports_sugar_cane", "#dirt", "#sand"},
}

// learnNeeds finds out what each block needs.
func (f *Facts) learnNeeds() {
	usual := f.group("supports_vegetation", "#dirt", "@FarmlandBlock")
	soil := func(b *registry.Block) *Set {
		for _, name := range [...]string{"supportBlocks", "stemSupportBlocks"} {
			if tag, ok := b.Extra[name].(string); ok {
				if i := strings.IndexByte(tag, '#'); i >= 0 {
					tag = tag[i+1:]
				}
				if _, ok := f.Data.TagsOf(blocks)[key.Key(tag)]; ok {
					return f.Tag(key.Key(tag))
				}
			}
		}
		if own, ok := soils[b.Class]; ok {
			return f.group(own[0], own[1:]...)
		}
		return usual
	}
	water := f.Where(func(s *registry.StateInfo) bool {
		return f.Table.Liquid(registry.State(f.Data.Fluids[s.Fluid].Block)) == block.Water && s.Fluid != 0
	})
	source := f.Where(func(s *registry.StateInfo) bool { return f.Data.Fluids[s.Fluid].Source })
	source = f.merge(source, water, func(a, b uint64) uint64 { return a & b })
	solid := f.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Solid != 0 })
	liquid := f.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Liquid != 0 })
	render := f.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.SolidRender != 0 })
	air := f.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Air != 0 })
	top := f.Where(func(s *registry.StateInfo) bool { return s.Sturdy>>(3*uint(geom.Up))&1 != 0 })
	bubbles := f.group("enables_bubble_column_drag_down", "@MagmaBlock")
	bed := f.merge(top, bubbles, func(a, b uint64) uint64 { return a &^ b })

	below := func(in *Set) need {
		return func(a *Area, _ State, x, y, z int32) bool { return in.Has(a.Get(x, y-1, z)) }
	}
	behind := func(a *Area, s State, x, y, z int32) bool {
		return a.holds(x, y, z, block.Opposite(a.facing(s)), block.Full)
	}
	under := func(a *Area, _ State, x, y, z int32) bool { return a.holds(x, y, z, geom.Up, block.Center) }
	anything := func(a *Area, _ State, x, y, z int32) bool { return !a.IsAir(a.Get(x, y-1, z)) }
	tall := func(lower need) need {
		return func(a *Area, s State, x, y, z int32) bool {
			if a.get(s, block.Half) == block.Upper {
				return a.lowerHalf(s, x, y, z)
			}
			return lower(a, s, x, y, z)
		}
	}

	f.needs = make([]need, len(f.Data.Blocks))
	for i := range f.Data.Blocks {
		b := &f.Data.Blocks[i]
		id, class := registry.ID(i), b.Class
		own := func(with ...string) *Set { // the block itself, together with those of other classes
			return f.merge(f.Blocks([]registry.ID{id}), f.Classes(with...), func(a, b uint64) uint64 { return a | b })
		}
		or := func(p, q *Set) *Set { return f.merge(p, q, func(a, b uint64) uint64 { return a | b }) }
		var n need
		switch class {
		case "FlowerBlock", "TallGrassBlock", "BushBlock", "FireflyBushBlock", "SweetBerryBushBlock", "SaplingBlock", "FlowerBedBlock", "EyeblossomBlock",
			"DryVegetationBlock", "ShortDryGrassBlock", "TallDryGrassBlock", "NetherRootsBlock", "NetherSproutsBlock", "NetherFungusBlock", "AzaleaBlock",
			"BambooStalkBlock", "BambooSaplingBlock":
			n = below(soil(b))
		case "DoublePlantBlock", "TallFlowerBlock":
			n = tall(below(soil(b)))
		case "MangrovePropaguleBlock":
			leaves, ground := f.group("supports_hanging_mangrove_propagule", "mangrove_leaves"), below(soil(b)) // no other of 808 kinds of blocks holds one (pale_hold.py)
			n = func(a *Area, s State, x, y, z int32) bool {
				if a.Table.Is(registry.State(s), block.Hanging) {
					return leaves.Has(a.Get(x, y+1, z))
				}
				return ground(a, s, x, y, z)
			}
		case "MushroomBlock":
			// src/measure/old_mush.py and old_dark.py of the oracle: 1,372 mushrooms on the ground of three older versions, and those put at 300 places of 96 chunks with
			// caves, are all on these. They stand on anything in the nether (n_soil.py), and only 26.4.1 asks in its files where there is light.
			dark := f.group("overrides_mushroom_light_requirement", "#mushroom_grow_block")
			all := or(render, dark)
			n = func(a *Area, _ State, x, y, z int32) bool {
				b := a.Get(x, y-1, z)
				return dark.Has(b) || !a.Bright && all.Has(b)
			}
		case "CoralPlantBlock", "CoralFanBlock", "BaseCoralPlantBlock", "BaseCoralFanBlock", "LeafLitterBlock":
			n = below(top)
		case "ShelfMushroomBlock", "CoralWallFanBlock", "BaseCoralWallFanBlock", "LadderBlock", "AmethystClusterBlock", "IceCrystalBlock":
			n = behind
		case "WallTorchBlock", "RedstoneWallTorchBlock":
			n = behind
		case "TorchBlock", "RedstoneTorchBlock":
			n = func(a *Area, _ State, x, y, z int32) bool { return a.holds(x, y, z, geom.Down, block.Center) }
		case "WallBannerBlock", "WallSignBlock":
			n = func(a *Area, s State, x, y, z int32) bool {
				return solid.Has(a.near(x, y, z, block.Opposite(a.facing(s))))
			}
		case "BannerBlock", "StandingSignBlock":
			n = below(solid)
		case "HangingRootsBlock":
			n = under
		case "SporeBlossomBlock":
			n = func(a *Area, s State, x, y, z int32) bool { return under(a, s, x, y, z) && !water.Has(a.Get(x, y, z)) }
		case "FireBlock":
			n = f.fireStays(top)
		case "CarpetBlock", "WoolCarpetBlock":
			n = anything
		case "MossyCarpetBlock":
			n = func(a *Area, s State, x, y, z int32) bool {
				if a.Table.Is(registry.State(s), block.Bottom) {
					return anything(a, s, x, y, z)
				}
				k := a.Get(x, y-1, z)
				return a.Block(k) == id && a.Table.Is(registry.State(k), block.Bottom)
			}
		case "HangingMossBlock":
			n = func(a *Area, _ State, x, y, z int32) bool {
				return a.Block(a.Get(x, y+1, z)) == id || a.clings(x, y, z, geom.Up) // below leaves too, as in all pale oaks of the game
			}
		case "CactusBlock":
			bad := or(solid, f.Where(func(s *registry.StateInfo) bool {
				return f.Table.Liquid(registry.State(f.Data.Fluids[s.Fluid].Block)) == block.Lava && s.Fluid != 0
			}))
			ground := or(own(), soil(b))
			n = func(a *Area, _ State, x, y, z int32) bool {
				return ground.Has(a.Get(x, y-1, z)) && !liquid.Has(a.Get(x, y+1, z)) &&
					!bad.Has(a.Get(x, y, z-1)) && !bad.Has(a.Get(x+1, y, z)) && !bad.Has(a.Get(x, y, z+1)) && !bad.Has(a.Get(x-1, y, z))
			}
		case "CactusFlowerBlock":
			ground := soil(b)
			n = func(a *Area, _ State, x, y, z int32) bool {
				return ground.Has(a.Get(x, y-1, z)) || a.holds(x, y, z, geom.Down, block.Center)
			}
		case "SugarCaneBlock":
			ground, wet := soil(b), or(water, f.Classes("FrostedIceBlock"))
			n = func(a *Area, _ State, x, y, z int32) bool {
				k := a.Get(x, y-1, z)
				return a.Block(k) == id || ground.Has(k) && (wet.Has(a.Get(x, y-1, z-1)) || wet.Has(a.Get(x+1, y-1, z)) || wet.Has(a.Get(x, y-1, z+1)) || wet.Has(a.Get(x-1, y-1, z)))
			}
		case "LilyPadBlock":
			ground := or(source, f.group("supports_lily_pad", "@IceBlock/FrostedIceBlock"))
			n = func(a *Area, _ State, x, y, z int32) bool {
				return ground.Has(a.Get(x, y-1, z)) && a.Fluid(a.Get(x, y, z)).Amount == 0
			}
		case "SeagrassBlock":
			n = below(bed)
		case "TallSeagrassBlock":
			n = tall(func(a *Area, _ State, x, y, z int32) bool {
				return bed.Has(a.Get(x, y-1, z)) && a.Fluid(a.Get(x, y, z)).Amount == 8
			})
		case "SeaPickleBlock":
			// Leaves only reach the top with what one bumps into, soul sand only with what carries something. On farmland neither does: 14,747 pickles of 26.2 on
			// 12 kinds of ground (src/measure/old_grass.py of the oracle).
			n = below(f.Where(func(s *registry.StateInfo) bool {
				for _, shape := range [2]uint16{s.Collision, s.Support} {
					for _, w := range f.Data.Shapes[shape] {
						if w.Max.Y >= 1 {
							return true
						}
					}
				}
				return false
			}))
		case "KelpBlock", "KelpPlantBlock":
			n = below(or(own("KelpBlock", "KelpPlantBlock"), bed))
		case "TwistingVinesBlock", "TwistingVinesPlantBlock":
			n = below(or(own("TwistingVinesBlock", "TwistingVinesPlantBlock"), top))
		case "WeepingVinesBlock", "WeepingVinesPlantBlock", "CaveVinesBlock", "CaveVinesPlantBlock":
			vine := own(strings.Replace(strings.TrimSuffix(class, "Block"), "Plant", "", 1)+"Block", strings.Replace(strings.TrimSuffix(class, "Block"), "Plant", "", 1)+"PlantBlock")
			n = func(a *Area, _ State, x, y, z int32) bool {
				return vine.Has(a.Get(x, y+1, z)) || a.holds(x, y, z, geom.Up, block.Full)
			}
		case "VineBlock":
			n = vineHangs
		case "GlowLichenBlock", "MultifaceBlock", "SculkVeinBlock":
			n = lichenClings
		case "CocoaBlock":
			logs := soil(b)
			n = func(a *Area, s State, x, y, z int32) bool { return logs.Has(a.near(x, y, z, a.facing(s))) }
		case "BigDripleafBlock":
			n = below(or(own("BigDripleafStemBlock"), soil(b)))
		case "BigDripleafStemBlock":
			leaf := own("BigDripleafBlock")
			ground := or(leaf, soil(b))
			n = func(a *Area, _ State, x, y, z int32) bool {
				return ground.Has(a.Get(x, y-1, z)) && leaf.Has(a.Get(x, y+1, z))
			}
		case "SmallDripleafBlock":
			ground := soil(b)
			n = tall(func(a *Area, _ State, x, y, z int32) bool {
				k := a.Get(x, y-1, z)
				return ground.Has(k) || usual.Has(k) && source.Has(a.Get(x, y, z))
			})
		case "SnowLayerBlock":
			never := f.group("cannot_support_snow_layer", "#snow_layer_cannot_survive_on")
			always := f.group("support_override_snow_layer", "#snow_layer_can_survive_on")
			full := f.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.FullCollision != 0 })
			ground := f.merge(or(or(always, top), full), never, func(a, b uint64) uint64 { return a &^ b })
			for k := b.First; k < b.First+b.Count(); k++ {
				if f.Table.Get(k, block.Layers) == 8 {
					ground = or(ground, f.Only(State(k)))
				}
			}
			n = below(ground)
		case "SoulFireBlock":
			n = below(f.Tag("minecraft:soul_fire_base_blocks"))
		case "PointedDripstoneBlock", "IcicleBlock":
			n = func(a *Area, s State, x, y, z int32) bool {
				way := geom.Face(a.get(s, block.Vertical))
				k := a.near(x, y, z, block.Opposite(way))
				return a.Table.Sturdy(registry.State(k), way, block.Full) || a.Block(k) == id && geom.Face(a.get(k, block.Vertical)) == way
			}
		case "ChorusFlowerBlock":
			stem := f.Classes("ChorusPlantBlock")
			ground := or(stem, soil(b))
			n = func(a *Area, _ State, x, y, z int32) bool {
				k := a.Get(x, y-1, z)
				if ground.Has(k) {
					return true
				}
				if !air.Has(k) {
					return false
				}
				stems := 0
				for _, side := range block.Sides {
					if k := a.near(x, y, z, side); stem.Has(k) {
						stems++
					} else if !air.Has(k) {
						return false
					}
				}
				return stems == 1
			}
		case "ChorusPlantBlock":
			stem := own()
			ground := or(stem, soil(b))
			n = func(a *Area, _ State, x, y, z int32) bool {
				k := a.Get(x, y-1, z)
				enclosed := !air.Has(a.Get(x, y+1, z)) && !air.Has(k)
				for _, side := range block.Sides {
					if !stem.Has(a.near(x, y, z, side)) {
						continue
					}
					if enclosed {
						return false
					}
					if ground.Has(a.near(x, y-1, z, side)) {
						return true
					}
				}
				return ground.Has(k)
			}
		}
		f.needs[i] = n
	}
}

// clings reports whether vines and lichen find a hold at a side.
func (a *Area) clings(x, y, z int32, side geom.Face) bool {
	s, f := registry.State(a.near(x, y, z, side)), block.Opposite(side)
	return a.Table.Sturdy(s, f, block.Full) || block.Covers(block.Whole, f, a.Table.Walls(s), nil)
}

// lichenClings holds when every face that is covered has its hold, and there is one.
func lichenClings(a *Area, s State, x, y, z int32) bool {
	some := false
	for side := geom.Down; side <= geom.East; side++ {
		if a.Table.Is(registry.State(s), block.SideProperty(side)) {
			if !a.clings(x, y, z, side) {
				return false
			}
			some = true
		}
	}
	return some
}

// vineHangs holds when one of the faces has its hold, or hangs from the same face of a vine above.
func vineHangs(a *Area, s State, x, y, z int32) bool {
	if a.Table.Is(registry.State(s), block.Up) && a.clings(x, y, z, geom.Up) {
		return true
	}
	over := a.Get(x, y+1, z)
	for _, side := range block.Sides {
		p := block.SideProperty(side)
		if a.Table.Is(registry.State(s), p) && (a.clings(x, y, z, side) || a.Block(over) == a.Block(s) && a.Table.Is(registry.State(over), p)) {
			return true
		}
	}
	return false
}
