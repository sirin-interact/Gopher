package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.getStatic;
import static gopher.helper.Reflect.type;

import java.util.Set;

/** The game's own upgrades of saved data. They work without the registries. */
final class Fixers {
    private static final Set<String> FINISHED = Set.of("minecraft:full", "full", "fullchunk", "postprocessed");
    /** What a chunk is upgraded to when it was finished in a version that made chunks in another way. */
    private static final Set<String> FINISHED_BEFORE = Set.of("minecraft:full", "minecraft:spawn");
    private static final String CONTEXT = "__context";
    /** What the game itself drops when it saves an upgraded chunk. */
    private static final String[] LEFT_OVER = {CONTEXT, "ToBeTicked", "LiquidsToBeTicked", "CarvingMasks"};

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

    /** Reports whether an upgraded chunk was finished before and lacks steps that are new since then. */
    static boolean lacksSteps(Object chunk) {
        for (String key : new String[]{"retrogen", "below_zero_retrogen"}) {
            Object record = Nbt.compound(chunk, key);
            if (record != null && FINISHED_BEFORE.contains(Nbt.string(record, "target_status"))) {
                return !wasFinished(chunk);
            }
        }
        return false;
    }
}
