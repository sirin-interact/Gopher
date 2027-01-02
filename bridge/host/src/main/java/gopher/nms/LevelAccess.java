package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.type;

import com.google.gson.JsonObject;
import gopher.boot.HostContext;
import gopher.boot.pack.Pack;
import gopher.boot.registry.Element;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.live.world.state.HostBlockState;
import java.lang.invoke.MethodHandle;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ThreadLocalRandom;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Player;
import org.bukkit.util.BoundingBox;

/** What plugins do to a hollow level happens in the world of the core. */
public final class LevelAccess {
    private static final int EVENT_DISTANCE = 64;
    private static final int UPDATE_NEIGHBOURS = 1;
    private static final Class<?> VECTOR = type("core.Vec3i");
    private static final MethodHandle X = Official.handle(VECTOR, "getX");
    private static final MethodHandle Y = Official.handle(VECTOR, "getY");
    private static final MethodHandle Z = Official.handle(VECTOR, "getZ");
    private static final String SPAWNER = "minecraft:spawner";
    private static final int LEAST_OF_SPAWNER = 15;

    private LevelAccess() {}

    static World world(Object level) {
        return (World) Official.get(level, "bukkitWorld");
    }

    public static void decorate(Object generator, Object world, Object chunk, Object structures) {
        call(generator, "applyBiomeDecoration", world, chunk, structures);
    }

    /** The core runs plugin populators separately. */
    public static void decorate(Object generator, Object world, Object chunk, Object structures, boolean vanilla) {
        if (vanilla) {
            decorate(generator, world, chunk, structures);
        }
    }

    /** The core supplies the world's generation settings. */
    public static Object generationState(Object generator, Object structures, Object random, long seed, Object config) {
        return call(generator, "createState", structures, random, seed);
    }

    public static long clock(Object level) {
        return world(level).getFullTime();
    }

    public static long firstClock(Object level) {
        return Bukkit.getWorlds().getFirst().getFullTime();
    }

    static int x(Object position) {
        try {
            return (int) X.invokeExact(position);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    static int y(Object position) {
        try {
            return (int) Y.invokeExact(position);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    static int z(Object position) {
        try {
            return (int) Z.invokeExact(position);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    static Block block(Object level, Object position) {
        return world(level).getBlockAt(x(position), y(position), z(position));
    }

    public static void save(Object level, Object progress, boolean flush, boolean unlessSwitchedOff) {
        world(level).save(flush);
    }

    public static Object blockState(Object level, Object position) {
        if ((boolean) get(level, "captureTreeGeneration")
                && ((Map<?, ?>) get(level, "capturedBlockStates")).get(position) instanceof BlockState pending) {
            return Bridges.toOfficial(pending.getBlockData());
        }
        return Bridges.toOfficialState(((HostWorld) world(level)).stateAt(x(position), y(position), z(position)));
    }

    public static Object fluidState(Object level, Object position) {
        return call(blockState(level, position), "getFluidState");
    }

    /** Placement tests the proposed shape against entities before the world contains the block. */
    public static boolean clearForBlock(Object level, Object state, Object source, Object collision, Object position,
            boolean visible) {
        Location at = block(level, position).getLocation();
        Player viewer = visible && source != null && Handles.entityOf(source) instanceof Player p ? p : null;
        for (BoundingBox part : Bridges.fromOfficialState(state).getCollisionShape(at).getBoundingBoxes()) {
            BoundingBox box = part.shift(at);
            for (var entity : world(level).getNearbyEntities(box)) {
                if (entity.isValid() && !(entity instanceof Player player && player.getGameMode() == org.bukkit.GameMode.SPECTATOR)
                        && (viewer == null || viewer.canSee(entity)) && (boolean) get(Handles.entity(entity), "blocksBuilding")) {
                    return false;
                }
            }
        }
        return true;
    }

    public static boolean place(Object snapshot, int flags) {
        return ((BlockState) snapshot).update(true, (flags & UPDATE_NEIGHBOURS) != 0);
    }

    public static void treeChanged(Object level, Object position, Object snapshot) {
        // The core notifies observers when a captured state is placed.
    }

    @SuppressWarnings("unchecked")
    public static boolean setBlock(Object level, Object position, Object state, int flags, int depth) {
        Block block = block(level, position);
        boolean tree = (boolean) get(level, "captureTreeGeneration");
        if (tree || (boolean) get(level, "captureBlockStates")) {
            Map<Object, BlockState> captured = (Map<Object, BlockState>) get(level, "capturedBlockStates");
            BlockState snapshot = captured.computeIfAbsent(call(position, "immutable"), ignored -> block.getState());
            ((HostBlockState) snapshot).placementFlags(flags);
            if (tree) {
                snapshot.setBlockData(Bridges.fromOfficialState(state));
                return true;
            }
        }
        block.setBlockData(Bridges.fromOfficialState(state), (flags & UPDATE_NEIGHBOURS) != 0);
        return true;
    }

    public static boolean destroyBlock(Object level, Object position, boolean drops, Object breaker, int depth) {
        Block block = block(level, position);
        if (block.isEmpty()) {
            return false;
        }
        if (drops) {
            return block.breakNaturally(true);
        }
        block.setType(Material.AIR);
        return true;
    }

    public static boolean removeBlock(Object level, Object position, boolean moved) {
        return destroyBlock(level, position, false, null, 0);
    }

    public static boolean isLoaded(Object level, Object position) {
        Block block = block(level, position);
        return block.getWorld().isChunkLoaded(block.getX() >> 4, block.getZ() >> 4);
    }

    public static Object blockStateIfLoaded(Object level, Object position) {
        boolean known = !type("world.level.Level").isInstance(level) || isLoaded(level, position);
        return known ? call(level, "getBlockState", position) : null;
    }

    public static Object blockIfLoaded(Object level, Object position) {
        Object state = blockStateIfLoaded(level, position);
        return state == null ? null : call(state, "getBlock");
    }

    public static Object fluidIfLoaded(Object level, Object position) {
        Object state = blockStateIfLoaded(level, position);
        return state == null ? null : call(state, "getFluidState");
    }

    /** The key of the dimension of a level, by which a world folder names what it holds. */
    public static Object kind(Object level) {
        String name = switch (world(level).getEnvironment()) {
            case NORMAL -> "overworld";
            case NETHER -> "the_nether";
            case THE_END -> "the_end";
            default -> null;
        };
        return callStatic(type("resources.ResourceKey"), "create", constant(type("core.registries.Registries"), "LEVEL_STEM"),
                Bridges.toOfficial(name == null ? world(level).getKey() : NamespacedKey.minecraft(name)));
    }

    public static long seed(Object level) {
        return world(level).getSeed();
    }

    public static Object border(Object level) {
        return Internals.hollow().levels().border(world(level));
    }

    /** The numbers count blocks of four by four by four. */
    public static Object biome(Object level, int x, int y, int z) {
        return Constants.holderOf(world(level).getBiome(x << 2, y << 2, z << 2));
    }

    /** What a level has to say about itself: where its spawn is. */
    public static Object respawn(Object data) {
        Object level = get(data, "level");
        return level == null ? call(data, Grafts.REPLACED + "getRespawnData") : spawn(level);
    }

    public static Object mainSpawn(Object server) {
        return spawn(Handles.overworld(server));
    }

    /** A hollow server has no operator list of its own. Match the core's spawn protection. */
    public static boolean protectedAt(Object server, Object level, Object position, Object player) {
        int radius = Bukkit.getSpawnRadius();
        if (radius <= 0 || Live.operators().isEmpty()) {
            return false;
        }
        World world = world(level);
        if (world != Bukkit.getWorlds().getFirst()) {
            return false;
        }
        Location spawn = world.getSpawnLocation();
        return Math.abs((long) x(position) - spawn.getBlockX()) <= radius
                && Math.abs((long) z(position) - spawn.getBlockZ()) <= radius
                && (player == null || !(Handles.entityOf(player) instanceof Player p && p.isOp()));
    }

    static Object spawn(Object level) {
        Location spawn = world(level).getSpawnLocation();
        return callStatic(type("world.level.storage.LevelData$RespawnData"), "of", call(level, "dimension"),
                create(type("core.BlockPos"), spawn.getBlockX(), spawn.getBlockY(), spawn.getBlockZ()), spawn.getYaw(), spawn.getPitch());
    }

    public static boolean isChunkLoaded(Object chunks, int x, int z) {
        return world(Official.get(chunks, "level")).isChunkLoaded(x, z);
    }

    /** The number holds x in its lower half and z in the upper one. */
    public static boolean isChunkTicking(Object level, long chunk) {
        return world(level).isChunkLoaded((int) chunk, (int) (chunk >>> 32));
    }

    public static boolean isChunkTicking(Object level, Object chunk) {
        return world(level).isChunkLoaded((int) get(chunk, "x"), (int) get(chunk, "z"));
    }

    /** Players nearby see or hear it. */
    public static void levelEvent(Object level, Object cause, int event, Object position, int data) {
        Object packet = create(type("network.protocol.game.ClientboundLevelEventPacket"), event, position, data, false);
        Location at = block(level, position).getLocation();
        for (Player player : at.getNearbyPlayers(EVENT_DISTANCE)) {
            if (cause == null || player.getEntityId() != (int) call(cause, "getId")) {
                call(Official.get(Handles.player(player), "connection"), "send", packet);
            }
        }
    }

    /** What is in a block. The core drops it itself when it breaks one. */
    public static int experience(Object block, Object state, Object level, Object position, Object tool, boolean drops) {
        String name = Bridges.fromOfficialState(state).getMaterial().getKey().toString();
        ThreadLocalRandom random = ThreadLocalRandom.current();
        if (!drops) {
            return 0;
        }
        if (name.equals(SPAWNER)) {
            return LEAST_OF_SPAWNER + random.nextInt(LEAST_OF_SPAWNER) + random.nextInt(LEAST_OF_SPAWNER);
        }
        int most = Experience.MOST.getOrDefault(name, 0);
        if (most <= 0 || Bridges.fromOfficial(tool).getEnchantments().keySet().stream().anyMatch(LevelAccess::takesAll)) {
            return 0;
        }
        return random.nextInt(Experience.LEAST.get(name), most + 1);
    }

    /** Silk touch leaves the experience in the block. */
    private static boolean takesAll(Enchantment enchantment) {
        return Element.of(enchantment).definition().get("effects") instanceof JsonObject effects
                && effects.has("minecraft:block_experience");
    }

    /** By the names of blocks. */
    private static final class Experience {
        private static final Map<String, Integer> LEAST = read("xp_min");
        private static final Map<String, Integer> MOST = read("xp_max");

        private static Map<String, Integer> read(String column) {
            Pack pack = HostContext.current().pack();
            int[] points = pack.tables().table("block").ints(column);
            List<String> names = pack.keys("block");
            Map<String, Integer> found = new HashMap<>();
            for (int i = 0; i < points.length; i++) {
                found.put(names.get(i), points[i]);
            }
            return found;
        }
    }
}
