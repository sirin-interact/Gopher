package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.getStatic;

import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.function.Predicate;

/**
 * What somebody looks for from a place.
 *
 * @param biome whether it is a biome, otherwise it is a structure
 * @param name  an entry of the registry, or a tag with a # in front
 */
record Search(int x, int y, int z, boolean biome, String name) {
    private static final int HEAD = 3 * Integer.BYTES;
    // As far as the command of the game looks: chunks for structures, blocks for biomes.
    private static final int STRUCTURE_RADIUS = 100;
    private static final int BIOME_RADIUS = 6400;
    private static final int BIOME_STEP = 32;
    private static final int BIOME_LAYER = 64;

    /** The place of the nearest one and its name, or nothing. */
    byte[] find(Object level) {
        Object key = getStatic(game("core.registries.Registries"), biome ? "BIOME" : "STRUCTURE");
        Object registry = call(call(level, "registryAccess"), "lookupOrThrow", key);
        Object from = construct(game("core.BlockPos"), x, y, z);
        Object wanted = wanted(registry, key);
        Object found;
        if (biome) {
            Predicate<Object> fits = holder -> (Boolean) call(wanted, "contains", holder);
            found = call(level, "findClosestBiome3d", fits, from, BIOME_RADIUS, BIOME_STEP, BIOME_LAYER);
        } else {
            Object generator = call(call(level, "getChunkSource"), "getGenerator");
            found = call(generator, "findNearestMapStructure", level, wanted, from, STRUCTURE_RADIUS, false);
        }
        if (found == null) {
            return new byte[0];
        }
        Object at = call(found, "getFirst");
        byte[] about = ((String) call(call(found, "getSecond"), "getRegisteredName")).getBytes(StandardCharsets.UTF_8);
        return ByteBuffer.allocate(HEAD + about.length).putInt((Integer) call(at, "getX")).putInt((Integer) call(at, "getY"))
            .putInt((Integer) call(at, "getZ")).put(about).array();
    }

    private Object wanted(Object registry, Object key) {
        boolean tag = name.startsWith("#");
        Object id = callStatic(game("resources.Identifier"), "parse", tag ? name.substring(1) : name);
        if (tag) {
            return call(registry, "getOrThrow", callStatic(game("tags.TagKey"), "create", key, id));
        }
        Object entry = call(registry, "getOrThrow", callStatic(game("resources.ResourceKey"), "create", key, id));
        return callStatic(game("core.HolderSet"), "direct", List.of(entry));
    }
}
