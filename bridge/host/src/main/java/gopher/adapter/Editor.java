package gopher.adapter;

import gopher.live.world.state.BlockStates;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInput;
import java.io.DataInputStream;
import java.io.DataOutput;
import java.io.DataOutputStream;
import java.lang.invoke.MethodHandle;
import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.locks.ReentrantLock;
import java.util.function.Supplier;

/**
 * What we call of a plugin that edits worlds, and its values in our terms. Everything is found by name when the plugin
 * is loaded. The handles are constants, so calls cost as little as if they had been compiled.
 */
final class Editor {
    private static final String LIGHTING = "com.fastasyncworldedit.core.extent.processor.lighting.";
    static final String OWN_NUMBERS = "world.block.BlockTypesCache";
    private static final int UNKNOWN = 0;
    private static final int PLAIN = 1;
    private static final int WITH_DATA = 2;
    private static final Map<Object, Integer> PARSED = new ConcurrentHashMap<>();
    private static Finder finder;

    /** Kept apart, because its constants must not be looked up before the finder is there. */
    private static final class Of {
        private static final Class<?> LAZY = finder.type("util.concurrency.LazyReference");
        private static final Class<?> TAG = finder.type("org.enginehub.linbus.tree.LinCompoundTag");
        private static final Class<?> STREAM = finder.type("org.enginehub.linbus.stream.LinStream");
        private static final Class<?> STATE = finder.type("world.block.BlockState");
        private static final Class<?> ITEM_TYPE = finder.type("world.item.ItemType");
        private static final Class<?> ITEMS = finder.type("blocks.BaseItemStack");
        private static final Class<?> EFFECT = finder.type("util.SideEffect");

        private static final MethodHandle STATE_BY_ID = finder.method("internal.block.BlockStateIdAccess", "getBlockStateById", int.class);
        private static final MethodHandle ID_OF_STATE = finder.method("internal.block.BlockStateIdAccess", "getBlockStateId", STATE);
        /** Set in editors that number the states in their own way. */
        private static final MethodHandle STATE_OF_TEXT =
                finder.has(OWN_NUMBERS) ? finder.method("world.block.BlockState", "get", String.class) : null;
        private static final MethodHandle STATE_OF_DATA = finder.method("bukkit.BukkitAdapter", "adapt", org.bukkit.block.data.BlockData.class);
        private static final MethodHandle TEXT_OF_STATE = finder.method("world.block.BlockState", "getAsString");
        private static final MethodHandle PLAIN_BLOCK = finder.method("world.block.BlockState", "toBaseBlock");
        private static final MethodHandle FULL_BLOCK = finder.method("world.block.BlockState", "toBaseBlock", LAZY);
        private static final MethodHandle LAZILY = finder.method("util.concurrency.LazyReference", "from", Supplier.class);
        private static final MethodHandle NBT = finder.method("world.NbtValued", "getNbt");

        private static final MethodHandle BLOCK_TYPE_ID = finder.method("world.block.BlockType", "id");
        private static final MethodHandle ITEM_TYPE_ID = finder.method("world.item.ItemType", "id");
        private static final MethodHandle ENTITY_TYPE_ID = finder.method("world.entity.EntityType", "id");
        private static final MethodHandle BIOME_ID = finder.method("world.biome.BiomeType", "id");
        private static final MethodHandle ITEM_TYPE_BY_ID = finder.method("world.item.ItemTypes", "get", String.class);
        private static final MethodHandle ENTITY_TYPE_BY_ID = finder.method("world.entity.EntityTypes", "get", String.class);
        private static final MethodHandle BIOME_BY_ID = finder.method("world.biome.BiomeTypes", "get", String.class);
        private static final MethodHandle REGISTER =
                finder.method("registry.NamespacedRegistry", "register", String.class, finder.type("registry.Keyed"));
        private static final MethodHandle REGISTERED = finder.method("registry.Registry", "get", String.class);
        private static final MethodHandle KEY = finder.method("registry.Keyed", "id");

        private static final MethodHandle X = finder.method("math.BlockVector3", "x");
        private static final MethodHandle Y = finder.method("math.BlockVector3", "y");
        private static final MethodHandle Z = finder.method("math.BlockVector3", "z");
        private static final MethodHandle AT = finder.method("math.BlockVector3", "at", int.class, int.class, int.class);
        private static final MethodHandle FLAT_X = finder.method("math.BlockVector2", "x");
        private static final MethodHandle FLAT_Z = finder.method("math.BlockVector2", "z");

        private static final MethodHandle ITEM = finder.constructor("blocks.BaseItemStack", ITEM_TYPE, LAZY, int.class);
        private static final MethodHandle ITEM_TYPE_OF = finder.method("blocks.BaseItemStack", "getType");
        private static final MethodHandle AMOUNT = finder.method("blocks.BaseItemStack", "getAmount");
        private static final MethodHandle ENTITY = finder.constructor("entity.BaseEntity", finder.type("world.entity.EntityType"), LAZY);
        private static final MethodHandle ENTITY_TYPE_OF = finder.method("entity.BaseEntity", "getType");
        private static final MethodHandle NAME = finder.method("util.formatting.text.TranslatableComponent", "of", String.class);

        private static final MethodHandle EFFECT_BY_NAME = finder.method("util.SideEffect", "valueOf", String.class);
        private static final MethodHandle APPLIES = finder.method("util.SideEffectSet", "shouldApply", EFFECT);
        private static final MethodHandle DIRECTION = finder.method("util.Direction", "valueOf", String.class);

        private static final MethodHandle ROOT = finder.constructor("org.enginehub.linbus.tree.LinRootEntry", String.class, TAG);
        private static final MethodHandle WRITE = finder.method("org.enginehub.linbus.stream.LinBinaryIO", "write",
                DataOutput.class, finder.type("org.enginehub.linbus.stream.LinStreamable"));
        private static final MethodHandle READ = finder.method("org.enginehub.linbus.stream.LinBinaryIO", "read", DataInput.class);
        private static final MethodHandle READ_ROOT = finder.method("org.enginehub.linbus.tree.LinRootEntry", "readFrom", STREAM);
        private static final MethodHandle ROOT_TAG = finder.method("org.enginehub.linbus.tree.LinRootEntry", "value");
    }

    private static Object[] states;
    private static Integer[] numbers;
    private static byte[] kinds;

    private Editor() {}

    /** Fails when this release of the plugin has other names than those we know. */
    static void find(Finder found) {
        finder = found;
        int count = Values.current().blocks().states().count();
        states = new Object[count];
        numbers = new Integer[count];
        kinds = new byte[count];
        for (int i = 0; i < count; i++) {
            numbers[i] = i;
        }
        try {
            Class.forName(Of.class.getName());
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException(e);
        } catch (ExceptionInInitializerError e) {
            throw Finder.failure(e.getCause());
        }
    }

    static Finder finder() {
        return finder;
    }

    static int count() {
        return states.length;
    }

    // ---- blocks ----

    /** The same object for the same state every time, because the plugin compares them that way. */
    static Integer number(int state) {
        return numbers[state];
    }

    static Object state(int id) {
        Object known = states[id];
        if (known != null) {
            return known;
        }
        try {
            Object state = Of.STATE_OF_TEXT != null ? (Object) Of.STATE_OF_TEXT.invokeExact(BlockForms.of(id).getAsString())
                    : (Object) Of.STATE_BY_ID.invokeExact(id);
            if (state == null) {
                state = (Object) Of.STATE_OF_DATA.invokeExact(BlockForms.of(id));
            }
            states[id] = state;
            return state;
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static boolean hasOwnNumbers() {
        return Of.STATE_OF_TEXT != null;
    }

    static boolean isState(Object block) {
        return Of.STATE.isInstance(block);
    }

    static int idOf(Object state) {
        if (Of.STATE_OF_TEXT != null) {
            return PARSED.computeIfAbsent(state, Editor::parsedId);
        }
        try {
            int id = (int) Of.ID_OF_STATE.invokeExact(state);
            return id >= 0 && id < states.length ? id : parsedId(state);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    /** For a state that the plugin has not numbered yet. */
    static int parsedId(Object state) {
        try {
            return BlockForms.stateOf(BlockForms.parse((String) Of.TEXT_OF_STATE.invokeExact(state)));
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static boolean hasData(int state) {
        if (kinds[state] == UNKNOWN) {
            kinds[state] = (byte) (BlockStates.entityOf(BlockForms.of(state)) == null ? PLAIN : WITH_DATA);
        }
        return kinds[state] == WITH_DATA;
    }

    static Object block(int state, Compound data) {
        try {
            Object known = state(state);
            return data == null ? (Object) Of.PLAIN_BLOCK.invokeExact(known) : (Object) Of.FULL_BLOCK.invokeExact(known, lazy(data));
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    /** Some editors change the lists that they get here. */
    static Object property(String name, List<String> values) {
        try {
            if (Set.of("true", "false").containsAll(values)) {
                return finder.constructor("registry.state.BooleanProperty", String.class, List.class)
                        .invoke(name, new ArrayList<>(values.stream().map(Boolean::valueOf).toList()));
            }
            if (values.stream().allMatch(value -> value.chars().allMatch(Character::isDigit))) {
                return finder.constructor("registry.state.IntegerProperty", String.class, List.class)
                        .invoke(name, new ArrayList<>(values.stream().map(Integer::valueOf).toList()));
            }
            if (Set.of("up", "down", "north", "south", "west", "east").containsAll(values)) {
                List<Object> directions = new ArrayList<>();
                for (String value : values) {
                    directions.add((Object) Of.DIRECTION.invokeExact(value.toUpperCase(java.util.Locale.ROOT)));
                }
                return finder.constructor("registry.state.DirectionalProperty", String.class, List.class).invoke(name, directions);
            }
            return finder.constructor("registry.state.EnumProperty", String.class, List.class).invoke(name, new ArrayList<>(values));
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    // ---- places ----

    static int x(Object at) {
        try {
            return (int) Of.X.invokeExact(at);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static int y(Object at) {
        try {
            return (int) Of.Y.invokeExact(at);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static int z(Object at) {
        try {
            return (int) Of.Z.invokeExact(at);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static Object at(int x, int y, int z) {
        try {
            return (Object) Of.AT.invokeExact(x, y, z);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static int chunkX(Object chunk) {
        try {
            return (int) Of.FLAT_X.invokeExact(chunk);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static int chunkZ(Object chunk) {
        try {
            return (int) Of.FLAT_Z.invokeExact(chunk);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    // ---- NBT, by way of the bytes of a file ----

    static Compound data(Object tag) {
        if (tag == null) {
            return null;
        }
        try {
            ByteArrayOutputStream bytes = new ByteArrayOutputStream();
            Of.WRITE.invokeExact((DataOutput) new DataOutputStream(bytes), (Object) Of.ROOT.invokeExact("", tag));
            return NbtReader.file(bytes.toByteArray());
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static Object tag(Compound data) {
        try {
            DataInput bytes = new DataInputStream(new ByteArrayInputStream(NbtWriter.file(data)));
            return (Object) Of.ROOT_TAG.invokeExact((Object) Of.READ_ROOT.invokeExact((Object) Of.READ.invokeExact(bytes)));
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    /** Most of what a plugin copies it never looks into. */
    private static Object lazy(Compound data) throws Throwable {
        return (Object) Of.LAZILY.invokeExact((Supplier<?>) () -> tag(data));
    }

    static Object lazily(Compound data) {
        try {
            return lazy(data);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static Compound dataOf(Object valued) {
        try {
            return data((Object) Of.NBT.invokeExact(valued));
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    // ---- items, entities, biomes ----

    static boolean isItem(Object value) {
        return Of.ITEMS.isInstance(value);
    }

    static String itemId(Object item) {
        try {
            return (String) Of.ITEM_TYPE_ID.invokeExact(isItem(item) ? (Object) Of.ITEM_TYPE_OF.invokeExact(item) : item);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static int amount(Object item) {
        try {
            return (int) Of.AMOUNT.invokeExact(item);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static Object item(String id, Compound components, int amount) {
        try {
            return (Object) Of.ITEM.invokeExact((Object) Of.ITEM_TYPE_BY_ID.invokeExact(id), lazy(components), amount);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static String blockId(Object blockType) {
        try {
            return (String) Of.BLOCK_TYPE_ID.invokeExact(blockType);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static Object entity(String id, Compound data) {
        try {
            Object type = (Object) Of.ENTITY_TYPE_BY_ID.invokeExact(id);
            return type == null ? null : (Object) Of.ENTITY.invokeExact(type, lazy(data));
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static String entityId(Object entity) {
        try {
            return (String) Of.ENTITY_TYPE_ID.invokeExact((Object) Of.ENTITY_TYPE_OF.invokeExact(entity));
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static String biomeId(Object biome) {
        try {
            return (String) Of.BIOME_ID.invokeExact(biome);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static Object biome(String id) {
        try {
            return (Object) Of.BIOME_BY_ID.invokeExact(id);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static void addBiome(String id) {
        register("world.biome.BiomeType", id);
    }

    /** Adds an entry to the registry of a type, unless it is there. */
    static void register(String owner, String id) {
        try {
            Object registry = finder.constant(owner, "REGISTRY");
            if ((Object) Of.REGISTERED.invokeExact(registry, id) == null) {
                Object added = (Object) Of.REGISTER.invokeExact(registry, id, (Object) finder.constructor(owner, String.class).invokeExact(id));
                assert added != null;
            }
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    /** The name of anything that is in a registry. */
    static String keyOf(Object entry) {
        try {
            return (String) Of.KEY.invokeExact(entry);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    static Object translated(String key) {
        try {
            return (Object) Of.NAME.invokeExact(key);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    // ---- side effects ----

    /** The effects with these names, as far as this release has them. */
    static Set<Object> effects(String... names) {
        Set<Object> effects = new HashSet<>();
        for (String name : names) {
            try {
                effects.add((Object) Of.EFFECT_BY_NAME.invokeExact(name));
            } catch (IllegalArgumentException unknown) {
                continue;
            } catch (Throwable e) {
                throw Finder.failure(e);
            }
        }
        return effects;
    }

    static boolean applies(Object effects, Object effect) {
        try {
            return (boolean) Of.APPLIES.invokeExact(effects, effect);
        } catch (Throwable e) {
            throw Finder.failure(e);
        }
    }

    /** Something that has the shape of a maker of lights, whose lights are always ready. */
    static Object idleLighting() {
        Class<?> shape = finder.type(LIGHTING + "Relighter");
        Object idle = idle(shape, new ReentrantLock());
        return idle(finder.type(LIGHTING + "RelighterFactory"), idle);
    }

    /** Every method that wants a boolean gets true, all others the one answer. */
    private static Object idle(Class<?> shape, Object answer) {
        return Proxy.newProxyInstance(shape.getClassLoader(), new Class<?>[] {shape}, (self, method, arguments) -> {
            if (method.getDeclaringClass() == Object.class) {
                return method.invoke(answer, arguments);
            }
            return method.getReturnType() == boolean.class ? (Object) true : method.getReturnType() == void.class ? null : answer;
        });
    }
}
