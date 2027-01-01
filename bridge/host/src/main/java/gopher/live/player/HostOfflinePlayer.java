package gopher.live.player;

import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.live.Live;
import gopher.value.data.Locations;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.persistent.DataContainer;
import gopher.value.profile.Profiles;
import io.papermc.paper.persistence.PersistentDataContainerView;
import java.time.Duration;
import java.time.Instant;
import java.util.Date;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.bukkit.BanEntry;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.Statistic;
import org.bukkit.World;
import org.bukkit.configuration.serialization.SerializableAs;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Player;

/** Somebody who is not online, or was not when the object was made. */
@SerializableAs("Player")
public abstract class HostOfflinePlayer implements OfflinePlayer {
    private static final String ID = "UUID";

    private UUID id;
    private String name;

    public void describe(UUID id, String name) {
        this.id = id;
        this.name = name;
    }

    /** What the game has saved, or an empty compound for somebody who never played here. */
    Compound saved() {
        byte[] file = Live.core().serverOffline(id);
        return file == null ? Compound.EMPTY : (Compound) NbtReader.network(file);
    }

    /** The section that servers with plugins add to the file of a player. */
    private static Compound section(Compound saved, String name) {
        Compound section = saved.compound(name);
        return section == null ? Compound.EMPTY : section;
    }

    @Override
    public UUID getUniqueId() {
        return id;
    }

    @Override
    public String getName() {
        Player player = getPlayer();
        if (player != null) {
            return player.getName();
        }
        if (name == null) {
            name = section(saved(), "bukkit").string("lastKnownName");
        }
        return name;
    }

    @Override
    public PlayerProfile getPlayerProfile() {
        Player player = getPlayer();
        return player == null ? Profiles.of(id, getName()) : player.getPlayerProfile();
    }

    @Override
    public Player getPlayer() {
        return Live.players().byUuid(id);
    }

    @Override
    public boolean isOnline() {
        return getPlayer() != null;
    }

    @Override
    public boolean isConnected() {
        Player player = getPlayer();
        return player != null && player.isConnected();
    }

    @Override
    public boolean isOp() {
        return Live.operators().contains(id);
    }

    @Override
    public void setOp(boolean op) {
        Live.operators().set(id, op);
    }

    @Override
    public boolean isBanned() {
        return HostBanList.players().isBanned(id.toString());
    }

    @Override
    @SuppressWarnings("unchecked")
    public <E extends BanEntry<? super PlayerProfile>> E ban(String reason, Date until, String source) {
        return (E) HostBanList.players().addBan(getPlayerProfile(), reason, until, source);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <E extends BanEntry<? super PlayerProfile>> E ban(String reason, Instant until, String source) {
        return (E) HostBanList.players().addBan(getPlayerProfile(), reason, until, source);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <E extends BanEntry<? super PlayerProfile>> E ban(String reason, Duration length, String source) {
        return (E) HostBanList.players().addBan(getPlayerProfile(), reason, length, source);
    }

    @Override
    public boolean isWhitelisted() {
        return Whitelist.contains(id);
    }

    @Override
    public void setWhitelisted(boolean allowed) {
        Whitelist.set(this, allowed);
    }

    @Override
    public boolean hasPlayedBefore() {
        return !saved().isEmpty();
    }

    @Override
    public long getFirstPlayed() {
        return section(saved(), "bukkit").longInteger("firstPlayed", 0);
    }

    @Override
    @SuppressWarnings("deprecation")
    public long getLastPlayed() {
        return section(saved(), "bukkit").longInteger("lastPlayed", 0);
    }

    @Override
    public long getLastLogin() {
        return section(saved(), "Paper").longInteger("LastLogin", 0);
    }

    @Override
    public long getLastSeen() {
        Compound saved = saved();
        return section(saved, "Paper").longInteger("LastSeen", section(saved, "bukkit").longInteger("lastPlayed", 0));
    }

    @Override
    public Location getLocation() {
        Compound saved = saved();
        List<Object> at = saved.list("Pos");
        World world = worldOf(saved.string("Dimension"));
        if (at.size() < 3 || world == null) {
            return null;
        }
        List<Object> looks = saved.list("Rotation");
        return new Location(world, decimal(at, 0), decimal(at, 1), decimal(at, 2),
                looks.size() < 2 ? 0 : (float) decimal(looks, 0), looks.size() < 2 ? 0 : (float) decimal(looks, 1));
    }

    private static World worldOf(String dimension) {
        return dimension == null ? null : Live.worlds().byKey(NamespacedKey.fromString(dimension));
    }

    private static double decimal(List<Object> numbers, int index) {
        return ((Number) numbers.get(index)).doubleValue();
    }

    @Override
    public Location getRespawnLocation(boolean load) {
        Compound respawn = section(saved(), "respawn");
        List<Object> at = respawn.list("pos");
        World world = worldOf(respawn.string("dimension"));
        return at.size() < 3 || world == null ? null
                : new Location(world, decimal(at, 0), decimal(at, 1), decimal(at, 2),
                        (float) respawn.decimal("yaw", 0), (float) respawn.decimal("pitch", 0));
    }

    Location lastDeath() {
        Compound at = saved().compound("LastDeathLocation");
        return at == null || at.isEmpty() ? null : Locations.toJava(at);
    }

    @Override
    public int getStatistic(Statistic statistic) {
        Player player = getPlayer();
        return player == null ? Statistics.get(saved(), statistic, Statistics.untyped(statistic))
                : player.getStatistic(statistic);
    }

    @Override
    public int getStatistic(Statistic statistic, Material material) {
        Player player = getPlayer();
        return player == null ? Statistics.get(saved(), statistic, material.getKey().toString())
                : player.getStatistic(statistic, material);
    }

    @Override
    public int getStatistic(Statistic statistic, EntityType type) {
        Player player = getPlayer();
        return player == null ? Statistics.get(saved(), statistic, type.getKey().toString())
                : player.getStatistic(statistic, type);
    }

    @Override
    public PersistentDataContainerView getPersistentDataContainer() {
        return DataContainer.of(section(saved(), "BukkitValues"));
    }

    @Override
    public Map<String, Object> serialize() {
        Map<String, Object> form = new LinkedHashMap<>();
        form.put(ID, id.toString());
        return form;
    }

    /** Called by name when a configuration file is read. */
    public static OfflinePlayer deserialize(Map<String, Object> form) {
        return Live.players().offline(UUID.fromString((String) form.get(ID)));
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof OfflinePlayer player && player.getUniqueId().equals(id);
    }

    @Override
    public int hashCode() {
        return id.hashCode();
    }

    @Override
    public String toString() {
        return "CraftOfflinePlayer[UUID=" + id + "]";
    }
}
