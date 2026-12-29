package gopher.live.player;

import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.Statistic;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Player;

/** Changes of the numbers of somebody who may be away. While he is here, his own object does it. */
public final class OfflineStatistics {
    private OfflineStatistics() {}

    private static void add(HostOfflinePlayer self, Statistic statistic, String key, int amount) {
        if (amount == 0) {
            throw new IllegalArgumentException("a statistic cannot change by nothing");
        }
        int now = self.getPlayer() instanceof HostPlayer player ? Statistics.get(player, statistic, key)
                : Statistics.get(self.saved(), statistic, key);
        Statistics.set(self.getUniqueId(), statistic, key, Math.addExact(now, amount));
    }

    private static int positive(int amount) {
        if (amount <= 0) {
            throw new IllegalArgumentException("a statistic cannot change by " + amount);
        }
        return amount;
    }

    public static void setStatistic(HostOfflinePlayer self, Statistic statistic, int value) {
        Statistics.set(self.getUniqueId(), statistic, Statistics.untyped(statistic), value);
    }

    public static void setStatistic(HostOfflinePlayer self, Statistic statistic, Material material, int value) {
        Statistics.set(self.getUniqueId(), statistic, material.getKey().toString(), value);
    }

    public static void setStatistic(HostOfflinePlayer self, Statistic statistic, EntityType type, int value) {
        Statistics.set(self.getUniqueId(), statistic, type.getKey().toString(), value);
    }

    public static void incrementStatistic(HostOfflinePlayer self, Statistic statistic) {
        incrementStatistic(self, statistic, 1);
    }

    public static void incrementStatistic(HostOfflinePlayer self, Statistic statistic, int amount) {
        add(self, statistic, Statistics.untyped(statistic), positive(amount));
    }

    public static void incrementStatistic(HostOfflinePlayer self, Statistic statistic, Material material) {
        incrementStatistic(self, statistic, material, 1);
    }

    public static void incrementStatistic(HostOfflinePlayer self, Statistic statistic, Material material, int amount) {
        add(self, statistic, material.getKey().toString(), positive(amount));
    }

    public static void incrementStatistic(HostOfflinePlayer self, Statistic statistic, EntityType type) {
        incrementStatistic(self, statistic, type, 1);
    }

    public static void incrementStatistic(HostOfflinePlayer self, Statistic statistic, EntityType type, int amount) {
        add(self, statistic, type.getKey().toString(), positive(amount));
    }

    public static void decrementStatistic(HostOfflinePlayer self, Statistic statistic) {
        decrementStatistic(self, statistic, 1);
    }

    public static void decrementStatistic(HostOfflinePlayer self, Statistic statistic, int amount) {
        add(self, statistic, Statistics.untyped(statistic), -positive(amount));
    }

    public static void decrementStatistic(HostOfflinePlayer self, Statistic statistic, Material material) {
        decrementStatistic(self, statistic, material, 1);
    }

    public static void decrementStatistic(HostOfflinePlayer self, Statistic statistic, Material material, int amount) {
        add(self, statistic, material.getKey().toString(), -positive(amount));
    }

    public static void decrementStatistic(HostOfflinePlayer self, Statistic statistic, EntityType type) {
        decrementStatistic(self, statistic, type, 1);
    }

    public static void decrementStatistic(HostOfflinePlayer self, Statistic statistic, EntityType type, int amount) {
        add(self, statistic, type.getKey().toString(), -positive(amount));
    }

    public static Location getLastDeathLocation(HostOfflinePlayer self) {
        Player player = self.getPlayer();
        return player == null ? self.lastDeath() : player.getLastDeathLocation();
    }
}
