package gopher.live.entity;

import java.util.Map;

/** The numbers of a spawner in a minecart. What the file does not say is as in every new spawner. */
public final class SpawnerCart {
    private static final Map<String, Integer> USUAL = Map.of("Delay", 20, "MinSpawnDelay", 200, "MaxSpawnDelay", 800,
            "SpawnCount", 4, "MaxNearbyEntities", 6, "RequiredPlayerRange", 16, "SpawnRange", 4);

    private SpawnerCart() {}

    private static int number(HostEntity self, String name) {
        return self.field(name) instanceof Number number ? number.intValue() : USUAL.get(name);
    }

    private static void number(HostEntity self, String name, int value) {
        if (value < 0 && !name.equals("Delay")) {
            throw new IllegalArgumentException(name + " cannot be " + value);
        }
        self.field(name, (short) value);
    }

    public static int getDelay(HostEntity self) {
        return number(self, "Delay");
    }

    public static void setDelay(HostEntity self, int ticks) {
        number(self, "Delay", ticks);
    }

    public static int getMinSpawnDelay(HostEntity self) {
        return number(self, "MinSpawnDelay");
    }

    public static void setMinSpawnDelay(HostEntity self, int ticks) {
        number(self, "MinSpawnDelay", ticks);
    }

    public static int getMaxSpawnDelay(HostEntity self) {
        return number(self, "MaxSpawnDelay");
    }

    public static void setMaxSpawnDelay(HostEntity self, int ticks) {
        number(self, "MaxSpawnDelay", ticks);
    }

    public static int getSpawnCount(HostEntity self) {
        return number(self, "SpawnCount");
    }

    public static void setSpawnCount(HostEntity self, int count) {
        number(self, "SpawnCount", count);
    }

    public static int getMaxNearbyEntities(HostEntity self) {
        return number(self, "MaxNearbyEntities");
    }

    public static void setMaxNearbyEntities(HostEntity self, int count) {
        number(self, "MaxNearbyEntities", count);
    }

    public static int getRequiredPlayerRange(HostEntity self) {
        return number(self, "RequiredPlayerRange");
    }

    public static void setRequiredPlayerRange(HostEntity self, int blocks) {
        number(self, "RequiredPlayerRange", blocks);
    }

    public static int getSpawnRange(HostEntity self) {
        return number(self, "SpawnRange");
    }

    public static void setSpawnRange(HostEntity self, int blocks) {
        number(self, "SpawnRange", blocks);
    }
}
