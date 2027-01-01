package gopher.live.world;

import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.world.WorldClock;
import io.papermc.paper.world.chunk.ChunkGenerationState;
import java.util.List;
import java.util.concurrent.CompletableFuture;
import org.bukkit.NamespacedKey;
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

    // ---- clocks ----

    private static String field(WorldClock clock) {
        return "clock:" + clock.getKey();
    }

    private static Compound now(HostWorld world, WorldClock clock) {
        return world.field(field(clock)) instanceof Compound known ? known : Compound.EMPTY;
    }

    public static WorldClock getDefaultClock(HostWorld self) {
        return self.field("defaultClock") instanceof String name
                ? RegistryAccess.registryAccess().getRegistry(RegistryKey.WORLD_CLOCK).get(NamespacedKey.fromString(name)) : null;
    }

    public static long getFullTime(HostWorld self, WorldClock clock) {
        return now(self, clock).longInteger("ticks", 0);
    }

    public static void setFullTime(HostWorld self, WorldClock clock, long time) {
        if (time < 0) {
            throw new IllegalArgumentException("a clock cannot show " + time);
        }
        self.field(field(clock), Compound.of("ticks", time));
    }

    public static boolean isClockPaused(HostWorld self, WorldClock clock) {
        return now(self, clock).flag("paused", false);
    }

    public static void setClockPaused(HostWorld self, WorldClock clock, boolean paused) {
        self.field(field(clock), Compound.of("paused", Nbt.flag(paused)));
    }

    public static float getClockRate(HostWorld self, WorldClock clock) {
        return (float) now(self, clock).decimal("rate", 1);
    }

    public static void setClockRate(HostWorld self, WorldClock clock, float rate) {
        if (!(rate > 0) || Float.isInfinite(rate)) {
            throw new IllegalArgumentException("a clock cannot run at the rate " + rate);
        }
        self.field(field(clock), Compound.of("rate", rate));
    }
}
