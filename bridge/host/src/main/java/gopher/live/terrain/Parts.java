package gopher.live.terrain;

import java.util.List;
import java.util.Random;
import java.util.function.Predicate;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.generator.WorldInfo;

/**
 * The parts of its land that a generator leaves to the game, as bits. What it says for each chunk is asked for the first one and counts for
 * all.
 */
enum Parts {
    // In the order of port.Parts of the core.
    NOISE("Noise", ChunkGenerator::shouldGenerateNoise, ChunkGenerator::shouldGenerateNoise),
    SURFACE("Surface", ChunkGenerator::shouldGenerateSurface, ChunkGenerator::shouldGenerateSurface),
    CAVES("Caves", ChunkGenerator::shouldGenerateCaves, ChunkGenerator::shouldGenerateCaves),
    DECORATIONS("Decorations", ChunkGenerator::shouldGenerateDecorations, ChunkGenerator::shouldGenerateDecorations),
    MOBS("Mobs", ChunkGenerator::shouldGenerateMobs, ChunkGenerator::shouldGenerateMobs),
    STRUCTURES("Structures", ChunkGenerator::shouldGenerateStructures, ChunkGenerator::shouldGenerateStructures);

    @FunctionalInterface
    private interface Question {
        boolean ask(ChunkGenerator generator, WorldInfo world, Random random, int x, int z);
    }

    private final String name;
    private final Predicate<ChunkGenerator> always;
    private final Question each;

    Parts(String name, Predicate<ChunkGenerator> always, Question each) {
        this.name = name;
        this.always = always;
        this.each = each;
    }

    /** Whether a generator may want something of the game, which it can only say for a chunk once its world is there. */
    static boolean any(ChunkGenerator generator) {
        return List.of(values()).stream().anyMatch(part -> part.always.test(generator) || part.isAskedForChunks(generator));
    }

    static int of(ChunkGenerator generator, WorldInfo world) {
        int parts = 0;
        for (Parts part : values()) {
            if (part.each.ask(generator, world, Terrain.random(0, 0), 0, 0)) {
                parts |= 1 << part.ordinal();
            }
        }
        return parts;
    }

    private boolean isAskedForChunks(ChunkGenerator generator) {
        try {
            return generator.getClass().getMethod("shouldGenerate" + name, WorldInfo.class, Random.class, int.class, int.class)
                    .getDeclaringClass() != ChunkGenerator.class;
        } catch (NoSuchMethodException e) {
            throw new IllegalStateException(e);
        }
    }
}
