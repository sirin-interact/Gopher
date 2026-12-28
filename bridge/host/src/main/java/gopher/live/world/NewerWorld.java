package gopher.live.world;

import io.papermc.paper.world.chunk.ChunkGenerationState;
import java.util.List;
import java.util.concurrent.CompletableFuture;
import org.bukkit.Particle;
import org.bukkit.entity.Player;

/** Methods of worlds that name a type which older versions of the API do not have. */
public final class NewerWorld {
    private NewerWorld() {}

    public static ChunkGenerationState getChunkGenerationState(HostWorld self, int x, int z) {
        return self.isChunkGenerated(x, z) ? ChunkGenerationState.GENERATED : ChunkGenerationState.NOT_GENERATED;
    }

    public static <T> void spawnParticle(HostWorld self, Particle particle, List<Player> receivers, Player source,
            double x, double y, double z, int count, double offsetX, double offsetY, double offsetZ, double speed,
            double speedY, double speedZ, T data, boolean force, Particle.RandomizationType randomization) {
        self.spawnParticle(particle, receivers, source, x, y, z, count, offsetX, offsetY, offsetZ, speed, data, force);
    }

    public static CompletableFuture<ChunkGenerationState> getChunkGenerationStateAsync(HostWorld self, int x, int z) {
        return CompletableFuture.completedFuture(getChunkGenerationState(self, x, z));
    }
}
