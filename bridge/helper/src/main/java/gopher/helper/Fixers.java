package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.getStatic;
import static gopher.helper.Reflect.type;

import java.nio.charset.StandardCharsets;
import java.util.Collection;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.StringJoiner;
import java.util.TreeSet;

/** The game's own upgrades of saved data. They work without the registries. */
final class Fixers {
    private static final Set<String> FINISHED = Set.of("minecraft:full", "full", "fullchunk", "postprocessed");
    /** What a chunk is upgraded to when it was finished in a version that made chunks in another way. */
    private static final Set<String> FINISHED_BEFORE = Set.of("minecraft:full", "minecraft:spawn");
    private static final String CONTEXT = "__context";
    /** What the upgrade notes about steps that a chunk lacks. The first name is that of 26.4. */
    private static final String[] LACKS = {"retrogen", "below_zero_retrogen"};
    /** The version of the data since which worlds go below zero. */
    private static final int DEEP = 2860;
    /** What the game itself drops when it saves an upgraded chunk. */
    private static final String[] LEFT_OVER = {CONTEXT, "ToBeTicked", "LiquidsToBeTicked", "CarvingMasks"};

    private static final byte BLOCK = 0;
    private static final byte ITEM = 1;
    private static final byte BIOME = 2;
    private static final byte BLOCK_ENTITY = 3;
    private static final byte ENTITY = 4;
    private static final byte CHUNK = 5;

    private final Object fixer;
    private final int current;

    Fixers() {
        callStatic(game("SharedConstants"), "tryDetectVersion");
        fixer = callStatic(game("util.datafix.DataFixers"), "getDataFixer");
        current = (Integer) call(call(callStatic(game("SharedConstants"), "getCurrentVersion"), "dataVersion"), "version");
    }

    int current() {
        return current;
    }

    /** Writes into level data which version it belongs to. */
    void sign(Object level) {
        Object running = callStatic(game("SharedConstants"), "getCurrentVersion");
        Object version = construct(game("nbt.CompoundTag"));
        call(version, "putInt", "Id", current);
        call(version, "putString", "Name", call(running, "name"));
        call(version, "putString", "Series", "main");
        call(version, "putBoolean", "Snapshot", !(Boolean) call(running, "stable"));
        call(level, "put", "Version", version);
        call(level, "putInt", "DataVersion", current);
    }

    Object upgrade(String type, Object tag, int from) {
        Object upgraded = call(getStatic(game("util.datafix.DataFixTypes"), type), "updateToCurrentVersion", fixer, tag, from);
        call(upgraded, "putInt", "DataVersion", current);
        return upgraded;
    }

    /** Upgrades something that is not in a file of its own. The kinds are those of the core, and the first three of them are texts. */
    byte[] thing(byte kind, byte[] thing, int from) {
        String text = kind < BLOCK_ENTITY ? new String(thing, StandardCharsets.UTF_8) : null;
        return switch (kind) {
            case BLOCK -> blockText(renew("BLOCK_STATE", blockTag(text), from)).getBytes(StandardCharsets.UTF_8);
            case ITEM, BIOME -> textOf(renew(kind == ITEM ? "ITEM_NAME" : "BIOME", tagOf(text), from)).getBytes(StandardCharsets.UTF_8);
            case BLOCK_ENTITY -> Nbt.write(renew("BLOCK_ENTITY", Nbt.read(thing), from));
            case ENTITY -> Nbt.write(renew("ENTITY_TREE", Nbt.read(thing), from));
            case CHUNK -> Nbt.write(chunk(Nbt.read(thing), from, "minecraft:overworld", ""));
            default -> throw new IllegalArgumentException("there is no kind " + kind);
        };
    }

    private Object renew(String type, Object tag, int from) {
        Object old = construct(type("com.mojang.serialization.Dynamic"), getStatic(game("nbt.NbtOps"), "INSTANCE"), tag);
        return call(call(fixer, "update", getStatic(game("util.datafix.fixes.References"), type), old, from, current), "getValue");
    }

    private static Object tagOf(String text) {
        return callStatic(game("nbt.StringTag"), "valueOf", text);
    }

    private static String textOf(Object tag) {
        return ((Optional<?>) call(tag, "asString")).map(Object::toString).orElse("");
    }

    /** Turns minecraft:oak_log[axis=x] into the form that chunks had. */
    private static Object blockTag(String text) {
        int bracket = text.indexOf('[');
        Object tag = construct(game("nbt.CompoundTag"));
        call(tag, "putString", "Name", bracket < 0 ? text : text.substring(0, bracket));
        if (bracket >= 0 && text.indexOf('=') > 0) {
            Object properties = construct(game("nbt.CompoundTag"));
            for (String property : text.substring(bracket + 1, text.lastIndexOf(']')).split(",")) {
                String[] pair = property.split("=", 2);
                call(properties, "putString", pair[0].strip(), pair[1].strip());
            }
            call(tag, "put", "Properties", properties);
        }
        return tag;
    }

    /** Blocks without properties are only a name since 26.3, and the keys have changed. */
    private static String blockText(Object tag) {
        if (!game("nbt.CompoundTag").isInstance(tag)) {
            return textOf(tag);
        }
        String name = Nbt.string(tag, "Name").isEmpty() ? Nbt.string(tag, "id") : Nbt.string(tag, "Name");
        Object properties = Nbt.compound(tag, "Properties") == null ? Nbt.compound(tag, "properties") : Nbt.compound(tag, "Properties");
        if (properties == null) {
            return name;
        }
        StringJoiner pairs = new StringJoiner(",", "[", "]").setEmptyValue("");
        for (Object key : new TreeSet<>((Collection<?>) call(properties, "keySet"))) {
            pairs.add(key + "=" + Nbt.string(properties, (String) key));
        }
        return name + pairs;
    }

    /** Statistics are the only upgraded data in JSON. */
    String statistics(String json, int from) {
        Object tree = callStatic(type("com.google.gson.JsonParser"), "parseString", json);
        Object old = construct(type("com.mojang.serialization.Dynamic"), getStatic(type("com.mojang.serialization.JsonOps"), "INSTANCE"), tree);
        Object upgraded = call(getStatic(game("util.datafix.DataFixTypes"), "STATS"), "updateToCurrentVersion", fixer, old, from);
        return call(upgraded, "getValue").toString();
    }

    /** Chunks change in different ways in different dimensions. The generator is the type of the one that made them, or empty. */
    Object chunk(Object tag, int from, String dimension, String generator) {
        Object context = construct(game("nbt.CompoundTag"));
        call(context, "putString", "dimension", dimension);
        if (!generator.isEmpty()) {
            call(context, "putString", "generator", generator);
        }
        call(tag, "put", CONTEXT, context);
        Object upgraded = upgrade("CHUNK", tag, from);
        for (String key : LEFT_OVER) {
            call(upgraded, "remove", key);
        }
        return upgraded;
    }

    /** Lets a chunk be where its file has it. The game makes a long report about each that says something else, as in files that were renamed. */
    static void place(Object chunk, int x, int z) {
        Object old = Nbt.compound(chunk, "Level");
        Object places = old != null ? old : chunk;
        call(places, "putInt", "xPos", x);
        call(places, "putInt", "zPos", z);
    }

    static String status(Object chunk) {
        String status = Nbt.string(chunk, "status");
        return status.isEmpty() ? Nbt.string(chunk, "Status") : status;
    }

    /** Reports whether a chunk of any version is finished. */
    static boolean wasFinished(Object chunk) {
        Object old = Nbt.compound(chunk, "Level");
        return FINISHED.contains(status(old != null ? old : chunk));
    }

    /** Calls a chunk finished that has seen the last step of the generator, which is how those of 1.12 come out. */
    static void finish(Object chunk) {
        for (String key : new String[]{"status", "Status"}) {
            if (Nbt.string(chunk, key).equals("minecraft:spawn")) {
                call(chunk, "putString", key, "minecraft:full");
            }
        }
    }

    /** Has a finished chunk get its animals once more. */
    static void reopen(Object chunk) {
        for (String key : new String[]{"status", "Status"}) {
            if (Nbt.string(chunk, key).equals("minecraft:full")) {
                call(chunk, "putString", key, "minecraft:light");
            }
        }
    }

    /** Calls a chunk finished that was finished before 1.18, so that it gets no land below the height at which it ended. */
    static void stayShallow(Object chunk, int from) {
        if (from >= DEEP || !lacksSteps(chunk)) {
            return;
        }
        for (String key : LACKS) {
            call(chunk, "remove", key);
        }
        call(chunk, "putString", Nbt.string(chunk, "status").isEmpty() ? "Status" : "status", "minecraft:full");
    }

    /** Reports whether an upgraded chunk was finished before and lacks steps that are new since then. */
    static boolean lacksSteps(Object chunk) {
        for (String key : LACKS) {
            Object record = Nbt.compound(chunk, key);
            if (record != null && FINISHED_BEFORE.contains(Nbt.string(record, "target_status"))) {
                return !wasFinished(chunk);
            }
        }
        return false;
    }

    /** The generator cannot see plugin registries or persistent data. Keep only the tags needed after it runs. */
    static Retained retain(Object chunk) {
        Object values = Nbt.compound(chunk, "ChunkBukkitValues");
        Object again = Nbt.compound(chunk, "retrogen");
        if (again == null || !(call(again, "get", "statuses_to_rerun") instanceof List<?> steps)
                || steps.size() != 1 || !textOf(steps.getFirst()).equals("minecraft:biomes")) {
            return new Retained(values, Map.of());
        }
        // 26.4 needs finer biomes. The data fixer already upgraded the block palettes,
        // including custom states that would turn into air if read by the generator.
        Map<Integer, Object> blocks = new HashMap<>();
        for (Object section : (List<?>) call(chunk, "getListOrEmpty", "sections")) {
            Object states = Nbt.compound(section, "block_states");
            if (states != null) {
                blocks.put((Integer) call(section, "getIntOr", "Y", 0), states);
            }
        }
        return new Retained(values, blocks);
    }

    record Retained(Object values, Map<Integer, Object> blocks) {
        void restore(Object chunk) {
            if (values != null) {
                call(chunk, "put", "ChunkBukkitValues", values);
            }
            if (!blocks.isEmpty()) {
                for (Object section : (List<?>) call(chunk, "getListOrEmpty", "sections")) {
                    Object states = blocks.get(call(section, "getIntOr", "Y", 0));
                    if (states != null) {
                        call(section, "put", "block_states", states);
                    }
                }
            }
        }
    }
}
