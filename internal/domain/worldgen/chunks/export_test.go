package chunks

// Fresh returns the same dimension as if nobody had asked it for a chunk. The cage of a corridor of a mineshaft goes to the first chunk of the corridor that is made,
// as in the game, so chunks are the same again only when they are made in the same order, and two tests at the same time must not share the structures that have begun.
func (g *Generator) Fresh() *Generator {
	return &Generator{o: g.o, facts: g.facts, ground: g.ground, plan: g.plan, biomes: g.biomes, used: g.used, cubes: g.cubes, mixed: g.mixed, planner: g.planner}
}
