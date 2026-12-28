package gopher.conformance;

import java.nio.ByteBuffer;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.zip.CRC32;

/** Reads the sections of a chunk packet as the client does when it builds its world. */
final class Chunks {
    private static final int SIZE = 16;
    private static final List<String> COUNTS = List.of("nonEmptyBlockCount", "fluidCount");

    private final Object sections;
    private final Object biomes;
    private final Class<?> block = Reflect.game("world.level.block.Block");
    private int height;

    Chunks(Object registries) {
        sections = Reflect.callStatic(Reflect.game("world.level.chunk.PalettedContainerFactory"), "create", registries);
        biomes = Reflect.call(registries, "lookupOrThrow", Reflect.constant(Reflect.game("core.registries.Registries"), "BIOME"));
    }

    /** Takes the height of the world from a login or respawn packet. */
    void enter(Object packet) {
        Object type = Reflect.call(Reflect.call(Reflect.call(packet, "commonPlayerSpawnInfo"), "dimensionType"), "value");
        height = (Integer) Reflect.call(type, "height");
    }

    List<Object> read(Object packet) {
        Object buffer = Reflect.call(Reflect.get(packet, "chunkData"), "getReadBuffer");
        List<Object> out = new ArrayList<>();
        for (int i = 0; i < height / SIZE; i++) {
            Object section = Reflect.construct(Reflect.game("world.level.chunk.LevelChunkSection"), sections);
            Reflect.call(section, "read", buffer);
            out.add(describe(section));
        }
        int left = (Integer) Reflect.call(buffer, "readableBytes");
        if (left > 0) {
            throw new IllegalStateException(left + " bytes are left after " + out.size() + " sections");
        }
        return out;
    }

    private Object describe(Object section) {
        ByteBuffer states = ByteBuffer.allocate(2 * SIZE * SIZE * SIZE);
        ByteBuffer climate = ByteBuffer.allocate(2 * SIZE * SIZE * SIZE);
        Object container = Reflect.call(section, "getBiomes");
        int step = biomeStep(container);
        for (int y = 0; y < SIZE; y++) {
            for (int z = 0; z < SIZE; z++) {
                for (int x = 0; x < SIZE; x++) {
                    states.putShort(((Integer) Reflect.callStatic(block, "getId", Reflect.call(section, "getBlockState", x, y, z))).shortValue());
                    Object biome = Reflect.call(container, "get", x / step, y / step, z / step);
                    climate.putShort(((Integer) Reflect.call(biomes, "getId", Reflect.call(biome, "value"))).shortValue());
                }
            }
        }
        Map<String, Object> sent = counts(section);
        // 1.21.11 has no count of fluids, and its own recount takes blocks with a fluid twice.
        if (sent.size() == COUNTS.size()) {
            Reflect.call(section, "recalcBlockCounts");
            if (!counts(section).equals(sent)) {
                throw new IllegalStateException("the section announces " + sent + " but holds " + counts(section));
            }
        }
        Map<String, Object> out = new LinkedHashMap<>(sent);
        out.put("blocks", sum(states));
        out.put("biomes", sum(climate));
        return out;
    }

    /** How many blocks share a biome along each axis: 4 up to 26.3, 1 afterwards. */
    private static int biomeStep(Object container) {
        return SIZE >> (Integer) Reflect.get(Reflect.get(container, "strategy"), "bitsPerAxis");
    }

    private static Map<String, Object> counts(Object section) {
        Map<String, Object> out = new LinkedHashMap<>();
        for (String name : COUNTS) {
            Object count = Reflect.get(section, name);
            if (count != null) {
                out.put(name, ((Number) count).intValue());
            }
        }
        return out;
    }

    private static long sum(ByteBuffer values) {
        CRC32 sum = new CRC32();
        sum.update(values.array());
        return sum.getValue();
    }
}
