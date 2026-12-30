package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.create;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import gopher.live.entity.HostEntity;
import gopher.live.terrain.HostRegion;
import gopher.live.world.state.HostBlockState;
import gopher.value.nbt.Compound;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.HashMap;
import java.util.Map;
import org.bukkit.HeightMap;
import org.bukkit.Material;
import org.bukkit.block.Biome;

/**
 * The land that a populator changes before it is in the world, in the form of the official server. Whatever has nothing to do
 * with blocks asks the level itself.
 */
public final class LandAccess {
    private static final Class<?> LEVEL = type("world.level.WorldGenLevel");
    private static final int SIDE = 16;

    private final HostRegion region;
    private final Object level;
    private final Object official;
    private final Map<Long, Object> chunks = new HashMap<>();
    private final Map<Object, Loan> tiles = new HashMap<>();

    /** An official tile, and what was in it before a plugin got it. */
    private record Loan(Object official, Compound before) {}

    private LandAccess(HostRegion region) {
        this.region = region;
        level = Handles.level(region.getWorld());
        official = Proxy.newProxyInstance(LEVEL.getClassLoader(), new Class<?>[] {LEVEL}, this::answer);
    }

    /** What getHandle of a region returns. */
    public static Object of(Object region) {
        HostRegion land = (HostRegion) region;
        if (land.official() == null) {
            LandAccess access = new LandAccess(land);
            land.official(access.official, access::settle);
        }
        return land.official();
    }

    private Object answer(Object self, Method method, Object[] arguments) throws Throwable {
        Object[] given = arguments == null ? new Object[0] : arguments;
        boolean abroad = method.isDefault();
        switch (method.getName()) {
            case "getBlockState" -> {
                return blockState(x(given[0]), y(given[0]), z(given[0]));
            }
            case "getFluidState" -> {
                return call(blockState(x(given[0]), y(given[0]), z(given[0])), "getFluidState");
            }
            case "getBlockEntity" -> {
                if (!abroad) {
                    return tile(given[0]);
                }
            }
            case "setBlock" -> {
                if (!abroad) {
                    return put(given[0], given[1]);
                }
            }
            case "removeBlock", "destroyBlock" -> {
                if (!abroad) {
                    return clear(given[0]);
                }
            }
            case "getChunk" -> {
                if (given[0] instanceof Integer x) {
                    return chunk(x, (int) given[1]);
                }
            }
            case "hasChunk" -> {
                return region.isInRegion((int) given[0] * SIDE, region.getWorld().getMinHeight(), (int) given[1] * SIDE);
            }
            case "getHeight" -> {
                if (given.length > 0) {
                    return height(given[0], (int) given[1], (int) given[2]);
                }
            }
            case "addFreshEntity" -> {
                return add(given[0]);
            }
            case "hashCode" -> {
                return System.identityHashCode(self);
            }
            case "equals" -> {
                return self == given[0];
            }
            default -> { }
        }
        if (abroad) {
            return InvocationHandler.invokeDefault(self, method, arguments);
        }
        try {
            return method.invoke(level, arguments);
        } catch (InvocationTargetException e) {
            throw e.getCause();
        }
    }

    private static int x(Object position) {
        return (int) call(position, "getX");
    }

    private static int y(Object position) {
        return (int) call(position, "getY");
    }

    private static int z(Object position) {
        return (int) call(position, "getZ");
    }

    private Object blockState(int x, int y, int z) {
        return region.isInRegion(x, y, z) ? Bridges.toOfficial(region.getBlockData(x, y, z))
                : Bridges.toOfficial(Material.AIR.createBlockData());
    }

    private boolean put(Object position, Object state) {
        boolean inside = region.isInRegion(x(position), y(position), z(position));
        if (inside) {
            region.setBlockData(x(position), y(position), z(position), Bridges.fromOfficialState(state));
        }
        return inside;
    }

    private boolean clear(Object position) {
        return !(boolean) call(blockState(x(position), y(position), z(position)), "isAir")
                && put(position, Bridges.toOfficial(Material.AIR.createBlockData()));
    }

    /** Heights of the official server are those of the first free block. */
    private int height(Object kind, int x, int z) {
        return region.getHighestBlockYAt(x, z, HeightMap.valueOf(((Enum<?>) kind).name())) + 1;
    }

    private boolean add(Object entity) {
        HostEntity host = Newcomers.prepare(entity);
        EntityAccess.describe(entity, host);
        region.addEntity(host);
        return true;
    }

    private Object tile(Object position) {
        Loan known = tiles.get(position);
        if (known != null) {
            return known.official;
        }
        int[] at = {x(position), y(position), z(position)};
        if (!region.isInRegion(at[0], at[1], at[2])
                || !(region.getBlockState(at[0], at[1], at[2]) instanceof HostBlockState state) || state.tile() == null) {
            return null;
        }
        Object tile = TileAccess.make(position, blockState(at[0], at[1], at[2]), state);
        if (tile != null) {
            call(tile, "setLevel", level);
            tiles.put(position, new Loan(tile, TileAccess.known(tile)));
        }
        return tile;
    }

    private void settle() {
        tiles.forEach((position, loan) -> Hollow.attempt(() -> {
            Compound now = TileAccess.known(loan.official);
            int[] at = {x(position), y(position), z(position)};
            if (!now.equals(loan.before) && region.getBlockState(at[0], at[1], at[2]) instanceof HostBlockState state && state.tile() != null) {
                state.tile(TileAccess.merged(loan.before, now, state.tile()));
                region.setBlockState(at[0], at[1], at[2], state);
            }
        }));
        tiles.clear();
    }

    // ---- chunks of the region ----

    private Object chunk(int x, int z) {
        return chunks.computeIfAbsent((long) x << Integer.SIZE | z & 0xFFFFFFFFL, ignored -> {
            Object made = create(type("world.level.chunk.LevelChunk"), level, create(type("world.level.ChunkPos"), x, z));
            set(made, "lentLand", this);
            set(made, "locX", x);
            set(made, "locZ", z);
            return made;
        });
    }

    /** Chunks only look at the part of a position that is inside of them. */
    private static Object within(Object chunk, Object position) {
        return create(type("core.BlockPos"), ((int) Official.get(chunk, "locX") << 4) + (x(position) & 15), y(position),
                ((int) Official.get(chunk, "locZ") << 4) + (z(position) & 15));
    }

    Object blockState(Object chunk, Object position) {
        Object at = within(chunk, position);
        return blockState(x(at), y(at), z(at));
    }

    Object setBlockState(Object chunk, Object position, Object state) {
        Object at = within(chunk, position);
        Object old = blockState(x(at), y(at), z(at));
        return old == state || !put(at, state) ? null : old;
    }

    Object blockEntity(Object chunk, Object position) {
        return tile(within(chunk, position));
    }

    int height(Object chunk, Object kind, int x, int z) {
        return height(kind, ((int) Official.get(chunk, "locX") << 4) + (x & 15), ((int) Official.get(chunk, "locZ") << 4) + (z & 15)) - 1;
    }

    /** The numbers count blocks of four by four by four. */
    void setBiome(Object chunk, int x, int y, int z, Object biome) {
        int cornerX = ((int) Official.get(chunk, "locX") << 4) + ((x & 3) << 2);
        int cornerZ = ((int) Official.get(chunk, "locZ") << 4) + ((z & 3) << 2);
        Biome known = Constants.biome(biome);
        if (known != null && region.isInRegion(cornerX, y << 2, cornerZ)) {
            region.setBiome(cornerX, y << 2, cornerZ, known);
        }
    }
}
