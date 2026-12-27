package gopher.scenario;

import java.io.File;
import java.util.List;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;

/** A world without blocks. */
public abstract class FakeWorld implements World {
    private final UUID id = UUID.randomUUID();
    private String name;
    private NamespacedKey key;
    private Environment environment;

    void describe(String name, NamespacedKey key, Environment environment) {
        this.name = name;
        this.key = key;
        this.environment = environment;
    }

    @Override
    public String getName() {
        return name;
    }

    @Override
    public UUID getUID() {
        return id;
    }

    @Override
    public NamespacedKey getKey() {
        return key;
    }

    @Override
    public Environment getEnvironment() {
        return environment;
    }

    @Override
    public File getWorldFolder() {
        return new File(Bukkit.getWorldContainer(), name);
    }

    @Override
    public int getMinHeight() {
        return environment == Environment.NORMAL ? -64 : 0;
    }

    @Override
    public int getMaxHeight() {
        return environment == Environment.NORMAL ? 320 : 256;
    }

    @Override
    public List<Player> getPlayers() {
        return List.of();
    }

    @Override
    public List<Entity> getEntities() {
        return List.of();
    }

    @Override
    public Location getSpawnLocation() {
        return new Location(this, 0, 64, 0);
    }
}
