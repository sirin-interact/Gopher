package gopher.value;

import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.boot.HostContext;
import gopher.boot.HostServer;
import gopher.value.block.BlockForms;
import gopher.value.profile.Profiles;
import java.util.UUID;
import java.util.function.Consumer;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.OfflinePlayer;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemFactory;

/** The methods of the server that make values. Worlds and players are added by a subclass. */
public abstract class ValueServer extends HostServer {
    private final ItemFactory items = HostContext.current().synthesizer().create(ValueModule.ITEM_FACTORY);

    @Override
    public ItemFactory getItemFactory() {
        return items;
    }

    @Override
    public BlockData createBlockData(Material material) {
        return BlockForms.of(material);
    }

    @Override
    public BlockData createBlockData(Material material, Consumer<? super BlockData> change) {
        BlockData data = BlockForms.of(material);
        if (change != null) {
            change.accept(data);
        }
        return data;
    }

    @Override
    public BlockData createBlockData(String text) {
        return BlockForms.parse(text);
    }

    @Override
    public BlockData createBlockData(Material material, String text) {
        return BlockForms.parse(material, text);
    }

    @Override
    public PlayerProfile createProfile(UUID id) {
        return createProfile(id, null);
    }

    @Override
    public PlayerProfile createProfile(String name) {
        return createProfile(null, name);
    }

    /** Players who are online are known completely. */
    @Override
    public PlayerProfile createProfile(UUID id, String name) {
        if (id == null && (name == null || name.isBlank())) {
            throw new IllegalArgumentException("a profile needs an id or a name");
        }
        Player player = id != null ? Bukkit.getPlayer(id) : Bukkit.getPlayerExact(name);
        PlayerProfile profile = player instanceof OfflinePlayer known ? known.getPlayerProfile() : null;
        return profile != null ? profile : createProfileExact(id, name);
    }

    @Override
    public PlayerProfile createProfileExact(UUID id, String name) {
        return Profiles.of(id, name);
    }

    @Override
    public org.bukkit.profile.PlayerProfile createPlayerProfile(UUID id, String name) {
        return createProfile(id, name);
    }

    @Override
    public org.bukkit.profile.PlayerProfile createPlayerProfile(UUID id) {
        return createProfile(id);
    }

    @Override
    public org.bukkit.profile.PlayerProfile createPlayerProfile(String name) {
        return createProfile(name);
    }
}
