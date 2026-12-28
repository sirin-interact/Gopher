package gopher.live.player;

import org.bukkit.Particle;

/** Methods of players that name a type which older versions of the API do not have. */
public final class NewerPlayer {
    private NewerPlayer() {}

    public static <T> void spawnParticle(HostPlayer self, Particle particle, double x, double y, double z, int count,
            double offsetX, double offsetY, double offsetZ, double speed, double speedY, double speedZ, T data,
            boolean force, Particle.RandomizationType randomization) {
        self.spawnParticle(particle, x, y, z, count, offsetX, offsetY, offsetZ, speed, data, force);
    }
}
