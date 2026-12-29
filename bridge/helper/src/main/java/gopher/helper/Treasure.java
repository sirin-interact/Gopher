package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.get;
import static gopher.helper.Reflect.getStatic;

import java.nio.ByteBuffer;

/**
 * What a map is to lead to.
 *
 * @param radius      in chunks, counted as the game does
 * @param fresh       leaves out structures that somebody has been to
 * @param zoom        the scale of the map
 * @param destination a tag of structures
 */
record Treasure(int x, int y, int z, int radius, boolean fresh, byte zoom, String destination) {
    private static final int HEAD = 4 * Integer.BYTES;

    /** The place of the structure, the middle of the map and its pixels. */
    byte[] find(Object level) {
        Object structures = getStatic(game("core.registries.Registries"), "STRUCTURE");
        Object tag = callStatic(game("tags.TagKey"), "create", structures, callStatic(game("resources.Identifier"), "parse", destination));
        Object found = call(level, "findNearestMapStructure", tag, construct(game("core.BlockPos"), x, y, z), radius, fresh);
        if (found == null) {
            return new byte[0];
        }
        int atX = (Integer) call(found, "getX");
        int atZ = (Integer) call(found, "getZ");
        Class<?> maps = game("world.item.MapItem");
        Object item = callStatic(maps, "create", level, atX, atZ, zoom, true, true);
        callStatic(maps, "renderBiomePreviewMap", level, item);
        Object map = callStatic(maps, "getSavedData", item, level);
        byte[] pixels = (byte[]) get(map, "colors");
        return ByteBuffer.allocate(HEAD + pixels.length).putInt(atX).putInt(atZ)
            .putInt((Integer) get(map, "centerX")).putInt((Integer) get(map, "centerZ")).put(pixels).array();
    }
}
