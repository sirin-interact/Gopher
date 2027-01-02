package gopher.live.terrain;

import gopher.live.Live;
import gopher.live.world.HostWorld;
import java.util.List;
import java.util.Random;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.logging.Level;
import org.bukkit.Chunk;
import org.bukkit.World;
import org.bukkit.generator.BlockPopulator;
import org.bukkit.generator.LimitedRegion;
import org.bukkit.generator.WorldInfo;
import org.bukkit.plugin.java.JavaPlugin;

/** The two kinds of populators. Those of the old one work on a new chunk that is in the world already. */
public final class Populating {
    private Populating() {}

    /** Whether populators of this class do something while a chunk is made. */
    private static final ClassValue<Boolean> IN_REGIONS = new ClassValue<>() {
        @Override
        protected Boolean computeValue(Class<?> type) {
            try {
                return type.getMethod("populate", WorldInfo.class, Random.class, int.class, int.class, LimitedRegion.class)
                        .getDeclaringClass() != BlockPopulator.class;
            } catch (NoSuchMethodException | LinkageError unclear) {
                return true;
            }
        }
    };

    /** Those of the newer kind, which work on land that is not in the world yet. */
    static List<BlockPopulator> inRegions(List<BlockPopulator> all) {
        return all.isEmpty() ? all : all.stream().filter(populator -> IN_REGIONS.get(populator.getClass())).toList();
    }

    private static final ClassValue<AtomicInteger> FAILURES = new ClassValue<>() {
        @Override
        protected AtomicInteger computeValue(Class<?> type) {
            return new AtomicInteger();
        }
    };

    /** Names the plugin, because the chunk only lacks what it wanted to add. Whoever fails in every chunk is not named for each. */
    static void failed(BlockPopulator populator, World world, int x, int z, Throwable e) {
        int times = FAILURES.get(populator.getClass()).incrementAndGet();
        if ((times & times - 1) != 0) {
            return;
        }
        String owner = "";
        try {
            owner = " of " + JavaPlugin.getProvidingPlugin(populator.getClass()).getName();
        } catch (IllegalArgumentException | IllegalStateException nobody) {
            // It comes from a library.
        }
        Live.logger().log(Level.SEVERE, "The populator " + populator.getClass().getName() + owner + " failed at the chunk "
                + x + ", " + z + " of " + world.getName() + (times == 1 ? "" : ", failure " + times), e);
    }

    /** Server thread only. */
    @SuppressWarnings("deprecation")
    public static void populate(HostWorld world, Chunk chunk) {
        if (world.getPopulators().isEmpty()) {
            return;
        }
        Random random = Terrain.decorating(world.getSeed(), chunk.getX(), chunk.getZ());
        for (BlockPopulator populator : world.getPopulators()) {
            try {
                populator.populate(world, random, chunk);
            } catch (RuntimeException | LinkageError e) {
                failed(populator, world, chunk.getX(), chunk.getZ(), e);
            }
        }
    }
}
