package gopher.adapter;

import gopher.boot.HostContext;
import gopher.boot.pack.Pack;
import gopher.gen.BlockSet;
import gopher.gen.Drawing;
import gopher.gen.Err;
import gopher.gen.NewChunk;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.world.HostWorld;
import gopher.live.world.Sections;
import gopher.value.block.BlockForms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import java.lang.invoke.MethodHandle;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.OptionalLong;
import java.util.Set;
import java.util.concurrent.ThreadLocalRandom;
import org.bukkit.Location;
import org.bukkit.TreeType;
import org.bukkit.World;
import org.bukkit.block.BlockState;

/** Trees, features, structures and new land, which go through the plugin, so that it can undo them and keep to its limits. */
final class EditorNature {
    /** Features have another folder since 26.3. */
    private static final List<String> FEATURES = List.of("worldgen/configured_feature", "worldgen/feature");
    private static final Set<String> TREES = Set.of("minecraft:tree", "minecraft:huge_fungus", "minecraft:huge_red_mushroom",
            "minecraft:huge_brown_mushroom", "minecraft:chorus_plant", "minecraft:fallen_tree");
    /** The core grows these itself, which takes a small part of the time. */
    private static final Map<String, TreeType> QUICK = Map.ofEntries(Map.entry("minecraft:oak", TreeType.TREE),
            Map.entry("minecraft:fancy_oak", TreeType.BIG_TREE), Map.entry("minecraft:spruce", TreeType.REDWOOD),
            Map.entry("minecraft:pine", TreeType.TALL_REDWOOD), Map.entry("minecraft:birch", TreeType.BIRCH),
            Map.entry("minecraft:mega_jungle_tree", TreeType.JUNGLE), Map.entry("minecraft:jungle_tree_no_vine", TreeType.SMALL_JUNGLE),
            Map.entry("minecraft:jungle_tree", TreeType.COCOA_TREE), Map.entry("minecraft:jungle_bush", TreeType.JUNGLE_BUSH),
            Map.entry("minecraft:swamp_oak", TreeType.SWAMP), Map.entry("minecraft:acacia", TreeType.ACACIA),
            Map.entry("minecraft:dark_oak", TreeType.DARK_OAK), Map.entry("minecraft:mega_spruce", TreeType.MEGA_REDWOOD),
            Map.entry("minecraft:mega_pine", TreeType.MEGA_PINE), Map.entry("minecraft:cherry", TreeType.CHERRY));
    private static final int AT_ONCE = 16;
    private static final int SIDE = 16;

    private static final MethodHandle SET_BLOCK = Editor.finder().method("extent.OutputExtent", "setBlock",
            Editor.finder().type("math.BlockVector3"), Editor.finder().type("world.block.BlockStateHolder"));
    private static final MethodHandle SET_BIOME = Editor.finder().method("extent.OutputExtent", "setBiome",
            Editor.finder().type("math.BlockVector3"), Editor.finder().type("world.biome.BiomeType"));
    private static final MethodHandle ADD_ENTITY = Editor.finder().method("extent.Extent", "createEntity",
            Editor.finder().type("util.Location"), Editor.finder().type("entity.BaseEntity"));
    private static final MethodHandle PLACE = Editor.finder().constructor("util.Location",
            Editor.finder().type("extent.Extent"), double.class, double.class, double.class, float.class, float.class);
    private static final MethodHandle LOWEST = Editor.finder().method("regions.Region", "getMinimumPoint");
    private static final MethodHandle HIGHEST = Editor.finder().method("regions.Region", "getMaximumPoint");
    private static final MethodHandle CONTAINS =
            Editor.finder().method("regions.Region", "contains", Editor.finder().type("math.BlockVector3"));
    private static final MethodHandle CHUNKS = Editor.finder().method("regions.Region", "getChunks");
    private static final MethodHandle SEED = Editor.finder().method("world.RegenOptions", "getSeed");
    private static final MethodHandle WITH_BIOMES = Editor.finder().method("world.RegenOptions", "shouldRegenBiomes");

    private EditorNature() {}

    /** Tells the plugin what there is. */
    static void register() {
        Pack pack = HostContext.current().pack();
        for (String folder : FEATURES) {
            for (String name : pack.keys(folder)) {
                Editor.register("world.generation.ConfiguredFeatureType", name);
                var type = pack.element(folder, name).get("type");
                if (type != null && type.isJsonPrimitive() && TREES.contains(type.getAsString())) {
                    Editor.register("world.generation.TreeType", name);
                }
            }
        }
        pack.keys("worldgen/structure").forEach(name -> Editor.register("world.generation.StructureType", name));
    }

    /** The plugin has checked exceptions of its own, such as for too many changes, and wants to catch them. */
    @SuppressWarnings("unchecked")
    private static <E extends Throwable> E passed(Throwable thrown) throws E {
        throw (E) thrown;
    }

    private static void set(Object extent, Object at, int state, Compound data) {
        try {
            boolean changed = (boolean) SET_BLOCK.invokeExact(extent, at, Editor.block(state, data));
        } catch (Throwable e) {
            throw EditorNature.<RuntimeException>passed(e);
        }
    }

    static boolean tree(String name, HostWorld world, Object extent, Object at) {
        TreeType species = QUICK.get(name);
        if (species == null) {
            return draw(false, name, world, extent, at);
        }
        Location place = new Location(world, Editor.x(at), Editor.y(at), Editor.z(at));
        List<BlockState> blocks = new ArrayList<>();
        world.generateTree(place, ThreadLocalRandom.current(), species, block -> {
            blocks.add(block);
            return false;
        });
        for (BlockState block : blocks) {
            set(extent, Editor.at(block.getX(), block.getY(), block.getZ()), BlockForms.stateOf(block.getBlockData()), null);
        }
        return !blocks.isEmpty();
    }

    static boolean draw(boolean structure, String name, HostWorld world, Object extent, Object at) {
        Drawing drawing = Live.core().worldDraw(world.id(), Editor.x(at), Editor.y(at), Editor.z(at), structure, name,
                ThreadLocalRandom.current().nextLong());
        if (drawing == null) {
            return false;
        }
        Compound rest = NbtReader.file(drawing.rest());
        Map<Object, Compound> tiles = tiles(rest);
        for (BlockSet block : drawing.blocks()) {
            Object place = Editor.at(block.x(), block.y(), block.z());
            set(extent, place, block.s(), tiles.remove(place));
        }
        tiles.forEach((place, data) -> set(extent, place, world.stateAt(Editor.x(place), Editor.y(place), Editor.z(place)), data));
        for (Object entity : list(rest, "entities")) {
            add(extent, (Compound) entity);
        }
        return true;
    }

    private static List<?> list(Compound data, String name) {
        List<?> list = data.list(name);
        return list == null ? List.of() : list;
    }

    private static Map<Object, Compound> tiles(Compound rest) {
        Map<Object, Compound> tiles = new HashMap<>();
        for (Object each : list(rest, "tiles")) {
            Compound tile = (Compound) each;
            tiles.put(Editor.at(tile.integer("x", 0), tile.integer("y", 0), tile.integer("z", 0)), tile);
        }
        return tiles;
    }

    private static double number(Object value) {
        return ((Number) value).doubleValue();
    }

    private static void add(Object extent, Compound entity) {
        List<?> at = entity.list("Pos");
        List<?> turn = entity.list("Rotation");
        Object described = entity.string("id") == null ? null : Editor.entity(entity.string("id"), entity);
        if (described == null || at == null || at.size() != 3) {
            return;
        }
        boolean turned = turn != null && turn.size() == 2;
        try {
            Object place = (Object) PLACE.invokeExact(extent, number(at.get(0)), number(at.get(1)), number(at.get(2)),
                    turned ? (float) number(turn.get(0)) : 0F, turned ? (float) number(turn.get(1)) : 0F);
            Object added = (Object) ADD_ENTITY.invokeExact(extent, place, described);
        } catch (Throwable e) {
            throw EditorNature.<RuntimeException>passed(e);
        }
    }

    // ---- new land ----

    static boolean regenerate(HostWorld world, Object region, Object extent, Object options) {
        if (world.getGenerator() != null) {
            return refused(world);
        }
        try {
            OptionalLong seed = (OptionalLong) SEED.invokeExact(options);
            boolean biomes = (boolean) WITH_BIOMES.invokeExact(options);
            List<Object> chunks = new ArrayList<>((Set<?>) CHUNKS.invokeExact(region));
            for (int from = 0; from < chunks.size(); from += AT_ONCE) {
                List<Object> some = chunks.subList(from, Math.min(from + AT_ONCE, chunks.size()));
                for (NewChunk chunk : Live.core().worldRemake(world.id(), seed.isPresent() ? (Long) seed.getAsLong() : null,
                        some.stream().mapToInt(Editor::chunkX).toArray(), some.stream().mapToInt(Editor::chunkZ).toArray())) {
                    lay(world, chunk, region, extent, biomes);
                }
            }
            return true;
        } catch (OpException e) {
            if (e.code != Err.UNSUPPORTED) {
                throw e;
            }
            return refused(world);
        } catch (Throwable e) {
            throw EditorNature.<RuntimeException>passed(e);
        }
    }

    private static boolean refused(HostWorld world) {
        Live.logger().warning("The land of " + world.getName() + " comes from a plugin, so the server cannot make it once more");
        return false;
    }

    private static void lay(World world, NewChunk chunk, Object region, Object extent, boolean withBiomes) throws Throwable {
        Map<Object, Compound> tiles = tiles(NbtReader.file(chunk.tiles()));
        int lowest = Math.max(Editor.y((Object) LOWEST.invokeExact(region)), world.getMinHeight());
        int highest = Math.min(Editor.y((Object) HIGHEST.invokeExact(region)), world.getMaxHeight() - 1);
        for (int section = lowest >> 4; section <= highest >> 4; section++) {
            int index = section - (world.getMinHeight() >> 4);
            char[] states = Sections.chars(chunk.blocks().get(index));
            char[] biomes = Sections.chars(chunk.biomes().get(index));
            long done = 0;
            for (int y = Math.max(lowest, section << 4); y <= Math.min(highest, (section << 4) + SIDE - 1); y++) {
                for (int cell = 0; cell < SIDE * SIDE; cell++) {
                    int x = chunk.x() << 4 | cell & 15;
                    int z = chunk.z() << 4 | cell >> 4;
                    Object at = Editor.at(x, y, z);
                    if (!(boolean) CONTAINS.invokeExact(region, at)) {
                        continue;
                    }
                    set(extent, at, states[states.length == 1 ? 0 : Sections.index(x, y, z)], tiles.get(at));
                    int quarter = EditorChunk.cell(x, y, z);
                    if (withBiomes && (done & 1L << quarter) == 0) {
                        done |= 1L << quarter;
                        String biome = Registries.BIOMES.get(biomes[biomes.length == 1 ? 0 : quarter]).getKey().toString();
                        boolean changed = (boolean) SET_BIOME.invokeExact(extent, at, Editor.biome(biome));
                    }
                }
            }
        }
    }
}
