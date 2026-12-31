package gopher.adapter;

import gopher.gen.Cells;
import gopher.gen.Err;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.Snapshots;
import gopher.live.entity.Spawner;
import gopher.live.world.CellSet;
import gopher.live.world.HostWorld;
import gopher.live.world.Sections;
import gopher.value.block.BlockForms;
import gopher.value.data.Elements;
import gopher.value.data.Forms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.lang.invoke.MethodHandle;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.IdentityHashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.Future;
import java.util.concurrent.atomic.AtomicReferenceArray;
import java.util.logging.Level;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Player;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;

/**
 * A chunk for editors that compute many of them on threads of their own. They read copies of its sections, and what they
 * want to change goes to the core as a whole, on the server thread. Blocks are the plugin's own numbers here.
 */
public class EditorChunk {
    /** The number that leaves a block as it is. */
    private static final int KEEP = 0;
    private static final int BIOME_CELLS = 64;
    private static final char KEEP_BIOME = 0xFFFF;

    private static final String FAST = "com.fastasyncworldedit.";

    /** The editor needs these before it knows its blocks. */
    private static final class Tags {
        private static final Class<?> TAG = Editor.finder().type(FAST + "core.nbt.FaweCompoundTag");
        private static final MethodHandle WRAP =
                Editor.finder().hidden(TAG, "of", Editor.finder().type("util.concurrency.LazyReference"));
        private static final MethodHandle UNWRAP = Editor.finder().hidden(TAG, "linTag");
    }

    /** Kept apart, because only some editors have these. */
    private static final class Of {
        private static final Class<?> PARENT = Editor.finder().type(FAST + "bukkit.adapter.AbstractBukkitGetBlocks");
        private static final Class<?> SET = Editor.finder().type(FAST + "core.queue.IChunkSet");

        private static final MethodHandle MAKE = make();
        private static final MethodHandle FINISH =
                Editor.finder().hidden(PARENT, "handleCallFinalizer", List.class, Runnable.class, Runnable.class);
        private static final MethodHandle COPIES = Editor.finder().field(PARENT, "copies");
        private static final MethodHandle WANTS_COPY = Editor.finder().field(PARENT, "createCopy");

        private static final MethodHandle HAS = Editor.finder().hidden(SET, "hasSection", int.class);
        private static final MethodHandle LOAD = Editor.finder().hidden(SET, "load", int.class);
        private static final MethodHandle LOWEST = Editor.finder().hidden(SET, "getMinSectionPosition");
        private static final MethodHandle BIOMES = Editor.finder().hidden(SET, "getBiomes");
        private static final MethodHandle TILES = Editor.finder().hidden(SET, "tiles");
        private static final MethodHandle ENTITIES = Editor.finder().hidden(SET, "entities");
        private static final MethodHandle REMOVED = Editor.finder().hidden(SET, "getEntityRemoves");

        private static final MethodHandle AT = Editor.finder().method("math.BlockVector3", "at", int.class, int.class, int.class);
        private static final MethodHandle SHOWN = Editor.finder().method("bukkit.BukkitAdapter", "adapt", Entity.class);

        /** The plugin's number of each state, and the other way around. */
        private static final char[] NUMBERS;
        private static final char[] STATES;
        private static final Object[] ALL = (Object[]) Editor.finder().constant(Editor.OWN_NUMBERS, "states");
        private static final char AIR;

        static {
            Object[] all = ALL;
            STATES = new char[all.length];
            NUMBERS = new char[Editor.count()];
            char air = (char) BlockForms.stateOf(BlockForms.of(org.bukkit.Material.AIR));
            Arrays.fill(STATES, air);
            MethodHandle material = Editor.finder().method("world.block.BlockState", "getMaterial");
            try {
                for (int i = KEEP + 1; i < all.length; i++) {
                    STATES[i] = (char) Editor.idOf(all[i]);
                    NUMBERS[STATES[i]] = (char) i;
                    if (Editor.hasData(STATES[i])) {
                        Object looked = (Object) material.invokeExact(all[i]); // only then a state goes on to ask for its data
                        assert looked != null;
                    }
                }
            } catch (Throwable e) {
                throw Finder.failure(e);
            }
            AIR = NUMBERS[air];
        }

        private static MethodHandle make() {
            try {
                return Finder.open(Shapes.extend(PARENT, EditorChunk.class, "GopherChunk"));
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        }
    }

    private final HostWorld world;
    private final int chunkX;
    private final int chunkZ;
    private final int lowest;
    /** The object that the plugin has. */
    private Object self;
    /** The sections as they were at a count of their changes. Editors keep a chunk longer than for one edit. */
    private final AtomicReferenceArray<Copy> copies;
    /** What an edit makes of a section, until it is in the world. */
    private final AtomicReferenceArray<char[]> ahead;
    private final AtomicReferenceArray<Copy> biomes;
    /** What was there before an edit, or null when this is the chunk itself. */
    private Before before;

    private record Copy(int revision, char[] numbers) {}

    private record Before(char[][] blocks, Map<Object, Object> tiles, Map<UUID, Object> entities) {}

    private EditorChunk(HostWorld world, int chunkX, int chunkZ) {
        this.world = world;
        this.chunkX = chunkX;
        this.chunkZ = chunkZ;
        lowest = world.getMinHeight() >> 4;
        int sections = world.getMaxHeight() - world.getMinHeight() >> 4;
        copies = new AtomicReferenceArray<>(sections);
        ahead = new AtomicReferenceArray<>(sections);
        biomes = new AtomicReferenceArray<>(sections);
    }

    static Object of(HostWorld world, int chunkX, int chunkZ) {
        return new EditorChunk(world, chunkX, chunkZ).expose();
    }

    private Object expose() {
        try {
            self = (Object) Of.MAKE.invoke(this, world, chunkX, chunkZ, world.getMinHeight(), world.getMaxHeight());
            return self;
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    // ---- what is there ----

    public boolean hasSection(int y) {
        return y >= lowest && y < lowest + copies.length();
    }

    /** The blocks of a section, which nobody may change. */
    private char[] section(int index) {
        if (before != null && before.blocks[index] != null) {
            return before.blocks[index];
        }
        char[] next = ahead.get(index);
        if (next != null) {
            return next;
        }
        int revision = Live.region().sectionRevision(world.id(), chunkX, lowest + index, chunkZ);
        Copy known = copies.get(index);
        if (known == null || known.revision != revision) {
            known = new Copy(revision, numbers(Sections.chars(Live.core().blockSection(world.id(), chunkX, lowest + index, chunkZ))));
            copies.set(index, known);
        }
        return known.numbers;
    }

    private static char[] numbers(char[] states) {
        char[] numbers = new char[Sections.VOLUME];
        if (states.length == 1) {
            Arrays.fill(numbers, Of.NUMBERS[states[0]]);
            return numbers;
        }
        for (int i = 0; i < numbers.length; i++) {
            numbers[i] = Of.NUMBERS[states[i]];
        }
        return numbers;
    }

    public char[] load(int y) {
        return section(y - lowest);
    }

    public char[] loadIfPresent(int y) {
        return hasSection(y) ? section(y - lowest) : null;
    }

    public char[] update(int index, char[] into, boolean aggressive) {
        return section(index).clone();
    }

    public char get(int x, int y, int z) {
        return hasSection(y >> 4) ? section((y >> 4) - lowest)[Sections.index(x, y, z)] : Of.AIR;
    }

    public Object getBlock(int x, int y, int z) {
        return Of.ALL[get(x, y, z)];
    }

    public Object getBiomeType(int x, int y, int z) {
        int index = Math.clamp((y >> 4) - lowest, 0, biomes.length() - 1);
        Copy known = biomes.get(index);
        if (known == null || before == null && known.revision != Live.tick()) {
            known = land(index);
        }
        char[] section = known.numbers;
        int cell = section.length == 1 ? 0 : section.length == BIOME_CELLS ? cell(x, y, z) : Sections.index(x, y, z);
        return Editor.biome(Elements.nameOf(Registries.BIOMES.get(section[cell])));
    }

    /** Nobody counts the changes of biomes, so a copy of them is good for one tick. */
    private Copy land(int index) {
        Copy fresh = new Copy(Live.tick(), Sections.chars(Live.core().blockBiomes(world.id(), chunkX, lowest + index, chunkZ)));
        biomes.set(index, fresh);
        return fresh;
    }

    static int cell(int x, int y, int z) {
        return (y & 15) >> 2 << 4 | (z & 15) >> 2 << 2 | (x & 15) >> 2;
    }

    private Block block(int x, int y, int z) {
        return world.getBlockAt(chunkX << 4 | x & 15, y, chunkZ << 4 | z & 15);
    }

    public int getSkyLight(int x, int y, int z) {
        return block(x, y, z).getLightFromSky();
    }

    public int getEmittedLight(int x, int y, int z) {
        return block(x, y, z).getLightFromBlocks();
    }

    public int[] getHeightMap(Object kind) {
        org.bukkit.HeightMap map = org.bukkit.HeightMap.valueOf(((Enum<?>) kind).name());
        int[] heights = new int[256];
        for (int i = 0; i < heights.length; i++) {
            heights[i] = world.getHighestBlockYAt(chunkX << 4 | i & 15, chunkZ << 4 | i >> 4, map) + 1 - world.getMinHeight();
        }
        return heights;
    }

    public Object tile(int x, int y, int z) {
        if (before != null) {
            return before.tiles.get(place(x & 15, y, z & 15));
        }
        Compound data = EditorAdapter.dataAt(world, chunkX << 4 | x & 15, y, chunkZ << 4 | z & 15);
        return data == null ? null : wrap(data);
    }

    public Map<?, ?> tiles() {
        if (before != null) {
            return before.tiles;
        }
        Map<Object, Object> tiles = new HashMap<>();
        for (var at : Live.core().worldTiles(world.id(), chunkX, chunkZ)) {
            Object tile = tile(at.x(), at.y(), at.z());
            if (tile != null) {
                tiles.put(place(at.x() & 15, at.y(), at.z() & 15), tile);
            }
        }
        return tiles;
    }

    private List<Entity> beings() {
        List<Entity> beings = new ArrayList<>(List.of(world.getChunkAt(chunkX, chunkZ, false).getEntities()));
        beings.removeIf(being -> being instanceof Player);
        return beings;
    }

    public Collection<?> entities() {
        return before != null ? before.entities.values() : beings().stream().map(EditorChunk::written).toList();
    }

    private static Object written(Entity being) {
        Compound data = NbtReader.file(Snapshots.write(being));
        return wrap(Compound.builder().putAll(data).put("id", being.getType().getKey().toString()).build());
    }

    public Object entity(UUID id) {
        if (before != null) {
            return before.entities.get(id);
        }
        Entity being = world.getEntity(id);
        return being == null ? null : written(being);
    }

    private static UUID idOf(Compound entity) {
        return entity.get("UUID") instanceof int[] parts && parts.length == 4 ? Forms.uuid(parts) : null;
    }

    public Set<?> getFullEntities() {
        Set<Object> shown = new HashSet<>();
        for (Entity being : beings()) {
            try {
                shown.add((Object) Of.SHOWN.invokeExact(being));
            } catch (Throwable e) {
                throw Finder.failure(e);
            }
        }
        return shown;
    }

    private static Object place(int x, int y, int z) {
        try {
            return (Object) Of.AT.invokeExact(x, y, z);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static Object wrap(Compound data) {
        try {
            return (Object) Tags.WRAP.invokeExact(Editor.lazily(data));
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    private static Compound unwrap(Object tag) {
        try {
            return Editor.data((Object) Tags.UNWRAP.invokeExact(tag));
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    // ---- light, heights and what clients see follow every change by themselves ----

    public void send() {}

    public void removeSectionLighting(int y, boolean sky) {}

    public void setLightingToGet(char[][] light, int from, int to) {}

    public void setSkyLightingToGet(char[][] light, int from, int to) {}

    public void setHeightmapToGet(Object kind, int[] heights) {}

    // ---- changes ----

    public CompletableFuture<?> ensureLoaded(Object world) {
        return this.world.isChunkLoaded(chunkX, chunkZ) ? CompletableFuture.completedFuture(this)
                : this.world.getChunkAtAsync(chunkX, chunkZ).thenApply(chunk -> this);
    }

    /** Runs on a thread of the plugin, which waits for the future that comes back. */
    public Object internalCall(Object wanted, Runnable after, int copy, Object chunk, Object level) throws Throwable {
        char[][] old = new char[copies.length()][];
        char[][] merged = new char[copies.length()][];
        List<Cells> cells = new ArrayList<>();
        for (int i = 0; i < old.length; i++) {
            if ((boolean) Of.HAS.invokeExact(wanted, lowest + i)) {
                old[i] = section(i);
                char[] next = old[i].clone();
                Cells changes = merge(i, (char[]) Of.LOAD.invokeExact(wanted, lowest + i), next);
                if (changes != null) {
                    cells.add(changes);
                    merged[i] = next;
                    ahead.set(i, next);
                }
            }
        }
        Map<Object, Object> tiles = new HashMap<>();
        // The plugin has one key, which changes, for all places.
        ((Map<?, ?>) Of.TILES.invokeExact(wanted)).forEach((at, tag) -> tiles.put(place(Editor.x(at), Editor.y(at), Editor.z(at)), tag));
        List<?> newcomers = List.copyOf((Collection<?>) Of.ENTITIES.invokeExact(wanted));
        Set<?> removed = (Set<?>) Of.REMOVED.invokeExact(wanted);
        Set<?> leaving = removed == null ? Set.of() : Set.copyOf(removed);
        Object biomesToSet = (Object) Of.BIOMES.invokeExact(wanted);
        Object[][] land = landOf((Object[][]) biomesToSet, (int) Of.LOWEST.invokeExact(wanted));
        if ((boolean) Of.WANTS_COPY.invoke(self)) {
            keep(copy, old, land, leaving);
        }
        List<Runnable> changes = new ArrayList<>();
        if (!cells.isEmpty()) {
            changes.add(() -> {
                try {
                    Live.core().blockEdit(world.id(), cells);
                } finally {
                    for (int i = 0; i < merged.length; i++) {
                        if (merged[i] != null) {
                            ahead.compareAndSet(i, merged[i], null);
                        }
                    }
                }
            });
        }
        if (land != null) {
            changes.add(() -> settle(land));
        }
        if (!tiles.isEmpty()) {
            changes.add(() -> tiles.forEach(this::fill));
        }
        if (!leaving.isEmpty() || !newcomers.isEmpty()) {
            changes.add(() -> {
                leaving.forEach(id -> leave((UUID) id));
                newcomers.forEach(this::enter);
            });
        }
        changes.replaceAll(EditorChunk::told);
        return (Future<?>) Of.FINISH.invokeExact(self, changes, (Runnable) null, after);
    }

    /** The plugin keeps failures to itself, and one of them must not stop the other changes. */
    private static Runnable told(Runnable change) {
        return () -> {
            try {
                change.run();
            } catch (RuntimeException e) {
                Live.logger().log(Level.WARNING, "Something that an editor has changed did not get into the world", e);
            }
        };
    }

    private Cells merge(int index, char[] wanted, char[] merged) {
        long[] mask = new long[Sections.VOLUME / Long.SIZE];
        char[] states = new char[Sections.VOLUME];
        boolean changes = false;
        for (int i = 0; i < merged.length; i++) {
            char number = wanted[i];
            if (number != KEEP && number != merged[i]) {
                merged[i] = number;
                states[i] = Of.STATES[number];
                mask[i >> 6] |= 1L << i;
                changes = true;
            }
        }
        return changes ? CellSet.cells(chunkX, lowest + index, chunkZ, mask, states) : null;
    }

    /** What the plugin wants to change may begin at another height than the world. */
    private Object[][] landOf(Object[][] wanted, int from) {
        if (wanted == null) {
            return null;
        }
        Object[][] land = new Object[biomes.length()][];
        for (int i = Math.max(0, lowest - from); i < wanted.length && from + i - lowest < land.length; i++) {
            land[from + i - lowest] = wanted[i];
        }
        return land;
    }

    /** The plugin takes this apart when it writes down what it has changed. */
    private void keep(int copy, char[][] old, Object[][] land, Set<?> leaving) throws Throwable {
        EditorChunk past = new EditorChunk(world, chunkX, chunkZ);
        past.before = new Before(old, new HashMap<>(), new LinkedHashMap<>());
        past.before.tiles.putAll(tiles());
        for (Object id : leaving) {
            Object entity = entity((UUID) id);
            if (entity != null) {
                past.before.entities.put((UUID) id, entity);
            }
        }
        for (int i = 0; land != null && i < land.length; i++) {
            if (land[i] != null) {
                past.land(i);
            }
        }
        @SuppressWarnings("unchecked")
        Map<Integer, Object> copies = (Map<Integer, Object>) Of.COPIES.invoke(self);
        copies.put(copy, past.expose());
    }

    private void settle(Object[][] land) {
        Map<Object, Character> known = new IdentityHashMap<>(); // most of the cells have one of a few biomes
        for (int i = 0; i < land.length; i++) {
            if (land[i] != null) {
                char[] numbers = new char[BIOME_CELLS];
                for (int cell = 0; cell < numbers.length; cell++) {
                    numbers[cell] = land[i][cell] == null ? KEEP_BIOME
                            : known.computeIfAbsent(land[i][cell], EditorChunk::numberOf);
                }
                Live.core().blockSetBiomes(world.id(), chunkX, lowest + i, chunkZ, Sections.bytes(numbers));
            }
        }
        world.refreshChunk(chunkX, chunkZ);
    }

    private static char numberOf(Object wanted) {
        Biome biome = Registry.BIOME.get(NamespacedKey.fromString(Editor.biomeId(wanted)));
        return biome == null ? KEEP_BIOME : (char) Registries.BIOMES.of(biome);
    }

    private void fill(Object at, Object tag) {
        Compound data = unwrap(tag).without("id").without("x").without("y").without("z");
        try {
            Live.core().blockSetEntity(world.id(), chunkX << 4 | Editor.x(at) & 15, Editor.y(at), chunkZ << 4 | Editor.z(at) & 15,
                    NbtWriter.network(data));
        } catch (OpException e) {
            if (e.code != Err.STATE) { // the block has no room for data
                throw e;
            }
        }
    }

    private void leave(UUID id) {
        Entity being = Bukkit.getEntity(id);
        if (being != null && !(being instanceof Player)) {
            being.remove();
        }
    }

    private void enter(Object tag) {
        Compound data = unwrap(tag);
        String id = data.string("id") == null ? data.string("Id") : data.string("id");
        EntityType type = id == null ? null : Registry.ENTITY_TYPE.get(NamespacedKey.fromString(id));
        List<?> at = data.list("Pos");
        if (type == null || at == null || at.size() != 3) {
            return;
        }
        List<?> turn = data.list("Rotation");
        Location place = new Location(world, number(at.get(0)), number(at.get(1)), number(at.get(2)),
                turn == null || turn.size() != 2 ? 0 : (float) number(turn.get(0)),
                turn == null || turn.size() != 2 ? 0 : (float) number(turn.get(1)));
        UUID known = idOf(data);
        if (known == null || Bukkit.getEntity(known) != null) {
            data = data.without("UUID");
        } // otherwise the plugin finds what it has made by this id, to undo it
        Spawner.add(Spawner.make(place, type, data.without("Pos").without("Rotation").without("id").without("Id")), SpawnReason.CUSTOM);
    }

    private static double number(Object value) {
        return ((Number) value).doubleValue();
    }
}
