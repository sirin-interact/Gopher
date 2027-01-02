package gopher.live.terrain;

import gopher.gen.NewChunk;
import gopher.gen.Pos;
import gopher.live.world.Sections;
import gopher.value.Values;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.Material;

/** A chunk that is not in the world yet. Coordinates count from its corner, heights from the bottom of the world. */
final class Draft {
    static final int WIDTH = 16;
    private static final int VOLUME = 4096;
    private static final int BIOME_CELLS = 64;
    private static final int BIOMES_OF_BLOCKS = 5116; // by the number of the data

    private final int sections;
    /** By section, with one entry where all of it is the same. */
    private final char[][] states;
    private final char[][] biomes;
    private final Map<Integer, Compound> tiles = new HashMap<>();
    private final List<Compound> entities = new ArrayList<>();
    /** Where blocks and fluids have to look around as soon as the chunk is in the world. */
    final List<Pos> blockTicks = new ArrayList<>();
    final List<Pos> fluidTicks = new ArrayList<>();

    Draft(int height, int biome) {
        sections = height >> 4;
        states = new char[sections][];
        biomes = new char[sections][];
        Arrays.fill(states, new char[] {(char) Values.current().blocks().of(Material.AIR).defaultState()});
        Arrays.fill(biomes, new char[] {(char) biome});
    }

    /** What the core has made already. Block entities there have the coordinates of the world. */
    void take(List<byte[]> blocks, List<byte[]> cells, List<byte[]> blockEntities, List<byte[]> mobs, int minY) {
        for (int i = 0; i < Math.min(sections, blocks.size()); i++) {
            states[i] = Sections.chars(blocks.get(i));
        }
        for (int i = 0; i < Math.min(sections, cells.size()); i++) {
            biomes[i] = Sections.chars(cells.get(i));
        }
        blockEntities.forEach(stored -> put((Compound) NbtReader.network(stored), minY));
        mobs.forEach(stored -> entities.add((Compound) NbtReader.network(stored)));
    }

    /** A chunk of the game without what lives there. */
    void take(NewChunk made, int minY) {
        take(made.blocks(), made.biomes(), List.of(), List.of(), minY);
        NbtReader.file(made.tiles()).list("tiles").forEach(tile -> put((Compound) tile, minY));
    }

    private void put(Compound tile, int minY) {
        put(tile.integer("x", 0) & 15, tile.integer("y", 0) - minY, tile.integer("z", 0) & 15, tile);
    }

    Draft copy() {
        Draft copy = new Draft(sections << 4, 0);
        for (int i = 0; i < sections; i++) {
            copy.states[i] = states[i].clone();
            copy.biomes[i] = biomes[i].clone();
        }
        copy.tiles.putAll(tiles);
        copy.entities.addAll(entities);
        copy.blockTicks.addAll(blockTicks);
        copy.fluidTicks.addAll(fluidTicks);
        return copy;
    }

    void put(Compound entity) {
        entities.add(entity);
    }

    int height() {
        return sections << 4;
    }

    boolean holds(int x, int y, int z) {
        return x >= 0 && x < WIDTH && z >= 0 && z < WIDTH && y >= 0 && y < height();
    }

    int get(int x, int y, int z) {
        char[] section = states[y >> 4];
        return section[section.length == 1 ? 0 : Sections.index(x, y, z)];
    }

    void set(int x, int y, int z, int state) {
        char[] section = states[y >> 4];
        if (section.length == 1) {
            if (section[0] == state) {
                return;
            }
            states[y >> 4] = section = full(section[0], VOLUME);
        }
        int index = Sections.index(x, y, z);
        section[index] = (char) state;
        if (!tiles.isEmpty()) {
            tiles.remove(y >> 4 << 12 | index);
        }
    }

    private static char[] full(char value, int size) {
        char[] all = new char[size];
        Arrays.fill(all, value);
        return all;
    }

    /** The end of the area is not part of it. */
    void fill(int fromX, int fromY, int fromZ, int toX, int toY, int toZ, int state) {
        for (int y = Math.max(fromY, 0); y < Math.min(toY, height()); y++) {
            boolean whole = (y & 15) == 0 && y + WIDTH <= toY && fromX <= 0 && fromZ <= 0 && toX >= WIDTH && toZ >= WIDTH;
            if (whole && tiles.isEmpty()) {
                states[y >> 4] = new char[] {(char) state};
                y += WIDTH - 1;
                continue;
            }
            for (int z = Math.max(fromZ, 0); z < Math.min(toZ, WIDTH); z++) {
                for (int x = Math.max(fromX, 0); x < Math.min(toX, WIDTH); x++) {
                    set(x, y, z, state);
                }
            }
        }
    }

    private static int cell(int x, int y, int z, int cells) {
        return switch (cells) {
            case 1 -> 0;
            case BIOME_CELLS -> (y & 15) >> 2 << 4 | z >> 2 << 2 | x >> 2;
            default -> Sections.index(x, y, z);
        };
    }

    int biome(int x, int y, int z) {
        char[] section = biomes[y >> 4];
        return section[cell(x, y, z, section.length)];
    }

    void biome(int x, int y, int z, int biome) {
        char[] section = biomes[y >> 4];
        if (section.length == 1) {
            if (section[0] == biome) {
                return;
            }
            biomes[y >> 4] = section = full(section[0], BIOME_CELLS);
        }
        section[cell(x, y, z, section.length)] = (char) biome;
    }

    /** Newer versions have a biome for each block. */
    static boolean isFine() {
        return Values.current().dataVersion() >= BIOMES_OF_BLOCKS;
    }

    /** The biome of a block alone, or of the cell around it in the other versions. */
    void biomeAt(int x, int y, int z, int biome) {
        char[] section = biomes[y >> 4];
        if (isFine() && section.length < VOLUME && biome(x, y, z) != biome) {
            char[] fine = new char[VOLUME];
            for (int i = 0; i < VOLUME; i++) {
                fine[i] = section[cell(i & 15, i >> 8, i >> 4 & 15, section.length)];
            }
            biomes[y >> 4] = fine;
        }
        biome(x, y, z, biome);
    }

    /** Fills 4 by 4 by 4 blocks, the least that all versions tell apart. */
    void biomeCell(int x, int y, int z, int biome) {
        char[] section = biomes[y >> 4];
        if (section.length <= BIOME_CELLS) {
            biome(x, y, z, biome);
            return;
        }
        for (int i = 0; i < BIOME_CELLS; i++) {
            section[Sections.index(x + (i & 3), y + (i >> 4), z + (i >> 2 & 3))] = (char) biome;
        }
    }

    /** The blocks of another draft, which is not used any more. */
    void takeBlocks(Draft other) {
        System.arraycopy(other.states, 0, states, 0, sections);
        tiles.clear();
    }

    void put(int x, int y, int z, Compound tile) {
        tiles.put(y >> 4 << 12 | Sections.index(x, y, z), tile);
    }

    Compound tile(int x, int y, int z) {
        return tiles.get(y >> 4 << 12 | Sections.index(x, y, z));
    }

    Map<Integer, Compound> tiles() {
        return tiles;
    }

    List<byte[]> packedStates() {
        return packed(states);
    }

    List<byte[]> packedBiomes() {
        return packed(biomes);
    }

    private static List<byte[]> packed(char[][] all) {
        List<byte[]> list = new ArrayList<>(all.length);
        for (char[] values : all) {
            list.add(Sections.bytes(values));
        }
        return list;
    }

    List<byte[]> packedTiles(int cornerX, int minY, int cornerZ) {
        List<byte[]> list = new ArrayList<>(tiles.size());
        tiles.forEach((at, tile) -> list.add(NbtWriter.network(Compound.builder().putAll(tile).put("x", cornerX + (at & 15))
                .put("y", minY + (at >> 8)).put("z", cornerZ + (at >> 4 & 15)).build())));
        return list;
    }

    List<byte[]> packedEntities() {
        return entities.stream().map(NbtWriter::network).toList();
    }
}
