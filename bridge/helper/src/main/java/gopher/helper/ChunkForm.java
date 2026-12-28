package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.copy;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.get;
import static gopher.helper.Reflect.getStatic;

import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.function.ToIntFunction;

/** Turns finished chunks into bytes, either in the form of the chunk files or in one that is quicker to make and to read. */
final class ChunkForm {
    private static final String ANNOUNCED = "DUMMY";
    private static final String[] TOOLS = {"retroGen", "belowZeroRetrogen", "noiseBiomeChunk", "carvingMask"};

    /** A chunk that went through all steps but was not turned into a part of the world, with the entities it was made with. */
    record Finished(Object chunk, List<?> entities) {
    }

    private final Object level;
    private final Object registries;
    private final Object biomes;
    private final Object full;

    ChunkForm(Object level, Object registries) {
        this.level = level;
        this.registries = registries;
        biomes = call(call(registries, "lookupOrThrow", getStatic(game("core.registries.Registries"), "BIOME")), "asHolderIdMap");
        full = getStatic(game("world.level.chunk.status.ChunkStatus"), "FULL");
    }

    /** Everything but the sections as NBT, then the sections with the numbers of block states and biomes. */
    byte[] compact(Finished finished) throws IOException {
        Object data = data(finished);
        byte[] rest = Nbt.write(finished(finished, copy(data, Map.of("sectionData", List.of()))));
        ByteArrayOutputStream bytes = new ByteArrayOutputStream(rest.length + (1 << 15));
        DataOutputStream out = new DataOutputStream(bytes);
        out.writeInt(rest.length);
        out.write(rest);
        Object[] sections = (Object[]) call(finished.chunk, "getSections");
        out.writeByte((Integer) call(data, "minSectionY"));
        out.writeByte(sections.length);
        Class<?> block = game("world.level.block.Block");
        for (Object section : sections) {
            write(out, call(section, "getStates"), state -> (Integer) callStatic(block, "getId", state));
            write(out, call(section, "getBiomes"), biome -> (Integer) call(biomes, "getId", biome));
        }
        return bytes.toByteArray();
    }

    /** The chunk as the game would save it, but with its entities. */
    byte[] file(Finished finished) {
        return Nbt.write(finished(finished, data(finished)));
    }

    /** The chunk as the game saves it one step before it is finished. */
    Object unfinished(Finished finished) {
        return call(copy(data(finished), Map.of("entities", finished.entities)), "write");
    }

    private Object data(Finished finished) {
        Object data = callStatic(game("world.level.chunk.storage.SerializableChunkData"), "copyOf", level, finished.chunk);
        List<Object> blockEntities = new ArrayList<>();
        for (Object saved : (List<?>) call(data, "blockEntities")) {
            Object complete = Nbt.string(saved, "id").equals(ANNOUNCED) ? create(finished.chunk, saved) : saved;
            if (complete != null) {
                blockEntities.add(complete);
            }
        }
        return copy(data, Map.of("blockEntities", blockEntities));
    }

    /** Creates a block entity that the generator only announced. */
    private Object create(Object chunk, Object saved) {
        Object position = construct(game("core.BlockPos"), call(saved, "getIntOr", "x", 0), call(saved, "getIntOr", "y", 0), call(saved, "getIntOr", "z", 0));
        Object state = call(chunk, "getBlockState", position);
        Object block = call(state, "getBlock");
        if (!game("world.level.block.EntityBlock").isInstance(block)) {
            return null;
        }
        Object created = call(block, "newBlockEntity", position, state);
        return created == null ? null : call(created, "saveWithFullMetadata", registries);
    }

    /** Leaves the light out, because the neighbours may still change it. */
    private Object finished(Finished finished, Object data) {
        Map<?, ?> heights = new HashMap<>((Map<?, ?>) get(data, "heightmaps"));
        heights.keySet().retainAll((Collection<?>) call(full, "heightmapsAfter")); // the others only serve the generator
        Map<String, Object> changes = new HashMap<>(Map.of("chunkStatus", full, "lightCorrect", false, "heightmaps", heights));
        for (String tool : TOOLS) {
            changes.put(tool, null);
        }
        Object compound = call(copy(data, changes), "write");
        if (!finished.entities.isEmpty()) {
            Object list = construct(game("nbt.ListTag"));
            call(list, "addAll", finished.entities);
            call(compound, "put", "entities", list);
        }
        return compound;
    }

    /** Writes the width of an entry, the palette and the entries. An empty palette means that the entries are the numbers themselves. */
    private static void write(DataOutputStream out, Object container, ToIntFunction<Object> number) throws IOException {
        Object data = get(container, "data");
        Object storage = call(data, "storage");
        Object palette = call(data, "palette");
        out.writeByte((Integer) call(storage, "getBits"));
        boolean direct = palette.getClass().getSimpleName().equals("GlobalPalette");
        int size = direct ? 0 : (Integer) call(palette, "getSize");
        out.writeShort(size);
        for (int i = 0; i < size; i++) {
            out.writeShort(number.applyAsInt(call(palette, "valueFor", i)));
        }
        long[] words = (long[]) call(storage, "getRaw");
        out.writeShort(words.length);
        for (long word : words) {
            out.writeLong(word);
        }
    }
}
