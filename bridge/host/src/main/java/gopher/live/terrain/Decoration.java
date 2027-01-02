package gopher.live.terrain;

import gopher.gen.Pos;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** What the populators of one chunk have changed in one of the chunks around. The keys count a chunk through from its lowest corner. */
final class Decoration {
    private final Map<Integer, Integer> states = new HashMap<>();
    private final Map<Integer, Integer> biomes = new HashMap<>();
    private final Map<Integer, Compound> tiles = new HashMap<>();
    final List<Compound> entities = new ArrayList<>();
    final List<Pos> blockTicks = new ArrayList<>();
    final List<Pos> fluidTicks = new ArrayList<>();

    Decoration copy() {
        Decoration copy = new Decoration();
        copy.states.putAll(states);
        copy.biomes.putAll(biomes);
        copy.tiles.putAll(tiles);
        copy.entities.addAll(entities);
        copy.blockTicks.addAll(blockTicks);
        copy.fluidTicks.addAll(fluidTicks);
        return copy;
    }

    int size() {
        return states.size() + biomes.size() + tiles.size() + entities.size() + blockTicks.size() + fluidTicks.size();
    }

    static int key(int x, int y, int z) {
        return y << 8 | (z & 15) << 4 | x & 15;
    }

    void state(int key, int state) {
        states.put(key, state);
        tiles.remove(key);
    }

    void biome(int key, int biome) {
        biomes.put(key, biome);
    }

    void tile(int key, Compound tile) {
        tiles.put(key, tile);
    }

    Integer state(int key) {
        return states.get(key);
    }

    Integer biome(int key) {
        return biomes.get(key);
    }

    Compound tile(int key) {
        return tiles.get(key);
    }

    void applyTo(Draft draft) {
        states.forEach((key, state) -> draft.set(key & 15, key >> 8, key >> 4 & 15, state));
        biomes.forEach((key, biome) -> draft.biomeAt(key & 15, key >> 8, key >> 4 & 15, biome));
        tiles.forEach((key, tile) -> draft.put(key & 15, key >> 8, key >> 4 & 15, tile));
        entities.forEach(draft::put);
        draft.blockTicks.addAll(blockTicks);
        draft.fluidTicks.addAll(fluidTicks);
    }
}
