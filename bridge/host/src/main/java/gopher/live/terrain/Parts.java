package gopher.live.terrain;

import java.util.Random;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.generator.WorldInfo;

/** The parts of its land that a generator leaves to the game, as bits. What one says for each chunk is asked for the first one and counts for all. */
final class Parts {
    private Parts() {}

    /** Then the world has to be there before somebody can ask, and what it says without one does not count. */
    static boolean sayNoiseByChunk(ChunkGenerator generator) {
        return overrides(generator, "shouldGenerateNoise", WorldInfo.class, Random.class, int.class, int.class);
    }

    static boolean overrides(ChunkGenerator generator, String method, Class<?>... parameters) {
        try {
            return generator.getClass().getMethod(method, parameters).getDeclaringClass() != ChunkGenerator.class;
        } catch (NoSuchMethodException e) {
            throw new IllegalStateException(e);
        }
    }

    @FunctionalInterface
    private interface Question {
        boolean ask(WorldInfo world, Random random, int x, int z);
    }

    static int of(ChunkGenerator generator, WorldInfo world) {
        // In the order of port.Parts of the core.
        Question[] questions = {generator::shouldGenerateNoise, generator::shouldGenerateSurface, generator::shouldGenerateCaves,
            generator::shouldGenerateDecorations, generator::shouldGenerateMobs, generator::shouldGenerateStructures};
        int parts = 0;
        for (int i = 0; i < questions.length; i++) {
            if (questions[i].ask(world, Terrain.random(0, 0), 0, 0)) {
                parts |= 1 << i;
            }
        }
        return parts;
    }
}
