package gopher.value.meta;

import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.value.nbt.Compound;
import gopher.value.profile.StoredProfiles;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;

/** Heads of players. */
public final class SkullTraits {
    private static final String PROFILE = "profile";
    private static final int MAX_NAME = 16;

    private SkullTraits() {}

    public static boolean hasOwner(HostMeta self) {
        return self.has(PROFILE) && (self.base(PROFILE).has("name") || self.base(PROFILE).has("id"));
    }

    public static String getOwner(HostMeta self) {
        return self.base(PROFILE).string("name");
    }

    public static boolean setOwner(HostMeta self, String name) {
        if (name != null && name.length() > MAX_NAME) {
            return false;
        }
        self.set(PROFILE, name == null ? null : Compound.of("name", name));
        return true;
    }

    public static PlayerProfile getPlayerProfile(HostMeta self) {
        return self.has(PROFILE) ? StoredProfiles.toProfile(self.base(PROFILE)) : null;
    }

    public static void setPlayerProfile(HostMeta self, PlayerProfile profile) {
        self.set(PROFILE, profile == null ? null : StoredProfiles.stored(profile));
    }

    public static org.bukkit.profile.PlayerProfile getOwnerProfile(HostMeta self) {
        return getPlayerProfile(self);
    }

    public static void setOwnerProfile(HostMeta self, org.bukkit.profile.PlayerProfile profile) {
        setPlayerProfile(self, (PlayerProfile) profile);
    }

    public static OfflinePlayer getOwningPlayer(HostMeta self) {
        PlayerProfile profile = getPlayerProfile(self);
        if (profile == null) {
            return null;
        }
        UUID id = profile.getId();
        return id != null ? Bukkit.getOfflinePlayer(id)
                : profile.getName() == null ? null : Bukkit.getOfflinePlayer(profile.getName());
    }

    public static boolean setOwningPlayer(HostMeta self, OfflinePlayer owner) {
        setPlayerProfile(self, owner == null ? null : owner.getPlayerProfile());
        return true;
    }

    public static NamespacedKey getNoteBlockSound(HostMeta self) {
        return self.get("note_block_sound") instanceof String sound ? NamespacedKey.fromString(sound) : null;
    }

    public static void setNoteBlockSound(HostMeta self, NamespacedKey sound) {
        self.set("note_block_sound", sound == null ? null : sound.toString());
    }
}
