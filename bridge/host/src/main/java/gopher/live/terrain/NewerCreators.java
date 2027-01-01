package gopher.live.terrain;

import gopher.gen.Loc;
import io.papermc.paper.math.Position;
import org.bukkit.WorldCreator;

/** What creators of worlds can say since 26.1. */
final class NewerCreators {
    private NewerCreators() {}

    /** Where a new world is to begin, or null. */
    static Loc spawn(WorldCreator creator) {
        Position at = creator.forcedSpawnPosition();
        return at == null ? null
                : new Loc(0, at.blockX(), at.blockY(), at.blockZ(), creator.forcedSpawnYaw(), creator.forcedSpawnPitch());
    }
}
