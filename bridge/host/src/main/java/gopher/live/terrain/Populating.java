package gopher.live.terrain;

import gopher.gen.Events;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.plugin.PluginHost;
import gopher.plugin.Subscriptions;
import java.util.Random;
import java.util.logging.Level;
import org.bukkit.Chunk;
import org.bukkit.generator.BlockPopulator;

/** Runs populators of the old kind, which work on a new chunk that is in the world already. Server thread only. */
public final class Populating {
    private Populating() {}

    /** From now on the core tells about chunks although no plugin listens. */
    static void begin() {
        Subscriptions subscriptions = PluginHost.current().subscriptions();
        subscriptions.always(Events.ChunkLoad.NUMBER);
        subscriptions.refresh();
    }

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
                Live.logger().log(Level.SEVERE, "The populator " + populator.getClass().getName() + " failed at the chunk "
                        + chunk.getX() + ", " + chunk.getZ() + " of " + world.getName(), e);
            }
        }
    }
}
