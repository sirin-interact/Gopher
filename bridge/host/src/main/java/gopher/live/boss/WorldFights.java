package gopher.live.boss;

import gopher.live.world.HostWorld;
import java.util.Comparator;
import java.util.List;
import org.bukkit.Location;
import org.bukkit.Raid;
import org.bukkit.boss.DragonBattle;

/** The raids and the dragon of a world. */
public final class WorldFights {
    private WorldFights() {}

    public static List<Raid> getRaids(HostWorld self) {
        return HostRaid.in(self);
    }

    public static Raid getRaid(HostWorld self, int id) {
        return HostRaid.in(self).stream().filter(raid -> ((HostRaid) raid).getId() == id).findFirst().orElse(null);
    }

    /** Only one that goes on. The radius is in blocks. */
    public static Raid locateNearestRaid(HostWorld self, Location at, int radius) {
        if (radius < 0) {
            throw new IllegalArgumentException("a radius of " + radius);
        }
        Location from = new Location(self, at.getX(), at.getY(), at.getZ());
        return HostRaid.in(self).stream()
                .filter(raid -> raid.getStatus() == Raid.RaidStatus.ONGOING && raid.getLocation().distance(from) < radius)
                .min(Comparator.comparingDouble(raid -> raid.getLocation().distance(from))).orElse(null);
    }

    public static DragonBattle getEnderDragonBattle(HostWorld self) {
        return HostDragonBattle.of(self);
    }
}
