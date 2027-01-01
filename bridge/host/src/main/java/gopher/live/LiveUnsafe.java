package gopher.live;

import gopher.live.entity.Snapshots;
import io.papermc.paper.entity.EntitySerializationFlag;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicInteger;
import net.kyori.adventure.key.Key;
import org.bukkit.NamespacedKey;
import org.bukkit.RegionAccessor;
import org.bukkit.Registry;
import org.bukkit.World;
import org.bukkit.advancement.Advancement;
import org.bukkit.block.Biome;
import org.bukkit.entity.Entity;

/** What the API asks its back doors about things that live in the core. */
public final class LiveUnsafe {
    /** The core counts up from zero and never gets here. */
    private static volatile AtomicInteger lastEntity = new AtomicInteger(1 << 30);

    private LiveUnsafe() {}

    /** Before plugins start, reserve ids from the same counter as their official entities. */
    public static void entityCounter(AtomicInteger counter) {
        counter.accumulateAndGet(lastEntity.get(), Math::max);
        lastEntity = counter;
    }

    public static String getMainLevelName(Object self) {
        return ServerState.settings().level();
    }

    public static Advancement loadAdvancement(Object self, NamespacedKey key, String json) {
        return Live.advancements().add(key, json);
    }

    /** Nothing is written to the disk, so that plugins have to add what they need at every start, as nearly all do. */
    public static Advancement loadAdvancement(Object self, Key key, String json, boolean persistent) {
        return Live.advancements().add(Map.of(key.asString(), json)).getFirst();
    }

    public static List<Advancement> loadAdvancements(Object self, Map<Key, String> files, boolean persistent) {
        Map<String, String> byName = new LinkedHashMap<>();
        files.forEach((key, json) -> byName.put(key.asString(), json));
        return Live.advancements().add(byName);
    }

    public static boolean removeAdvancement(Object self, NamespacedKey key) {
        return Live.advancements().remove(key);
    }

    /** The same in the older versions. */
    public static int nextEntityId(Object self) {
        return lastEntity.incrementAndGet();
    }

    /** For entities that a plugin only shows to players. */
    public static int nextEntityId(Object self, World world) {
        return lastEntity.incrementAndGet();
    }

    public static NamespacedKey getBiomeKey(Object self, RegionAccessor world, int x, int y, int z) {
        return world.getBiome(x, y, z).getKey();
    }

    public static void setBiomeKey(Object self, RegionAccessor world, int x, int y, int z, NamespacedKey key) {
        Biome biome = Registry.BIOME.get(key);
        if (biome == null) {
            throw new IllegalStateException("there is no biome " + key);
        }
        world.setBiome(x, y, z, biome);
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
