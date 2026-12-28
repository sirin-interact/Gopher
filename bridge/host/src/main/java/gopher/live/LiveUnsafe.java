package gopher.live;

import gopher.live.entity.Snapshots;
import io.papermc.paper.entity.EntitySerializationFlag;
import java.util.concurrent.atomic.AtomicInteger;
import org.bukkit.World;
import org.bukkit.entity.Entity;

/** What the API asks its back doors about things that live in the core. */
public final class LiveUnsafe {
    /** The core counts up from zero and never gets here. */
    private static final AtomicInteger LAST_ENTITY = new AtomicInteger(1 << 30);

    private LiveUnsafe() {}

    public static String getMainLevelName(Object self) {
        return ServerState.text("level");
    }

    /** For entities that a plugin only shows to players. */
    public static int nextEntityId(Object self, World world) {
        return LAST_ENTITY.incrementAndGet();
    }

    public static byte[] serializeEntity(Object self, Entity entity, EntitySerializationFlag... flags) {
        return Snapshots.write(entity);
    }

    /** The entity is not in the world yet. */
    public static Entity deserializeEntity(
            Object self, byte[] data, World world, boolean keepId, boolean keepPassengers) {
        return Snapshots.read(data, world, keepId);
    }
}
