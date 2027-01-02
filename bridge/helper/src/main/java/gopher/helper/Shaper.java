package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;

import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executor;

/** Puts the land of somebody else in the place of what the game has just shaped, before the game goes on with it. */
final class Shaper {
    /** Since 26.3 the shape, the surface and the caves are one step. */
    private static final Set<String> STEPS = Set.of("minecraft:noise", "minecraft:terrain");
    private static final int SIDE = 16;
    private static final int COLUMNS = SIDE * SIDE;
    private static final int EVERYBODY = 3; // flags of a change

    /** A chunk of somebody else in the form of the chunk files. */
    record Shape(int x, int z, byte[] content) {
    }

    /** After this one a chunk has its shape and nothing of its neighbours. */
    final Object step;
    private final Object level;
    private final Object sections;
    private final Executor workers;
    private final int low;
    private final MethodHandle stateAt;
    private final Object air;
    private final Map<Object, Boolean> fluids = new ConcurrentHashMap<>();
    private final Map<Long, CompletableFuture<Void>> shaped = new ConcurrentHashMap<>();

    Shaper(Object level, Object registries, Executor workers) {
        this.level = level;
        this.workers = workers;
        sections = callStatic(game("world.level.chunk.PalettedContainerFactory"), "create", registries);
        low = (Integer) call(level, "getMinY");
        Class<?> statuses = game("world.level.chunk.status.ChunkStatus");
        step = Reflect.constants(statuses, statuses).stream().filter(status -> STEPS.contains(status.toString())).findFirst()
            .orElseThrow(() -> new Reflect.Missing(STEPS.toString()));
        Class<?> section = game("world.level.chunk.LevelChunkSection");
        try {
            stateAt = MethodHandles.lookup().unreflect(section.getMethod("getBlockState", int.class, int.class, int.class))
                .asType(MethodType.methodType(Object.class, Object.class, int.class, int.class, int.class));
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
        air = state(construct(section, sections), 0, 0, 0);
    }

    /** Changes a chunk once, unless it has gone on already. */
    CompletableFuture<Void> shape(long key, Object chunk, Shape wanted) {
        return shaped.computeIfAbsent(key, k -> CompletableFuture.runAsync(() -> {
            if (call(chunk, "getPersistedStatus") == step) {
                change(chunk, wanted);
            }
        }, workers));
    }

    /** Runs when a chunk is saved or goes, and returns whether it was still waiting for its shape. */
    boolean forget(long key) {
        return shaped.remove(key) == null;
    }

    private void change(Object chunk, Shape wanted) {
        Object[] now = (Object[]) call(chunk, "getSections");
        int[][] before = tops(now);
        int lowest = (Integer) call(level, "getMinSectionY");
        for (int i = 0; i < now.length; i++) {
            now[i] = construct(now[i].getClass(), sections);
        }
        Object data = callStatic(game("world.level.chunk.storage.SerializableChunkData"), "parse", level, sections, Nbt.read(wanted.content));
        for (Object section : (List<?>) call(data, "sectionData")) {
            int at = (Integer) call(section, "y") - lowest;
            Object content = call(section, "chunkSection");
            if (at >= 0 && at < now.length && content != null) {
                now[at] = content;
            }
        }
        int[][] after = tops(now);
        // The game looks at its height maps again when something is put where the top was or is.
        for (int[] tops : new int[][]{before[0], before[1], after[0], after[1]}) {
            for (int column = 0; column < COLUMNS; column++) {
                int y = tops[column];
                if (y >= 0) {
                    int x = column % SIDE;
                    int z = column / SIDE;
                    Object at = construct(game("core.BlockPos"), (wanted.x << 4) + x, low + y, (wanted.z << 4) + z);
                    call(chunk, "setBlockState", at, state(now[y / SIDE], x, y % SIDE, z), EVERYBODY);
                }
            }
        }
    }

    /** Returns above the lowest block where the highest one of each column is, and the highest one that is no fluid, or -1. */
    private int[][] tops(Object[] sections) {
        int[] any = new int[COLUMNS];
        int[] firm = new int[COLUMNS];
        Arrays.fill(any, -1);
        Arrays.fill(firm, -1);
        int open = COLUMNS;
        for (int y = sections.length * SIDE - 1; y >= 0 && open > 0; y--) {
            for (int column = 0; column < COLUMNS; column++) {
                if (firm[column] >= 0) {
                    continue;
                }
                Object state = state(sections[y / SIDE], column % SIDE, y % SIDE, column / SIDE);
                if (state == air) {
                    continue;
                }
                any[column] = Math.max(any[column], y);
                if (!isFluid(state)) {
                    firm[column] = y;
                    open--;
                }
            }
        }
        return new int[][]{any, firm};
    }

    private boolean isFluid(Object state) {
        return fluids.computeIfAbsent(state, s -> call(call(s, "getFluidState"), "createLegacyBlock") == s);
    }

    private Object state(Object section, int x, int y, int z) {
        try {
            return (Object) stateAt.invokeExact(section, x, y, z);
        } catch (Throwable e) {
            throw new IllegalStateException(e);
        }
    }
}
