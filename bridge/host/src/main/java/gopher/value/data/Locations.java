package gopher.value.data;

import gopher.value.nbt.Compound;
import java.util.List;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.World;

/** Block positions together with the world they are in. */
public final class Locations {
    private Locations() {}

    /** The location has no world when that world is not loaded. */
    public static Location toJava(Compound stored) {
        List<Object> position = stored.list("pos");
        World world = Bukkit.getWorld(NamespacedKey.fromString(stored.string("dimension")));
        return new Location(world, coordinate(position, 0), coordinate(position, 1), coordinate(position, 2));
    }

    private static int coordinate(List<Object> position, int index) {
        return ((Number) position.get(index)).intValue();
    }

    public static Compound stored(Location location) {
        if (location.getWorld() == null) {
            throw new IllegalArgumentException("the location has no world");
        }
        return Compound.builder().put("dimension", location.getWorld().getKey().toString())
                .put("pos", new int[] {location.getBlockX(), location.getBlockY(), location.getBlockZ()}).build();
    }
}
