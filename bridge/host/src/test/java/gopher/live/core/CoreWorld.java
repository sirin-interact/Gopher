package gopher.live.core;

import gopher.gen.Border;
import gopher.gen.Loc;
import gopher.gen.Pos;
import gopher.gen.WorldInfo;
import gopher.value.nbt.Compound;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Set;
import java.util.UUID;

/** A flat world: bedrock, dirt and grass up to y 63. */
final class CoreWorld {
    static final int GROUND = 63;
    private static final int VOLUME = 4096;

    final WorldInfo info;
    final Map<String, Object> fields = new HashMap<>();
    final Map<String, String> rules = new HashMap<>();
    final Map<Pos, Compound> tiles = new LinkedHashMap<>();
    final Map<Pos, Integer> biomes = new HashMap<>();
    final Map<Long, Compound> chunkData = new HashMap<>();
    final Set<Long> loaded = new HashSet<>();
    private final Map<Pos, char[]> sections = new HashMap<>();
    private final States states;
    Border border = new Border(0, 0, 5.9999968E7, 5.9999968E7, 0, 0.2, 5, 5, 15);
    Loc spawn;
    long time = 1000;

    /** The numbers of the few blocks that the terrain has. */
    record States(int air, int bedrock, int dirt, int grass) {}

    CoreWorld(int id, String key, String name, int env, long seed, States states) {
        info = new WorldInfo(id, key, name, UUID.nameUUIDFromBytes(name.getBytes()), env,
                env == 0 ? -64 : 0, env == 0 ? 320 : 256, seed, GROUND);
        this.states = states;
        spawn = new Loc(id, 0.5, GROUND + 1, 0.5, 0, 0);
        fields.put("difficulty", 2);
        fields.put("gameTime", 5000L);
        fields.put("pvp", (byte) 1);
        fields.put("autoSave", (byte) 1);
        fields.put("viewDistance", 10);
        fields.put("simulationDistance", 10);
        fields.put("folder", name);
        fields.put("animals", (byte) 1);
        fields.put("spawnLimit:monster", 70);
        fields.put("spawnPace:monster", 1);
        rules.put("minecraft:respawn_radius", "10");
    }

    static long pack(int x, int z) {
        return (long) z << 32 | x & 0xFFFFFFFFL;
    }

    char[] section(int x, int y, int z) {
        return sections.computeIfAbsent(new Pos(x, y, z), at -> {
            char[] fresh = new char[VOLUME];
            for (int i = 0; i < VOLUME; i++) {
                int height = (y << 4) + (i >> 8);
                fresh[i] = (char) (height > GROUND ? states.air : height == GROUND ? states.grass
                        : height == info.minY() ? states.bedrock : states.dirt);
            }
            return fresh;
        });
    }

    private static int index(int x, int y, int z) {
        return (y & 15) << 8 | (z & 15) << 4 | x & 15;
    }

    int get(int x, int y, int z) {
        return section(x >> 4, y >> 4, z >> 4)[index(x, y, z)];
    }

    void set(int x, int y, int z, int state) {
        section(x >> 4, y >> 4, z >> 4)[index(x, y, z)] = (char) state;
        tiles.remove(new Pos(x, y, z));
    }

    int highest(int x, int z) {
        int y = info.maxY() - 1;
        while (y >= info.minY() && get(x, y, z) == states.air) {
            y--;
        }
        return y;
    }

    int air() {
        return states.air;
    }
}
